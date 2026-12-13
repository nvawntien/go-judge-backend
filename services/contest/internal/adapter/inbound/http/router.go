package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type Services struct {
	Queries        *application.Queries
	Management     *application.Management
	Core           *application.Core
	Results        *application.Results
	ProtectedReady bool
}

func NewRouter(s Services, authenticate gin.HandlerFunc, ready func(context.Context) error) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		defer func() {
			if recover() != nil {
				response.Error(c, response.CodeInternalError, "contest request failed")
			}
		}()
		ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	r.GET("/healthz", func(c *gin.Context) {
		if ready == nil || ready(c.Request.Context()) != nil {
			response.Error(c, response.CodeServiceUnavailable, "contest schema unavailable")
			return
		}
		c.JSON(200, gin.H{"status": "ok", "schema_version": 1})
	})
	r.GET("/api/v1/contests", func(c *gin.Context) {
		page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
		if err != nil {
			fail(c, application.ErrInvalid)
			return
		}
		size, err := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if err != nil {
			fail(c, application.ErrInvalid)
			return
		}
		views, total, err := s.Queries.List(c.Request.Context(), page, size)
		if err != nil {
			fail(c, err)
			return
		}
		items := []any{}
		for _, v := range views {
			items = append(items, viewJSON(v, false, s.ProtectedReady))
		}
		response.Success(c, response.CodeRetrieved, gin.H{"items": items, "total": total, "page": page, "page_size": size})
	})
	r.GET("/api/v1/contests/:contest_id", func(c *gin.Context) { detail(c, s, false) })
	r.GET("/api/v1/contests/:contest_id/standings", func(c *gin.Context) {
		view, err := s.Queries.Detail(c.Request.Context(), c.Param("contest_id"), false)
		if err != nil {
			fail(c, err)
			return
		}
		state, err := s.Results.Read(c.Request.Context(), view.ID)
		if err != nil {
			fail(c, err)
			return
		}
		rows := []any{}
		for _, v := range state.Rows {
			problems := []any{}
			for _, p := range v.Problems {
				problems = append(problems, gin.H{"problem_id": strconv.FormatInt(p.ProblemID, 10), "solved": p.Solved, "wrong_attempts": p.WrongAttempts, "pending": p.Pending, "penalty_minutes": p.PenaltyMinutes})
			}
			rows = append(rows, gin.H{"rank": v.Rank, "user_id": v.UserID, "solved": v.Solved, "penalty_minutes": v.PenaltyMinutes, "problems": problems})
		}
		response.Success(c, response.CodeRetrieved, gin.H{"contest_id": view.ID, "schedule_revision": strconv.FormatInt(view.Schedule.Revision, 10), "standings_revision": strconv.FormatInt(state.Revision, 10), "finalized": state.Finalized, "rows": rows})
	})
	protected := r.Group("/api/v1")
	protected.Use(func(c *gin.Context) {
		if !s.ProtectedReady || authenticate == nil {
			response.Error(c, response.CodeServiceUnavailable, "contest authenticated access unavailable")
			return
		}
		authenticate(c)
	})
	protected.Use(func(c *gin.Context) {
		claims, ok := auth.GetClaims(c)
		if !ok || !domain.IsCanonicalUUID(claims.UserID) {
			response.Error(c, response.CodeUnauthorized, "trusted session required")
			return
		}
		c.Next()
	})
	protected.GET("/contests/:contest_id/registration", func(c *gin.Context) {
		claims, _ := auth.GetClaims(c)
		registration, err := s.Queries.Registration(c.Request.Context(), c.Param("contest_id"), claims.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		var id any
		if registration != nil {
			id = registration.ID
		}
		response.Success(c, response.CodeRetrieved, gin.H{"registered": registration != nil, "registration_id": id})
	})
	protected.POST("/contests/:contest_id/registrations", func(c *gin.Context) {
		var empty struct{}
		if decode(c, &empty) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		claims, _ := auth.GetClaims(c)
		registration, err := s.Core.Register(c.Request.Context(), c.Param("contest_id"), claims.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, response.CodeCreated, gin.H{"registered": true, "registration_id": registration.ID})
	})
	admin := protected.Group("/admin/contests")
	admin.Use(func(c *gin.Context) {
		claims, _ := auth.GetClaims(c)
		if claims.Role != rbac.RoleAdmin {
			response.Error(c, response.CodeForbidden, "admin required")
			return
		}
		c.Next()
	})
	admin.GET("/:contest_id", func(c *gin.Context) { detail(c, s, true) })
	admin.GET("/:contest_id/corrections", func(c *gin.Context) {
		page, e1 := strconv.Atoi(c.DefaultQuery("page", "1"))
		size, e2 := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		if e1 != nil || e2 != nil {
			fail(c, application.ErrInvalid)
			return
		}
		rows, total, err := s.Results.Corrections(c.Request.Context(), c.Param("contest_id"), actorClaims(c), page, size)
		if err != nil {
			fail(c, err)
			return
		}
		items := []any{}
		for _, row := range rows {
			var eventID, operationID any
			if row.Fact != nil {
				eventID = row.Fact.ID
				operationID = row.Fact.Binding.OperationID
			}
			if row.Observation != nil {
				operationID = row.Observation.Binding.OperationID
			}
			items = append(items, gin.H{"correction_id": row.ID, "status": row.Status, "kind": row.Kind, "standings_revision": strconv.FormatInt(row.StandingsRevision, 10), "snapshot_id": row.SnapshotID, "rating_input_id": row.RatingInputID, "event_id": eventID, "operation_id": operationID})
		}
		response.Success(c, response.CodeRetrieved, gin.H{"items": items, "total": total, "page": page, "page_size": size})
	})
	admin.POST("", func(c *gin.Context) {
		var req struct {
			ID         string   `json:"contest_id"`
			Title      string   `json:"title"`
			StartsAt   string   `json:"starts_at"`
			ProblemIDs []string `json:"problem_ids"`
		}
		if decode(c, &req) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		start, err := time.Parse(time.RFC3339Nano, req.StartsAt)
		if err != nil || !strings.HasSuffix(req.StartsAt, "Z") {
			fail(c, application.ErrInvalid)
			return
		}
		ids := []int64{}
		for _, raw := range req.ProblemIDs {
			id, err := decimal(raw, false)
			if err != nil {
				fail(c, application.ErrInvalid)
				return
			}
			ids = append(ids, id)
		}
		_, err = s.Management.Create(c.Request.Context(), req.ID, req.Title, domain.Schedule{StartsAt: start, EndsAt: start.Add(90 * time.Minute), ProblemIDs: ids}, actorClaims(c))
		if err != nil {
			fail(c, err)
			return
		}
		v, err := s.Queries.Detail(c.Request.Context(), req.ID, true)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, response.CodeCreated, viewJSON(v, true, s.ProtectedReady))
	})
	admin.PATCH("/:contest_id", func(c *gin.Context) {
		var req struct {
			Title    string  `json:"title"`
			Revision string  `json:"expected_revision"`
			StartsAt *string `json:"starts_at,omitempty"`
		}
		if decode(c, &req) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		revision, err := decimal(req.Revision, true)
		if err != nil {
			fail(c, application.ErrInvalid)
			return
		}
		var proposed *time.Time
		if req.StartsAt != nil {
			at, err := time.Parse(time.RFC3339Nano, *req.StartsAt)
			if err != nil || !strings.HasSuffix(*req.StartsAt, "Z") {
				fail(c, application.ErrInvalid)
				return
			}
			proposed = &at
		}
		if err := s.Management.Edit(c.Request.Context(), c.Param("contest_id"), req.Title, revision, proposed, actorClaims(c)); err != nil {
			fail(c, err)
			return
		}
		v, err := s.Queries.Detail(c.Request.Context(), c.Param("contest_id"), true)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, response.CodeUpdated, viewJSON(v, true, s.ProtectedReady))
	})
	admin.POST("/:contest_id/schedule", func(c *gin.Context) {
		var req struct {
			Revision string `json:"expected_revision"`
		}
		if decode(c, &req) != nil {
			fail(c, application.ErrInvalid)
			return
		}
		revision, err := decimal(req.Revision, true)
		if err != nil {
			fail(c, application.ErrInvalid)
			return
		}
		if _, err := s.Management.Schedule(c.Request.Context(), c.Param("contest_id"), revision, actorClaims(c)); err != nil {
			fail(c, err)
			return
		}
		v, err := s.Queries.Detail(c.Request.Context(), c.Param("contest_id"), true)
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, response.CodeUpdated, viewJSON(v, true, s.ProtectedReady))
	})
	return r
}

// Trust only the actual peer address; forwarded headers cannot grant gateway trust.
func TrustedGateway(prefixes []netip.Prefix) gin.HandlerFunc {
	return func(c *gin.Context) {
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		address, parseErr := netip.ParseAddr(host)
		if err != nil || parseErr != nil {
			response.Error(c, response.CodeForbidden, "trusted gateway required")
			return
		}
		for _, prefix := range prefixes {
			if prefix.Contains(address.Unmap()) {
				return
			}
		}
		response.Error(c, response.CodeForbidden, "trusted gateway required")
	}
}

func detail(c *gin.Context, s Services, admin bool) {
	v, err := s.Queries.Detail(c.Request.Context(), c.Param("contest_id"), admin)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, viewJSON(v, admin, s.ProtectedReady))
}
func viewJSON(v application.ContestView, admin, protected bool) gin.H {
	ids := []string{}
	if admin || v.Confirmed && !v.Now.Before(v.Schedule.StartsAt) {
		for _, id := range v.Schedule.ProblemIDs {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
	}
	return gin.H{"contest_id": v.ID, "title": v.Metadata.Title, "starts_at": v.Schedule.StartsAt.UTC().Format(time.RFC3339Nano), "ends_at": v.Schedule.EndsAt.UTC().Format(time.RFC3339Nano), "schedule_revision": strconv.FormatInt(v.Schedule.Revision, 10), "state": v.State(), "problem_ids": ids, "capabilities": gin.H{"registration": protected && v.Confirmed && !v.Results.Finalized && v.Now.Before(v.Schedule.EndsAt), "submission": false, "reminders": false}}
}
func decode(c *gin.Context, v any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return application.ErrInvalid
	}
	return nil
}
func decimal(raw string, zero bool) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || (!zero && n == 0) || strconv.FormatInt(n, 10) != raw {
		return 0, application.ErrInvalid
	}
	return n, nil
}
func fail(c *gin.Context, err error) {
	code := response.CodeServiceUnavailable
	msg := "contest dependency unavailable"
	switch {
	case errors.Is(err, application.ErrForbidden):
		code = response.CodeForbidden
		msg = "contest action forbidden"
	case errors.Is(err, application.ErrInvalid):
		code = response.CodeParamInvalid
		msg = "invalid contest request"
	case errors.Is(err, application.ErrConflict):
		code = response.CodeConflict
		msg = "contest state conflict"
	case errors.Is(err, application.ErrNotFound):
		code = response.CodeNotFound
		msg = "contest not found"
	}
	response.Error(c, code, msg)
}

func actorClaims(c *gin.Context) auth.Claims { claims, _ := auth.GetClaims(c); return claims }

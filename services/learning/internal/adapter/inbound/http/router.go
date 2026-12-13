// Package http adapts Learning use cases without establishing an identity trust boundary.
package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	pkgmiddleware "go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/application"
	"go-judge-system/services/learning/internal/content"
	"go-judge-system/services/learning/internal/domain"
	"go.uber.org/zap"
)

const bodyLimit = 1 << 20
const requestTimeout = 5 * time.Second

type handlers struct {
	svc *application.Service
	now func() time.Time
}

// NewRouter panics for nil service or private middleware. The caller MUST supply
// verified gateway mTLS + shared authentication/revocation middleware; this router
// only consumes Claims and never authenticates request headers itself. Public
// handlers always use Guest, regardless of headers or preexisting claims.
func NewRouter(svc *application.Service, private gin.HandlerFunc) *gin.Engine {
	return newRouter(svc, private, time.Now)
}
func newRouter(svc *application.Service, private gin.HandlerFunc, now func() time.Time) *gin.Engine {
	if svc == nil || private == nil {
		panic("learning HTTP requires service and verified private middleware")
	}
	h := handlers{svc: svc, now: now}
	r := gin.New()
	r.Use(pkgmiddleware.Recovery(zap.NewNop()))
	r.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	public := r.Group("/api/v1/learning/roadmaps")
	public.GET("", h.catalog(false))
	public.GET("/:id", h.read(false, false))
	public.GET("/:id/nodes/:node", h.read(false, true))
	me := r.Group("/api/v1/me/learning", private, requireClaims(false))
	me.GET("/roadmaps", h.catalog(true))
	me.GET("/roadmaps/:id", h.read(true, false))
	me.GET("/roadmaps/:id/nodes/:node", h.read(true, true))
	me.GET("/continue", h.continueLearning)
	me.PUT("/roadmaps/:id/follow", h.follow)
	me.POST("/roadmaps/:id/nodes/:node/reading", h.markReading)
	admin := r.Group("/api/v1/admin/learning", private, requireClaims(true))
	admin.GET("/templates", h.templates)
	admin.POST("/roadmaps", h.save(false))
	admin.GET("/roadmaps/:id", h.definition)
	admin.PUT("/roadmaps/:id", h.save(true))
	return r
}

const actorKey = "learning.actor"

func requireClaims(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetClaims(c)
		if !ok || strings.TrimSpace(claims.UserID) == "" {
			response.Error(c, response.CodeUnauthorized, "authentication required")
			return
		}
		role, ok := rbac.ParseRole(string(claims.Role))
		if !ok || (staff && role != rbac.RoleModerator && role != rbac.RoleAdmin) {
			response.Error(c, response.CodeForbidden, "operation forbidden")
			return
		}
		c.Set(actorKey, application.Actor{UserID: claims.UserID, Role: role, PremiumUntil: claims.PremiumUntil})
		c.Next()
	}
}
func actor(c *gin.Context, private bool) application.Actor {
	if !private {
		return application.Actor{}
	}
	return c.MustGet(actorKey).(application.Actor)
}
func finish(c *gin.Context, code int, data any, err error) {
	if contextErr := c.Request.Context().Err(); contextErr != nil {
		err = contextErr
	}
	if err == nil {
		response.Success(c, code, data)
		return
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, response.CodeGatewayTimeout, "learning request timed out")
	case errors.Is(err, context.Canceled):
		response.Error(c, response.CodeServiceUnavailable, "learning request unavailable")
	case errors.Is(err, domain.ErrInvalid):
		response.Error(c, response.CodeBadRequest, "invalid learning request")
	case errors.Is(err, application.ErrNotFound):
		response.Error(c, response.CodeNotFound, "learning content not found")
	case errors.Is(err, application.ErrForbidden):
		response.Error(c, response.CodeForbidden, "operation forbidden")
	case errors.Is(err, application.ErrLocked), errors.Is(err, application.ErrConflict):
		response.Error(c, response.CodeConflict, "learning operation conflicts with current state")
	default:
		response.Error(c, response.CodeInternalServer, "learning request failed")
	}
}
func decode(c *gin.Context, dst any) bool {
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "application/json" {
		response.Error(c, response.CodeBadRequest, "application/json required")
		return false
	}
	raw, err := io.ReadAll(stdhttp.MaxBytesReader(c.Writer, c.Request.Body, bodyLimit))
	if err != nil {
		var tooLarge *stdhttp.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(c, response.CodePayloadTooLarge, "request body exceeds 1 MiB")
		} else {
			response.Error(c, response.CodeBadRequest, "invalid JSON body")
		}
		return false
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '{' {
		response.Error(c, response.CodeBadRequest, "JSON object required")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(dst); err == nil {
		var extra any
		err = dec.Decode(&extra)
		if err == io.EOF {
			return true
		}
	}
	response.Error(c, response.CodeBadRequest, "invalid JSON body")
	return false
}
func (h handlers) catalog(private bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a := actor(c, private)
		limit := 20
		if raw, exists := c.GetQuery("limit"); exists {
			var err error
			limit, err = strconv.Atoi(raw)
			if err != nil || limit < 1 || limit > 50 {
				response.Error(c, response.CodeBadRequest, "limit must be between 1 and 50")
				return
			}
		}
		page, err := h.svc.Catalog(c.Request.Context(), a, contenttrack.Track(c.Query("track")), c.Query("after"), limit, h.now)
		finish(c, response.CodeRetrieved, catalogWire(page), err)
	}
}
func (h handlers) read(private, node bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a := actor(c, private)
		if node {
			v, err := h.svc.ReadNode(c.Request.Context(), a, c.Param("id"), c.Param("node"), h.now)
			finish(c, response.CodeRetrieved, nodeWire(v), err)
			return
		}
		v, err := h.svc.Read(c.Request.Context(), a, c.Param("id"), h.now)
		finish(c, response.CodeRetrieved, roadmapWire(v), err)
	}
}
func (h handlers) continueLearning(c *gin.Context) {
	a := actor(c, true)
	views, err := h.svc.Continue(c.Request.Context(), a, h.now)
	items := make([]roadmapDTO, len(views))
	for i, v := range views {
		items[i] = roadmapWire(v)
	}
	finish(c, response.CodeRetrieved, struct {
		Items []roadmapDTO `json:"items"`
	}{items}, err)
}
func (h handlers) follow(c *gin.Context) {
	a := actor(c, true)
	var body followDTO
	if !decode(c, &body) {
		return
	}
	if body.Followed == nil {
		response.Error(c, response.CodeBadRequest, "followed is required")
		return
	}
	err := h.svc.Follow(c.Request.Context(), a, c.Param("id"), *body.Followed, h.now)
	finish(c, response.CodeUpdated, struct {
		Followed bool `json:"followed"`
	}{*body.Followed}, err)
}
func (h handlers) markReading(c *gin.Context) {
	a := actor(c, true)
	var body struct{}
	if !decode(c, &body) {
		return
	}
	err := h.svc.MarkReading(c.Request.Context(), a, c.Param("id"), c.Param("node"), h.now)
	finish(c, response.CodeUpdated, struct {
		ReadingDone bool `json:"reading_done"`
	}{true}, err)
}
func (h handlers) save(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a := actor(c, true)
		var body definitionDTO
		if !decode(c, &body) {
			return
		}
		if update {
			if body.idPresent && (body.ID == "" || body.ID != c.Param("id")) {
				response.Error(c, response.CodeBadRequest, "body id must match path id")
				return
			}
			body.ID = c.Param("id")
		}
		var err error
		code := response.CodeCreated
		if update {
			err = h.svc.Update(c.Request.Context(), a, body.definition())
			code = response.CodeUpdated
		} else {
			err = h.svc.Create(c.Request.Context(), a, body.definition())
		}
		finish(c, code, struct {
			ID string `json:"id"`
		}{body.ID}, err)
	}
}
func (h handlers) definition(c *gin.Context) {
	a := actor(c, true)
	r, err := h.svc.ReadDefinition(c.Request.Context(), a, c.Param("id"))
	finish(c, response.CodeRetrieved, definitionWire(application.Definition{ID: r.ID, Title: r.Title, Track: r.Track, Published: r.Published, Nodes: r.Nodes}), err)
}
func (h handlers) templates(c *gin.Context) {
	definitions := content.Templates()
	items := make([]definitionDTO, len(definitions))
	for i, d := range definitions {
		items[i] = definitionWire(d)
	}
	finish(c, response.CodeRetrieved, struct {
		Items []definitionDTO `json:"items"`
	}{items}, nil)
}

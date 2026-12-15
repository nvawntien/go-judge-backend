package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/moderation"
	"go-judge-system/pkg/response"
	"go-judge-system/services/discussion/internal/application"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

type Handler struct {
	Reads    application.Reads
	Commands application.Commands
}

func actor(c *gin.Context, private bool) (domain.Actor, bool) {
	if !private {
		return domain.Actor{}, true
	}
	claims, ok := auth.GetClaims(c)
	a := domain.Actor{ID: claims.UserID, Role: claims.Role, PremiumUntil: claims.PremiumUntil}
	if !ok || !a.SignedIn() {
		response.Error(c, response.CodeUnauthorized, "authentication required")
		return domain.Actor{}, false
	}
	return a, true
}
func fail(c *gin.Context, e error) {
	switch {
	case errors.Is(e, domain.ErrDenied):
		response.Error(c, response.CodeForbidden, "operation forbidden")
	case errors.Is(e, domain.ErrMissing):
		response.Error(c, response.CodeNotFound, "item unavailable")
	case errors.Is(e, domain.ErrInvalid):
		response.Error(c, response.CodeBadRequest, "invalid request")
	case errors.Is(e, domain.ErrConflict):
		response.Error(c, response.CodeConflict, "conflicting operation")
	default:
		response.Error(c, response.CodeServiceUnavailable, "discussion unavailable")
	}
}
func (h Handler) Read(scope string, private bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a, ok := actor(c, private)
		if !ok {
			return
		}
		values, e := url.ParseQuery(c.Request.URL.RawQuery)
		if e != nil {
			fail(c, domain.ErrInvalid)
			return
		}
		for k, v := range values {
			if len(v) != 1 || k != "q" && k != "tag" && k != "page" && k != "sort" {
				fail(c, domain.ErrInvalid)
				return
			}
		}
		q := port.Query{Scope: scope, PostID: c.Param("post_id"), Text: values.Get("q"), Tag: values.Get("tag"), Sort: values.Get("sort"), Page: 1}
		if q.Sort == "" {
			q.Sort = "latest"
		}
		if values.Has("page") {
			q.Page, e = strconv.Atoi(values.Get("page"))
			if e != nil || strconv.Itoa(q.Page) != values.Get("page") {
				fail(c, domain.ErrInvalid)
				return
			}
		}
		out, e := h.Reads.Read(c.Request.Context(), a, q)
		if e != nil {
			fail(c, e)
			return
		}
		response.Success(c, response.CodeSuccess, out)
	}
}

// Accept a flat, exact command shape. Never reinterpret duplicate or case-aliased fields.
func parse(c *gin.Context, action string) (application.Command, error) {
	cmd := application.Command{PostID: c.Param("post_id"), Action: action}
	fields := map[string]any{"command_id": &cmd.ID}
	decision := moderation.Decision{}
	switch action {
	case "submit":
		fields["title"] = &cmd.Draft.Title
		fields["teaser"] = &cmd.Draft.Teaser
		fields["body"] = &cmd.Draft.Body
		fields["tags"] = &cmd.Draft.Tags
		fields["prior_id"] = &cmd.PostID
	case "decide":
		fields["decision"] = &decision.Type
		fields["decision_id"] = &decision.ID
		fields["comment"] = &decision.Comment
		fields["reason"] = &decision.Reason
		fields["reason_category"] = &decision.Category
	case "comment":
		fields["body"] = &cmd.Body
		fields["parent_id"] = &cmd.CommentID
	case "report", "remove":
		fields["comment_id"] = &cmd.CommentID
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 131073))
	if err != nil || len(raw) > 131072 || !utf8.Valid(raw) || c.Request.URL.RawQuery != "" || c.ContentType() != "application/json" {
		return cmd, domain.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return cmd, domain.ErrInvalid
	}
	for d.More() {
		k, e := d.Token()
		key, ok := k.(string)
		if e != nil || !ok || fields[key] == nil {
			return cmd, domain.ErrInvalid
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) || json.Unmarshal(value, fields[key]) != nil {
			return cmd, domain.ErrInvalid
		}
		delete(fields, key)
	}
	if t, e := d.Token(); e != nil || t != json.Delim('}') || d.Decode(new(any)) != io.EOF {
		return cmd, domain.ErrInvalid
	}
	cmd.Decision = decision
	return cmd, nil
}
func (h Handler) Write(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		a, ok := actor(c, true)
		if !ok {
			return
		}
		cmd, err := parse(c, action)
		if err != nil {
			fail(c, err)
			return
		}
		receipt, err := h.Commands.Execute(c.Request.Context(), a, cmd)
		if err != nil {
			fail(c, err)
			return
		}
		data := gin.H{"id": receipt.TargetID, "post_id": receipt.PostID}
		if action == "claim" || action == "decide" {
			data["review_id"] = receipt.PostID
		}
		if action == "decide" {
			data["decision_id"] = cmd.Decision.ID
		}
		response.Success(c, response.CodeSuccess, data)
	}
}

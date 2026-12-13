package membership

import (
	"encoding/json"
	"io"
	"net/http"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"

	"github.com/gin-gonic/gin"
)

type Handler struct{ uc inbound.MembershipUseCase }

func NewHandler(uc inbound.MembershipUseCase) *Handler { return &Handler{uc: uc} }

func identity(c *gin.Context) (auth.Claims, bool) {
	c.Header("Cache-Control", "private, no-store")
	claims, ok := auth.GetClaims(c)
	if !ok {
		response.Error(c, response.CodeUnauthorized, "unauthorized")
	}
	return claims, ok
}

func bind(c *gin.Context, target any) bool {
	if c.ContentType() != "application/json" {
		response.Error(c, response.CodeBadRequest, "JSON payload is required")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		response.Error(c, response.CodeBadRequest, "invalid membership payload")
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		response.Error(c, response.CodeBadRequest, "invalid membership payload")
		return false
	}
	return true
}

func (h *Handler) Self(c *gin.Context) {
	claims, ok := identity(c)
	if !ok {
		return
	}
	res, err := h.uc.GetSelf(c.Request.Context(), claims)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, res)
}

func (h *Handler) Admin(c *gin.Context) {
	claims, ok := identity(c)
	if !ok {
		return
	}
	res, err := h.uc.GetAdmin(c.Request.Context(), claims, c.Param("user_id"))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, res)
}

func (h *Handler) Checkout(c *gin.Context) {
	claims, ok := identity(c)
	if !ok {
		return
	}
	var req dto.CheckoutRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.uc.Checkout(c.Request.Context(), claims, req)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	// Preserve the existing Auth cookie path, TTL and HttpOnly contract.
	c.SetCookie("access_token", res.Credentials.AccessToken, res.Credentials.AccessExpire, "/", "", false, true)
	c.SetCookie("refresh_token", res.Credentials.RefreshToken, res.Credentials.RefreshExpire, "/", "", false, true)
	response.Success(c, response.CodeSuccess, res)
}

func (h *Handler) Grant(c *gin.Context)  { h.change(c, false) }
func (h *Handler) Revoke(c *gin.Context) { h.change(c, true) }

func (h *Handler) change(c *gin.Context, revoke bool) {
	claims, ok := identity(c)
	if !ok {
		return
	}
	var req dto.MembershipRequest
	if !bind(c, &req) {
		return
	}
	var res dto.MembershipStatus
	var err error
	if revoke {
		res, err = h.uc.Revoke(c.Request.Context(), claims, c.Param("user_id"), req)
	} else {
		res, err = h.uc.Grant(c.Request.Context(), claims, c.Param("user_id"), req)
	}
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, res)
}

package user

import (
	"errors"
	"net/http"
	"strconv"

	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/domain"

	"github.com/gin-gonic/gin"
)

type UploadAvatarHandler struct {
	uc inbound.UploadAvatarUseCase
}

func NewUploadAvatarHandler(uc inbound.UploadAvatarUseCase) *UploadAvatarHandler {
	return &UploadAvatarHandler{uc: uc}
}

func (h *UploadAvatarHandler) Handle(c *gin.Context) {
	response.HandleWithFormAndClaims(
		c,
		h.uc.Execute,
		response.CodeSuccess,
	)
}

func (h *UploadAvatarHandler) Serve(c *gin.Context) {
	content, err := h.uc.ReadAvatar(c.Request.Context(), c.Param("user_id"), c.Param("filename"))
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		c.Status(http.StatusServiceUnavailable)
		return
	}
	defer content.Reader.Close()

	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "public, max-age=3600")
	c.Header("Content-Length", strconv.FormatInt(content.Size, 10))
	c.DataFromReader(http.StatusOK, content.Size, content.ContentType, content.Reader, nil)
}

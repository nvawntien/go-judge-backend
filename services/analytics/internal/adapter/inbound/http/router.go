package http

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
)

func NewRouter(verified gin.HandlerFunc, h Handler) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	r.GET("/api/v1/admin/kpi/activity", verified, middleware.RequireRole(rbac.RoleAdmin), h.Activity)
	return r
}

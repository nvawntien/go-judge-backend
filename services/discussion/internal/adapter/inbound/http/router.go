package http

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/services/discussion/internal/adapter/inbound/http/handler"
)

func NewRouter(h handler.Handler, verified gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() })
	pub := r.Group("/api/v1/discussion")
	pub.GET("/posts", h.Read("public", false))
	pub.GET("/posts/:post_id", h.Read("public", false))
	me := r.Group("/api/v1/me/discussion", verified)
	me.GET("/posts", h.Read("public", true))
	me.GET("/posts/:post_id", h.Read("public", true))
	me.GET("/history", h.Read("history", true))
	me.POST("/posts", h.Write("submit"))
	me.POST("/posts/:post_id/like", h.Write("like"))
	me.POST("/posts/:post_id/unlike", h.Write("unlike"))
	me.POST("/posts/:post_id/comments", h.Write("comment"))
	me.POST("/posts/:post_id/reports", h.Write("report"))
	staff := r.Group("/api/v1/moderation/discussion", verified)
	staff.GET("/queue", h.Read("queue", true))
	staff.GET("/reports", h.Read("reports", true))
	staff.GET("/published", h.Read("published", true))
	staff.POST("/posts/:post_id/claim", h.Write("claim"))
	staff.POST("/posts/:post_id/decisions", h.Write("decide"))
	staff.POST("/posts/:post_id/hide", h.Write("hide"))
	staff.POST("/posts/:post_id/remove", h.Write("remove"))
	return r
}

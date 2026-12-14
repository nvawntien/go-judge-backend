package http

import (
	"context"
	"github.com/gin-gonic/gin"
	"time"
)

const requestTimeout = 5 * time.Second

func requestBudget() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), requestTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

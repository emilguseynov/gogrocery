package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

func RequestLogger(c *gin.Context) {
	start := time.Now()
	c.Next()
	duration := time.Since(start)

	slog.Info(
		"request completed",
		"request_id", c.GetString("request_id"),
		"method", c.Request.Method,
		"path", c.Request.URL.Path,
		"status", c.Writer.Status(),
		"duration", duration,
		"client_ip", c.ClientIP(),
	)
}

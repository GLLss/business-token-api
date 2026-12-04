package middleware

import (
	"time"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/logging"
)

func Logger(logger *logging.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		logger.Info("request completed", map[string]any{
			"request_id": c.GetString("request_id"),
			"trace_id":   c.GetString("trace_id"),
			"method":     c.Request.Method,
			"path":       c.Request.URL.Path,
			"status":     c.Writer.Status(),
			"latency":    time.Since(start).String(),
		})
	}
}

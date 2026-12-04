package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"
)

const requestIDHeader = "X-Request-ID"
const traceIDHeader = "X-Trace-ID"
const traceParentHeader = "traceparent"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader(requestIDHeader)
		if requestID == "" {
			requestID = generateID()
		}
		traceID := c.GetHeader(traceIDHeader)
		if traceID == "" {
			traceID = generateID()
		}
		if parent := c.GetHeader(traceParentHeader); parent != "" {
			traceID = traceIDFromParent(parent, traceID)
		}
		c.Set("request_id", requestID)
		c.Set("trace_id", traceID)
		c.Writer.Header().Set(requestIDHeader, requestID)
		c.Writer.Header().Set(traceIDHeader, traceID)
		c.Writer.Header().Set(traceParentHeader, "00-"+traceID+requestID+"-01")
		c.Next()
	}
}

func traceIDFromParent(parent, fallback string) string {
	parts := strings.Split(parent, "-")
	if len(parts) != 4 || len(parts[1]) != 32 {
		return fallback
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return fallback
	}
	return parts[1]
}

func generateID() string {
	buffer := make([]byte, 16)
	_, _ = rand.Read(buffer)
	return hex.EncodeToString(buffer)
}

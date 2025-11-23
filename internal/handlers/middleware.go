package handlers

import (
	"avito/internal/logger"
	"time"

	"github.com/gin-gonic/gin"
)

func LoggingMiddleware(log logger.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		raw := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		clientIP := c.ClientIP()
		method := c.Request.Method
		statusCode := c.Writer.Status()

		if raw != "" {
			path = path + "?" + raw
		}

		log.Info(c.Request.Context(),
			"HTTP request",
			"status", statusCode,
			"latency_ms", latency.Milliseconds(),
			"client_ip", clientIP,
			"method", method,
			"path", path,
		)
	}
}

func ResponseFormatMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
	}
}

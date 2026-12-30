package middleware

import (
	"time"

	"rss-tracker-backend/utils"

	"github.com/gin-gonic/gin"
)

// AccessLog 输出访问日志，与业务日志分开打标，并记录状态码与耗时。
func AccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		latency := time.Since(start)
		query := ""
		if raw := c.Request.URL.RawQuery; raw != "" {
			query = "?" + raw
		}
		utils.Accessf("%3d | %10s | %15s | %-7s %s%s",
			c.Writer.Status(), latency.Round(time.Millisecond), c.ClientIP(),
			c.Request.Method, c.Request.URL.Path, query)
		if len(c.Errors) > 0 {
			utils.Errorf("[GIN] %s", c.Errors.String())
		}
	}
}

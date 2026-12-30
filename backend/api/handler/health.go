package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Health 无需鉴权的健康检查：检查 SQLite 是否可 ping，返回版本与运行时长。
func (h *Handler) Health(c *gin.Context) {
	status := "ok"
	databaseStatus := "ok"
	code := http.StatusOK

	if h.DB == nil {
		status = "error"
		databaseStatus = "unavailable"
		code = http.StatusServiceUnavailable
	} else if sqlDB, err := h.DB.DB(); err != nil {
		status = "error"
		databaseStatus = "error"
		code = http.StatusServiceUnavailable
	} else if err := sqlDB.Ping(); err != nil {
		status = "error"
		databaseStatus = "error"
		code = http.StatusServiceUnavailable
	}

	uptimeSeconds := int64(0)
	if !h.StartedAt.IsZero() {
		uptimeSeconds = int64(time.Since(h.StartedAt).Seconds())
	}

	version := h.Version
	if version == "" {
		version = "dev"
	}
	commit := h.Commit
	if commit == "" {
		commit = "unknown"
	}

	c.JSON(code, gin.H{
		"code": code,
		"data": gin.H{
			"status":         status,
			"database":       databaseStatus,
			"version":        version,
			"commit":         commit,
			"uptime_seconds": uptimeSeconds,
		},
	})
}

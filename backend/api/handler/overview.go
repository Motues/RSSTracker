package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Overview 一次性返回侧边栏需要的订阅与分组数据，减少轮询请求数。
func (h *Handler) Overview(c *gin.Context) {
	feeds, err := h.feedList()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取订阅失败", "api.errors.readFeedsFailed", nil)
		return
	}
	folders, err := h.folderList()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取分组失败", "api.errors.readFoldersFailed", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"feeds":   feeds,
			"folders": folders,
		},
	})
}

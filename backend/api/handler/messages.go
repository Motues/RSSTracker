package handler

import (
	"rss-tracker-backend/internal/apperr"

	"github.com/gin-gonic/gin"
)

// withMessage 给成功响应补充稳定的 message_key / message_params，message 保留兼容。
func withMessage(body gin.H, key string, params map[string]any) gin.H {
	if key != "" {
		body["message_key"] = key
		if len(params) > 0 {
			body["message_params"] = params
		}
	}
	return body
}

// fail 输出带本地化 key 的错误响应。
func fail(c *gin.Context, status int, message, key string, params map[string]any) {
	body := gin.H{"code": status, "message": message}
	c.JSON(status, withMessage(body, key, params))
}

// failErr 优先使用错误自带的本地化 key，否则回退到 fallbackKey。
func failErr(c *gin.Context, status int, message, fallbackKey string, err error) {
	if key, params, ok := apperr.Details(err); ok {
		fail(c, status, message, key, params)
		return
	}
	fail(c, status, message, fallbackKey, nil)
}

package middleware

import (
	"net/http"
	"strings"

	"rss-tracker-backend/utils"

	"github.com/gin-gonic/gin"
)

// TokenVersionFunc 返回当前有效的会话版本号。
type TokenVersionFunc func() int

// AuthMiddleware 校验 Bearer JWT：签名算法固定 HS256、必须带有效期，且版本号与当前会话一致。
func AuthMiddleware(secretKey string, tokenVersion TokenVersionFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			abortUnauthorized(c)
			return
		}

		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		username, version, err := utils.ParseToken(tokenString, secretKey)
		if err != nil {
			abortUnauthorized(c)
			return
		}
		if tokenVersion != nil && version != tokenVersion() {
			abortUnauthorized(c)
			return
		}

		c.Set("username", username)
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "Invalid token", "message_key": "api.errors.invalidToken"})
	c.Abort()
}

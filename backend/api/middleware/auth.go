package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func AuthMiddleware(secretKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "Invalid token", "message_key": "api.errors.invalidToken"})
			c.Abort()
			return
		}

		tokenString := authHeader[7:]
		token, _ := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
			return []byte(secretKey), nil
		})

		if token != nil && token.Valid {
			c.Next()
		} else {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "Invalid token", "message_key": "api.errors.invalidToken"})
			c.Abort()
		}
	}
}

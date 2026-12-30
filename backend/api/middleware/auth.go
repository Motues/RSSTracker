package middleware

import (
	"net/http"
	"rss-tracker-backend/internal/service"
	"strings"

	"rss-tracker-backend/utils"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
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

const (
	ctxAuthType      = "auth_type"
	ctxAPITokenID    = "api_token_id"
	ctxAPITokenScope = "api_token_scope"
)

// AuthMiddlewareWithAPITokens 同时支持登录 JWT 与自动化 API 令牌。
// API 令牌需以 rsst_ 开头，通过数据库哈希校验，并写入权限范围到上下文。
func AuthMiddlewareWithAPITokens(secretKey string, tokenVersion TokenVersionFunc, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			abortUnauthorized(c)
			return
		}
		tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))

		if strings.HasPrefix(tokenString, service.APITokenPrefix) {
			token, err := service.VerifyAPIToken(db, tokenString)
			if err != nil {
				abortUnauthorized(c)
				return
			}
			c.Set(ctxAuthType, "api_token")
			c.Set(ctxAPITokenID, token.ID)
			c.Set(ctxAPITokenScope, token.Scope)
			c.Set("username", "api-token:"+token.Name)
			c.Next()
			return
		}

		username, version, err := utils.ParseToken(tokenString, secretKey)
		if err != nil {
			abortUnauthorized(c)
			return
		}
		if tokenVersion != nil && version != tokenVersion() {
			abortUnauthorized(c)
			return
		}
		c.Set(ctxAuthType, "jwt")
		c.Set("username", username)
		c.Next()
	}
}

// IsAPIToken 判断当前请求是否通过自动化 API 令牌认证。
func IsAPIToken(c *gin.Context) bool {
	value, ok := c.Get(ctxAuthType)
	return ok && value == "api_token"
}

// APITokenScope 返回 API 令牌权限范围（JWT 请求返回空字符串）。
func APITokenScope(c *gin.Context) string {
	if !IsAPIToken(c) {
		return ""
	}
	if value, ok := c.Get(ctxAPITokenScope); ok {
		if scope, ok := value.(string); ok {
			return scope
		}
	}
	return ""
}

// RequireJWT 拒绝使用 API 令牌访问敏感/写操作接口（仅登录会话可用）。
func RequireJWT() gin.HandlerFunc {
	return func(c *gin.Context) {
		if IsAPIToken(c) {
			abortForbidden(c)
			return
		}
		c.Next()
	}
}

// RequireRefreshOrJWT 允许登录会话或具备 refresh 权限的 API 令牌访问。
func RequireRefreshOrJWT() gin.HandlerFunc {
	return func(c *gin.Context) {
		if IsAPIToken(c) && APITokenScope(c) != service.TokenScopeRefresh {
			abortForbidden(c)
			return
		}
		c.Next()
	}
}

func abortUnauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "Invalid token", "message_key": "api.errors.invalidToken"})
	c.Abort()
}

func abortForbidden(c *gin.Context) {
	c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "该接口需要登录会话或更高权限", "message_key": "api.errors.apiTokenForbidden"})
	c.Abort()
}

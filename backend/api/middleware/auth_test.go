package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/internal/service"
	"rss-tracker-backend/utils"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAuthMiddlewareChecksTokenVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	version := 2
	router := gin.New()
	router.Use(AuthMiddleware("secret", func() int { return version }))
	router.GET("/protected", func(c *gin.Context) {
		username, _ := c.Get("username")
		c.JSON(http.StatusOK, gin.H{"username": username})
	})

	token, err := utils.GenerateToken("alice", "secret", 2)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	do := func(auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/protected", nil)
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	w := do(token)
	if w.Code != http.StatusOK {
		t.Fatalf("valid token status = %d body = %s", w.Code, w.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["username"] != "alice" {
		t.Fatalf("username = %v", body["username"])
	}

	// 版本号递增后旧 Token 必须失效
	version = 3
	if w := do(token); w.Code != http.StatusUnauthorized {
		t.Fatalf("stale version status = %d, want 401", w.Code)
	}
	if w := do("not-a-jwt"); w.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d, want 401", w.Code)
	}
	if w := do(""); w.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", w.Code)
	}
}

func TestAPITokenAuthScopesAndGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&database.APIToken{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	create := func(name, scope string) string {
		plain, prefix, hash, err := service.GenerateAPIToken()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		token := database.APIToken{Name: name, TokenHash: hash, Prefix: prefix, Scope: scope}
		if err := db.Create(&token).Error; err != nil {
			t.Fatalf("create token: %v", err)
		}
		return plain
	}
	readToken := create("reader", service.TokenScopeRead)
	refreshToken := create("refresher", service.TokenScopeRefresh)

	router := gin.New()
	router.Use(AuthMiddlewareWithAPITokens("secret", func() int { return 1 }, db))
	router.GET("/read", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"scope": APITokenScope(c), "api": IsAPIToken(c)})
	})
	router.GET("/refresh", RequireRefreshOrJWT(), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	router.POST("/write", RequireJWT(), func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	do := func(method, path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}

	// 只读令牌：可以读取，但不能刷新或写入
	if w := do(http.MethodGet, "/read", readToken); w.Code != http.StatusOK {
		t.Fatalf("read token /read = %d body=%s", w.Code, w.Body.String())
	}
	if w := do(http.MethodGet, "/refresh", readToken); w.Code != http.StatusForbidden {
		t.Fatalf("read token /refresh = %d, want 403", w.Code)
	}
	if w := do(http.MethodPost, "/write", readToken); w.Code != http.StatusForbidden {
		t.Fatalf("read token /write = %d, want 403", w.Code)
	}

	// 刷新令牌：可以读取与触发刷新，但仍不能执行写操作
	if w := do(http.MethodGet, "/read", refreshToken); w.Code != http.StatusOK {
		t.Fatalf("refresh token /read = %d", w.Code)
	}
	if w := do(http.MethodGet, "/refresh", refreshToken); w.Code != http.StatusOK {
		t.Fatalf("refresh token /refresh = %d body=%s", w.Code, w.Body.String())
	}
	if w := do(http.MethodPost, "/write", refreshToken); w.Code != http.StatusForbidden {
		t.Fatalf("refresh token /write = %d, want 403", w.Code)
	}

	// 登录 JWT 仍可执行写操作
	jwtToken, err := utils.GenerateToken("alice", "secret", 1)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	if w := do(http.MethodPost, "/write", jwtToken); w.Code != http.StatusOK {
		t.Fatalf("jwt /write = %d body=%s", w.Code, w.Body.String())
	}

	// 伪造/不存在的令牌返回 401
	if w := do(http.MethodGet, "/read", "rsst_invalid"); w.Code != http.StatusUnauthorized {
		t.Fatalf("invalid api token = %d, want 401", w.Code)
	}

	// 校验 last_used_at 已被记录
	var stored database.APIToken
	if err := db.Where("name = ?", "reader").First(&stored).Error; err != nil {
		t.Fatalf("query token: %v", err)
	}
	if stored.LastUsedAt == nil {
		t.Fatal("last_used_at not updated")
	}
}

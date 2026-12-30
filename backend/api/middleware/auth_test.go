package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"rss-tracker-backend/utils"
	"testing"

	"github.com/gin-gonic/gin"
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

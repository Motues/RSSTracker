package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/account"
	"rss-tracker-backend/internal/database"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newAccountTestHandler(t *testing.T) *Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dsn := filepath.Join(t.TempDir(), "account-api.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("underlying db: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.Setting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := &config.Config{
		AppUsername: config.DefaultUsername,
		AppPassword: config.DefaultPassword,
		JWTSecret:   "test-secret",
	}
	store, err := account.NewStore(db, cfg)
	if err != nil {
		t.Fatalf("new account store: %v", err)
	}
	return &Handler{DB: db, Config: cfg, Account: store}
}

func accountRequest(t *testing.T, router *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func decodeAccountResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", w.Body.String(), err)
	}
	return body
}

func TestLoginFlagAndAccountUpdateFlow(t *testing.T) {
	h := newAccountTestHandler(t)
	router := gin.New()
	router.POST("/api/login", h.Login)
	router.GET("/api/account", h.GetAccount)
	router.PUT("/api/account", h.UpdateAccount)

	// 默认凭据登录应返回提醒标记
	w := accountRequest(t, router, http.MethodPost, "/api/login", map[string]any{
		"username": config.DefaultUsername,
		"password": config.DefaultPassword,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("default login status = %d body = %s", w.Code, w.Body.String())
	}
	body := decodeAccountResponse(t, w)
	if body["using_default_credentials"] != true {
		t.Fatalf("default login flag = %v", body["using_default_credentials"])
	}
	if token, _ := body["token"].(string); token == "" {
		t.Fatal("default login should return a token")
	}

	// 读取当前账号
	w = accountRequest(t, router, http.MethodGet, "/api/account", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get account status = %d body = %s", w.Code, w.Body.String())
	}
	data, _ := decodeAccountResponse(t, w)["data"].(map[string]any)
	if data["username"] != config.DefaultUsername || data["using_default_credentials"] != true {
		t.Fatalf("initial account data = %v", data)
	}

	// 修改用户名和密码
	w = accountRequest(t, router, http.MethodPut, "/api/account", map[string]any{
		"current_password": config.DefaultPassword,
		"username":         "root",
		"new_password":     "new-password-1",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update account status = %d body = %s", w.Code, w.Body.String())
	}
	body = decodeAccountResponse(t, w)
	if body["message_key"] != "api.account.updated" {
		t.Fatalf("update message_key = %v", body["message_key"])
	}
	data, _ = body["data"].(map[string]any)
	if data["username"] != "root" || data["using_default_credentials"] != false {
		t.Fatalf("updated account data = %v", data)
	}

	// 旧凭据失效，新凭据可登录且不再提示默认凭据
	w = accountRequest(t, router, http.MethodPost, "/api/login", map[string]any{
		"username": config.DefaultUsername,
		"password": config.DefaultPassword,
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("old login status = %d body = %s", w.Code, w.Body.String())
	}

	w = accountRequest(t, router, http.MethodPost, "/api/login", map[string]any{
		"username": "root",
		"password": "new-password-1",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("new login status = %d body = %s", w.Code, w.Body.String())
	}
	if decodeAccountResponse(t, w)["using_default_credentials"] != false {
		t.Fatal("new credentials should not trigger the default reminder")
	}

	// 当前密码错误时返回可本地化的错误 key
	w = accountRequest(t, router, http.MethodPut, "/api/account", map[string]any{
		"current_password": "wrong-password",
		"username":         "root",
		"new_password":     "another-password",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password status = %d body = %s", w.Code, w.Body.String())
	}
	if decodeAccountResponse(t, w)["message_key"] != "api.errors.currentPasswordIncorrect" {
		t.Fatalf("wrong current password body = %s", w.Body.String())
	}
}

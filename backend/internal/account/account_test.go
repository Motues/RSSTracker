package account

import (
	"path/filepath"
	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestStore(t *testing.T, cfg *config.Config) (*Store, *gorm.DB) {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "account.db")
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

	store, err := NewStore(db, cfg)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store, db
}

func appErrKey(err error) string {
	key, _, _ := apperr.Details(err)
	return key
}

func TestDefaultsUseDefaultCredentials(t *testing.T) {
	store, _ := newTestStore(t, nil)
	if store.Username() != config.DefaultUsername {
		t.Fatalf("username = %q", store.Username())
	}
	if !store.UsingDefaultCredentials() {
		t.Fatal("fresh store should be using default credentials")
	}
	if !store.Verify(config.DefaultUsername, config.DefaultPassword) {
		t.Fatal("default credentials should verify")
	}
	if store.Verify(config.DefaultUsername, "wrong-password") {
		t.Fatal("wrong password should not verify")
	}
}

func TestEnvOverrideIsNotDefault(t *testing.T) {
	store, _ := newTestStore(t, &config.Config{AppUsername: "alice", AppPassword: "s3cret-pass"})
	if store.Username() != "alice" {
		t.Fatalf("username = %q", store.Username())
	}
	if store.UsingDefaultCredentials() {
		t.Fatal("env credentials should not be treated as defaults")
	}
	if !store.Verify("alice", "s3cret-pass") {
		t.Fatal("env credentials should verify")
	}
}

func TestUpdatePersistsAndReloads(t *testing.T) {
	store, db := newTestStore(t, nil)
	newName := "  root  "
	username, usingDefault, err := store.Update("password", &newName, "new-password-1")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if username != "root" {
		t.Fatalf("username = %q", username)
	}
	if usingDefault {
		t.Fatal("updated credentials should not be default")
	}
	if store.Verify(config.DefaultUsername, config.DefaultPassword) {
		t.Fatal("old credentials should stop working")
	}
	if !store.Verify("root", "new-password-1") {
		t.Fatal("new credentials should verify")
	}

	// 重启后应从数据库恢复修改过的用户名与密码
	reloaded, err := NewStore(db, &config.Config{
		AppUsername: config.DefaultUsername,
		AppPassword: config.DefaultPassword,
	})
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if reloaded.Username() != "root" || !reloaded.Verify("root", "new-password-1") {
		t.Fatal("saved credentials were not reloaded")
	}
	if reloaded.UsingDefaultCredentials() {
		t.Fatal("reloaded credentials should not be default")
	}
}

func TestUpdateValidationAndPartialChanges(t *testing.T) {
	store, _ := newTestStore(t, nil)

	if _, _, err := store.Update("wrong-password", nil, "new-password-1"); appErrKey(err) != "api.errors.currentPasswordIncorrect" {
		t.Fatalf("wrong current password error = %v", err)
	}
	if _, _, err := store.Update("password", nil, "short"); appErrKey(err) != "api.errors.passwordTooShort" {
		t.Fatalf("short password error = %v", err)
	}
	if _, _, err := store.Update("password", nil, ""); appErrKey(err) != "api.errors.accountUnchanged" {
		t.Fatalf("unchanged error = %v", err)
	}

	// 只改用户名，密码保持不变
	newName := "admin2"
	if _, usingDefault, err := store.Update("password", &newName, ""); err != nil || usingDefault {
		t.Fatalf("username-only update: usingDefault=%v err=%v", usingDefault, err)
	}
	if !store.Verify("admin2", "password") {
		t.Fatal("username-only update should keep the password")
	}

	// 改密码后再改回默认密码，默认凭据提示应重新出现
	defaultName := config.DefaultUsername
	if _, _, err := store.Update("password", &defaultName, ""); err != nil {
		t.Fatalf("restore username: %v", err)
	}
	if !store.UsingDefaultCredentials() {
		t.Fatal("restoring admin + default password should be flagged as default")
	}
	if _, _, err := store.Update("password", nil, "new-password-1"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	if _, usingDefault, err := store.Update("new-password-1", nil, config.DefaultPassword); err != nil || !usingDefault {
		t.Fatalf("restore default password: usingDefault=%v err=%v", usingDefault, err)
	}
}

// Package account 管理单个管理员账号（用户名 + 密码哈希）。
// 环境变量 RSS_USER / RSS_PASS 只是初始默认值；在设置页修改后，
// 用户名与密码哈希写入 settings 表并优先于环境变量，重启后仍然生效。
package account

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"rss-tracker-backend/config"
	"rss-tracker-backend/internal/apperr"
	"rss-tracker-backend/internal/database"
	"rss-tracker-backend/utils"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	keyUsername     = "account_username"
	keyPasswordHash = "account_password_hash"
	keyTokenVersion = "account_token_version"

	MinPasswordLength = 8
	MaxPasswordLength = 128
	MaxUsernameLength = 64
)

// Store 保存内存中的当前账号，并负责读写 settings 表里的凭据。
type Store struct {
	db *gorm.DB

	mu           sync.RWMutex
	username     string
	passwordHash string
	// tokenVersion 会话版本号：随 JWT 下发，改密码/退出所有设备时递增。
	tokenVersion int
	// usingDefault 表示当前用户名和密码仍是出厂默认值（admin / password）
	usingDefault bool
}

// NewStore 加载账号：数据库里有保存值就用保存值，否则回退到环境变量/默认值。
func NewStore(db *gorm.DB, cfg *config.Config) (*Store, error) {
	username := config.DefaultUsername
	password := config.DefaultPassword
	if cfg != nil {
		if cfg.AppUsername != "" {
			username = cfg.AppUsername
		}
		if cfg.AppPassword != "" {
			password = cfg.AppPassword
		}
	}

	storedUsername, storedHash, tokenVersion := loadStoredCredentials(db)
	if storedUsername != "" {
		username = storedUsername
	}

	hash := storedHash
	if hash == "" {
		var err error
		hash, err = hashPassword(password)
		if err != nil {
			return nil, fmt.Errorf("初始化账号密码失败: %w", err)
		}
	}

	return &Store{
		db:           db,
		username:     username,
		passwordHash: hash,
		tokenVersion: tokenVersion,
		usingDefault: username == config.DefaultUsername && verifyPassword(hash, config.DefaultPassword),
	}, nil
}

// loadStoredCredentials 读取账号设置；读取失败时回退，不阻塞启动。
func loadStoredCredentials(db *gorm.DB) (string, string, int) {
	if db == nil {
		return "", "", 0
	}
	var rows []database.Setting
	if err := db.Where("name IN ?", []string{keyUsername, keyPasswordHash, keyTokenVersion}).Find(&rows).Error; err != nil {
		utils.Warnf("[Account] 读取账号设置失败，回退到环境变量默认值: %v", err)
		return "", "", 0
	}

	var username, hash string
	version := 0
	for _, row := range rows {
		switch row.Name {
		case keyUsername:
			username = row.Value
		case keyPasswordHash:
			hash = row.Value
		case keyTokenVersion:
			if parsed, err := strconv.Atoi(strings.TrimSpace(row.Value)); err == nil && parsed >= 0 {
				version = parsed
			}
		}
	}
	return strings.TrimSpace(username), strings.TrimSpace(hash), version
}

// Username 返回当前用户名。
func (s *Store) Username() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.username
}

// UsingDefaultCredentials 当前是否仍在使用默认用户名和密码。
func (s *Store) UsingDefaultCredentials() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.usingDefault
}

// TokenVersion 返回当前会话版本号，用于签发与校验 JWT。
func (s *Store) TokenVersion() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tokenVersion
}

// InvalidateTokens 递增会话版本号，使所有已签发 Token 立即失效。
func (s *Store) InvalidateTokens() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return apperr.New("api.errors.accountUnavailable", "账号存储不可用", nil)
	}
	next := s.tokenVersion + 1
	row := database.Setting{Name: keyTokenVersion, Value: strconv.Itoa(next)}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&row).Error; err != nil {
		return apperr.Wrap("api.errors.saveAccountFailed", "保存账号失败: "+err.Error(), nil, err)
	}
	s.tokenVersion = next
	return nil
}

// Verify 校验登录凭据。
func (s *Store) Verify(username, password string) bool {
	s.mu.RLock()
	hash, currentUsername := s.passwordHash, s.username
	s.mu.RUnlock()

	if subtle.ConstantTimeCompare([]byte(currentUsername), []byte(username)) != 1 {
		return false
	}
	return verifyPassword(hash, password)
}

// Update 验证当前密码后更新用户名和/或密码。
// newUsername 为 nil、newPassword 为空时表示保持不变；两者都没有变化会返回错误。
func (s *Store) Update(currentPassword string, newUsername *string, newPassword string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !verifyPassword(s.passwordHash, currentPassword) {
		return "", false, apperr.New("api.errors.currentPasswordIncorrect", "当前密码不正确", nil)
	}

	targetUsername := s.username
	if newUsername != nil {
		targetUsername = strings.TrimSpace(*newUsername)
		if targetUsername == "" {
			return "", false, apperr.New("api.errors.usernameRequired", "用户名不能为空", nil)
		}
		if utf8.RuneCountInString(targetUsername) > MaxUsernameLength {
			return "", false, apperr.New(
				"api.errors.usernameTooLong",
				fmt.Sprintf("用户名不能超过 %d 个字符", MaxUsernameLength),
				map[string]any{"max": MaxUsernameLength},
			)
		}
	}

	targetHash := s.passwordHash
	usernameChanged := targetUsername != s.username
	passwordChanged := false
	if newPassword != "" {
		if err := ValidatePassword(newPassword); err != nil {
			return "", false, err
		}
		if !verifyPassword(s.passwordHash, newPassword) {
			hash, err := hashPassword(newPassword)
			if err != nil {
				return "", false, apperr.Wrap("api.errors.saveAccountFailed", "保存账号失败", nil, err)
			}
			targetHash = hash
			passwordChanged = true
		}
	}

	if !usernameChanged && !passwordChanged {
		return "", false, apperr.New("api.errors.accountUnchanged", "用户名和密码没有变化", nil)
	}
	if s.db == nil {
		return "", false, apperr.New("api.errors.accountUnavailable", "账号存储不可用", nil)
	}

	rows := []database.Setting{
		{Name: keyUsername, Value: targetUsername},
		{Name: keyPasswordHash, Value: targetHash},
		// 账号凭据变更后旧 Token 一律失效
		{Name: keyTokenVersion, Value: strconv.Itoa(s.tokenVersion + 1)},
	}
	if err := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value"}),
	}).Create(&rows).Error; err != nil {
		return "", false, apperr.Wrap("api.errors.saveAccountFailed", "保存账号失败: "+err.Error(), nil, err)
	}

	usingDefault := targetUsername == config.DefaultUsername && verifyPassword(targetHash, config.DefaultPassword)
	s.username = targetUsername
	s.passwordHash = targetHash
	s.tokenVersion++
	s.usingDefault = usingDefault
	return targetUsername, usingDefault, nil
}

// ValidatePassword 校验新密码长度。
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < MinPasswordLength {
		return apperr.New(
			"api.errors.passwordTooShort",
			fmt.Sprintf("密码长度至少 %d 位", MinPasswordLength),
			map[string]any{"min": MinPasswordLength},
		)
	}
	if length > MaxPasswordLength {
		return apperr.New(
			"api.errors.passwordTooLong",
			fmt.Sprintf("密码长度不能超过 %d 位", MaxPasswordLength),
			map[string]any{"max": MaxPasswordLength},
		)
	}
	return nil
}

// 口令先做 SHA-256 再交给 bcrypt：避免 bcrypt 的 72 字节限制截断长密码。
func prehash(password string) []byte {
	sum := sha256.Sum256([]byte(password))
	out := make([]byte, base64.StdEncoding.EncodedLen(len(sum)))
	base64.StdEncoding.Encode(out, sum[:])
	return out
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(prehash(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func verifyPassword(hash, password string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), prehash(password)) == nil
}

package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"rss-tracker-backend/internal/database"

	"gorm.io/gorm"
)

// API 令牌前缀与权限范围
const (
	APITokenPrefix    = "rsst_"
	TokenScopeRead    = "read"    // 只读：仅允许读取订阅、文章等数据
	TokenScopeRefresh = "refresh" // 刷新：只读权限 + 触发抓取/刷新任务
)

// IsValidAPITokenScope 判断令牌权限是否合法
func IsValidAPITokenScope(scope string) bool {
	return scope == TokenScopeRead || scope == TokenScopeRefresh
}

// HashAPIToken 计算令牌 SHA-256 哈希（数据库只保存哈希）
func HashAPIToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIToken 生成新的明文令牌、展示用前缀与哈希值
func GenerateAPIToken() (plain, prefix, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	tokenBody := base64.RawURLEncoding.EncodeToString(buf)
	plain = APITokenPrefix + tokenBody
	if len(plain) > 12 {
		prefix = plain[:12]
	} else {
		prefix = plain
	}
	hash = HashAPIToken(plain)
	return plain, prefix, hash, nil
}

// VerifyAPIToken 根据明文令牌查找有效令牌，并在需要时更新 last_used_at。
func VerifyAPIToken(db *gorm.DB, plain string) (*database.APIToken, error) {
	plain = strings.TrimSpace(plain)
	if db == nil || !strings.HasPrefix(plain, APITokenPrefix) {
		return nil, errors.New("invalid api token")
	}
	var token database.APIToken
	if err := db.Where("token_hash = ?", HashAPIToken(plain)).First(&token).Error; err != nil {
		return nil, errors.New("invalid api token")
	}
	now := time.Now().UTC()
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) > time.Minute {
		if err := db.Model(&database.APIToken{}).Where("id = ?", token.ID).Update("last_used_at", now).Error; err == nil {
			token.LastUsedAt = &now
		}
	}
	return &token, nil
}

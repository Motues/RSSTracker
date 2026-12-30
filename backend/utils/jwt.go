package utils

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// tokenTTL 登录 Token 的有效期。
const tokenTTL = time.Hour

// GenerateToken 生成带会话版本号（ver）的 HS256 JWT。
// 账号密码修改或「退出所有设备」会递增 token_version，使旧 Token 立即失效。
func GenerateToken(username string, secretKey string, tokenVersion int) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"username": username,
		"ver":      tokenVersion,
		"iat":      now.Unix(),
		"exp":      now.Add(tokenTTL).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secretKey))
}

// ParseToken 校验签名算法（仅 HS256）、有效期与必需声明，返回用户名和会话版本号。
func ParseToken(tokenString string, secretKey string) (string, int, error) {
	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(secretKey), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	if err != nil {
		return "", 0, err
	}
	if token == nil || !token.Valid {
		return "", 0, fmt.Errorf("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return "", 0, fmt.Errorf("invalid claims")
	}
	username, _ := claims["username"].(string)
	version := 0
	switch raw := claims["ver"].(type) {
	case float64:
		version = int(raw)
	case int64:
		version = int(raw)
	case int:
		version = raw
	}
	if version < 0 {
		return "", 0, fmt.Errorf("invalid token version")
	}
	return username, version, nil
}

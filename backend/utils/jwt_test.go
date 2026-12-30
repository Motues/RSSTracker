package utils

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestGenerateAndParseTokenWithVersion(t *testing.T) {
	token, err := GenerateToken("alice", "secret", 3)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	username, version, err := ParseToken(token, "secret")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if username != "alice" || version != 3 {
		t.Fatalf("parsed = %q/%d", username, version)
	}
	if _, _, err := ParseToken(token, "other-secret"); err == nil {
		t.Fatal("wrong secret should fail")
	}
}

func TestParseTokenRejectsOtherAlgorithmsAndMissingExp(t *testing.T) {
	claims := jwt.MapClaims{"username": "alice", "ver": 0, "exp": time.Now().Add(time.Hour).Unix()}
	hs512, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte("secret"))
	if err != nil {
		t.Fatalf("sign hs512: %v", err)
	}
	if _, _, err := ParseToken(hs512, "secret"); err == nil {
		t.Fatal("HS512 token should be rejected (only HS256 allowed)")
	}

	noExp, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"username": "alice"}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatalf("sign no-exp: %v", err)
	}
	if _, _, err := ParseToken(noExp, "secret"); err == nil {
		t.Fatal("token without exp should be rejected")
	}

	expired := jwt.MapClaims{"username": "alice", "ver": 0, "exp": time.Now().Add(-time.Hour).Unix()}
	expiredToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, expired).SignedString([]byte("secret"))
	if _, _, err := ParseToken(expiredToken, "secret"); err == nil {
		t.Fatal("expired token should be rejected")
	}
}

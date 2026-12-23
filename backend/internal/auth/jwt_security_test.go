package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestInitJWTSecret_FailClosed(t *testing.T) {
	t.Cleanup(resetJWTSecretForTest)

	for _, bad := range []string{
		"",
		"   ",
		"short-secret",
		strings.Repeat("a", 31),
		"wuzz-chat-super-secret-key-2026",
		"your_super_secret_jwt_key_wuzz_chat_2026",
	} {
		if err := InitJWTSecret(bad); err == nil {
			t.Fatalf("expected InitJWTSecret(%q) to fail", bad)
		}
	}

	good := strings.Repeat("s", 32)
	if err := InitJWTSecret(good); err != nil {
		t.Fatalf("expected valid 32-byte secret to succeed: %v", err)
	}
	tok, err := GenerateToken("u1", "alice", "Alice")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}
	if _, err := ValidateToken(tok); err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}
}

func TestValidateToken_StrictAlgExpIssuer(t *testing.T) {
	t.Cleanup(resetJWTSecretForTest)
	if err := InitJWTSecret(strings.Repeat("k", 40)); err != nil {
		t.Fatal(err)
	}
	secret := getJWTSecret()

	// Reject HS512 even with matching secret
	hs512 := jwt.NewWithClaims(jwt.SigningMethodHS512, &UserClaims{
		UserID: "u1",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    jwtIssuer,
		},
	})
	hs512Str, _ := hs512.SignedString(secret)
	if _, err := ValidateToken(hs512Str); err == nil {
		t.Fatal("expected HS512 token to be rejected")
	}

	// Reject missing exp
	noExp := jwt.NewWithClaims(jwt.SigningMethodHS256, &UserClaims{
		UserID:           "u1",
		RegisteredClaims: jwt.RegisteredClaims{Issuer: jwtIssuer},
	})
	noExpStr, _ := noExp.SignedString(secret)
	if _, err := ValidateToken(noExpStr); err == nil {
		t.Fatal("expected token without exp to be rejected")
	}

	// Reject wrong issuer
	wrongIss := jwt.NewWithClaims(jwt.SigningMethodHS256, &UserClaims{
		UserID: "u1",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    "other-service",
		},
	})
	wrongIssStr, _ := wrongIss.SignedString(secret)
	if _, err := ValidateToken(wrongIssStr); err == nil {
		t.Fatal("expected token with wrong issuer to be rejected")
	}
}

func TestExtractRequestToken_ConflictDetection(t *testing.T) {
	// Matching header & query -> allowed
	r1 := httptest.NewRequest(http.MethodGet, "/ws?token=abc", nil)
	r1.Header.Set("Authorization", "Bearer abc")
	tok, conflict := ExtractRequestToken(r1)
	if conflict || tok != "abc" {
		t.Fatalf("expected matching token abc without conflict, got tok=%q conflict=%v", tok, conflict)
	}

	// Differing header & query -> conflict rejected
	r2 := httptest.NewRequest(http.MethodGet, "/ws?token=query-tok", nil)
	r2.Header.Set("Authorization", "Bearer header-tok")
	tok, conflict = ExtractRequestToken(r2)
	if !conflict || tok != "" {
		t.Fatalf("expected conflict on mismatched tokens, got tok=%q conflict=%v", tok, conflict)
	}

	// Query fallback only
	r3 := httptest.NewRequest(http.MethodGet, "/ws?token=only-query", nil)
	tok, conflict = ExtractRequestToken(r3)
	if conflict || tok != "only-query" {
		t.Fatalf("expected only-query fallback, got tok=%q conflict=%v", tok, conflict)
	}
}

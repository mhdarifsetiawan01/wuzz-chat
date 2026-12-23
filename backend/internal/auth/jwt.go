package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	// TokenLifetime adalah masa berlaku satu JWT sejak diterbitkan (login maupun refresh).
	TokenLifetime = 30 * 24 * time.Hour
	// RefreshWindow: token baru boleh diminta bila sisa masa berlaku kurang dari ini (50% TokenLifetime).
	RefreshWindow = TokenLifetime / 2
	// MaxSessionAge: batas absolut sesi sejak login awal (auth_time); lewat ini wajib login ulang.
	MaxSessionAge = 365 * 24 * time.Hour
	// MinJWTSecretBytes adalah panjang minimum JWT_SECRET (256-bit) untuk HS256.
	MinJWTSecretBytes = 32
	jwtIssuer         = "wuzz-chat"
)

var (
	ErrInvalidToken         = errors.New("token tidak valid atau kadaluarsa")
	jwtSecretMu             sync.RWMutex
	configuredJWTSecret          []byte
	knownPlaceholderSecretHashes = map[string]bool{
		// SHA-256 dari placeholder JWT bawaan lama agar ditolak fail-closed tanpa menyimpan literalnya di kode.
		"c05c1fc44325fc4624cab0fa0b579741ddc3a007fda52db80c2ae74cbeb5847e": true,
		"8b2daadb84ef7d6b419df3b5045c5758d5bd4d8ece4c33d61448cc43ca8306ce": true,
	}
	testFallbackSecret = []byte("test-only-ephemeral-jwt-secret-32b!")
)

// UserClaims adalah struktur data yang disimpan di dalam token JWT.
type UserClaims struct {
	UserID      string `json:"user_id"`
	TenantID    string `json:"tenant_id,omitempty"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	DeviceID    string `json:"device_id,omitempty"`
	SystemRole  string `json:"system_role,omitempty"`
	// AuthTime adalah waktu login awal (unix detik). Disalin saat refresh agar batas MaxSessionAge tidak bisa
	// diperpanjang tanpa batas. Token lama (tanpa klaim ini) memakai iat sebagai gantinya.
	AuthTime int64 `json:"auth_time,omitempty"`
	jwt.RegisteredClaims
}

// InitJWTSecret memvalidasi dan menetapkan JWT_SECRET secara fail-closed saat startup aplikasi.
// Secret tidak boleh kosong, placeholder bawaan lama, atau kurang dari MinJWTSecretBytes (32 byte).
func InitJWTSecret(secret string) error {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return errors.New("JWT_SECRET wajib disetel (tidak boleh kosong)")
	}
	sum := sha256.Sum256([]byte(secret))
	if knownPlaceholderSecretHashes[hex.EncodeToString(sum[:])] {
		return errors.New("JWT_SECRET tidak boleh menggunakan nilai placeholder bawaan")
	}
	if len(secret) < MinJWTSecretBytes {
		return fmt.Errorf("JWT_SECRET minimal %d byte (256-bit), saat ini %d byte", MinJWTSecretBytes, len(secret))
	}
	jwtSecretMu.Lock()
	configuredJWTSecret = []byte(secret)
	jwtSecretMu.Unlock()
	return nil
}

// resetJWTSecretForTest mengosongkan secret terkonfigurasi untuk isolasi unit test.
func resetJWTSecretForTest() {
	jwtSecretMu.Lock()
	configuredJWTSecret = nil
	jwtSecretMu.Unlock()
}

// getJWTSecret mengembalikan secret key terkonfigurasi atau env JWT_SECRET.
// Pada runtime produksi (bukan go test), secret kosong langsung fail-closed (panic) agar tidak pernah
// menandatangani atau memvalidasi token dengan secret fallback hardcoded.
func getJWTSecret() []byte {
	jwtSecretMu.RLock()
	if len(configuredJWTSecret) > 0 {
		out := make([]byte, len(configuredJWTSecret))
		copy(out, configuredJWTSecret)
		jwtSecretMu.RUnlock()
		return out
	}
	jwtSecretMu.RUnlock()

	if secret := strings.TrimSpace(os.Getenv("JWT_SECRET")); secret != "" {
		return []byte(secret)
	}
	if testing.Testing() {
		return testFallbackSecret
	}
	panic("JWT_SECRET tidak disetel; fail-closed")
}

// GenerateToken membuat token JWT baru dengan masa berlaku auth.TokenLifetime (30 hari) dan JTI unik.
func GenerateToken(userID, username, displayName string) (string, error) {
	tokenStr, _, err := GenerateTokenDetailed(userID, username, displayName)
	return tokenStr, err
}

// GenerateSessionToken membuat token JWT sesi penuh dengan tenant_id dan device_id spesifik (default systemRole: 'user').
func GenerateSessionToken(userID, username, displayName, tenantID, deviceID string) (string, *UserClaims, error) {
	return GenerateSessionTokenWithRole(userID, username, displayName, tenantID, deviceID, "user")
}

// GenerateSessionTokenWithRole membuat token JWT sesi penuh dengan tenant_id, device_id, dan system_role spesifik.
func GenerateSessionTokenWithRole(userID, username, displayName, tenantID, deviceID, systemRole string) (string, *UserClaims, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if systemRole == "" {
		systemRole = "user"
	}
	claims := &UserClaims{
		UserID:      userID,
		TenantID:    tenantID,
		Username:    username,
		DisplayName: displayName,
		DeviceID:    deviceID,
		SystemRole:  systemRole,
		AuthTime:    time.Now().Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(TokenLifetime)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "wuzz-chat",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString(getJWTSecret())
	if err != nil {
		return "", nil, err
	}
	return tokenStr, claims, nil
}

// GenerateTokenDetailedWithTenant membuat token JWT baru dengan tenant_id spesifik.
func GenerateTokenDetailedWithTenant(userID, username, displayName, tenantID string) (string, *UserClaims, error) {
	return GenerateSessionToken(userID, username, displayName, tenantID, "")
}

// GenerateTokenDetailedWithTenantAndRole membuat token JWT baru dengan tenant_id dan system_role spesifik.
func GenerateTokenDetailedWithTenantAndRole(userID, username, displayName, tenantID, systemRole string) (string, *UserClaims, error) {
	return GenerateSessionTokenWithRole(userID, username, displayName, tenantID, "", systemRole)
}

// GenerateTokenDetailed membuat token JWT baru dan mengembalikan string token beserta pointer UserClaims (berisi ID JTI dan ExpiresAt).
func GenerateTokenDetailed(userID, username, displayName string) (string, *UserClaims, error) {
	return GenerateSessionToken(userID, username, displayName, "default", "")
}

// EffectiveAuthTime mengembalikan waktu login awal token (auth_time, fallback ke iat untuk token lama).
func (c *UserClaims) EffectiveAuthTime() time.Time {
	if c.AuthTime > 0 {
		return time.Unix(c.AuthTime, 0)
	}
	if c.IssuedAt != nil {
		return c.IssuedAt.Time
	}
	return time.Time{}
}

// GenerateRefreshedToken menerbitkan token baru (jti baru, masa berlaku penuh) dengan identitas dan auth_time
// yang sama seperti token lama.
func GenerateRefreshedToken(old *UserClaims) (string, *UserClaims, error) {
	authTime := old.EffectiveAuthTime()
	now := time.Now()
	claims := &UserClaims{
		UserID:      old.UserID,
		TenantID:    old.TenantID,
		Username:    old.Username,
		DisplayName: old.DisplayName,
		DeviceID:    old.DeviceID,
		SystemRole:  old.SystemRole,
		AuthTime:    authTime.Unix(),
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        uuid.New().String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(TokenLifetime)),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    "wuzz-chat",
		},
	}
	tokenStr, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(getJWTSecret())
	if err != nil {
		return "", nil, err
	}
	return tokenStr, claims, nil
}

// ValidateToken memvalidasi string JWT token secara ketat (HS256, exp wajib, issuer "wuzz-chat")
// dan mengembalikan UserClaims jika sah.
func ValidateToken(tokenString string) (*UserClaims, error) {
	token, err := jwt.ParseWithClaims(
		tokenString,
		&UserClaims{},
		func(token *jwt.Token) (interface{}, error) {
			if token.Method != jwt.SigningMethodHS256 {
				return nil, ErrInvalidToken
			}
			return getJWTSecret(), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithIssuer(jwtIssuer),
	)

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*UserClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, ErrInvalidToken
}

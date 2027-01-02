package auth

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
)

type contextKey string

const (
	UserContextKey contextKey = "user_claims"
)

// TokenRevocationChecker mendefinisikan antarmuka untuk memvalidasi apakah token atau sesi pengguna telah dicabut.
type TokenRevocationChecker interface {
	IsTokenRevoked(jti string) (bool, error)
	IsUserRevokedBefore(userID string, issuedAt time.Time) (bool, error)
}

// RevocationReason menjelaskan mengapa sebuah token ditolak oleh pemeriksaan pencabutan.
type RevocationReason int

const (
	NotRevoked         RevocationReason = iota
	TokenRevoked                        // token (jti) atau sesinya dicabut individual (logout, perangkat dikeluarkan)
	AllSessionsRevoked                  // semua token akun dicabut massal (ganti password, dll)
)

// CombinedRevocationChecker adalah kemampuan OPSIONAL untuk memeriksa pencabutan token, sesi, dan pencabutan massal akun
// dalam SATU putaran ke database (alih-alih tiga query berurutan di setiap permintaan). Semantiknya harus identik dengan
// IsTokenRevoked + IsUserRevokedBefore: pencabutan individual didahulukan, issuedAt nol berarti pemeriksaan massal dilewati.
type CombinedRevocationChecker interface {
	CheckRevocation(jti, userID string, issuedAt time.Time) (RevocationReason, error)
}

var (
	tokenCheckerMu sync.RWMutex
	tokenChecker   TokenRevocationChecker
)

// SetTokenChecker menyuntikkan implementasi pengecekan token revocation (misal TokenStore).
func SetTokenChecker(checker TokenRevocationChecker) {
	tokenCheckerMu.Lock()
	defer tokenCheckerMu.Unlock()
	tokenChecker = checker
}

// GetTokenChecker mengembalikan checker token revocation aktif jika ada.
func GetTokenChecker() TokenRevocationChecker {
	tokenCheckerMu.RLock()
	defer tokenCheckerMu.RUnlock()
	return tokenChecker
}

// ExtractRequestToken mengekstrak JWT secara konsisten di seluruh middleware dan handler WebSocket:
// header Authorization: Bearer diutamakan, fallback ke query ?token=.
// Jika keduanya hadir namun berbeda, mengembalikan conflict=true agar permintaan ditolak 401
// dan mencegah bypass middleware melalui ketidaksamaan urutan ekstraksi.
func ExtractRequestToken(r *http.Request) (token string, conflict bool) {
	headerTok := ""
	if authHeader := r.Header.Get("Authorization"); strings.HasPrefix(authHeader, "Bearer ") {
		headerTok = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	}
	queryTok := strings.TrimSpace(r.URL.Query().Get("token"))
	if headerTok != "" && queryTok != "" && headerTok != queryTok {
		return "", true
	}
	if headerTok != "" {
		return headerTok, false
	}
	return queryTok, false
}

// CheckClaimsRevocation memeriksa apakah token atau seluruh sesi user telah dicabut.
// Galat database dikembalikan langsung agar pemanggil sensitif (mis. /ws) dapat berlaku fail-closed.
func CheckClaimsRevocation(claims *UserClaims) (RevocationReason, error) {
	return checkRevocation(GetTokenChecker(), claims)
}

func checkRevocation(checker TokenRevocationChecker, claims *UserClaims) (RevocationReason, error) {
	if checker == nil || claims == nil {
		return NotRevoked, nil
	}
	var issuedAt time.Time
	if claims.UserID != "" && claims.IssuedAt != nil {
		issuedAt = claims.IssuedAt.Time
	}
	if combined, ok := checker.(CombinedRevocationChecker); ok {
		return combined.CheckRevocation(claims.ID, claims.UserID, issuedAt)
	}
	if claims.ID != "" {
		revoked, err := checker.IsTokenRevoked(claims.ID)
		if err != nil {
			return NotRevoked, err
		}
		if revoked {
			return TokenRevoked, nil
		}
	}
	if !issuedAt.IsZero() {
		userRevoked, err := checker.IsUserRevokedBefore(claims.UserID, issuedAt)
		if err != nil {
			return NotRevoked, err
		}
		if userRevoked {
			return AllSessionsRevoked, nil
		}
	}
	return NotRevoked, nil
}

// RequireJWT adalah middleware yang memvalidasi header Authorization: Bearer <token> dan revocation list.
func RequireJWT() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			strictFeed := r.URL.Path == "/api/feed" || strings.HasPrefix(r.URL.Path, "/api/feed/")
			if strictFeed && r.URL.Query().Has("token") {
				http.Error(w, "Gunakan Authorization", 401)
				return
			}
			tokenStr, conflict := ExtractRequestToken(r)
			if conflict {
				http.Error(w, `{"error":"Akses ditolak: token autentikasi konflik"}`, http.StatusUnauthorized)
				return
			}

			if tokenStr == "" {
				http.Error(w, `{"error":"Akses ditolak: token tidak ditemukan"}`, http.StatusUnauthorized)
				return
			}

			claims, err := ValidateToken(tokenStr)
			if err != nil {
				http.Error(w, `{"error":"Token tidak valid atau kadaluarsa"}`, http.StatusUnauthorized)
				return
			}

			// Cek apakah token masuk dalam daftar revocation
			path := r.URL.Path
			strictSession := strictFeed || path == "/api/users/profile" || path == "/api/auth/me/contact-privacy" ||
				strings.HasPrefix(path, "/api/follows/") || path == "/api/media/signed-upload-url" ||
				(path == "/api/link-preview" && r.Method == http.MethodPost) ||
				(r.Method != http.MethodGet && (path == "/api/connections" || strings.HasPrefix(path, "/api/connections/")))
			checker := GetTokenChecker()
			if reason, err := checkRevocation(checker, claims); strictSession && (checker == nil || err != nil) {
				http.Error(w, "Validasi sesi gagal", 503)
				return
			} else if err == nil {
				switch reason {
				case TokenRevoked:
					http.Error(w, `{"error":"Token telah dicabut atau kadaluarsa"}`, http.StatusUnauthorized)
					return
				case AllSessionsRevoked:
					http.Error(w, `{"error":"Sesi telah berakhir karena perubahan kredensial akun. Silakan login ulang."}`, http.StatusUnauthorized)
					return
				}
			}

			// Peran istimewa dari token diverifikasi ke database (pencabutan peran berlaku tanpa menunggu token habis).
			if rr := getRoleResolver(); rr != nil {
				claims.SystemRole = rr.EffectiveSystemRole(r.Context(), claims.UserID, claims.SystemRole)
			}

			// Masukkan claims user ke context request
			ctx := context.WithValue(r.Context(), UserContextKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// SetUserContext memasukkan UserClaims ke context HTTP request (berguna untuk testing dan middleware internal).
func SetUserContext(ctx context.Context, claims *UserClaims) context.Context {
	return context.WithValue(ctx, UserContextKey, claims)
}

// GetUserFromContext mengekstrak UserClaims dari context HTTP request.
func GetUserFromContext(ctx context.Context) (*UserClaims, bool) {
	claims, ok := ctx.Value(UserContextKey).(*UserClaims)
	return claims, ok
}

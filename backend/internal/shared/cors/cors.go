// Package cors menyediakan CORSValidator untuk mengelola daftar domain origin yang diizinkan
// untuk REST API dan WebSocket handshake secara fail-closed.
package cors

import (
	"net/http"
	"net/url"
	"os"
	"strings"
)

// DefaultAllowedOrigins dipakai bila env CORS_ALLOWED_ORIGINS tidak disetel (fail-closed).
var DefaultAllowedOrigins = []string{
	"https://chat.wuzzhub.id",
	"https://wuzz-chat.vercel.app",
}

// CORSValidator mengelola daftar domain origin yang diizinkan untuk REST API dan WebSocket handshake.
type CORSValidator struct {
	allowedOrigins []string
	allowAll       bool
}

// NewCORSValidator membuat CORSValidator dari list string origins.
// List kosong bersifat fail-closed (memakai DefaultAllowedOrigins); wildcard "*" hanya aktif bila ditulis eksplisit.
func NewCORSValidator(origins []string) *CORSValidator {
	for _, o := range origins {
		if strings.TrimSpace(o) == "*" {
			return &CORSValidator{allowAll: true}
		}
	}
	var clean []string
	for _, o := range origins {
		t := strings.ToLower(strings.TrimSpace(o))
		if t != "" {
			clean = append(clean, t)
		}
	}
	if len(clean) == 0 {
		clean = append([]string(nil), DefaultAllowedOrigins...)
	}
	return &CORSValidator{
		allowedOrigins: clean,
		allowAll:       false,
	}
}

// NewCORSValidatorFromEnv membuat CORSValidator dari env CORS_ALLOWED_ORIGINS atau CORS_ALLOWED_ORIGIN.
// Bila kosong, fallback ke DefaultAllowedOrigins (fail-closed).
func NewCORSValidatorFromEnv() *CORSValidator {
	raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGIN"))
	}
	if raw == "" {
		return NewCORSValidator(DefaultAllowedOrigins)
	}
	if raw == "*" {
		return &CORSValidator{allowAll: true}
	}

	var origins []string
	for _, part := range strings.Split(raw, ",") {
		clean := strings.TrimSpace(part)
		if clean != "" {
			if clean == "*" {
				return &CORSValidator{allowAll: true}
			}
			origins = append(origins, strings.ToLower(clean))
		}
	}

	return NewCORSValidator(origins)
}

func isValidHostname(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	for _, r := range host {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.'
		if !ok {
			return false
		}
	}
	return !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") && !strings.Contains(host, "..")
}

// matchOrigin mencocokkan origin terhadap pola eksak atau pola subdomain ketat (https://*.example.com).
func matchOrigin(pattern, origin string) bool {
	if pattern == origin {
		return true
	}
	pURL, err := url.Parse(pattern)
	if err != nil || pURL.Scheme == "" || pURL.Host == "" || pURL.Path != "" || pURL.RawQuery != "" || pURL.Fragment != "" {
		return false
	}
	oURL, err := url.Parse(origin)
	if err != nil || oURL.Scheme == "" || oURL.Host == "" || oURL.Path != "" || oURL.RawQuery != "" || oURL.Fragment != "" || oURL.User != nil {
		return false
	}
	if !strings.EqualFold(pURL.Scheme, oURL.Scheme) {
		return false
	}
	if pURL.Port() != oURL.Port() {
		return false
	}
	pHost := strings.ToLower(pURL.Hostname())
	oHost := strings.ToLower(oURL.Hostname())
	if !isValidHostname(oHost) {
		return false
	}
	if pHost == oHost {
		return true
	}
	if strings.HasPrefix(pHost, "*.") {
		suffix := pHost[1:] // ".example.com"
		base := pHost[2:]   // "example.com"
		if !isValidHostname(base) {
			return false
		}
		if strings.HasSuffix(oHost, suffix) && len(oHost) > len(suffix) {
			label := strings.TrimSuffix(oHost, suffix)
			return label != "" && !strings.Contains(label, ".")
		}
	}
	return false
}

// IsOriginAllowed memeriksa apakah origin yang diberikan diizinkan (menolak Origin: null secara eksplisit).
func (c *CORSValidator) IsOriginAllowed(origin string) bool {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" {
		return true
	}
	if strings.EqualFold(trimmed, "null") {
		return false
	}
	if c.allowAll {
		return true
	}

	originLower := strings.ToLower(trimmed)
	for _, pattern := range c.allowedOrigins {
		if matchOrigin(pattern, originLower) {
			return true
		}
	}

	return false
}

// CheckWebSocketOrigin adalah fungsi helper untuk websocket.Upgrader.CheckOrigin.
func (c *CORSValidator) CheckWebSocketOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return c.IsOriginAllowed(origin)
}

// Middleware membuat HTTP middleware untuk menangani CORS header secara dinamis.
func (c *CORSValidator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && strings.EqualFold(strings.TrimSpace(origin), "null") {
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusForbidden)
				return
			}
		} else if c.allowAll {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else if origin != "" && c.IsOriginAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}

		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			if origin != "" && !c.IsOriginAllowed(origin) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

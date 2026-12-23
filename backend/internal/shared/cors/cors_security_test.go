package cors

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCORSValidator_FailClosedAndStrictMatching(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("CORS_ALLOWED_ORIGIN", "")

	v := NewCORSValidatorFromEnv()
	if !v.IsOriginAllowed("https://chat.wuzzhub.id") {
		t.Fatalf("default origin https://chat.wuzzhub.id harus diizinkan")
	}
	if v.IsOriginAllowed("https://evil.example.com") {
		t.Fatalf("origin asing tidak boleh diizinkan saat env kosong")
	}
	if v.IsOriginAllowed("null") {
		t.Fatalf("Origin: null wajib ditolak")
	}

	sub := NewCORSValidator([]string{"https://*.wuzzhub.id"})
	if !sub.IsOriginAllowed("https://app.wuzzhub.id") {
		t.Fatalf("subdomain satu level valid harus diizinkan")
	}
	if sub.IsOriginAllowed("https://a.b.wuzzhub.id") {
		t.Fatalf("subdomain bertingkat tidak boleh lolos wildcard satu level")
	}
	if sub.IsOriginAllowed("https://evil.wuzzhub.id.attacker.com") {
		t.Fatalf("suffix spoofing tidak boleh lolos")
	}
	if sub.IsOriginAllowed("http://app.wuzzhub.id") {
		t.Fatalf("scheme downgrade http tidak boleh lolos pola https")
	}

	// Preflight OPTIONS dari origin tidak sah -> 403
	req := httptest.NewRequest(http.MethodOptions, "/api/auth/me", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("preflight dari origin asing harus 403, got %d", rec.Code)
	}
}

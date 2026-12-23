package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/shared/config"
)

func TestSecurityHeadersAndJSONBodyLimitMiddleware(t *testing.T) {
	h := securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options DENY")
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing Referrer-Policy no-referrer")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("API response harus Cache-Control: no-store")
	}

	// Body limit JSON 512 KB menolak body melebihi batas.
	lim := jsonBodyLimitMiddleware(16)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(r.Body); err != nil {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	bigReq := httptest.NewRequest(http.MethodPost, "/api/feed", bytes.NewReader(bytes.Repeat([]byte("a"), 32)))
	bigReq.Header.Set("Content-Type", "application/json")
	bigRec := httptest.NewRecorder()
	lim.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("body melebihi batas harus 413, got %d", bigRec.Code)
	}

	// Multipart dikecualikan dari JSON body limit.
	mpReq := httptest.NewRequest(http.MethodPost, "/api/media/upload", bytes.NewReader(bytes.Repeat([]byte("a"), 32)))
	mpReq.Header.Set("Content-Type", "multipart/form-data; boundary=abc")
	mpRec := httptest.NewRecorder()
	lim.ServeHTTP(mpRec, mpReq)
	if mpRec.Code != http.StatusOK {
		t.Fatalf("upload multipart harus dikecualikan dari batas JSON, got %d", mpRec.Code)
	}

	// Default config EnableAPIDocs harus false (fail-closed).
	t.Setenv("ENABLE_API_DOCS", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.EnableAPIDocs {
		t.Fatalf("EnableAPIDocs default harus false")
	}
	if cfg.CORSAllowedOrigins == "*" {
		t.Fatalf("CORSAllowedOrigins default tidak boleh '*'")
	}
}

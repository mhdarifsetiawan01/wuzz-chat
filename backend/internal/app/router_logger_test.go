package app

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
)

func TestRequestLoggerMiddleware_UsesTrustedProxyClientIP(t *testing.T) {
	ratelimit.ConfigureTrustedProxies([]string{"127.0.0.1/32", "::1/128"}, "X-Real-IP")
	t.Cleanup(func() {
		ratelimit.ConfigureTrustedProxies([]string{"127.0.0.1/32", "::1/128", "172.16.0.0/12", "10.0.0.0/8"}, "X-Real-IP")
	})

	origOut := log.Writer()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() {
		log.SetOutput(origOut)
	})

	handler := requestLoggerMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// 1. Dari proxy tepercaya (loopback): wajib memakai X-Real-IP dan mengabaikan header spoofed.
	reqProxy := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqProxy.RemoteAddr = "127.0.0.1:43210"
	reqProxy.Header.Set("X-Real-IP", "203.0.113.10")
	reqProxy.Header.Set("CF-Connecting-IP", "1.2.3.4")
	reqProxy.Header.Set("X-Forwarded-For", "5.6.7.8")
	handler.ServeHTTP(httptest.NewRecorder(), reqProxy)

	logProxy := buf.String()
	if !strings.Contains(logProxy, "IP: 203.0.113.10") {
		t.Fatalf("log proxy harus memakai X-Real-IP 203.0.113.10, got: %s", logProxy)
	}
	if strings.Contains(logProxy, "1.2.3.4") || strings.Contains(logProxy, "5.6.7.8") {
		t.Fatalf("log proxy tidak boleh memuat header spoofed, got: %s", logProxy)
	}

	// 2. Dari IP non-proxy langsung: seluruh header proxy wajib diabaikan dan memakai RemoteAddr.
	buf.Reset()
	reqDirect := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqDirect.RemoteAddr = "198.51.100.77:55555"
	reqDirect.Header.Set("X-Real-IP", "203.0.113.10")
	reqDirect.Header.Set("CF-Connecting-IP", "1.2.3.4")
	handler.ServeHTTP(httptest.NewRecorder(), reqDirect)

	logDirect := buf.String()
	if !strings.Contains(logDirect, "IP: 198.51.100.77") {
		t.Fatalf("log non-proxy harus memakai RemoteAddr 198.51.100.77, got: %s", logDirect)
	}
	if strings.Contains(logDirect, "203.0.113.10") || strings.Contains(logDirect, "1.2.3.4") {
		t.Fatalf("log non-proxy tidak boleh memercayai header proxy, got: %s", logDirect)
	}
}

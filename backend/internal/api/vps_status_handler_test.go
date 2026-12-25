package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
)

type vpsTestRole struct {
	role string
	err  error
}

func (r vpsTestRole) SystemRoleOf(context.Context, string) (string, error) {
	return r.role, r.err
}

type vpsTestRevocation struct {
	revoked bool
	err     error
}

func (c vpsTestRevocation) IsTokenRevoked(string) (bool, error) { return c.revoked, c.err }
func (c vpsTestRevocation) IsUserRevokedBefore(string, time.Time) (bool, error) {
	return false, c.err
}

func TestVPSStatusRequiresCurrentAdminAndCleanSession(t *testing.T) {
	original := auth.GetTokenChecker()
	t.Cleanup(func() { auth.SetTokenChecker(original) })
	token := func(role, tenant string) string {
		t.Helper()
		value, _, err := auth.GenerateSessionTokenWithRole("test-vps-admin", "admin", "Admin", tenant, "", role)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	admin := token("wuzz_admin", "default")
	validRole := vpsTestRole{role: "wuzz_admin"}
	clean := vpsTestRevocation{}
	tests := []struct {
		name, method, bearer, query string
		role                        vpsTestRole
		checker                     auth.TokenRevocationChecker
		want                        int
	}{
		{"anonymous", "GET", "", "", validRole, clean, 401},
		{"query token", "GET", "", "?token=" + admin, validRole, clean, 401},
		{"query with bearer", "GET", admin, "?token=" + admin, validRole, clean, 401},
		{"invalid", "GET", "invalid-token", "", validRole, clean, 401},
		{"moderator", "GET", token("wuzz_moderator", "default"), "", validRole, clean, 403},
		{"non-default tenant", "GET", token("wuzz_admin", "other"), "", validRole, clean, 403},
		{"demoted", "GET", admin, "", vpsTestRole{role: "user"}, clean, 403},
		{"role lookup error", "GET", admin, "", vpsTestRole{err: errors.New("db offline")}, clean, 503},
		{"revoked", "GET", admin, "", validRole, vpsTestRevocation{revoked: true}, 401},
		{"revocation lookup error", "GET", admin, "", validRole, vpsTestRevocation{err: errors.New("db offline")}, 503},
		{"missing revocation store", "GET", admin, "", validRole, nil, 503},
		{"unhandled verb", "POST", admin, "", validRole, clean, 405},
		{"valid admin", "GET", admin, "", validRole, clean, 200},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			auth.SetTokenChecker(test.checker)
			handler := NewVPSStatusHandler(t.TempDir(), test.role, func() string { return "normal" }, 88)
			req := httptest.NewRequest(test.method, VPSStatusPath+test.query, nil)
			if test.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+test.bearer)
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != test.want || res.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("status=%d cache=%s body=%s", res.Code, res.Header().Get("Cache-Control"), res.Body)
			}
			if test.want == 200 && !strings.Contains(res.Body.String(), `"snapshot":null`) {
				t.Fatalf("expected unavailable snapshot: %s", res.Body)
			}
		})
	}
}

func TestVPSStatusOnlyEmitsAllowlistedSnapshot(t *testing.T) {
	original := auth.GetTokenChecker()
	t.Cleanup(func() { auth.SetTokenChecker(original) })
	auth.SetTokenChecker(vpsTestRevocation{})
	token, _, err := auth.GenerateSessionTokenWithRole("test-vps-admin", "admin", "Admin", "default", "", "wuzz_admin")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	collected := time.Now().Add(-6 * time.Minute).Format(time.RFC3339)
	content := `{
		"collected_at":"` + collected + `","history":[{"at":"` + collected + `","cpu_percent":10,"memory_percent":20}],
		"disk":{"total_bytes":100,"available_bytes":50},"memory":{"total_bytes":20,"available_bytes":16},
		"services":{"backend":"healthy","nginx":"running","coturn":"/private/path"},
		"checkout_revision":"host-name","private_field":"unpublished"
	}`
	path := filepath.Join(dir, vpsStatusFile)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	h := NewVPSStatusHandler(dir, vpsTestRole{role: "wuzz_admin"}, func() string { return "normal" }, 88)
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, VPSStatusPath, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	res := request()
	body := res.Body.String()
	if res.Code != 200 || strings.Contains(body, "private") || strings.Contains(body, "host-name") ||
		!strings.Contains(body, `"coturn":"unknown"`) || !strings.Contains(body, `"stale":true`) {
		t.Fatalf("unexpected filtered status: %s", body)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat(" ", maxVPSStatus+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if body := request().Body.String(); !strings.Contains(body, `"snapshot":null`) {
		t.Fatalf("accepted oversized snapshot: %s", body)
	}
}

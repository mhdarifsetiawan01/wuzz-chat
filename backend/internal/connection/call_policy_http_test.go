package connection_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
)

func TestCallContactHTTP(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			h := &api.CallHandler{Service: callService(e)}
			request := func(method, actor, tenant, body string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, "/api/calls/prepare", strings.NewReader(body))
				if actor != "" {
					r = r.WithContext(auth.SetUserContext(r.Context(), &auth.UserClaims{UserID: actor, TenantID: tenant}))
				}
				w := httptest.NewRecorder()
				h.Prepare(w, r)
				if w.Header().Get("Cache-Control") != "no-store" {
					t.Fatal("cacheable prepare")
				}
				return w
			}
			if w := request("POST", "", "", `{}`); w.Code != 401 {
				t.Fatal(w.Code)
			}
			if w := request("POST", "a", "default", `{"target_user_id":"b"}`); w.Code != 503 || !strings.Contains(w.Body.String(), "CONTACT_POLICY_UNAVAILABLE") {
				t.Fatal(w.Code, w.Body.String())
			}
			h.Ready = true
			for _, body := range []string{`null`, `{}`, `{"target_user_id":null}`, `{"target_user_id":7}`, `{"target_user_id":"a"}`, `{"target_user_id":" b "}`, `{"target_user_id":"b","tenant_id":"other"}`, `{"target_user_id":"b"} {}`, strings.Repeat(" ", 1025) + `{}`} {
				if w := request("POST", "a", "default", body); w.Code != 400 {
					t.Fatalf("body %q = %d %s", body, w.Code, w.Body.String())
				}
			}
			if w := request("GET", "a", "default", ""); w.Code != 405 || w.Header().Get("Allow") != "POST" {
				t.Fatal(w.Code, w.Header())
			}
			for _, tc := range []struct{ actor, tenant, target string }{{"a", "default", "x"}, {"a", "other", "b"}, {"a", "default", "missing"}} {
				if w := request("POST", tc.actor, tc.tenant, `{"target_user_id":"`+tc.target+`"}`); w.Code != 404 || !strings.Contains(w.Body.String(), "NOT_FOUND") {
					t.Fatal(tc, w.Code, w.Body.String())
				}
			}
			// Default call=friends rejects without creating room/history/permissions.
			if w := request("POST", "a", "default", `{"target_user_id":"b"}`); w.Code != 403 || !strings.Contains(w.Body.String(), "CONTACT_RESTRICTED") {
				t.Fatal(w.Code, w.Body.String())
			}
			e.count(`SELECT COUNT(*) FROM conversations`, 0)
			e.exec(`UPDATE users SET call_privacy='everyone',dm_privacy='friends',is_private_account=TRUE WHERE id='b'`)
			w := request("POST", "a", "default", `{"target_user_id":"b"}`)
			var out struct {
				Room string `json:"room_id"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || out.Room == "" {
				t.Fatal(w.Code, w.Body.String(), err)
			}
			dmPerm(t, e, out.Room, "b", "unopened")
			e.mutate("b", "a", "block")
			w = request("POST", "a", "default", `{"target_user_id":"b"}`)
			if w.Code != 403 || strings.Contains(w.Body.String(), "blocked") || strings.Contains(w.Body.String(), "privacy") {
				t.Fatal(w.Code, w.Body.String())
			}
			h.Limiter = ratelimit.NewIPRateLimiter(1, time.Minute)
			request("POST", "a", "default", `{"target_user_id":"b"}`)
			if w := request("POST", "a", "default", `{"target_user_id":"b"}`); w.Code != 429 || w.Header().Get("Retry-After") == "" {
				t.Fatal(w.Code, w.Header())
			}
		})
	}
}

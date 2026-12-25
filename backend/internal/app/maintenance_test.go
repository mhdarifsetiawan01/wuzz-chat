package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/maintenance"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/gorilla/websocket"
)

func TestFeatureMaintenanceAccess(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MAINTENANCE_STATE_DIR", dir)
	_, handler := newModerationApp(t, config.Config{})
	register := func(name string) (string, string) {
		t.Helper()
		res := call(handler, http.MethodPost, "/api/auth/register", "", `{"username":"`+name+`","password":"password123","display_name":"Tester"}`)
		var response struct {
			Token string `json:"token"`
			User  struct {
				ID string `json:"id"`
			} `json:"user"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &response); res.Code != http.StatusCreated || err != nil || response.Token == "" {
			t.Fatalf("register %s: %d %s", name, res.Code, res.Body.String())
		}
		return response.User.ID, response.Token
	}
	tester, testerToken := register("maintenance_tester")
	_, ordinaryToken := register("maintenance_user")
	server := httptest.NewServer(handler)
	defer server.Close()
	dial := func(token string) (*websocket.Conn, *http.Response, error) {
		header := http.Header{"Authorization": {"Bearer " + token}}
		return websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/ws", header)
	}
	ordinarySocket, _, err := dial(ordinaryToken)
	if err != nil {
		t.Fatalf("ordinary socket before maintenance: %v", err)
	}
	defer ordinarySocket.Close()
	if err := maintenance.WritePolicy(dir, maintenance.FeaturePolicy{Active: true, AccountIDs: []string{tester}}); err != nil {
		t.Fatal(err)
	}
	_ = ordinarySocket.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		if _, _, err := ordinarySocket.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, maintenance.CloseCode) {
				t.Fatalf("expected the existing ordinary socket to close for maintenance: %v", err)
			}
			break
		}
	}
	testSocket, _, err := dial(testerToken)
	if err != nil {
		t.Fatalf("tester cannot connect during maintenance: %v", err)
	}
	defer testSocket.Close()
	_, rejected, err := dial(ordinaryToken)
	if err == nil || rejected == nil || rejected.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("ordinary websocket accepted during maintenance: response=%v, error=%v", rejected, err)
	}
	defer rejected.Body.Close()
	for _, tc := range []struct {
		path, token, body string
		method            string
		code              int
	}{
		{"/api/config", testerToken, "", http.MethodGet, 200},
		{"/api/config", ordinaryToken, "", http.MethodGet, 503},
		{"/api/config", "", "", http.MethodGet, 503},
		{"/api/config?maintenance_probe=login", "", "", http.MethodGet, 200},
		{"/api/config?maintenance_probe=login", ordinaryToken, "", http.MethodGet, 503},
		{"/api/auth/me", testerToken, "", http.MethodGet, 200},
		{"/api/auth/me", ordinaryToken, "", http.MethodGet, 503},
		{"/api/auth/me", "", "", http.MethodGet, 503},
		{"/api/admin/staff/lookup?username=maintenance_tester", ordinaryToken, "", http.MethodGet, 403},
		{"/api/auth/login", "", `{"username":"maintenance_tester","password":"password123"}`, http.MethodPost, 200},
		{"/api/auth/login", "", `{"username":"maintenance_user","password":"password123"}`, http.MethodPost, 503},
	} {
		res := call(handler, tc.method, tc.path, tc.token, tc.body)
		if res.Code != tc.code {
			t.Errorf("%s %s: %d want %d: %s", tc.method, tc.path, res.Code, tc.code, res.Body.String())
		}
		if res.Code == 503 && res.Header().Get("Retry-After") == "" {
			t.Error("maintenance response lacks Retry-After")
		}
	}
	claims, err := auth.ValidateToken(testerToken)
	if err != nil || claims.UserID != tester {
		t.Fatalf("expected tester to own their token: %v", err)
	}
	if err := maintenance.WritePolicy(dir, maintenance.FeaturePolicy{}); err != nil {
		t.Fatal(err)
	}
	res := call(handler, http.MethodGet, "/api/auth/me", ordinaryToken, "")
	if res.Code != http.StatusOK {
		t.Fatalf("ordinary user blocked after recovery: %d", res.Code)
	}
}

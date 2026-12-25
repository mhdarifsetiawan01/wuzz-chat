package app

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/shared/cors"
)

func TestCallContactRoutesRemainGated(t *testing.T) {
	old := auth.GetTokenChecker()
	auth.SetTokenChecker(nil)
	t.Cleanup(func() { auth.SetTokenChecker(old) })
	a := &Application{Config: &config.Config{UploadDir: t.TempDir()}, CorsValidator: cors.NewCORSValidator([]string{"*"})}
	router := a.setupRouter()
	token, err := auth.GenerateToken("a", "a", "A")
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, bearer string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{"target_user_id":"b"}`))
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	if w := request("POST", "/api/calls/prepare", ""); w.Code != 401 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("POST", "/api/calls/prepare", token); w.Code != 503 || !strings.Contains(w.Body.String(), "CONTACT_POLICY_UNAVAILABLE") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request("GET", "/api/calls/ice-servers", token); w.Code != 200 || !strings.Contains(w.Body.String(), "ice_servers") {
		t.Fatal("ICE shadowed", w.Code, w.Body.String())
	}
}

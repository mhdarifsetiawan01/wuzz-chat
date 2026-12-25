package app

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/shared/cors"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestDMContactRoutesRemainGated(t *testing.T) {
	old := auth.GetTokenChecker()
	auth.SetTokenChecker(nil)
	t.Cleanup(func() { auth.SetTokenChecker(old) })
	ms, err := store.NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "routes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), "sqlite")
	for _, id := range []string{"a", "b"} {
		if _, err = ms.DB().Exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,?, 'hash','everyone','friends',?)`, id, id, id, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	room, err := us.GetOrCreateDirectConversation("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	a := &Application{Config: &config.Config{UploadDir: t.TempDir()}, CorsValidator: cors.NewCORSValidator([]string{"*"}), ChatHandler: api.NewChatHandler(us, ms)}
	router := a.setupRouter()
	token, err := auth.GenerateToken("a", "a", "A")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, authToken string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if authToken != "" {
			r.Header.Set("Authorization", "Bearer "+authToken)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	path := "/api/conversations/" + room + "/reply-permission"
	if w := call("DELETE", path, ""); w.Code != 401 {
		t.Fatal("auth", w.Code, w.Body.String())
	}
	if w := call("DELETE", path, token); w.Code != 503 || !strings.Contains(w.Body.String(), "CONTACT_POLICY_UNAVAILABLE") {
		t.Fatal("gate", w.Code, w.Body.String())
	}
	if w := call("POST", "/api/conversations/pin?id="+room, token); w.Code != 200 {
		t.Fatal("pin shadowed", w.Code, w.Body.String())
	}
	if w := call("POST", "/api/conversations/unpin?id="+room, token); w.Code != 200 {
		t.Fatal("unpin shadowed", w.Code, w.Body.String())
	}
	if w := call("POST", "/api/conversations/clear?id="+room, token); w.Code != 200 {
		t.Fatal("clear shadowed", w.Code, w.Body.String())
	}
	if w := call("GET", "/api/conversations/"+room+"/unknown", token); w.Code != 404 {
		t.Fatal("unknown suffix", w.Code, w.Body.String())
	}
}

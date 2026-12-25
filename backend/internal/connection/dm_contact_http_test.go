package connection_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestDMContactHTTP(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			room := dmRoom(t, e, "a", "b")
			us := store.NewSQLUserStore(e.ms.DB(), driver)
			h := api.NewChatHandler(us, e.ms)
			call := func(fn http.HandlerFunc, method, path, actor, tenant, body string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(method, path, strings.NewReader(body))
				if actor != "" {
					req = req.WithContext(auth.SetUserContext(req.Context(), &auth.UserClaims{UserID: actor, TenantID: tenant}))
				}
				w := httptest.NewRecorder()
				fn(w, req)
				return w
			}
			path := "/api/conversations/" + room + "/reply-permission"
			if w := call(h.ConversationAction, "DELETE", path, "", "", " "); w.Code != 401 {
				t.Fatal(w.Code, w.Body.String())
			}
			if w := call(h.ConversationAction, "DELETE", path, "a", "default", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "CONTACT_POLICY_UNAVAILABLE") {
				t.Fatal("gate", w.Code, w.Body.String())
			}
			var events []store.ContactEvent
			e.ms.ConfigureDMContactPolicy(true, func(e store.ContactEvent) { events = append(events, e) })
			dmSave(t, e, "http-first", room, "b")
			for _, tc := range []struct {
				method, path, actor, tenant string
				want                        int
			}{
				{"GET", path, "a", "default", 405},
				{"DELETE", "/api/conversations/unknown/reply-permission", "a", "default", 404},
				{"DELETE", "/api/conversations/" + room + "/wrong", "a", "default", 404},
				{"DELETE", path, "c", "default", 404},
				{"DELETE", path, "b", "other", 404},
				{"DELETE", path, "b", "default", 204},
				{"DELETE", path, "b", "default", 204},
			} {
				w := call(h.ConversationAction, tc.method, tc.path, tc.actor, tc.tenant, "")
				if w.Code != tc.want {
					t.Fatalf("%+v got %d %s", tc, w.Code, w.Body.String())
				}
			}
			dmPerm(t, e, room, "b", "revoked")
			dmPerm(t, e, room, "a", "allowed")
			before := len(events)
			if w := call(h.ClearConversation, "DELETE", "/api/conversations?id="+room, "b", "default", ""); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if len(events) != before+1 || events[len(events)-1].UserID != "b" || events[len(events)-1].ClearedAt.IsZero() {
				t.Fatal("clear owner event", events)
			}
			dmPerm(t, e, room, "b", "revoked")
			var count int
			if err := e.ms.DB().QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&count); err != nil || count != 1 {
				t.Fatal("history changed", count, err)
			}
			// Opening a room for a private account with DM everyone grants no reply permission.
			h.SetFollowHandler(&api.FollowHandler{Service: e.svc, Ready: true})
			e.private("d", true)
			wStart := call(h.StartDirectChat, "POST", "/api/conversations", "c", "default", `{"target_user_id":"d"}`)
			if wStart.Code != 200 {
				t.Fatal("private everyone room", wStart.Code, wStart.Body.String())
			}
			var start struct {
				Room string `json:"room_id"`
			}
			if err := json.Unmarshal(wStart.Body.Bytes(), &start); err != nil {
				t.Fatal(err)
			}
			dmPerm(t, e, start.Room, "c", "unopened")
			dmPerm(t, e, start.Room, "d", "unopened")
			// HTTP forward maps denied policy to the stable generic contact error.
			denied := dmRoom(t, e, "a", "d")
			e.exec(`UPDATE users SET dm_privacy='friends' WHERE id='d'`)
			w := call(h.ForwardMessage, "POST", "/api/messages/forward", "a", "default", `{"message_id":"http-first","target_room_ids":["`+denied+`"]}`)
			if w.Code != 403 || !strings.Contains(w.Body.String(), "CONTACT_RESTRICTED") {
				t.Fatal("forward denied", w.Code, w.Body.String())
			}
		})
	}
}

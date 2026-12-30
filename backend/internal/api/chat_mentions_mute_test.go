package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func withJWTUser(req *http.Request, user *store.User) *http.Request {
	claims := &auth.UserClaims{
		UserID:   user.ID,
		Username: user.Username,
		TenantID: "default",
	}
	return req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, claims))
}

func TestChatHandler_MentionAndMuteEndpoints(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "api_mentions_mute.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())

	alice, _ := us.Register("alice_api_mm", "Alice", "password123")
	bob, _ := us.Register("bob_api_mm", "Bob", "password123")
	stranger, _ := us.Register("stranger_api_mm", "Stranger", "password123")
	grp, err := gs.CreateGroup("Grup API Mention", "", "", alice.ID, "", false, []string{bob.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	h := NewChatHandler(us, ms)

	// 1. Mute & Unmute — stranger -> 403, bob -> 200, empty -> 400
	t.Run("mute and unmute", func(t *testing.T) {
		bodyEmpty := bytes.NewBufferString(`{}`)
		w := httptest.NewRecorder()
		h.MuteConversation(w, withJWTUser(httptest.NewRequest(http.MethodPost, "/api/conversations/mute", bodyEmpty), bob))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for empty conv id, got %d", w.Code)
		}

		bodyStranger, _ := json.Marshal(map[string]string{"conversation_id": grp.ID})
		w = httptest.NewRecorder()
		h.MuteConversation(w, withJWTUser(httptest.NewRequest(http.MethodPost, "/api/conversations/mute", bytes.NewReader(bodyStranger)), stranger))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for stranger mute, got %d: %s", w.Code, w.Body.String())
		}

		bodyBob, _ := json.Marshal(map[string]string{"conversation_id": grp.ID})
		w = httptest.NewRecorder()
		h.MuteConversation(w, withJWTUser(httptest.NewRequest(http.MethodPost, "/api/conversations/mute", bytes.NewReader(bodyBob)), bob))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for bob mute, got %d: %s", w.Code, w.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["is_notify_muted"] != true {
			t.Fatalf("expected is_notify_muted=true, got %+v", resp)
		}

		w = httptest.NewRecorder()
		h.UnmuteConversation(w, withJWTUser(httptest.NewRequest(http.MethodPost, "/api/conversations/unmute", bytes.NewReader(bodyBob)), bob))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for bob unmute, got %d", w.Code)
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["is_notify_muted"] != false {
			t.Fatalf("expected is_notify_muted=false, got %+v", resp)
		}
	})

	// 2. Unread mentions & mark read via ConversationAction
	t.Run("unread mentions and mark read", func(t *testing.T) {
		now := time.Now().UTC()
		_ = ms.Save(store.StoredMessage{
			ID: "api-m1", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
			Content: "Halo @bob_api_mm", Mentions: `["` + bob.ID + `"]`, Timestamp: now.Add(-time.Minute),
		})
		_ = ms.RecordMessageMentions(context.Background(), store.MentionRecordInput{
			RoomID: grp.ID, MessageID: "api-m1", SenderID: alice.ID, DirectUserIDs: []string{bob.ID}, CreatedAt: now.Add(-time.Minute),
		})
		_ = ms.Save(store.StoredMessage{
			ID: "api-m2", RoomID: grp.ID, FromID: alice.ID, Nickname: "Alice", ToID: grp.ID,
			Content: "@all ayo", Mentions: `["all"]`, Timestamp: now,
		})
		_ = ms.RecordMessageMentions(context.Background(), store.MentionRecordInput{
			RoomID: grp.ID, MessageID: "api-m2", SenderID: alice.ID, IncludeAll: true, CreatedAt: now,
		})

		// Stranger ditolak -> 403
		w := httptest.NewRecorder()
		h.ConversationAction(w, withJWTUser(httptest.NewRequest(http.MethodGet, "/api/conversations/"+grp.ID+"/mentions/unread", nil), stranger))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for stranger unread mentions, got %d", w.Code)
		}

		// Bob dapat 2 unread mention IDs
		w = httptest.NewRecorder()
		h.ConversationAction(w, withJWTUser(httptest.NewRequest(http.MethodGet, "/api/conversations/"+grp.ID+"/mentions/unread", nil), bob))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for bob unread mentions, got %d: %s", w.Code, w.Body.String())
		}
		var unreadResp struct {
			UnreadMentionCount int      `json:"unread_mention_count"`
			MessageIDs         []string `json:"message_ids"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &unreadResp)
		if unreadResp.UnreadMentionCount != 2 || len(unreadResp.MessageIDs) != 2 || unreadResp.MessageIDs[0] != "api-m1" {
			t.Fatalf("unexpected unreadResp: %+v", unreadResp)
		}

		// Mark read api-m1 -> sisa 1
		markBody, _ := json.Marshal(map[string]any{"message_ids": []string{"api-m1"}})
		w = httptest.NewRecorder()
		h.ConversationAction(w, withJWTUser(httptest.NewRequest(http.MethodPost, "/api/conversations/"+grp.ID+"/mentions/read", bytes.NewReader(markBody)), bob))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for mark mentions read, got %d: %s", w.Code, w.Body.String())
		}
		var markResp struct {
			UnreadMentionCount int `json:"unread_mention_count"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &markResp)
		if markResp.UnreadMentionCount != 1 {
			t.Fatalf("expected remaining 1, got %d", markResp.UnreadMentionCount)
		}
	})

	// 3. around_message_id pada GET /api/messages
	t.Run("around_message_id context", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.GetMessages(w, withJWTUser(httptest.NewRequest(http.MethodGet, "/api/messages?room_id="+grp.ID+"&around_message_id=api-m1", nil), stranger))
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for stranger around_message_id, got %d", w.Code)
		}

		w = httptest.NewRecorder()
		h.GetMessages(w, withJWTUser(httptest.NewRequest(http.MethodGet, "/api/messages?room_id="+grp.ID+"&around_message_id=api-m1", nil), bob))
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for bob around_message_id, got %d: %s", w.Code, w.Body.String())
		}
		var msgs []store.StoredMessage
		_ = json.Unmarshal(w.Body.Bytes(), &msgs)
		if len(msgs) < 2 {
			t.Fatalf("expected context messages, got %d", len(msgs))
		}
	})
}

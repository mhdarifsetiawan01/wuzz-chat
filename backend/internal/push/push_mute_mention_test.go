package push

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type spyPushProvider struct {
	mu   sync.Mutex
	sent map[string]NotificationPayload
}

func (p *spyPushProvider) Name() string { return "spy_fcm" }

func (p *spyPushProvider) Send(_ context.Context, sub store.PushSubscription, payload []byte) error {
	var parsed NotificationPayload
	_ = json.Unmarshal(payload, &parsed)
	p.mu.Lock()
	if p.sent == nil {
		p.sent = make(map[string]NotificationPayload)
	}
	p.sent[sub.UserID] = parsed
	p.mu.Unlock()
	return nil
}

func (p *spyPushProvider) snapshot() map[string]NotificationPayload {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]NotificationPayload, len(p.sent))
	for k, v := range p.sent {
		out[k] = v
	}
	return out
}

type muteAwareMockUserStore struct {
	mockUserStoreForPush
	memberIDs []string
	mutedIDs  map[string]bool
}

func (m *muteAwareMockUserStore) GetConversationMemberIDs(conversationID string) ([]string, error) {
	return m.memberIDs, nil
}

func (m *muteAwareMockUserStore) GetNotifyMutedUserIDs(ctx context.Context, roomID string, userIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	for _, id := range userIDs {
		if m.mutedIDs[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (m *muteAwareMockUserStore) GetPushSubscriptionsForRecipients(userIDs []string) ([]store.PushSubscription, error) {
	want := make(map[string]bool, len(userIDs))
	for _, id := range userIDs {
		want[id] = true
	}
	var out []store.PushSubscription
	for _, sub := range m.subs {
		if want[sub.UserID] {
			out = append(out, sub)
		}
	}
	return out, nil
}

func TestNotifyOfflineRecipients_WhatsAppMuteAndMentionMatrix(t *testing.T) {
	// Anggota grup: alice (pengirim), bob (muted), charlie (unmuted), dave (muted + personal mention)
	ms := &muteAwareMockUserStore{
		mockUserStoreForPush: mockUserStoreForPush{
			subs: []store.PushSubscription{
				{UserID: "uid_bob", Platform: "android", Endpoint: "tok_bob"},
				{UserID: "uid_charlie", Platform: "android", Endpoint: "tok_charlie"},
				{UserID: "uid_dave", Platform: "android", Endpoint: "tok_dave"},
			},
		},
		memberIDs: []string{"uid_alice", "uid_bob", "uid_charlie", "uid_dave"},
		mutedIDs: map[string]bool{
			"uid_bob":  true,
			"uid_dave": true,
		},
	}

	// Kasus 1: Pesan reguler -> bob & dave (muted) SKIP; charlie (unmuted) SEND regular
	t.Run("muted skips regular message", func(t *testing.T) {
		spy := &spyPushProvider{}
		svc := NewService(ms)
		svc.fcmProvider = spy

		svc.NotifyOfflineRecipients("m-reg", "grp_test_1", "uid_alice", "Alice", "Halo semua", "", nil)
		time.Sleep(150 * time.Millisecond)

		got := spy.snapshot()
		if _, sent := got["uid_bob"]; sent {
			t.Fatalf("muted bob should not receive regular push")
		}
		if _, sent := got["uid_dave"]; sent {
			t.Fatalf("muted dave should not receive regular push")
		}
		if _, sent := got["uid_charlie"]; !sent {
			t.Fatalf("unmuted charlie should receive regular push")
		}
	})

	// Kasus 2: Pesan dengan @all + personal mention ke dave ->
	//   - bob (muted, hanya kena @all): SKIP (gaya WhatsApp)
	//   - charlie (unmuted, kena @all): SEND dengan mention_kind="all" & "menyebut semua orang"
	//   - dave (muted, kena personal mention): SEND (tembus mute!) dengan mention_kind="direct" & "menyebut Anda"
	t.Run("whatsapp rule: personal mention bypasses mute, @all respects mute", func(t *testing.T) {
		spy := &spyPushProvider{}
		svc := NewService(ms)
		svc.fcmProvider = spy

		svc.NotifyOfflineRecipients("m-all", "grp_test_1", "uid_alice", "Alice", "@all @dave cek ini", "", nil, []string{"all", "uid_dave"})
		time.Sleep(150 * time.Millisecond)

		got := spy.snapshot()
		if _, sent := got["uid_bob"]; sent {
			t.Fatalf("muted bob should NOT receive @all push")
		}
		charliePayload, okC := got["uid_charlie"]
		if !okC {
			t.Fatalf("unmuted charlie should receive @all push")
		}
		if charliePayload.Data["mention_kind"] != store.MentionKindAll || charliePayload.Data["is_mention"] != true {
			t.Fatalf("expected charlie mention_kind=all, got %+v", charliePayload.Data)
		}
		davePayload, okD := got["uid_dave"]
		if !okD {
			t.Fatalf("muted dave MUST receive personal direct mention push")
		}
		if davePayload.Data["mention_kind"] != store.MentionKindDirect || davePayload.Data["is_mention"] != true {
			t.Fatalf("expected dave mention_kind=direct, got %+v", davePayload.Data)
		}
	})
}

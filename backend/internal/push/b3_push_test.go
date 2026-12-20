package push

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type capturePushProvider struct {
	mu       sync.Mutex
	sentSubs []store.PushSubscription
	payloads []NotificationPayload
}

func (c *capturePushProvider) Name() string { return "capture" }

func (c *capturePushProvider) Send(_ context.Context, sub store.PushSubscription, raw []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var p NotificationPayload
	_ = json.Unmarshal(raw, &p)
	c.sentSubs = append(c.sentSubs, sub)
	c.payloads = append(c.payloads, p)
	return nil
}

func TestB3_NotifyOfflineRecipients_SkipsOnlineAndMasksDM(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b3_push.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	alice, _ := us.Register("alice_push", "Alice", "password123")
	bob, _ := us.Register("bob_push", "Bob", "password123")
	dmID, _ := us.GetOrCreateDirectConversation(alice.ID, bob.ID)

	_ = us.SavePushSubscription(&store.PushSubscription{
		UserID: bob.ID, Platform: "android", Endpoint: "fcm-token-bob",
	})

	capProv := &capturePushProvider{}
	svc := NewService(us)
	svc.fcmProvider = capProv

	// 1. Bob sedang online di room -> TIDAK boleh dikirimi push
	svc.NotifyOfflineRecipients("m1", dmID, alice.ID, "Alice", "rahasia dm", "", []string{bob.ID})
	time.Sleep(150 * time.Millisecond)

	capProv.mu.Lock()
	countOnline := len(capProv.sentSubs)
	capProv.mu.Unlock()
	if countOnline != 0 {
		t.Fatalf("expected 0 pushes when recipient is in onlineUserIDs, got %d", countOnline)
	}

	// 2. Bob offline -> dikirimi push dan body DM WAJIB dimasker walau tanpa prefix e2ee:v1:
	svc.NotifyOfflineRecipients("m2", dmID, alice.ID, "Alice", "teks polos dm", "", nil)
	time.Sleep(200 * time.Millisecond)

	capProv.mu.Lock()
	defer capProv.mu.Unlock()
	if len(capProv.payloads) != 1 {
		t.Fatalf("expected 1 push when recipient is offline, got %d", len(capProv.payloads))
	}
	if capProv.payloads[0].Body != "🔒 Pesan Baru (Terenkripsi)" {
		t.Fatalf("expected masked DM push body, got %q", capProv.payloads[0].Body)
	}
}

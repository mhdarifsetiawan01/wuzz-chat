package push

import (
	"context"
	"errors"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestValidateWebPushEndpoint(t *testing.T) {
	allowed := []string{
		"https://fcm.googleapis.com/fcm/send/abc123",
		"https://updates.push.services.mozilla.com/wpush/v2/xyz",
		"https://wns2-sg2p.notify.windows.com/w/?token=abc",
		"https://web.push.apple.com/QABCD123",
	}
	for _, u := range allowed {
		if err := ValidateWebPushEndpoint(u); err != nil {
			t.Errorf("expected endpoint %q to be allowed, got: %v", u, err)
		}
	}

	blocked := []string{
		"",
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://127.0.0.1/push",
		"https://169.254.169.254/latest/meta-data/",
		"https://evil.example.com/push",
		"https://fcm.googleapis.com.evil.example/push",
		"https://user:pass@fcm.googleapis.com/fcm/send/abc",
	}
	for _, u := range blocked {
		if err := ValidateWebPushEndpoint(u); err == nil {
			t.Errorf("expected endpoint %q to be BLOCKED", u)
		}
	}
}

func TestVAPIDWebPushProvider_RejectsInvalidEndpoint(t *testing.T) {
	p := NewVAPIDWebPushProvider("pub", "priv", "mailto:admin@wuzzhub.id")
	err := p.Send(context.Background(), store.PushSubscription{
		Endpoint: "http://169.254.169.254/latest/meta-data/",
	}, []byte(`{}`))
	if !errors.Is(err, ErrSubscriptionExpired) {
		t.Fatalf("expected ErrSubscriptionExpired for blocked SSRF endpoint, got: %v", err)
	}
}

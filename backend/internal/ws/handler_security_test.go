package ws

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/gorilla/websocket"
)

type stubRevocationChecker struct {
	revokedJTI map[string]bool
	failErr    error
}

func (s *stubRevocationChecker) IsTokenRevoked(jti string) (bool, error) {
	if s.failErr != nil {
		return false, s.failErr
	}
	return s.revokedJTI[jti], nil
}
func (s *stubRevocationChecker) IsUserRevokedBefore(string, time.Time) (bool, error) {
	return false, s.failErr
}

type memDeviceStore struct {
	devices map[string]*store.Device
}

func (m *memDeviceStore) RegisterOrUpdateDevice(d *store.Device) error {
	cp := *d
	m.devices[d.ID] = &cp
	return nil
}
func (m *memDeviceStore) GetUserDevices(userID string) ([]store.Device, error) { return nil, nil }
func (m *memDeviceStore) GetDeviceByID(deviceID string) (*store.Device, error) {
	if d, ok := m.devices[deviceID]; ok {
		cp := *d
		return &cp, nil
	}
	return nil, nil
}
func (m *memDeviceStore) CountActiveDevices(userID string) (int, error) { return 0, nil }
func (m *memDeviceStore) UpdateLastSeen(deviceID string) error          { return nil }
func (m *memDeviceStore) DeactivateDevice(deviceID, userID string) error {
	return nil
}
func (m *memDeviceStore) TouchDevice(deviceID string) error { return nil }
func (m *memDeviceStore) GetOldestActiveDevice(userID string) (*store.Device, error) {
	return nil, nil
}

func TestWebSocketHandler_SecurityHardening(t *testing.T) {
	prevChecker := auth.GetTokenChecker()
	t.Cleanup(func() { auth.SetTokenChecker(prevChecker) })

	checker := &stubRevocationChecker{revokedJTI: map[string]bool{}}
	auth.SetTokenChecker(checker)

	hub := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())
	devStore := &memDeviceStore{devices: map[string]*store.Device{
		"dev-victim": {ID: "dev-victim", UserID: "victim", IsActive: true},
	}}
	handler := NewHandler(hub)
	handler.SetDeviceStore(devStore)

	srv := httptest.NewServer(handler)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	// 1. Revoked JWT rejected with 401
	revTok, revClaims, err := auth.GenerateSessionToken("alice", "alice", "Alice", "default", "dev-alice")
	if err != nil {
		t.Fatal(err)
	}
	checker.revokedJTI[revClaims.ID] = true
	_, resp, err := websocket.DefaultDialer.Dial(wsURL+"?token="+revTok, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked JWT, got err=%v resp=%v", err, resp)
	}

	// 2. Revocation DB error fails closed with 503
	checker.failErr = errors.New("db timeout")
	_, resp, err = websocket.DefaultDialer.Dial(wsURL+"?token="+revTok, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed on revocation DB error, got err=%v resp=%v", err, resp)
	}
	checker.failErr = nil

	// 3. Conflicting header + query token rejected with 401
	tokA, _, _ := auth.GenerateSessionToken("alice", "alice", "Alice", "default", "dev-alice")
	tokB, _, _ := auth.GenerateSessionToken("bob", "bob", "Bob", "default", "dev-bob")
	hdr := http.Header{"Authorization": []string{"Bearer " + tokA}}
	_, resp, err = websocket.DefaultDialer.Dial(wsURL+"?token="+tokB, hdr)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for conflicting header+query tokens, got err=%v resp=%v", err, resp)
	}

	// 4. Device mismatch against claims.DeviceID rejected with 403
	_, resp, err = websocket.DefaultDialer.Dial(wsURL+"?token="+tokA+"&device_id=dev-other", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for device_id mismatch, got err=%v resp=%v", err, resp)
	}

	// 5. Cross-user device ownership hijack rejected with 403 and victim row intact
	hijackTok, _, _ := auth.GenerateSessionToken("attacker", "attacker", "Attacker", "default", "dev-victim")
	_, resp, err = websocket.DefaultDialer.Dial(wsURL+"?token="+hijackTok, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-user device hijack, got err=%v resp=%v", err, resp)
	}
	if devStore.devices["dev-victim"].UserID != "victim" {
		t.Fatal("victim device ownership must NOT be overwritten")
	}
}

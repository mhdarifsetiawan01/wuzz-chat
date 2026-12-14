package live

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// MockMediaProvider adalah implementasi in-memory deterministik untuk unit & integration test tanpa jaringan.
type MockMediaProvider struct {
	mu           sync.Mutex
	wsURL        string
	rooms        map[string]RoomOptions
	deletedRooms []string
	removedUsers []string
	permissions  map[string]bool
	webhookToken string
}

func NewMockMediaProvider() *MockMediaProvider {
	return &MockMediaProvider{
		wsURL:        "wss://mock.livekit.local",
		rooms:        make(map[string]RoomOptions),
		permissions:  make(map[string]bool),
		webhookToken: "mock-webhook-secret",
	}
}

func (m *MockMediaProvider) Name() string     { return "mock" }
func (m *MockMediaProvider) Configured() bool { return true }

func (m *MockMediaProvider) EnsureRoom(_ context.Context, roomName string, opts RoomOptions) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rooms[roomName] = opts
	return nil
}

func (m *MockMediaProvider) DeleteRoom(_ context.Context, roomName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rooms, roomName)
	m.deletedRooms = append(m.deletedRooms, roomName)
	return nil
}

func (m *MockMediaProvider) IssueToken(_ context.Context, req TokenRequest) (TokenResult, error) {
	ttl := req.TTL
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	return TokenResult{
		Provider:    m.Name(),
		WSURL:       m.wsURL,
		AccessToken: fmt.Sprintf("mock:%s:%s:pub=%t", req.RoomName, req.Identity, req.CanPublish),
		ExpiresAt:   time.Now().UTC().Add(ttl),
	}, nil
}

func (m *MockMediaProvider) UpdateParticipantPermissions(_ context.Context, roomName, identity string, canPublish bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.permissions[roomName+":"+identity] = canPublish
	return nil
}

func (m *MockMediaProvider) RemoveParticipant(_ context.Context, roomName, identity string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.permissions, roomName+":"+identity)
	m.removedUsers = append(m.removedUsers, roomName+":"+identity)
	return nil
}

func (m *MockMediaProvider) VerifyWebhook(authHeader string, body []byte) (*MediaWebhookEvent, error) {
	if authHeader != "Bearer "+m.webhookToken {
		return nil, ErrWebhookUnauthorized
	}
	var ev MediaWebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}

// Helper inspeksi untuk test assertions.
func (m *MockMediaProvider) DeletedRooms() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.deletedRooms))
	copy(out, m.deletedRooms)
	return out
}

func (m *MockMediaProvider) HasRoom(roomName string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.rooms[roomName]
	return ok
}

func (m *MockMediaProvider) WebhookAuthHeader() string {
	return "Bearer " + m.webhookToken
}

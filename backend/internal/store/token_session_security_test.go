package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLSessionStore_RevokeSessionChecksOwnership(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "sessions_sec.db")
	ms, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	us := NewSQLUserStore(ms.DB(), ms.DriverName())
	alice, err := us.Register("alice", "Alice", "pw123456")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := us.Register("bob", "Bob", "pw123456")
	if err != nil {
		t.Fatal(err)
	}

	ss := NewSQLSessionStore(ms.DB(), ms.DriverName())
	if err := ss.CreateSession(&Session{
		ID:        "sess-alice",
		UserID:    alice.ID,
		DeviceID:  "dev-a",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	// Bob tries to revoke Alice's session -> ErrSessionNotFound
	if err := ss.RevokeSession("sess-alice", bob.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for cross-user revoke, got: %v", err)
	}
	// Unknown session -> ErrSessionNotFound
	if err := ss.RevokeSession("sess-missing", bob.ID); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expected ErrSessionNotFound for missing session, got: %v", err)
	}
	// Alice revokes her own session -> succeeds
	if err := ss.RevokeSession("sess-alice", alice.ID); err != nil {
		t.Fatalf("expected Alice revoke to succeed, got: %v", err)
	}
}

func TestSQLTokenStore_NoStaleUserRevocationCache(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tokens_sec.db")
	ms, err := NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	ts := NewSQLTokenStore(ms.DB(), ms.DriverName())
	userID := "user-cache-test"

	// 1. Earlier revocation at T1
	if err := ts.RevokeAllUserTokens(userID); err != nil {
		t.Fatal(err)
	}
	// Warm read path
	if _, err := ts.IsUserRevokedBefore(userID, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	// 2. Simulate direct SQL upsert by admin RevokeUserSessions / EraseUser at T3 (future relative to issuedAt T2)
	t2 := time.Now().UTC().Add(2 * time.Second)
	t3 := time.Now().UTC().Add(10 * time.Second)
	if _, err := ms.DB().Exec(
		`INSERT INTO user_token_revocations (user_id, revoked_before) VALUES (?, ?) ON CONFLICT(user_id) DO UPDATE SET revoked_before = excluded.revoked_before`,
		userID, t3,
	); err != nil {
		t.Fatal(err)
	}

	revoked, err := ts.IsUserRevokedBefore(userID, t2)
	if err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Fatal("expected token issued at T2 to be revoked immediately after DB update to T3 (no stale cache)")
	}
}

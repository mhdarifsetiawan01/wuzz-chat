package connection_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/connection"
	conninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestB4_PrivacyCallChecker_BlocksPublicBlockedUsersAndGroupCalls(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b4_call_privacy.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	connRepo := conninfra.NewSQLConnectionRepository(ms.DB(), ms.DriverName())
	connSvc := connection.NewConnectionService(connRepo, us, config.ConfigConnection{})
	checker := connection.NewPrivacyCallChecker(us, connSvc)

	alice, _ := us.Register("alice_call", "Alice", "password123")
	bob, _ := us.Register("bob_call", "Bob", "password123")
	dmID, _ := us.GetOrCreateDirectConversation(alice.ID, bob.ID)

	ctx := context.Background()

	// 1. Grup ditolak
	if ok, _ := checker.IsCallAllowed(ctx, "default", alice.ID, "grp_123"); ok {
		t.Fatalf("expected group call to be rejected")
	}

	// 2. Akun publik belum diblokir -> diizinkan
	if ok, reason := checker.IsCallAllowed(ctx, "default", alice.ID, dmID); !ok {
		t.Fatalf("expected public unblocked call to be allowed, got %q", reason)
	}

	// 3. Bob memblokir Alice -> panggilan ke akun publik Bob HARUS ditolak!
	if err := connSvc.BlockUser(ctx, bob.ID, alice.ID); err != nil {
		t.Fatalf("BlockUser: %v", err)
	}
	if ok, _ := checker.IsCallAllowed(ctx, "default", alice.ID, dmID); ok {
		t.Fatalf("CRITICAL BUG: blocked user was allowed to call public account!")
	}
	// Arah sebaliknya (Bob memanggil Alice yang dia blokir) juga ditolak
	if ok, _ := checker.IsCallAllowed(ctx, "default", bob.ID, dmID); ok {
		t.Fatalf("expected blocker calling blocked user to be rejected too")
	}
}

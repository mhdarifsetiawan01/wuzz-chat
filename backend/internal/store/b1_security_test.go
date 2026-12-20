package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestB1_SecurityHardening(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "b1_security.db")
	msgStore, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatalf("init msg store: %v", err)
	}
	defer msgStore.Close()

	db := msgStore.DB()
	driver := msgStore.DriverName()
	userStore := store.NewSQLUserStore(db, driver)
	groupStore := store.NewSQLGroupStore(db, driver)
	memStore := store.NewSQLMemoryStore(db, driver)
	reportStore, err := store.NewSQLReportStore(db, driver)
	if err != nil {
		t.Fatalf("init report store: %v", err)
	}
	modStore, err := store.NewSQLModerationStore(db, driver)
	if err != nil {
		t.Fatalf("init moderation store: %v", err)
	}
	transferStore := store.NewSQLTransferStore(db, driver)

	alice, err := userStore.Register("alice_b1", "Alice", "password123")
	if err != nil {
		t.Fatalf("register alice: %v", err)
	}
	bob, err := userStore.Register("bob_b1", "Bob", "password123")
	if err != nil {
		t.Fatalf("register bob: %v", err)
	}
	mod, err := userStore.Register("mod_b1", "Mod", "password123")
	if err != nil {
		t.Fatalf("register mod: %v", err)
	}

	ctx := context.Background()

	// B1.3: DM conversation baru harus selalu is_e2ee = TRUE
	dmID, err := userStore.GetOrCreateDirectConversationWithContext(ctx, alice.ID, bob.ID)
	if err != nil {
		t.Fatalf("create DM: %v", err)
	}
	var dmIsE2EE bool
	if err := db.QueryRow(`SELECT COALESCE(is_e2ee, 0) FROM conversations WHERE id = ?`, dmID).Scan(&dmIsE2EE); err != nil {
		t.Fatalf("query dm is_e2ee: %v", err)
	}
	if !dmIsE2EE {
		t.Fatalf("expected new DM %s to have is_e2ee = true", dmID)
	}

	// B1.1: ExpireSubGroupNow & MemoryStore.CreateJob menolak DM dan grup induk
	grp, err := groupStore.CreateGroup("Grup Induk", "", "", alice.ID, "", false, []string{bob.ID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := groupStore.ExpireSubGroupNow(dmID); !errors.Is(err, store.ErrGroupNotFound) {
		t.Fatalf("expected ErrGroupNotFound when expiring DM, got %v", err)
	}
	if err := groupStore.ExpireSubGroupNow(grp.ID); !errors.Is(err, store.ErrGroupNotFound) {
		t.Fatalf("expected ErrGroupNotFound when expiring parent group, got %v", err)
	}
	if _, err := memStore.CreateJob(ctx, dmID, grp.ID); err == nil {
		t.Fatalf("expected CreateJob to reject DM forumID")
	}
	if _, err := memStore.CreateJob(ctx, grp.ID, grp.ID); err == nil {
		t.Fatalf("expected CreateJob to reject parent group without parent_id")
	}

	// B1.2: ToggleReaction harus terikat room_id yang benar
	if err := msgStore.Save(store.StoredMessage{
		ID:        "msg-dm-1",
		RoomID:    dmID,
		Nickname:  alice.Username,
		FromID:    alice.ID,
		Content:   "e2ee:v1:abc",
		Timestamp: time.Now().UTC(),
		Status:    "sent",
	}); err != nil {
		t.Fatalf("save dm msg: %v", err)
	}
	if _, err := msgStore.ToggleReaction("msg-dm-1", grp.ID, "🔥", bob.ID); err == nil {
		t.Fatalf("expected ToggleReaction with wrong room_id to fail")
	}
	reactionsJSON, err := msgStore.ToggleReaction("msg-dm-1", dmID, "🔥", bob.ID)
	if err != nil {
		t.Fatalf("expected ToggleReaction with matching room_id to succeed: %v", err)
	}
	var parsedReactions []struct {
		Emoji string   `json:"emoji"`
		Users []string `json:"users"`
	}
	if err := json.Unmarshal([]byte(reactionsJSON), &parsedReactions); err != nil {
		t.Fatalf("unmarshal reactions JSON %q: %v", reactionsJSON, err)
	}
	if len(parsedReactions) != 1 || parsedReactions[0].Emoji != "🔥" || len(parsedReactions[0].Users) != 1 || parsedReactions[0].Users[0] != bob.ID {
		t.Fatalf("unexpected reactions: %+v", parsedReactions)
	}

	// B1.3: Moderasi tetap menolak baca/hapus pesan DM meski kolom is_e2ee sengaja dipaksa false
	if _, err := db.Exec(`UPDATE conversations SET is_e2ee = 0 WHERE id = ?`, dmID); err != nil {
		t.Fatalf("force dm is_e2ee=0: %v", err)
	}
	rep := &store.ContentReport{
		TenantID:     "default",
		ReporterID:   bob.ID,
		TargetType:   store.ReportTargetMessage,
		TargetID:     "msg-dm-1",
		TargetUserID: alice.ID,
		Reason:       "spam",
	}
	if err := reportStore.Create(ctx, rep); err != nil {
		t.Fatalf("create report: %v", err)
	}
	detail, err := modStore.GetReportDetail(ctx, "default", rep.ID)
	if err != nil {
		t.Fatalf("get report detail: %v", err)
	}
	if detail.Content.Available || detail.Content.Text != "" {
		t.Fatalf("expected DM message detail to be masked (Available=false, empty Text), got %+v", detail.Content)
	}
	if _, err := modStore.ApplyAction(ctx, store.ApplyActionInput{
		TenantID:    "default",
		ReportID:    rep.ID,
		ModeratorID: mod.ID,
		Action:      store.ModActionDeleteContent,
		Note:        "attempt delete dm",
	}); !errors.Is(err, store.ErrModerationNotApplicable) {
		t.Fatalf("expected ErrModerationNotApplicable when moderator tries deleting DM, got %v", err)
	}

	// B1.4: Transfer consume menutup oracle antar-user & langsung menghapus encrypted_bundle
	token := "tok_b1_security_123456"
	if err := transferStore.CreateTransferSession(alice.ID, token, "super-secret-encrypted-bundle", 5*time.Minute); err != nil {
		t.Fatalf("create transfer session: %v", err)
	}
	// User lain (bob) mencoba consume -> harus ErrTransferUnauthorized
	if _, err := transferStore.ConsumeTransferSession(token, bob.ID, "dev_bob"); !errors.Is(err, store.ErrTransferUnauthorized) {
		t.Fatalf("expected ErrTransferUnauthorized for non-owner, got %v", err)
	}
	// Owner (alice) consume -> sukses, dan encrypted_bundle di DB langsung dikosongkan
	bundle, err := transferStore.ConsumeTransferSession(token, alice.ID, "dev_alice_2")
	if err != nil {
		t.Fatalf("owner consume failed: %v", err)
	}
	if bundle != "super-secret-encrypted-bundle" {
		t.Fatalf("unexpected bundle: %q", bundle)
	}
	var storedBundle string
	if err := db.QueryRow(`SELECT encrypted_bundle FROM device_transfer_sessions WHERE session_token = ?`, token).Scan(&storedBundle); err != nil {
		t.Fatalf("query stored bundle: %v", err)
	}
	if storedBundle != "" {
		t.Fatalf("expected encrypted_bundle to be wiped after consume, got %q", storedBundle)
	}
	// Setelah terpakai, user lain (bob) tetap mendapat ErrTransferUnauthorized (bukan ErrTransferUsed oracle)
	if _, err := transferStore.ConsumeTransferSession(token, bob.ID, "dev_bob"); !errors.Is(err, store.ErrTransferUnauthorized) {
		t.Fatalf("expected ErrTransferUnauthorized for non-owner even after used, got %v", err)
	}
}

package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupContactPerfStore(t *testing.T) (*SQLMessageStore, *SQLUserStore) {
	t.Helper()
	ms, err := NewSQLMessageStore("sqlite", filepath.Join(t.TempDir(), "perf.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ms.Close() })
	us := NewSQLUserStore(ms.DB(), "sqlite")
	now := time.Now().UTC()
	for _, id := range []string{"u1", "u2", "u3", "outsider"} {
		if _, err := ms.DB().Exec(
			`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES(?,'default',?,?, 'hash','everyone','friends',?)`,
			id, id, id, now,
		); err != nil {
			t.Fatal(err)
		}
	}
	ms.ConfigureDMContactPolicy(true, nil)
	return ms, us
}

func TestCanSendContactTyping_SingleQueryAllBranches(t *testing.T) {
	ms, us := setupContactPerfStore(t)
	ctx := context.Background()

	// Verify PostgreSQL rebound SQL is single read-only query without FOR UPDATE.
	pgSQL := canSendContactTypingQuery("postgres")
	if strings.Contains(strings.ToUpper(pgSQL), "FOR UPDATE") {
		t.Fatalf("typing query must be read-only without FOR UPDATE, got: %s", pgSQL)
	}
	for _, ph := range []string{"$1", "$2", "$3", "$4", "$5"} {
		if !strings.Contains(pgSQL, ph) {
			t.Fatalf("expected placeholder %s in postgres typing query: %s", ph, pgSQL)
		}
	}
	if strings.Contains(pgSQL, "$6") || strings.Contains(pgSQL, "?") {
		t.Fatalf("unexpected placeholder mismatch in postgres typing query: %s", pgSQL)
	}

	dmRoom, err := us.GetOrCreateDirectConversation("u1", "u2")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Unopened DM must deny typing (typing never initiates contact).
	if ms.CanSendContactTyping(ctx, "default", dmRoom, "u1") {
		t.Fatal("expected unopened DM to deny typing")
	}

	// 2. Non-member / wrong tenant / missing room / empty args -> fail-closed.
	if ms.CanSendContactTyping(ctx, "default", dmRoom, "outsider") {
		t.Fatal("expected outsider to be denied")
	}
	if ms.CanSendContactTyping(ctx, "other-tenant", dmRoom, "u1") {
		t.Fatal("expected wrong tenant to be denied")
	}
	if ms.CanSendContactTyping(ctx, "default", "dm_nonexistent", "u1") {
		t.Fatal("expected missing room to be denied")
	}
	if ms.CanSendContactTyping(ctx, "default", "", "u1") || ms.CanSendContactTyping(ctx, "", dmRoom, "u1") {
		t.Fatal("expected empty args to be denied")
	}

	// 3. Peer allows reply -> actor can type; peer is still unopened -> peer cannot type yet.
	if _, err := ms.DB().Exec(`UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=? AND user_id='u2'`, dmRoom); err != nil {
		t.Fatal(err)
	}
	if !ms.CanSendContactTyping(ctx, "default", dmRoom, "u1") {
		t.Fatal("expected u1 to type once peer u2 has reply_permission=allowed")
	}
	if ms.CanSendContactTyping(ctx, "default", dmRoom, "u2") {
		t.Fatal("expected u2 denied while u1 reply_permission is unopened")
	}

	// 4. Revoke immediately denies typing (fresh read, no stale cache).
	if err := ms.RevokeReplyPermission(ctx, "default", dmRoom, "u2"); err != nil {
		t.Fatal(err)
	}
	if ms.CanSendContactTyping(ctx, "default", dmRoom, "u1") {
		t.Fatal("expected u1 denied immediately after u2 revoke")
	}

	// 5. Re-allow then block -> immediately denies typing.
	if _, err := ms.DB().Exec(`UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=? AND user_id='u2'`, dmRoom); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(
		`INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES('blk1','default','u2','u1','blocked',?,?)`,
		time.Now().UTC(), time.Now().UTC(),
	); err != nil {
		t.Fatal(err)
	}
	if ms.CanSendContactTyping(ctx, "default", dmRoom, "u1") {
		t.Fatal("expected blocked DM to deny typing")
	}

	// 6. Self-DM allows typing.
	selfRoom := "dm_default_u1_u1"
	now := time.Now().UTC()
	if _, err := ms.DB().Exec(`INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES(?,'default','direct',?,?)`, selfRoom, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(`INSERT INTO conversation_members(conversation_id,user_id,reply_permission,joined_at) VALUES(?,'u1','unopened',?)`, selfRoom, now); err != nil {
		t.Fatal(err)
	}
	if !ms.CanSendContactTyping(ctx, "default", selfRoom, "u1") {
		t.Fatal("expected self-DM to allow typing")
	}

	// 7. Group allows valid member, denies outsider, denies tombstone user.
	grpRoom := "grp_typing_perf"
	if _, err := ms.DB().Exec(`INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES(?,'default','group',?,?)`, grpRoom, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?,'u1',?),(?,'u3',?)`, grpRoom, now, grpRoom, now); err != nil {
		t.Fatal(err)
	}
	if !ms.CanSendContactTyping(ctx, "default", grpRoom, "u1") {
		t.Fatal("expected valid group member to type")
	}
	if ms.CanSendContactTyping(ctx, "default", grpRoom, "outsider") {
		t.Fatal("expected group outsider to be denied")
	}
	// Mark u3 as tombstone user.
	if _, err := ms.DB().Exec(`UPDATE users SET username='deleted_u3', password_hash='' WHERE id='u3'`); err != nil {
		t.Fatal(err)
	}
	if ms.CanSendContactTyping(ctx, "default", grpRoom, "u3") {
		t.Fatal("expected tombstone user to be denied")
	}
}

func TestPostgresContactPolicySQL_ValidForUpdateAndPlaceholders(t *testing.T) {
	// 1. LockContactUsers Postgres batch query
	lockQ := lockContactUsersQuery("postgres", 2)
	if !strings.Contains(lockQ, "id IN ($2,$3)") || !strings.Contains(lockQ, "ORDER BY id FOR UPDATE") || strings.Contains(lockQ, "?") {
		t.Fatalf("invalid postgres LockContactUsers query: %s", lockQ)
	}

	// 2. lockAndValidateUsers Postgres batch query
	lvQ := lockAndValidateUsersQuery("postgres", 2)
	if !strings.Contains(lvQ, "id IN ($2,$3)") || !strings.Contains(lvQ, "ORDER BY id FOR UPDATE") || strings.Contains(lvQ, "?") {
		t.Fatalf("invalid postgres lockAndValidateUsers query: %s", lvQ)
	}

	// 3. readContactRoom Postgres query with LEFT JOIN MUST use FOR UPDATE OF c (not bare FOR UPDATE)
	roomQ := readContactRoomQuery("postgres", true)
	if !strings.HasSuffix(roomQ, "FOR UPDATE OF c") {
		t.Fatalf("postgres LEFT JOIN lock query MUST end with FOR UPDATE OF c, got: %s", roomQ)
	}
	if !strings.Contains(roomQ, "$1") || !strings.Contains(roomQ, "$2") || strings.Contains(roomQ, "$3") || strings.Contains(roomQ, "?") {
		t.Fatalf("invalid postgres readContactRoom placeholders: %s", roomQ)
	}

	// 4. readContactRoomSingleMsg Postgres query with LEFT JOIN MUST use FOR UPDATE OF c and $1..$7
	singleQ := readContactRoomSingleMsgQuery("postgres", true)
	if !strings.HasSuffix(singleQ, "FOR UPDATE OF c") {
		t.Fatalf("postgres single-msg LEFT JOIN lock query MUST end with FOR UPDATE OF c, got: %s", singleQ)
	}
	for _, ph := range []string{"$1", "$2", "$3", "$4", "$5", "$6", "$7"} {
		if !strings.Contains(singleQ, ph) {
			t.Fatalf("missing placeholder %s in postgres single-msg query: %s", ph, singleQ)
		}
	}
	if strings.Contains(singleQ, "$8") || strings.Contains(singleQ, "?") {
		t.Fatalf("unexpected placeholder in postgres single-msg query: %s", singleQ)
	}
}

func TestSaveSingleContactMessage_AllInvariantsAndFastPaths(t *testing.T) {
	ms, us := setupContactPerfStore(t)
	ctx := context.Background()

	dmRoom, err := us.GetOrCreateDirectConversation("u1", "u2")
	if err != nil {
		t.Fatal(err)
	}

	// 1. First message in empty unopened DM opens both directions to 'allowed'.
	ins, err := ms.SaveWithResult(StoredMessage{
		ID:       "m1",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u1",
		Content:  "hello first",
	})
	if err != nil || !ins {
		t.Fatalf("first DM message failed: ins=%v err=%v", ins, err)
	}
	var p1, p2 string
	_ = ms.DB().QueryRow(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id='u1'`, dmRoom).Scan(&p1)
	_ = ms.DB().QueryRow(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id='u2'`, dmRoom).Scan(&p2)
	if p1 != "allowed" || p2 != "allowed" {
		t.Fatalf("expected both directions allowed after first DM, got u1=%s u2=%s", p1, p2)
	}

	// 2. Second message hits daily allowed fast path (openContactDM=0 SQL).
	ins, err = ms.SaveWithResult(StoredMessage{
		ID:       "m2",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u2",
		Content:  "reply fast",
	})
	if err != nil || !ins {
		t.Fatalf("second DM message failed: ins=%v err=%v", ins, err)
	}

	// 3. Revoke by u1, then test:
	//    (a) u2 ID collision on u1's 'm1' -> ErrMessageScope (NOT ErrContactRestricted!)
	//    (b) u1 idempotent retry of 'm1' -> ins=false, err=nil, permission stays 'revoked'
	if err := ms.RevokeReplyPermission(ctx, "default", dmRoom, "u1"); err != nil {
		t.Fatal(err)
	}
	_, err = ms.SaveWithResult(StoredMessage{
		ID:       "m1",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u2",
		Content:  "collide",
	})
	if err != ErrMessageScope {
		t.Fatalf("expected ErrMessageScope on ID collision after revoke, got %v", err)
	}
	ins, err = ms.SaveWithResult(StoredMessage{
		ID:       "m1",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u1",
		Content:  "hello first",
	})
	if err != nil || ins {
		t.Fatalf("expected idempotent retry ins=false err=nil, got ins=%v err=%v", ins, err)
	}
	_ = ms.DB().QueryRow(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id='u1'`, dmRoom).Scan(&p1)
	if p1 != "revoked" {
		t.Fatalf("idempotent retry must not reopen revoked permission, got %s", p1)
	}

	// 4. u1 sending a NEW message reopens ONLY u1 (not peer) without scanning messages.
	ins, err = ms.SaveWithResult(StoredMessage{
		ID:       "m3",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u1",
		Content:  "new after revoke",
	})
	if err != nil || !ins {
		t.Fatalf("u1 new message after self-revoke failed: ins=%v err=%v", ins, err)
	}
	_ = ms.DB().QueryRow(`SELECT reply_permission FROM conversation_members WHERE conversation_id=? AND user_id='u1'`, dmRoom).Scan(&p1)
	if p1 != "allowed" {
		t.Fatalf("expected u1 permission reopened to allowed, got %s", p1)
	}

	// 5. Block denies message immediately with ErrContactRestricted.
	if _, err := ms.DB().Exec(
		`INSERT INTO user_connections(id,tenant_id,requester_id,receiver_id,status,created_at,updated_at) VALUES('blk-save','default','u2','u1','blocked',?,?)`,
		time.Now().UTC(), time.Now().UTC(),
	); err != nil {
		t.Fatal(err)
	}
	_, err = ms.SaveWithResult(StoredMessage{
		ID:       "m-blocked",
		TenantID: "default",
		RoomID:   dmRoom,
		FromID:   "u1",
		Content:  "blocked",
	})
	if err != ErrContactRestricted {
		t.Fatalf("expected ErrContactRestricted on blocked DM, got %v", err)
	}

	// 6. Group message works O(1) for valid member and rejects outsider.
	now := time.Now().UTC()
	grpRoom := "grp_save_perf"
	if _, err := ms.DB().Exec(`INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES(?,'default','group',?,?)`, grpRoom, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := ms.DB().Exec(`INSERT INTO conversation_members(conversation_id,user_id,joined_at) VALUES(?,'u1',?),(?,'u2',?)`, grpRoom, now, grpRoom, now); err != nil {
		t.Fatal(err)
	}
	ins, err = ms.SaveWithResult(StoredMessage{
		ID:       "gm1",
		TenantID: "default",
		RoomID:   grpRoom,
		FromID:   "u1",
		Content:  "hello group",
	})
	if err != nil || !ins {
		t.Fatalf("group message save failed: ins=%v err=%v", ins, err)
	}
	_, err = ms.SaveWithResult(StoredMessage{
		ID:       "gm-out",
		TenantID: "default",
		RoomID:   grpRoom,
		FromID:   "outsider",
		Content:  "intruder",
	})
	if err != ErrContactRoom {
		t.Fatalf("expected ErrContactRoom for group outsider, got %v", err)
	}
}

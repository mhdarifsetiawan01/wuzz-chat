package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestGroupOwnershipAndOrphanAudit_Postgres(t *testing.T) {
	dsn, ok := pgtest.NewDSN(t)
	if !ok {
		t.Skip("PG_TEST_ADMIN_DSN is not set")
	}

	ms, err := NewSQLMessageStore("postgres", dsn)
	if err != nil {
		t.Fatalf("NewSQLMessageStore(postgres): %v", err)
	}
	defer ms.Close()

	us := NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := NewSQLGroupStore(ms.DB(), ms.DriverName())
	ctx := context.Background()

	owner, err := us.Register("pgowner1", "PG Owner", "password123")
	if err != nil {
		t.Fatalf("register owner: %v", err)
	}
	member, err := us.Register("pgmember1", "PG Member", "password123")
	if err != nil {
		t.Fatalf("register member: %v", err)
	}
	joiner, err := us.Register("pgjoiner1", "PG Joiner", "password123")
	if err != nil {
		t.Fatalf("register joiner: %v", err)
	}

	// 1. Concurrent join + solo creator leave on Postgres FOR UPDATE -> never orphans.
	grpRace, err := gs.CreateGroup("PG Race Group", "", "", owner.ID, "pg_race_grp", true, nil)
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var leaveErr error
	go func() {
		defer wg.Done()
		_ = gs.JoinPublicGroup(grpRace.ID, joiner.ID)
	}()
	go func() {
		defer wg.Done()
		leaveErr = gs.RemoveGroupMember(grpRace.ID, owner.ID, owner.ID)
	}()
	wg.Wait()
	if !errors.Is(leaveErr, ErrCreatorMustDelete) && !errors.Is(leaveErr, ErrCreatorMustTransfer) {
		t.Fatalf("Postgres creator leave harus selalu ditolak, dapat: %v", leaveErr)
	}

	// 2. AuditOrphanGroups (READ ONLY tx on Postgres) -> detects both categories cleanly.
	orphEmpty, err := gs.CreateGroup("PG Orphan Empty", "", "", owner.ID, "", false, nil)
	if err != nil {
		t.Fatalf("CreateGroup orphEmpty: %v", err)
	}
	orphMem, err := gs.CreateGroup("PG Orphan Member", "", "", owner.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup orphMem: %v", err)
	}
	if _, err := gs.db.Exec(`DELETE FROM conversation_members WHERE conversation_id = $1`, orphEmpty.ID); err != nil {
		t.Fatalf("delete empty members: %v", err)
	}
	if _, err := gs.db.Exec(`DELETE FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`, orphMem.ID, owner.ID); err != nil {
		t.Fatalf("delete creator from orphMem: %v", err)
	}

	report, err := gs.AuditOrphanGroups(ctx)
	if err != nil {
		t.Fatalf("AuditOrphanGroups(postgres): %v", err)
	}
	if report.Summary.EmptyCount != 1 || report.Summary.MemberCount != 1 {
		t.Fatalf("ringkasan audit Postgres salah: %+v", report.Summary)
	}
	if report.MemberGroups[0].SuggestedHeir == nil || report.MemberGroups[0].SuggestedHeir.UserID != member.ID {
		t.Fatalf("suggested_heir Postgres tidak cocok: %+v", report.MemberGroups[0].SuggestedHeir)
	}

	// 3. Transfer -> Leave -> SoftDelete (7d) -> Locked -> Restore -> SoftDelete -> Purge on Postgres.
	grpFlow, err := gs.CreateGroup("PG Flow Group", "", "https://media.wuzzhub.id/pg-av.jpg", owner.ID, "pg_flow_grp", true, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup flow: %v", err)
	}
	trRes, err := gs.TransferGroupOwnership(ctx, grpFlow.ID, owner.ID, member.ID)
	if err != nil {
		t.Fatalf("TransferGroupOwnership(postgres): %v", err)
	}
	if trRes.NewCreatorID != member.ID || trRes.PreviousCreatorRole != "admin" {
		t.Fatalf("transfer Postgres salah: %+v", trRes)
	}
	if err := gs.RemoveGroupMember(grpFlow.ID, owner.ID, owner.ID); err != nil {
		t.Fatalf("mantan creator keluar di Postgres gagal: %v", err)
	}

	sdRes, err := gs.SoftDeleteGroup(ctx, grpFlow.ID, member.ID, "PG Flow Group", 7*24*time.Hour)
	if err != nil {
		t.Fatalf("SoftDeleteGroup(postgres): %v", err)
	}
	if sdRes.Status != "pending_deletion" || !us.IsConversationExpired(grpFlow.ID) {
		t.Fatalf("soft-delete Postgres tidak mengunci ruang: %+v", sdRes)
	}
	if err := gs.RestoreGroup(ctx, grpFlow.ID, member.ID); err != nil {
		t.Fatalf("RestoreGroup(postgres): %v", err)
	}
	if us.IsConversationExpired(grpFlow.ID) {
		t.Fatalf("setelah restore Postgres, ruang tidak boleh terkunci")
	}

	// Soft-delete ulang lalu purge pasca-7 hari.
	if _, err := gs.SoftDeleteGroup(ctx, grpFlow.ID, member.ID, "PG Flow Group", 7*24*time.Hour); err != nil {
		t.Fatalf("SoftDeleteGroup #2: %v", err)
	}
	dueIDs, err := gs.ListGroupsDueForPurge(ctx, time.Now().UTC().Add(8*24*time.Hour), 10)
	if err != nil || len(dueIDs) != 1 || dueIDs[0] != grpFlow.ID {
		t.Fatalf("ListGroupsDueForPurge(postgres): ids=%v err=%v", dueIDs, err)
	}
	purged, err := gs.PurgeDeletedGroup(ctx, grpFlow.ID, time.Now().UTC().Add(8*24*time.Hour))
	if err != nil || purged == nil || len(purged.MediaURLs) != 1 {
		t.Fatalf("PurgeDeletedGroup(postgres): res=%+v err=%v", purged, err)
	}
}

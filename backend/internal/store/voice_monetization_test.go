package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestVoiceMonetization_TicketAndExtendAtomic(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "voice_monetize")
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	stars := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), stars)

	now := time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC)
	stars.SetClock(func() time.Time { return now })
	vs.SetClock(func() time.Time { return now })

	creator, _ := us.Register("vm_creator", "Creator", "password123")
	hostAdmin, _ := us.Register("vm_admin", "Admin", "password123")
	member, _ := us.Register("vm_member", "Member", "password123")
	debtor, _ := us.Register("vm_debtor", "Debtor", "password123")

	grp, err := gs.CreateGroup("Grup Voice Berbayar", "", "", creator.ID, "", false, []string{hostAdmin.ID, member.ID, debtor.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Top up Star untuk member, hostAdmin, dan debtor
	for _, uid := range []string{member.ID, hostAdmin.ID, debtor.ID} {
		if _, err := stars.TestGrant(ctx, "default", "staf", uid, 100, "test", "grant_"+uid); err != nil {
			t.Fatalf("TestGrant %s: %v", uid, err)
		}
	}
	// Beri utang Star pada debtor
	if _, err := ms.DB().ExecContext(ctx, `
		INSERT INTO star_debts (tenant_id, user_id, amount, updated_at) VALUES ('default', $1, 5, $2)`,
		debtor.ID, now); err != nil {
		t.Fatalf("insert star_debt: %v", err)
	}

	room, err := vs.CreateRoom(ctx, store.VoiceRoom{
		ID:                  "vrm_paid_1",
		TenantID:            store.VoiceTenantDefault,
		GroupID:             grp.ID,
		CreatorID:           creator.ID,
		HostUserID:          hostAdmin.ID,
		Title:               "Podcast Eksklusif",
		Mode:                store.VoiceModePodcast,
		IsPaid:              true,
		TicketPriceStars:    25,
		PlanTier:            store.VoicePlanFree,
		BaseDurationMinutes: 30,
		MaxParticipants:     20,
		CurrentParticipants: 1,
		PeakParticipants:    1,
		LiveKitRoomName:     "voice_vrm_paid_1",
		StartedAt:           now,
		ScheduledEndAt:      now.Add(30 * time.Minute),
	}, 100)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	// Debtor harus ditolak membeli tiket
	if _, err := vs.PurchaseVoiceTicket(ctx, room.ID, debtor.ID, "idem_debtor_1"); err == nil {
		t.Fatalf("pengguna berutang Star harus ditolak membeli tiket")
	}

	// Member membeli tiket (idempoten)
	tk1, err := vs.PurchaseVoiceTicket(ctx, room.ID, member.ID, "idem_tk_1")
	if err != nil || tk1.PriceStars != 25 || tk1.Balance != 75 || tk1.AlreadyPaid {
		t.Fatalf("PurchaseVoiceTicket gagal: %+v err=%v", tk1, err)
	}
	tk2, err := vs.PurchaseVoiceTicket(ctx, room.ID, member.ID, "idem_tk_2")
	if err != nil || !tk2.AlreadyPaid || tk2.Balance != 75 {
		t.Fatalf("PurchaseVoiceTicket ulang tidak boleh memotong dua kali: %+v err=%v", tk2, err)
	}

	// Verifikasi creator_earnings dikreditkan ke creator.ID (bukan hostAdmin.ID)
	var earnCount int
	if err := ms.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM creator_earnings WHERE creator_id = $1 AND item_type = $2 AND item_id = $3`,
		creator.ID, store.StarItemVoiceTicket, room.ID).Scan(&earnCount); err != nil || earnCount != 1 {
		t.Fatalf("creator_earnings tiket harus 1 baris untuk creator, got %d err=%v", earnCount, err)
	}

	// Host memperpanjang durasi (+10 menit = 10 Star, hard cap 50 menit)
	ext1, err := vs.ExtendVoiceDuration(ctx, room.ID, hostAdmin.ID, "ext_k1", 10, 10, 50)
	if err != nil || ext1.ExtendedMinutes != 10 || ext1.Balance != 90 || ext1.AlreadyProcessed {
		t.Fatalf("ExtendVoiceDuration 1 gagal: %+v err=%v", ext1, err)
	}
	// Replay idempotency key yang sama tidak memotong ulang
	ext1Replay, err := vs.ExtendVoiceDuration(ctx, room.ID, hostAdmin.ID, "ext_k1", 10, 10, 50)
	if err != nil || !ext1Replay.AlreadyProcessed || ext1Replay.Balance != 90 {
		t.Fatalf("ExtendVoiceDuration replay gagal: %+v err=%v", ext1Replay, err)
	}
	// Extend kedua masih diizinkan (30 + 10 + 10 = 50 <= 50)
	if _, err := vs.ExtendVoiceDuration(ctx, room.ID, hostAdmin.ID, "ext_k2", 10, 10, 50); err != nil {
		t.Fatalf("ExtendVoiceDuration 2 gagal: %v", err)
	}
	// Extend ketiga melewati hard cap 50 menit harus ditolak
	if _, err := vs.ExtendVoiceDuration(ctx, room.ID, hostAdmin.ID, "ext_k3", 10, 10, 50); !errors.Is(err, store.ErrVoiceExtendCapReached) {
		t.Fatalf("ExtendVoiceDuration melewati hard cap harus ditolak ErrVoiceExtendCapReached, got %v", err)
	}

	// Pastikan 0 baris creator_earnings untuk voice_duration_extend (100% platform)
	var extEarnCount int
	if err := ms.DB().QueryRowContext(ctx, `
		SELECT COUNT(*) FROM creator_earnings WHERE item_type = $1 AND item_id = $2`,
		store.StarItemVoiceDurationExtend, room.ID).Scan(&extEarnCount); err != nil || extEarnCount != 0 {
		t.Fatalf("voice_duration_extend wajib 0 baris creator_earnings, got %d err=%v", extEarnCount, err)
	}
}

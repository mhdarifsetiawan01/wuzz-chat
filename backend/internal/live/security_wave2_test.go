package live_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestWave2_JoinLiveMutedStageGuestCannotPublish(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	env.enableLive(t)

	started, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.creatorID, Title: "Tes Mute Publish",
	})
	if err != nil {
		t.Fatalf("StartLive: %v", err)
	}
	liveID := started.Session.ID

	// Jadikan member sebagai tamu on_stage lalu mute oleh host.
	if _, err := env.ls.UpsertStageParticipant(ctx, liveID, env.memberID, store.LiveStageOnStage, true); err != nil {
		t.Fatalf("UpsertStageParticipant: %v", err)
	}

	joined, err := env.svc.JoinLive(ctx, liveID, env.memberID, "default")
	if err != nil {
		t.Fatalf("JoinLive: %v", err)
	}
	if joined.CanPublish {
		t.Fatalf("tamu on_stage yang di-mute host tidak boleh mendapat CanPublish=true")
	}

	// Unmute -> boleh publish kembali.
	if _, err := env.ls.UpsertStageParticipant(ctx, liveID, env.memberID, store.LiveStageOnStage, false); err != nil {
		t.Fatalf("UpsertStageParticipant unmute: %v", err)
	}
	joinedUnmuted, err := env.svc.JoinLive(ctx, liveID, env.memberID, "default")
	if err != nil {
		t.Fatalf("JoinLive unmuted: %v", err)
	}
	if !joinedUnmuted.CanPublish {
		t.Fatalf("tamu on_stage yang tidak di-mute harus mendapat CanPublish=true")
	}
}

func TestWave2_ManageStageAcceptRejectsKickedAndUnpaid(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	env.enableLive(t)

	// 1. Live berbayar: undang member tanpa tiket -> accept wajib ErrLiveTicketRequired.
	paid, err := env.ls.CreateSession(ctx, store.LiveSession{
		ID:                 "live_paid_stage",
		TenantID:           store.LiveTenantDefault,
		GroupID:            env.groupID,
		CreatorID:          env.creatorID,
		HostUserID:         env.creatorID,
		Title:              "Live Berbayar",
		Status:             store.LiveStatusLive,
		IsPaid:             true,
		TicketPriceStars:   25,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "mock",
		MediaRoomName:      "wuzz_live_paid_stage",
		StartedAt:          env.now,
	})
	if err != nil {
		t.Fatalf("CreateSession paid: %v", err)
	}
	if _, err := env.ls.UpsertStageParticipant(ctx, paid.ID, env.memberID, store.LiveStageInvited, false); err != nil {
		t.Fatalf("UpsertStageParticipant invited: %v", err)
	}
	if _, err := env.svc.ManageStage(ctx, paid.ID, env.memberID, env.memberID, "accept"); !errors.Is(err, store.ErrLiveTicketRequired) {
		t.Fatalf("accept tanpa tiket harus ErrLiveTicketRequired, got %v", err)
	}

	// 2. Member di-kick -> accept wajib ErrLiveBanned.
	if err := env.ls.SetSessionBan(ctx, paid.ID, env.memberID, store.LiveBanKick, env.creatorID); err != nil {
		t.Fatalf("SetSessionBan: %v", err)
	}
	if _, err := env.svc.ManageStage(ctx, paid.ID, env.memberID, env.memberID, "accept"); !errors.Is(err, store.ErrLiveBanned) {
		t.Fatalf("accept setelah di-kick harus ErrLiveBanned, got %v", err)
	}
}

func TestWave2_PauseLiveEnforcesPausedSlotQuota(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	cfg := env.enableLive(t)
	cfg.FreePausedSlotLimit = 1
	if _, err := env.ls.UpdateSettings(ctx, "admin_sys", cfg); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}

	// Buat grup kedua untuk creator yang sama agar bisa menjalankan 2 sesi terpisah.
	grp2, err := env.gs.CreateGroup("Grup Kedua", "", "", env.creatorID, "", false, []string{env.memberID})
	if err != nil {
		t.Fatalf("CreateGroup 2: %v", err)
	}

	// Sisipkan 1 sesi paused yang sudah memenuhi kuota FreePausedSlotLimit=1.
	if _, err := env.ls.CreateSession(ctx, store.LiveSession{
		ID:                 "live_paused_existing",
		TenantID:           store.LiveTenantDefault,
		GroupID:            grp2.ID,
		CreatorID:          env.creatorID,
		HostUserID:         env.creatorID,
		Title:              "Sesi Paused Lama",
		Status:             store.LiveStatusPaused,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "mock",
		MediaRoomName:      "wuzz_live_paused_existing",
		StartedAt:          env.now,
	}); err != nil {
		t.Fatalf("CreateSession paused: %v", err)
	}

	// Sesi live aktif dibuat langsung di store untuk menguji gerbang PauseLive.
	active, err := env.ls.CreateSession(ctx, store.LiveSession{
		ID:                 "live_active_quota",
		TenantID:           store.LiveTenantDefault,
		GroupID:            env.groupID,
		CreatorID:          env.creatorID,
		HostUserID:         env.creatorID,
		Title:              "Sesi Aktif",
		Status:             store.LiveStatusLive,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "mock",
		MediaRoomName:      "wuzz_live_active_quota",
		StartedAt:          env.now,
	})
	if err != nil {
		t.Fatalf("CreateSession active: %v", err)
	}

	if _, err := env.svc.PauseLive(ctx, active.ID, env.creatorID); !errors.Is(err, store.ErrLivePausedSlotLimit) {
		t.Fatalf("PauseLive melebihi kuota harus ErrLivePausedSlotLimit, got %v", err)
	}
}

func TestWave2_CanReceiveLiveEventsAccessMatrix(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	env.enableLive(t)

	// 1. Live berbayar.
	paid, err := env.ls.CreateSession(ctx, store.LiveSession{
		ID:                 "live_paid_events",
		TenantID:           store.LiveTenantDefault,
		GroupID:            env.groupID,
		CreatorID:          env.creatorID,
		HostUserID:         env.creatorID,
		Title:              "Event Filter Paid",
		Status:             store.LiveStatusLive,
		IsPaid:             true,
		TicketPriceStars:   20,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "mock",
		MediaRoomName:      "wuzz_live_paid_events",
		StartedAt:          env.now,
	})
	if err != nil {
		t.Fatalf("CreateSession paid: %v", err)
	}
	if !env.svc.CanReceiveLiveEvents(ctx, paid.ID, env.creatorID) {
		t.Fatalf("creator/host harus boleh menerima event live")
	}
	if env.svc.CanReceiveLiveEvents(ctx, paid.ID, env.memberID) {
		t.Fatalf("viewer tanpa tiket tidak boleh menerima event live berbayar")
	}
	if _, err := env.ms.DB().ExecContext(ctx,
		`INSERT INTO live_session_tickets (id, live_id, user_id, price_stars, star_ledger_id, created_at) VALUES ('tk_ev_1', ?, ?, 20, '', ?)`,
		paid.ID, env.memberID, env.now,
	); err != nil {
		t.Fatalf("insert ticket: %v", err)
	}
	if !env.svc.CanReceiveLiveEvents(ctx, paid.ID, env.memberID) {
		t.Fatalf("pemegang tiket harus boleh menerima event live berbayar")
	}
	if err := env.ls.SetSessionBan(ctx, paid.ID, env.memberID, store.LiveBanKick, env.creatorID); err != nil {
		t.Fatalf("SetSessionBan kick: %v", err)
	}
	if env.svc.CanReceiveLiveEvents(ctx, paid.ID, env.memberID) {
		t.Fatalf("viewer yang di-kick tidak boleh menerima event live meski bertiket")
	}

	// 2. Live gratis di grup kedua.
	grp2, err := env.gs.CreateGroup("Grup Gratis", "", "", env.creatorID, "", false, []string{env.memberID})
	if err != nil {
		t.Fatalf("CreateGroup free: %v", err)
	}
	free, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: grp2.ID, ActorID: env.creatorID, Title: "Event Filter Free",
	})
	if err != nil {
		t.Fatalf("StartLive free: %v", err)
	}
	if !env.svc.CanReceiveLiveEvents(ctx, free.Session.ID, env.memberID) {
		t.Fatalf("viewer pada live gratis harus boleh menerima event live")
	}
}

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestVoiceStore_SettingsValidationAndPersistence(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "voice_settings")
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), nil)

	cfg, err := vs.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if cfg.VoiceEnabled || cfg.PaidVoiceEnabled || cfg.VoiceExtendEnabled || cfg.VoiceExtendAllowParticipants {
		t.Fatalf("sakelar Voice harus fail-closed (false) secara bawaan: %+v", cfg)
	}
	if cfg.FreeBaseDurationMinutes != 60 || cfg.ProBaseDurationMinutes != 1440 || cfg.FreeMeetingMaxParticipants != 8 || cfg.ProPodcastMaxParticipants != 50 || cfg.MaxTotalDurationMinutes != 1440 {
		t.Fatalf("nilai bawaan V2 tidak sesuai: %+v", cfg)
	}

	next := cfg
	next.VoiceEnabled = true
	next.PaidVoiceEnabled = true
	next.FreeBaseDurationMinutes = 45
	next.ProBaseDurationMinutes = 90
	if err := vs.UpdateSettings(ctx, next); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	reloaded, err := vs.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings reload: %v", err)
	}
	if !reloaded.VoiceEnabled || !reloaded.PaidVoiceEnabled || reloaded.FreeBaseDurationMinutes != 45 || reloaded.ProBaseDurationMinutes != 90 {
		t.Fatalf("reloaded settings tidak persisten: %+v", reloaded)
	}

	bad := reloaded
	bad.FreeBaseDurationMinutes = 2
	if err := vs.UpdateSettings(ctx, bad); !errors.Is(err, store.ErrVoiceSettingsInvalid) {
		t.Fatalf("harus menolak durasi < 5 mnt, got %v", err)
	}
}

func TestVoiceStore_RoomLifecycleConflictAndModeration(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "voice_lifecycle")
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), nil)

	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	vs.SetClock(func() time.Time { return now })

	u1, _ := us.Register("v_host", "Host", "password123")
	u2, _ := us.Register("v_member", "Member", "password123")
	grp, err := gs.CreateGroup("Grup Voice Test", "", "", u1.ID, "", false, []string{u2.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	// Buat room pertama
	r1, err := vs.CreateRoom(ctx, store.VoiceRoom{
		ID:                  "vrm_1",
		TenantID:            store.VoiceTenantDefault,
		GroupID:             grp.ID,
		CreatorID:           u1.ID,
		HostUserID:          u1.ID,
		Title:               "Diskusi Mingguan",
		Mode:                store.VoiceModeMeeting,
		PlanTier:            store.VoicePlanFree,
		BaseDurationMinutes: 30,
		MaxParticipants:     20,
		CurrentParticipants: 1,
		PeakParticipants:    1,
		LiveKitRoomName:     "voice_vrm_1",
		StartedAt:           now,
		ScheduledEndAt:      now.Add(30 * time.Minute),
	}, 100)
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	// Single active room per group
	_, err = vs.CreateRoom(ctx, store.VoiceRoom{
		ID: "vrm_2", GroupID: grp.ID, CreatorID: u1.ID, HostUserID: u1.ID, Title: "Duplikat",
		Mode: store.VoiceModeMeeting, LiveKitRoomName: "voice_vrm_2", StartedAt: now, ScheduledEndAt: now.Add(30 * time.Minute),
	}, 100)
	if !errors.Is(err, store.ErrVoiceGroupBusy) {
		t.Fatalf("harus menolak voice room kedua di grup yang sama, got %v", err)
	}

	// Tambah peserta & raise hand
	if err := vs.UpsertParticipant(ctx, store.VoiceParticipant{
		RoomID: r1.ID, UserID: u2.ID, Role: store.VoiceRoleListener, CanSpeak: false, IsConnected: true,
	}); err != nil {
		t.Fatalf("UpsertParticipant: %v", err)
	}
	if err := vs.SetHandRaised(ctx, r1.ID, u2.ID, true); err != nil {
		t.Fatalf("SetHandRaised: %v", err)
	}
	if err := vs.SetParticipantSpeak(ctx, r1.ID, u2.ID, store.VoiceRoleSpeaker, true, false); err != nil {
		t.Fatalf("SetParticipantSpeak: %v", err)
	}
	parts, err := vs.ListParticipants(ctx, r1.ID)
	if err != nil || len(parts) != 2 {
		t.Fatalf("ListParticipants expected 2, got %d err=%v", len(parts), err)
	}

	// Ownership guard: hapus grup harus ditolak selama voice room aktif
	if _, err := gs.SoftDeleteGroup(ctx, grp.ID, u1.ID, grp.Title, 7*24*time.Hour); err == nil {
		t.Fatalf("SoftDeleteGroup harus ditolak saat voice room masih aktif")
	}

	// Akhiri room & cek konflik live_sessions
	if _, err := vs.EndRoom(ctx, r1.ID, store.VoiceEndHost); err != nil {
		t.Fatalf("EndRoom: %v", err)
	}

	// Buat live_session aktif dan pastikan CreateRoom ditolak ErrVoiceLiveConflict
	if _, err := ls.CreateSession(ctx, store.LiveSession{
		ID: "live_conflict_1", TenantID: store.LiveTenantDefault, GroupID: grp.ID,
		CreatorID: u1.ID, HostUserID: u1.ID, Title: "Live Video", Status: store.LiveStatusLive,
		MaxDurationSeconds: 1800, MaxViewers: 20, MaxStageGuests: 3, MediaProvider: "mock", MediaRoomName: "live_conflict_1",
		StartedAt: now,
	}); err != nil {
		t.Fatalf("CreateSession live: %v", err)
	}
	_, err = vs.CreateRoom(ctx, store.VoiceRoom{
		ID: "vrm_3", GroupID: grp.ID, CreatorID: u1.ID, HostUserID: u1.ID, Title: "Konflik Live",
		Mode: store.VoiceModeMeeting, LiveKitRoomName: "voice_vrm_3", StartedAt: now, ScheduledEndAt: now.Add(30 * time.Minute),
	}, 100)
	if !errors.Is(err, store.ErrVoiceLiveConflict) {
		t.Fatalf("harus menolak voice room saat live video aktif, got %v", err)
	}

	// Selesaikan Live Video, lalu mulai Voice Room -> LiveStore.CreateSession harus menolak ErrLiveGroupBusy (2-way mutual exclusion)
	if _, err := ls.EndSession(ctx, "live_conflict_1", store.LiveEndHost, now); err != nil {
		t.Fatalf("EndSession: %v", err)
	}
	if _, err := vs.CreateRoom(ctx, store.VoiceRoom{
		ID: "vrm_4", GroupID: grp.ID, CreatorID: u1.ID, HostUserID: u1.ID, Title: "Voice Aktif",
		Mode: store.VoiceModeMeeting, LiveKitRoomName: "voice_vrm_4", StartedAt: now, ScheduledEndAt: now.Add(30 * time.Minute),
	}, 100); err != nil {
		t.Fatalf("CreateRoom vrm_4: %v", err)
	}
	if _, err := ls.CreateSession(ctx, store.LiveSession{
		ID: "live_conflict_2", TenantID: store.LiveTenantDefault, GroupID: grp.ID,
		CreatorID: u1.ID, HostUserID: u1.ID, Title: "Konflik Voice", Status: store.LiveStatusLive,
		MaxDurationSeconds: 1800, MaxViewers: 20, MaxStageGuests: 3, MediaProvider: "mock", MediaRoomName: "live_conflict_2",
		StartedAt: now,
	}); !errors.Is(err, store.ErrLiveGroupBusy) {
		t.Fatalf("LiveStore.CreateSession harus menolak saat Voice Room aktif (ErrLiveGroupBusy), got %v", err)
	}
}

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestLiveStore_DefaultSettingsUpdateAndValidation(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "live_settings")
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())

	cfg, err := ls.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if cfg.LiveEnabled || cfg.PaidLiveEnabled || cfg.LiveGiftsEnabled || cfg.PausedSlotPurchaseEnabled {
		t.Fatalf("sakelar Live harus fail-closed (false) secara bawaan: %+v", cfg)
	}
	if !cfg.StageGuestEnabled {
		t.Fatalf("StageGuestEnabled harus default true")
	}
	if cfg.MaxDurationMinutes != 30 || cfg.MaxViewersPerLive != 20 || cfg.MaxVideoResolution != "480p" || cfg.MaxStageGuests != 3 || cfg.FreePausedSlotLimit != 3 {
		t.Fatalf("nilai batas bawaan V1 tidak sesuai spesifikasi: %+v", cfg)
	}

	// Update dinamis berhasil
	next := cfg
	next.LiveEnabled = true
	next.MaxDurationMinutes = 60
	next.MaxViewersPerLive = 50
	next.MaxVideoResolution = "720p"
	next.MaxVideoBitrateKbps = 1500
	next.MaxStageGuests = 4
	next.FreePausedSlotLimit = 5
	next.ExtraConfig = map[string]any{"beta_note": "v1"}

	saved, err := ls.UpdateSettings(ctx, "admin_1", next)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if !saved.LiveEnabled || saved.MaxDurationMinutes != 60 || saved.MaxViewersPerLive != 50 || saved.MaxVideoResolution != "720p" || saved.MaxStageGuests != 4 || saved.FreePausedSlotLimit != 5 {
		t.Fatalf("saved settings tidak sesuai: %+v", saved)
	}

	reloaded, err := ls.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings reload: %v", err)
	}
	if !reloaded.LiveEnabled || reloaded.MaxDurationMinutes != 60 || reloaded.ExtraConfig["beta_note"] != "v1" {
		t.Fatalf("reloaded settings tidak persisten: %+v", reloaded)
	}

	// Validasi batas tidak valid harus ditolak
	bad := reloaded
	bad.MaxDurationMinutes = 0
	if _, err := ls.UpdateSettings(ctx, "admin_1", bad); !errors.Is(err, store.ErrLiveSettingsInvalid) {
		t.Fatalf("durasi 0 harus ditolak ErrLiveSettingsInvalid, got: %v", err)
	}

	badRes := reloaded
	badRes.MaxVideoResolution = "8k"
	if _, err := ls.UpdateSettings(ctx, "admin_1", badRes); !errors.Is(err, store.ErrLiveSettingsInvalid) {
		t.Fatalf("resolusi tak dikenal harus ditolak, got: %v", err)
	}

	badPrice := reloaded
	badPrice.NonKYCTicketPriceMax = badPrice.TicketPriceMax + 1
	if _, err := ls.UpdateSettings(ctx, "admin_1", badPrice); !errors.Is(err, store.ErrLiveSettingsInvalid) {
		t.Fatalf("non_kyc_ticket_price_max > ticket_price_max harus ditolak, got: %v", err)
	}
}

func TestLiveStore_DefaultGiftsSeededOnceAndUpsert(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "live_gifts")
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())

	gifts, err := ls.ListGifts(ctx, true)
	if err != nil {
		t.Fatalf("ListGifts: %v", err)
	}
	if len(gifts) != 7 {
		t.Fatalf("harus ada 7 gift bawaan, got %d", len(gifts))
	}
	if gifts[0].Code != "fire" || gifts[0].PriceStars != 1 || gifts[6].Code != "meteor" || gifts[6].PriceStars != 500 {
		t.Fatalf("urutan/harga gift bawaan tidak sesuai: first=%+v last=%+v", gifts[0], gifts[6])
	}

	// Tambah gift musiman dinamis
	ramadan, err := ls.UpsertGift(ctx, store.LiveGift{
		Code:          "ketupat",
		Name:          "Ketupat Spesial",
		IconKey:       "ketupat",
		AnimationTier: store.LiveGiftTierBanner,
		PriceStars:    15,
		SortOrder:     25,
		IsActive:      true,
		RulesJSON:     `{"seasonal":"ramadan","combo_window_sec":5}`,
	})
	if err != nil {
		t.Fatalf("UpsertGift baru: %v", err)
	}
	if ramadan.ID == "" || ramadan.Code != "ketupat" {
		t.Fatalf("gift baru tidak valid: %+v", ramadan)
	}

	// Soft-disable gift & cek filter activeOnly
	ramadan.IsActive = false
	if _, err := ls.UpsertGift(ctx, *ramadan); err != nil {
		t.Fatalf("disable gift: %v", err)
	}
	activeOnly, err := ls.ListGifts(ctx, true)
	if err != nil {
		t.Fatalf("ListGifts activeOnly: %v", err)
	}
	if len(activeOnly) != 7 {
		t.Fatalf("gift nonaktif tidak boleh muncul di activeOnly, got %d", len(activeOnly))
	}
	allGifts, err := ls.ListGifts(ctx, false)
	if err != nil {
		t.Fatalf("ListGifts all: %v", err)
	}
	if len(allGifts) != 8 {
		t.Fatalf("semua gift harus 8, got %d", len(allGifts))
	}
}

func TestLiveStore_SessionLifecyclePauseResumeEndAndSlots(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "live_lifecycle")
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())

	t0 := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	sess, err := ls.CreateSession(ctx, store.LiveSession{
		GroupID:            "grp_test_1",
		CreatorID:          "usr_creator",
		HostUserID:         "usr_admin",
		Title:              "Ngobrol Produk V1",
		IsPaid:             true,
		TicketPriceStars:   25,
		MaxStageGuests:     3,
		MaxDurationSeconds: 1800,
		MaxViewers:         20,
		MediaProvider:      "livekit",
		MediaRoomName:      "wuzz_live_1",
		StartedAt:          t0,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess.Status != store.LiveStatusLive || sess.EndedAt != nil {
		t.Fatalf("sesi baru harus berstatus live dengan ended_at=nil: %+v", sess)
	}

	// Pause setelah 5 menit aktif -> active_duration_seconds = 300, ended_at tetap nil
	tPause := t0.Add(5 * time.Minute)
	paused, err := ls.PauseSession(ctx, sess.ID, tPause)
	if err != nil {
		t.Fatalf("PauseSession: %v", err)
	}
	if paused.Status != store.LiveStatusPaused || paused.EndedAt != nil || paused.ActiveDurationSeconds != 300 {
		t.Fatalf("hasil pause tidak sesuai: %+v", paused)
	}

	pausedCount, err := ls.CountPausedByCreator(ctx, "usr_creator")
	if err != nil || pausedCount != 1 {
		t.Fatalf("paused count harus 1, got %d err=%v", pausedCount, err)
	}

	// Resume 2 jam kemudian -> status kembali live, active_duration tetap 300 (waktu pause tidak dihitung!)
	tResume := tPause.Add(2 * time.Hour)
	resumed, err := ls.ResumeSession(ctx, sess.ID, tResume)
	if err != nil {
		t.Fatalf("ResumeSession: %v", err)
	}
	if resumed.Status != store.LiveStatusLive || resumed.ActiveDurationSeconds != 300 || resumed.EndedAt != nil {
		t.Fatalf("hasil resume tidak sesuai: %+v", resumed)
	}

	// End 10 menit setelah resume -> total active_duration_seconds = 900, ended_at terisi
	tEnd := tResume.Add(10 * time.Minute)
	ended, err := ls.EndSession(ctx, sess.ID, store.LiveEndHost, tEnd)
	if err != nil {
		t.Fatalf("EndSession: %v", err)
	}
	if ended.Status != store.LiveStatusEnded || ended.EndedAt == nil || ended.ActiveDurationSeconds != 900 || ended.EndReason != store.LiveEndHost {
		t.Fatalf("hasil end tidak sesuai: %+v", ended)
	}

	// Resume sesi yang sudah ended wajib gagal
	if _, err := ls.ResumeSession(ctx, sess.ID, tEnd.Add(time.Minute)); !errors.Is(err, store.ErrLiveAlreadyEnded) {
		t.Fatalf("resume sesi ended harus ErrLiveAlreadyEnded, got: %v", err)
	}
}

func TestGroupPermissions_StartLiveDefaultAndOverride(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "gperm_live")

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	creator, err := us.Register("live_c", "Creator", "password123")
	if err != nil {
		t.Fatalf("register creator: %v", err)
	}
	admin, err := us.Register("live_a", "Admin", "password123")
	if err != nil {
		t.Fatalf("register admin: %v", err)
	}
	grp, err := gs.CreateGroup("Grup Live", "", "", creator.ID, "", false, []string{admin.ID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := gs.UpdateMemberRole(grp.ID, creator.ID, admin.ID, "admin"); err != nil {
		t.Fatalf("promote admin: %v", err)
	}

	// Creator selalu punya StartLive=true; Admin default StartLive=false
	_, cPerms, err := ps.EffectiveAdminPermissions(ctx, grp.ID, creator.ID)
	if err != nil || !cPerms.StartLive {
		t.Fatalf("creator harus selalu punya StartLive=true, got %+v err=%v", cPerms, err)
	}
	_, aPerms, err := ps.EffectiveAdminPermissions(ctx, grp.ID, admin.ID)
	if err != nil || aPerms.StartLive {
		t.Fatalf("admin default harus StartLive=false, got %+v err=%v", aPerms, err)
	}

	// Creator memberi izin StartLive ke admin tertentu via override
	allow := store.DefaultAdminPermissions()
	allow.StartLive = true
	if err := ps.SetAdminOverride(ctx, grp.ID, creator.ID, admin.ID, &allow); err != nil {
		t.Fatalf("SetAdminOverride: %v", err)
	}
	_, aPermsAfter, err := ps.EffectiveAdminPermissions(ctx, grp.ID, admin.ID)
	if err != nil || !aPermsAfter.StartLive {
		t.Fatalf("admin override harus punya StartLive=true, got %+v err=%v", aPermsAfter, err)
	}
}

func TestLiveStore_GiftAssetURLSecurityAndSettingsCacheInvalidation(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "live_sec_cache")
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())

	// 1. Tolak asset_url non-HTTPS (anti javascript: / http://)
	for _, badURL := range []string{"javascript:alert(1)", "http://insecure.example/a.png", "data:image/svg+xml,boom"} {
		_, err := ls.UpsertGift(ctx, store.LiveGift{
			Code:          "bad_gift",
			Name:          "Bad",
			IconKey:       "star",
			AssetURL:      badURL,
			AnimationTier: store.LiveGiftTierMini,
			PriceStars:    5,
			IsActive:      true,
		})
		if err == nil {
			t.Fatalf("UpsertGift harus menolak asset_url %q", badURL)
		}
	}

	// Terima asset_url HTTPS valid
	savedGift, err := ls.UpsertGift(ctx, store.LiveGift{
		Code:          "good_gift",
		Name:          "Good",
		IconKey:       "star",
		AssetURL:      "https://media.wuzzhub.id/gifts/good.png",
		AnimationTier: store.LiveGiftTierMini,
		PriceStars:    5,
		IsActive:      true,
	})
	if err != nil || savedGift.AssetURL != "https://media.wuzzhub.id/gifts/good.png" {
		t.Fatalf("UpsertGift HTTPS gagal: %+v err=%v", savedGift, err)
	}

	// 2. Cache GetSettings langsung ter-invalidasi saat UpdateSettings dipanggil
	initial, err := ls.GetSettings(ctx)
	if err != nil || initial.LiveEnabled {
		t.Fatalf("bawaan harus live_enabled=false, got %+v err=%v", initial, err)
	}
	next := initial
	next.LiveEnabled = true
	next.MaxViewersPerLive = 35
	if _, err := ls.UpdateSettings(ctx, "admin_1", next); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	after, err := ls.GetSettings(ctx)
	if err != nil || !after.LiveEnabled || after.MaxViewersPerLive != 35 {
		t.Fatalf("GetSettings harus langsung mencerminkan UpdateSettings tanpa stale cache: %+v err=%v", after, err)
	}
}

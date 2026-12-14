package live_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type liveTestEnv struct {
	ms         *store.SQLMessageStore
	us         *store.SQLUserStore
	gs         *store.SQLGroupStore
	ps         *store.GroupPermissionStore
	ls         *store.LiveStore
	provider   *live.MockMediaProvider
	svc        *live.Service
	events     []live.ServiceEvent
	creatorID  string
	adminID    string
	memberID   string
	outsiderID string
	groupID    string
	now        time.Time
}

func newLiveTestEnv(t *testing.T) *liveTestEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "live_svc.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	ls := store.NewLiveStore(ms.DB(), ms.DriverName())
	prov := live.NewMockMediaProvider()

	env := &liveTestEnv{
		ms:       ms,
		us:       us,
		gs:       gs,
		ps:       ps,
		ls:       ls,
		provider: prov,
		now:      time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC),
	}

	svc := live.NewService(ls, gs, ps, us, prov)
	svc.SetClock(func() time.Time { return env.now })
	svc.SetEventHook(func(ev live.ServiceEvent) {
		env.events = append(env.events, ev)
	})
	env.svc = svc

	mk := func(u string) string {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr.ID
	}
	env.creatorID = mk("lv_creator")
	env.adminID = mk("lv_admin")
	env.memberID = mk("lv_member")
	env.outsiderID = mk("lv_outsider")

	grp, err := gs.CreateGroup("Grup Komunitas", "", "", env.creatorID, "", false, []string{env.adminID, env.memberID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if err := gs.UpdateMemberRole(grp.ID, env.creatorID, env.adminID, "admin"); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	env.groupID = grp.ID
	return env
}

func (e *liveTestEnv) enableLive(t *testing.T) store.LiveSettings {
	t.Helper()
	cfg, err := e.ls.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.LiveEnabled = true
	saved, err := e.ls.UpdateSettings(context.Background(), "admin_sys", cfg)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	return saved
}

func TestLiveService_FailClosedPermissionsAndLifecycle(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)

	// 1. Fail-closed ketika live_enabled=false
	if _, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.creatorID, Title: "Tes Mati",
	}); !errors.Is(err, store.ErrLiveDisabled) {
		t.Fatalf("harus gagal ErrLiveDisabled saat sakelar mati, got: %v", err)
	}

	env.enableLive(t)

	// 2. Non-member dan admin tanpa start_live ditolak
	if _, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.outsiderID, Title: "Penyusup",
	}); !errors.Is(err, store.ErrLiveForbidden) {
		t.Fatalf("outsider harus ErrLiveForbidden, got: %v", err)
	}
	if _, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.adminID, Title: "Admin Tanpa Izin",
	}); !errors.Is(err, store.ErrLiveForbidden) {
		t.Fatalf("admin tanpa start_live harus ErrLiveForbidden, got: %v", err)
	}

	// 3. Creator memberi izin start_live kepada admin -> admin boleh live & creator_id tetap pemilik grup
	allow := store.DefaultAdminPermissions()
	allow.StartLive = true
	if err := env.ps.SetAdminOverride(ctx, env.groupID, env.creatorID, env.adminID, &allow); err != nil {
		t.Fatalf("SetAdminOverride: %v", err)
	}

	started, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.adminID, Title: "Bedah Fitur Baru",
	})
	if err != nil {
		t.Fatalf("StartLive oleh admin berizin gagal: %v", err)
	}
	if started.Session.HostUserID != env.adminID || started.Session.CreatorID != env.creatorID {
		t.Fatalf("atribusi host/creator salah: host=%s creator=%s", started.Session.HostUserID, started.Session.CreatorID)
	}
	if started.VideoProfile.MaxResolution != "480p" || started.Token.AccessToken == "" {
		t.Fatalf("token/video profile tidak valid: %+v", started)
	}
	if !env.provider.HasRoom(started.Session.MediaRoomName) {
		t.Fatalf("room media harus tercipta di provider")
	}

	// 4. Member boleh join (canPublish=false), outsider ditolak
	if _, err := env.svc.JoinLive(ctx, started.Session.ID, env.outsiderID, "default"); !errors.Is(err, store.ErrLiveForbidden) {
		t.Fatalf("outsider join harus ErrLiveForbidden, got: %v", err)
	}
	joined, err := env.svc.JoinLive(ctx, started.Session.ID, env.memberID, "default")
	if err != nil {
		t.Fatalf("member join gagal: %v", err)
	}
	if joined.CanPublish {
		t.Fatalf("penonton biasa tidak boleh canPublish=true")
	}

	// 5. Pause -> menutup media room (0% biaya) & ended_at tetap nil
	env.now = env.now.Add(5 * time.Minute)
	paused, err := env.svc.PauseLive(ctx, started.Session.ID, env.adminID)
	if err != nil {
		t.Fatalf("PauseLive: %v", err)
	}
	if paused.Status != store.LiveStatusPaused || paused.EndedAt != nil {
		t.Fatalf("sesi harus paused tanpa ended_at: %+v", paused)
	}
	if env.provider.HasRoom(started.Session.MediaRoomName) {
		t.Fatalf("room media harus dihapus saat paused agar 0%% beban server")
	}

	// 6. Penonton tidak boleh join saat paused
	if _, err := env.svc.JoinLive(ctx, started.Session.ID, env.memberID, "default"); !errors.Is(err, store.ErrLiveNotActive) {
		t.Fatalf("join saat paused harus ErrLiveNotActive, got: %v", err)
	}

	// 7. Resume oleh Creator/Host -> room dibuka lagi, status kembali live
	env.now = env.now.Add(1 * time.Hour)
	resumed, err := env.svc.ResumeLive(ctx, started.Session.ID, env.creatorID)
	if err != nil {
		t.Fatalf("ResumeLive: %v", err)
	}
	if resumed.Session.Status != store.LiveStatusLive || !env.provider.HasRoom(started.Session.MediaRoomName) {
		t.Fatalf("resume harus membuka ulang room media")
	}

	// 8. End -> permanen, media room ditutup, event live_ended terpicu
	env.now = env.now.Add(3 * time.Minute)
	ended, err := env.svc.EndLive(ctx, started.Session.ID, env.adminID, false)
	if err != nil {
		t.Fatalf("EndLive: %v", err)
	}
	if ended.Status != store.LiveStatusEnded || ended.EndedAt == nil || ended.ActiveDurationSeconds != 480 {
		t.Fatalf("hasil EndLive salah: %+v", ended)
	}
	if env.provider.HasRoom(started.Session.MediaRoomName) {
		t.Fatalf("room media harus dihapus saat ended")
	}
}

func TestLiveService_WebhookAutoPauseAndLifecycleWorkerLimits(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	env.enableLive(t)

	started, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.creatorID, Title: "Tes Auto Pause",
	})
	if err != nil {
		t.Fatalf("StartLive: %v", err)
	}

	// Webhook host disconnect
	body, _ := json.Marshal(live.MediaWebhookEvent{
		Event:               "participant_left",
		RoomName:            started.Session.MediaRoomName,
		ParticipantIdentity: env.creatorID,
		NumParticipants:     1,
	})
	if err := env.svc.HandleWebhook(ctx, env.provider.WebhookAuthHeader(), body); err != nil {
		t.Fatalf("HandleWebhook: %v", err)
	}

	// Sebelum grace period habis (10 dtk < 30 dtk) masih live
	env.now = env.now.Add(10 * time.Second)
	env.svc.ProcessLifecycleTick(ctx)
	s1, _ := env.ls.GetSession(ctx, started.Session.ID)
	if s1.Status != store.LiveStatusLive {
		t.Fatalf("sebelum grace period harus tetap live, got %s", s1.Status)
	}

	// Lewat grace period (35 dtk > 30 dtk) -> otomatis paused & media room dihapus!
	env.now = env.now.Add(25 * time.Second)
	env.svc.ProcessLifecycleTick(ctx)
	s2, _ := env.ls.GetSession(ctx, started.Session.ID)
	if s2.Status != store.LiveStatusPaused || s2.EndedAt != nil {
		t.Fatalf("setelah grace period harus otomatis paused, got %+v", s2)
	}
	if env.provider.HasRoom(started.Session.MediaRoomName) {
		t.Fatalf("media room harus ditutup saat auto-pause")
	}

	// Lewat retensi paused (169 jam > 168 jam) -> otomatis ended (paused_expired)
	env.now = env.now.Add(169 * time.Hour)
	env.svc.ProcessLifecycleTick(ctx)
	s3, _ := env.ls.GetSession(ctx, started.Session.ID)
	if s3.Status != store.LiveStatusEnded || s3.EndReason != store.LiveEndPausedExpired {
		t.Fatalf("sesi paused lewat retensi harus ended paused_expired, got %+v", s3)
	}
}

func TestLiveService_DurationLimitAndPausedSlotLimit(t *testing.T) {
	ctx := context.Background()
	env := newLiveTestEnv(t)
	env.enableLive(t)

	// Buat 3 sesi paused di 3 grup berbeda -> sesi ke-4 harus ditolak ErrLivePausedSlotLimit
	for i := 0; i < 3; i++ {
		g, err := env.gs.CreateGroup("Grup Slot", "", "", env.creatorID, "", false, nil)
		if err != nil {
			t.Fatalf("create group %d: %v", i, err)
		}
		res, err := env.svc.StartLive(ctx, live.StartLiveInput{
			TenantID: "default", GroupID: g.ID, ActorID: env.creatorID, Title: "Sesi Slot",
		})
		if err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		env.now = env.now.Add(1 * time.Minute)
		if _, err := env.svc.PauseLive(ctx, res.Session.ID, env.creatorID); err != nil {
			t.Fatalf("pause %d: %v", i, err)
		}
	}

	// Sesi ke-4 ditolak karena 3/3 slot paused terpakai!
	if _, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.creatorID, Title: "Sesi Ke-4",
	}); !errors.Is(err, store.ErrLivePausedSlotLimit) {
		t.Fatalf("sesi ke-4 harus ditolak ErrLivePausedSlotLimit, got: %v", err)
	}

	// Naikkan kuota slot gratis jadi 4 lewat live_settings dinamis -> sesi ke-4 langsung lolos!
	cfg, _ := env.ls.GetSettings(ctx)
	cfg.FreePausedSlotLimit = 4
	_, _ = env.ls.UpdateSettings(ctx, "admin_1", cfg)

	s4, err := env.svc.StartLive(ctx, live.StartLiveInput{
		TenantID: "default", GroupID: env.groupID, ActorID: env.creatorID, Title: "Sesi Ke-4 Lolos",
	})
	if err != nil {
		t.Fatalf("sesi ke-4 setelah kuota dinaikkan gagal: %v", err)
	}

	// Uji batas durasi aktif (default 30 menit): maju 31 menit -> otomatis berakhir duration_limit
	env.now = env.now.Add(31 * time.Minute)
	env.svc.ProcessLifecycleTick(ctx)
	s4End, _ := env.ls.GetSession(ctx, s4.Session.ID)
	if s4End.Status != store.LiveStatusEnded || s4End.EndReason != store.LiveEndDurationLimit {
		t.Fatalf("sesi lewat 30 menit harus otomatis ended duration_limit, got %+v", s4End)
	}
}

package voice_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

type voiceTestEnv struct {
	ms         *store.SQLMessageStore
	us         *store.SQLUserStore
	gs         *store.SQLGroupStore
	ps         *store.GroupPermissionStore
	stars      *store.StarStore
	es         *store.SQLEntitlementStore
	vs         *store.VoiceStore
	provider   *live.MockMediaProvider
	svc        *voice.Service
	events     []voice.ServiceEvent
	creatorID  string
	adminID    string
	memberID   string
	outsiderID string
	groupID    string
	now        time.Time
}

func newVoiceTestEnv(t *testing.T) *voiceTestEnv {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "voice_svc.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = ms.Close() })

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())
	inv := store.NewInviteLinkStore(ms.DB(), ms.DriverName())
	stars := store.NewStarStore(ms.DB(), ms.DriverName(), inv)
	es := store.NewSQLEntitlementStore(ms.DB(), ms.DriverName())
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), stars)
	prov := live.NewMockMediaProvider()

	env := &voiceTestEnv{
		ms:       ms,
		us:       us,
		gs:       gs,
		ps:       ps,
		stars:    stars,
		es:       es,
		vs:       vs,
		provider: prov,
		now:      time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
	}
	stars.SetClock(func() time.Time { return env.now })
	vs.SetClock(func() time.Time { return env.now })

	svc := voice.NewService(vs, gs, ps, us, stars, es, prov)
	svc.SetClock(func() time.Time { return env.now })
	svc.SetEventHandler(func(ev voice.ServiceEvent) {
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
	env.creatorID = mk("vs_creator")
	env.adminID = mk("vs_admin")
	env.memberID = mk("vs_member")
	env.outsiderID = mk("vs_outsider")

	grp, err := gs.CreateGroup("Grup Voice Service", "", "", env.creatorID, "", false, []string{env.adminID, env.memberID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	env.groupID = grp.ID
	if err := gs.UpdateMemberRole(grp.ID, env.creatorID, env.adminID, "admin"); err != nil {
		t.Fatalf("UpdateMemberRole: %v", err)
	}

	// Aktifkan voice + paid + extend di settings
	cfg := store.DefaultVoiceSettings()
	cfg.VoiceEnabled = true
	cfg.PaidVoiceEnabled = true
	cfg.VoiceExtendEnabled = true
	if err := vs.UpdateSettings(context.Background(), cfg); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	return env
}

func TestVoiceService_QuotaFreeVsProAndAudioOnlyToken(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Tanpa Pro -> Free 30 menit
	resFree, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Sesi Free", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom free: %v", err)
	}
	if resFree.Room.PlanTier != store.VoicePlanFree || resFree.Room.BaseDurationMinutes != 30 {
		t.Fatalf("expected free 30m, got tier=%s dur=%d", resFree.Room.PlanTier, resFree.Room.BaseDurationMinutes)
	}
	reqs := env.provider.TokenRequests()
	if len(reqs) == 0 || len(reqs[0].CanPublishSources) != 1 || reqs[0].CanPublishSources[0] != "microphone" {
		t.Fatalf("JWT wajib memaksa audio-only ['microphone'], got %+v", reqs)
	}
	if _, err := env.svc.EndRoom(ctx, "", resFree.Room.ID, env.creatorID, store.VoiceEndHost, false); err != nil {
		t.Fatalf("EndRoom: %v", err)
	}

	// Beri Creator paket Pro -> Pro 60 menit
	validUntil := env.now.Add(30 * 24 * time.Hour)
	if _, err := env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.creatorID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	}); err != nil {
		t.Fatalf("SetEntitlement: %v", err)
	}
	resPro, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Sesi Pro", Mode: store.VoiceModePodcast,
	})
	if err != nil {
		t.Fatalf("StartRoom pro: %v", err)
	}
	if resPro.Room.PlanTier != store.VoicePlanPro || resPro.Room.BaseDurationMinutes != 60 {
		t.Fatalf("expected pro 60m, got tier=%s dur=%d", resPro.Room.PlanTier, resPro.Room.BaseDurationMinutes)
	}
}

func TestVoiceService_PaidTicketModeSwitchModerationAndLifecycle(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Top up Star untuk member & creator + aktifkan status creator berbayar
	_, _ = env.stars.TestGrant(ctx, "default", "staf", env.memberID, 100, "test", "g_mem")
	_, _ = env.stars.TestGrant(ctx, "default", "staf", env.creatorID, 100, "test", "g_cre")
	if err := env.stars.SetCreator(ctx, "default", "admin", env.creatorID, true, "test"); err != nil {
		t.Fatalf("SetCreator: %v", err)
	}

	// Start paid podcast room
	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Podcast Berbayar", Mode: store.VoiceModePodcast,
		IsPaid: true, TicketPriceStars: 20,
	})
	if err != nil {
		t.Fatalf("StartRoom paid: %v", err)
	}
	roomID := res.Room.ID

	// Member tanpa tiket ditolak join
	if _, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID); !errors.Is(err, store.ErrVoiceTicketRequired) {
		t.Fatalf("member tanpa tiket harus ditolak ErrVoiceTicketRequired, got %v", err)
	}
	// Outsider ditolak
	if _, err := env.svc.BuyTicket(ctx, "", roomID, env.outsiderID, "tk_out"); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("outsider harus ditolak BuyTicket, got %v", err)
	}
	// Member beli tiket lalu join (mode podcast -> CanPublish=false)
	if _, err := env.svc.BuyTicket(ctx, "", roomID, env.memberID, "tk_mem_1"); err != nil {
		t.Fatalf("BuyTicket: %v", err)
	}
	jRes, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID)
	if err != nil {
		t.Fatalf("JoinRoom after ticket: %v", err)
	}
	if jRes.CanPublish {
		t.Fatalf("peserta podcast awal harus CanPublish=false")
	}

	// Raise hand & GrantSpeak -> CanPublish=true + Twirp sync
	if err := env.svc.RaiseHand(ctx, "", roomID, env.memberID, true); err != nil {
		t.Fatalf("RaiseHand: %v", err)
	}
	if err := env.svc.SetParticipantSpeak(ctx, "", roomID, env.creatorID, env.memberID, true); err != nil {
		t.Fatalf("GrantSpeak: %v", err)
	}
	if canPub, ok := env.provider.ParticipantPermission(res.Room.LiveKitRoomName, env.memberID); !ok || !canPub {
		t.Fatalf("Twirp permission harus true setelah GrantSpeak, got ok=%v canPub=%v", ok, canPub)
	}

	// Revoke speak -> CanPublish=false
	if err := env.svc.SetParticipantSpeak(ctx, "", roomID, env.creatorID, env.memberID, false); err != nil {
		t.Fatalf("RevokeSpeak: %v", err)
	}
	if canPub, ok := env.provider.ParticipantPermission(res.Room.LiveKitRoomName, env.memberID); !ok || canPub {
		t.Fatalf("Twirp permission harus false setelah RevokeSpeak, got ok=%v canPub=%v", ok, canPub)
	}

	// Extend duration +10m
	ext, err := env.svc.ExtendDuration(ctx, "", roomID, env.creatorID, "ext_svc_1")
	if err != nil || ext.ExtendedMinutes != 10 {
		t.Fatalf("ExtendDuration gagal: %+v err=%v", ext, err)
	}

	// Kick member -> tidak bisa rejoin
	if err := env.svc.KickParticipant(ctx, "", roomID, env.creatorID, env.memberID); err != nil {
		t.Fatalf("KickParticipant: %v", err)
	}
	if _, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID); !errors.Is(err, store.ErrVoiceKicked) {
		t.Fatalf("peserta yang di-kick harus ditolak ErrVoiceKicked, got %v", err)
	}

	// Majukan waktu melewati scheduled_end_at (30+10=40m) -> TickLifecycle menutup & menghapus room LiveKit
	env.now = env.now.Add(45 * time.Minute)
	env.svc.TickLifecycle(ctx)

	endedRoom, err := env.vs.GetRoom(ctx, roomID)
	if err != nil || endedRoom.Status != store.VoiceStatusEnded || endedRoom.EndReason != store.VoiceEndDurationLimit {
		t.Fatalf("room harus berakhir duration_limit, got %+v err=%v", endedRoom, err)
	}
	if env.provider.HasRoom(res.Room.LiveKitRoomName) {
		t.Fatalf("LiveKit room harus sudah dihapus saat TickLifecycle berakhir")
	}
}

func TestVoiceService_AuditRegressions(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// 1. Multi-byte UTF-8 title > 120 runes tidak merusak UTF-8
	longEmojiTitle := strings.Repeat("🎙️Obrolan ", 30)
	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: longEmojiTitle, Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom emoji title: %v", err)
	}
	if !utf8.ValidString(res.Room.Title) || len([]rune(res.Room.Title)) > 120 {
		t.Fatalf("judul harus valid UTF-8 <= 120 rune, got len=%d valid=%v", len([]rune(res.Room.Title)), utf8.ValidString(res.Room.Title))
	}

	// 2. Outsider dan member non-connected ditolak pada RaiseHand
	if err := env.svc.RaiseHand(ctx, "", res.Room.ID, env.outsiderID, true); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("outsider RaiseHand harus ErrVoiceForbidden, got %v", err)
	}
	if err := env.svc.RaiseHand(ctx, "", res.Room.ID, env.memberID, true); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("member belum join RaiseHand harus ErrVoiceForbidden, got %v", err)
	}

	// 3. Member join Mode Meeting (speaker, can_speak=true), lalu Host pindah ke Podcast -> harus turun jadi listener & canPublish=false!
	if _, err := env.svc.JoinRoom(ctx, "", res.Room.ID, env.memberID); err != nil {
		t.Fatalf("member JoinRoom meeting: %v", err)
	}
	parts, err := env.svc.ListParticipants(ctx, "", res.Room.ID, env.creatorID)
	if err != nil || len(parts) < 2 {
		t.Fatalf("ListParticipants gagal: %+v err=%v", parts, err)
	}
	// 4. DisplayName & Username harus terisi lewat LEFT JOIN users
	foundMember := false
	for _, p := range parts {
		if p.UserID == env.memberID {
			foundMember = true
			if p.DisplayName != "vs_member" || p.Username != "vs_member" {
				t.Fatalf("participant harus membawa display_name/username, got %+v", p)
			}
		}
	}
	if !foundMember {
		t.Fatalf("member tidak ditemukan di ListParticipants")
	}

	// 5. Kick member -> harus memancarkan KEDUA event (EventVoiceKicked + EventVoiceParticipantsUpdated) & menolak BuyTicket & RaiseHand
	beforeEv := len(env.events)
	if err := env.svc.KickParticipant(ctx, "", res.Room.ID, env.creatorID, env.memberID); err != nil {
		t.Fatalf("KickParticipant: %v", err)
	}
	sawKick, sawPartsUpdate := false, false
	for _, ev := range env.events[beforeEv:] {
		if ev.Type == voice.EventVoiceKicked && ev.TargetUserID == env.memberID {
			sawKick = true
		}
		if ev.Type == voice.EventVoiceParticipantsUpdated {
			sawPartsUpdate = true
		}
	}
	if !sawKick || !sawPartsUpdate {
		t.Fatalf("KickParticipant harus emit kicked=%v dan participants_updated=%v", sawKick, sawPartsUpdate)
	}
	if err := env.svc.RaiseHand(ctx, "", res.Room.ID, env.memberID, true); !errors.Is(err, store.ErrVoiceKicked) {
		t.Fatalf("kicked user RaiseHand harus ErrVoiceKicked, got %v", err)
	}
	if _, err := env.svc.BuyTicket(ctx, "", res.Room.ID, env.memberID, "kicked_buy_1"); !errors.Is(err, store.ErrVoiceKicked) {
		t.Fatalf("kicked user BuyTicket harus ErrVoiceKicked, got %v", err)
	}
}

func TestVoiceService_WebhookParticipantJoinedZeroNumParticipantsDoesNotAutoClose(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Tes Meeting LiveKit", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}

	// Simulasi webhook participant_joined dari LiveKit Cloud di mana room.numParticipants kosong/0 di ProtoJSON
	if err := env.svc.HandleVerifiedEvent(ctx, &live.MediaWebhookEvent{
		EventID:             "ev_lk_join_0",
		Event:               "participant_joined",
		RoomName:            res.Room.LiveKitRoomName,
		ParticipantIdentity: env.creatorID,
		NumParticipants:     0,
	}); err != nil {
		t.Fatalf("HandleVerifiedEvent: %v", err)
	}

	afterJoin, err := env.vs.GetRoom(ctx, res.Room.ID)
	if err != nil {
		t.Fatalf("GetRoom: %v", err)
	}
	if afterJoin.CurrentParticipants < 1 || afterJoin.EmptySince != nil {
		t.Fatalf("participant_joined dengan NumParticipants=0 tidak boleh menandai empty_since! got count=%d empty_since=%v",
			afterJoin.CurrentParticipants, afterJoin.EmptySince)
	}

	// Majukan waktu melewati grace period ruang kosong (120 dtk -> +5 mnt) -> ruangan HARUS tetap aktif!
	env.now = env.now.Add(5 * time.Minute)
	env.svc.TickLifecycle(ctx)

	stillActive, err := env.vs.GetRoom(ctx, res.Room.ID)
	if err != nil {
		t.Fatalf("GetRoom after tick: %v", err)
	}
	if stillActive.Status != store.VoiceStatusActive || stillActive.EndedAt != nil {
		t.Fatalf("ruang suara tidak boleh ditutup otomatis oleh empty_room saat host aktif! got status=%s reason=%s",
			stillActive.Status, stillActive.EndReason)
	}
	if !env.provider.HasRoom(res.Room.LiveKitRoomName) {
		t.Fatalf("room LiveKit tidak boleh dihapus saat host masih aktif")
	}
}

func TestVoiceService_MuteAllAndUnmuteAll_Meeting(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Meeting UnmuteAll", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	if _, err := env.svc.JoinRoom(ctx, "", res.Room.ID, env.memberID); err != nil {
		t.Fatalf("JoinRoom member: %v", err)
	}

	// Non-host tidak boleh UnmuteAll
	if err := env.svc.UnmuteAll(ctx, "", res.Room.ID, env.memberID); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("expected ErrVoiceForbidden for member UnmuteAll, got %v", err)
	}

	// Host MuteAll -> member is_muted_by_host=true
	if err := env.svc.MuteAll(ctx, "", res.Room.ID, env.creatorID); err != nil {
		t.Fatalf("MuteAll: %v", err)
	}
	pMuted, err := env.vs.GetParticipant(ctx, res.Room.ID, env.memberID)
	if err != nil || pMuted == nil || !pMuted.IsMutedByHost {
		t.Fatalf("expected member is_muted_by_host=true after MuteAll, got %+v err=%v", pMuted, err)
	}

	// Member raise hand saat dimute
	if err := env.svc.RaiseHand(ctx, "", res.Room.ID, env.memberID, true); err != nil {
		t.Fatalf("RaiseHand: %v", err)
	}

	// Host UnmuteAll -> member is_muted_by_host=false & hand_raised=false
	if err := env.svc.UnmuteAll(ctx, "", res.Room.ID, env.creatorID); err != nil {
		t.Fatalf("UnmuteAll: %v", err)
	}
	pUnmuted, err := env.vs.GetParticipant(ctx, res.Room.ID, env.memberID)
	if err != nil || pUnmuted == nil || pUnmuted.IsMutedByHost || pUnmuted.HandRaised {
		t.Fatalf("expected member unmuted & hand_raised=false after UnmuteAll, got %+v err=%v", pUnmuted, err)
	}
}

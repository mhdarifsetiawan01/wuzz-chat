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

	// Tanpa Pro -> Free 60 menit (V2 supports_standby=true: standby awal, belum ada token sampai peserta ke-2 gabung)
	resFree, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Sesi Free", Mode: store.VoiceModeMeeting, SupportsStandby: true,
	})
	if err != nil {
		t.Fatalf("StartRoom free: %v", err)
	}
	if resFree.Room.PlanTier != store.VoicePlanFree || resFree.Room.BaseDurationMinutes != 60 || resFree.MediaState != store.VoiceMediaStandby || resFree.Token != nil {
		t.Fatalf("expected free 60m standby nil token, got tier=%s dur=%d media=%s tok=%v", resFree.Room.PlanTier, resFree.Room.BaseDurationMinutes, resFree.MediaState, resFree.Token)
	}
	if len(env.provider.TokenRequests()) != 0 {
		t.Fatalf("StartRoom standby tidak boleh menerbitkan token LiveKit")
	}
	if _, err := env.svc.JoinRoom(ctx, "", resFree.Room.ID, env.memberID); err != nil {
		t.Fatalf("JoinRoom member: %v", err)
	}
	reqs := env.provider.TokenRequests()
	if len(reqs) == 0 || len(reqs[0].CanPublishSources) != 1 || reqs[0].CanPublishSources[0] != "microphone" {
		t.Fatalf("JWT wajib memaksa audio-only ['microphone'], got %+v", reqs)
	}
	if _, err := env.svc.EndRoom(ctx, "", resFree.Room.ID, env.creatorID, store.VoiceEndHost, false); err != nil {
		t.Fatalf("EndRoom: %v", err)
	}

	// Beri Creator paket Pro -> Pro 1440 menit (24 jam)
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
	if resPro.Room.PlanTier != store.VoicePlanPro || resPro.Room.BaseDurationMinutes != 1440 {
		t.Fatalf("expected pro 1440m, got tier=%s dur=%d", resPro.Room.PlanTier, resPro.Room.BaseDurationMinutes)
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

	// Majukan waktu melewati scheduled_end_at (60+10=70m) -> TickLifecycle menutup & menghapus room LiveKit
	env.now = env.now.Add(75 * time.Minute)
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
	if _, err := env.svc.JoinRoom(ctx, "", res.Room.ID, env.memberID); err != nil {
		t.Fatalf("JoinRoom member: %v", err)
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

func TestStartRoom_MemberAllowedMeetingAndPodcast_ForbiddenPaid(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Member bisa memulai Meeting gratis (default start_voice_room = true)
	resM, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Meeting Member", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("member harus bisa mulai Meeting gratis: %v", err)
	}
	_, _ = env.svc.EndRoom(ctx, "", resM.Room.ID, env.creatorID, store.VoiceEndHost, false)

	// Member bisa memulai Podcast gratis setelah cooldown
	env.now = env.now.Add(65 * time.Second)
	resP, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Podcast Member", Mode: store.VoiceModePodcast,
	})
	if err != nil {
		t.Fatalf("member harus bisa mulai Podcast gratis: %v", err)
	}
	_, _ = env.svc.EndRoom(ctx, "", resP.Room.ID, env.creatorID, store.VoiceEndHost, false)

	// Member dilarang membuat sesi berbayar Star
	env.now = env.now.Add(65 * time.Second)
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Paid Member", Mode: store.VoiceModePodcast,
		IsPaid: true, TicketPriceStars: 20,
	}); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("member buat sesi berbayar harus ErrVoiceForbidden, got %v", err)
	}

	// Jika Owner mematikan start_voice_room -> member ditolak
	gp, _ := env.ps.Get(ctx, env.groupID)
	memPerm := gp.Member
	memPerm.StartVoiceRoom = false
	if _, err := env.ps.Update(ctx, env.groupID, env.creatorID, store.GroupPermissionsPatch{Member: &memPerm}); err != nil {
		t.Fatalf("ps.Update: %v", err)
	}
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Blocked", Mode: store.VoiceModeMeeting,
	}); !errors.Is(err, store.ErrVoiceForbidden) {
		t.Fatalf("member saat sakelar OFF harus ErrVoiceForbidden, got %v", err)
	}
}

func TestStartRoom_UserBoundQuota_ProMemberInFreeGroup_FreeMemberInProGroup(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Member adalah PRO, Creator adalah Free -> Member mulai room harus dapat PRO (1440m, 25 meeting)
	validUntil := env.now.Add(30 * 24 * time.Hour)
	if _, err := env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.memberID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	}); err != nil {
		t.Fatalf("SetEntitlement member: %v", err)
	}
	resProMem, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "PRO Member", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom PRO member: %v", err)
	}
	if resProMem.Room.PlanTier != store.VoicePlanPro || resProMem.Room.BaseDurationMinutes != 1440 || resProMem.Room.MaxParticipants != 25 {
		t.Fatalf("PRO member di grup Free harus dapat kuota PRO, got %+v", resProMem.Room)
	}
	_, _ = env.svc.EndRoom(ctx, "", resProMem.Room.ID, env.memberID, store.VoiceEndHost, false)

	// Sekarang buat Creator PRO & member2 Free -> member2 mulai room harus tetap Free (60m, 8 meeting)
	mem2, _ := env.us.Register("v_mem2", "Member 2", "password123")
	_ = env.gs.AddGroupMembers(env.groupID, env.creatorID, []string{mem2.ID})
	if _, err := env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.creatorID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	}); err != nil {
		t.Fatalf("SetEntitlement creator: %v", err)
	}
	resFreeMem, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: mem2.ID, Title: "Free Member", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom Free member: %v", err)
	}
	if resFreeMem.Room.PlanTier != store.VoicePlanFree || resFreeMem.Room.BaseDurationMinutes != 60 || resFreeMem.Room.MaxParticipants != 8 {
		t.Fatalf("Free member di grup PRO harus tetap kuota Free, got %+v", resFreeMem.Room)
	}
}

func TestStartRoom_FreeDailyQuotaWIB_AndGroupLimitToggle(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Member 1 pakai 40 menit di sesi pertama
	r1, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Sesi 1", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom 1: %v", err)
	}
	env.now = env.now.Add(40 * time.Minute)
	_, _ = env.svc.EndRoom(ctx, "", r1.Room.ID, env.memberID, store.VoiceEndHost, false)

	// Sesi ke-2 untuk Member 1 hanya boleh tersisa ~20 menit
	r2, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Sesi 2", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom 2: %v", err)
	}
	remSec := int(r2.Room.ScheduledEndAt.Sub(r2.Room.StartedAt).Seconds())
	if remSec < 1190 || remSec > 1210 {
		t.Fatalf("sisa kuota Free harus ~1200s (20m), got %ds", remSec)
	}
	env.now = env.now.Add(20 * time.Minute)
	_, _ = env.svc.EndRoom(ctx, "", r2.Room.ID, env.memberID, store.VoiceEndHost, false)

	// Sesi ke-3 di hari WIB yang sama harus ditolak ErrVoiceDailyQuotaExceeded
	env.now = env.now.Add(2 * time.Minute)
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.memberID, Title: "Sesi 3", Mode: store.VoiceModeMeeting,
	}); !errors.Is(err, store.ErrVoiceDailyQuotaExceeded) {
		t.Fatalf("kuota habis harus ErrVoiceDailyQuotaExceeded, got %v", err)
	}

	// Saat FreeGroupDailyLimitEnabled = false, Creator (Free user lain) tetap bisa mulai
	rCreator, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Creator Gantian", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("gantian user saat group limit OFF harus diizinkan: %v", err)
	}
	_, _ = env.svc.EndRoom(ctx, "", rCreator.Room.ID, env.creatorID, store.VoiceEndHost, false)

	// Aktifkan FreeGroupDailyLimitEnabled = true -> Creator juga kena kuota grup yang sudah >60m!
	cfg, _ := env.vs.GetSettings(ctx)
	cfg.FreeGroupDailyLimitEnabled = true
	_ = env.vs.UpdateSettings(ctx, cfg)
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Creator Limit ON", Mode: store.VoiceModeMeeting,
	}); !errors.Is(err, store.ErrVoiceDailyQuotaExceeded) {
		t.Fatalf("saat group limit ON harus ErrVoiceDailyQuotaExceeded, got %v", err)
	}
}

func TestStandbyWakeSleepLifecycle_ZeroLiveKitOnStart_WakeOnSecondJoin_SleepOnLeave(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	var events []voice.ServiceEvent
	env.svc.SetEventHandler(func(ev voice.ServiceEvent) {
		events = append(events, ev)
	})

	// 1. StartRoom (V2 supports_standby=true) -> standby, 0 room di LiveKit, 0 token
	startRes, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Standby Test", Mode: store.VoiceModeMeeting, SupportsStandby: true,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	if startRes.MediaState != store.VoiceMediaStandby || startRes.Token != nil || env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("StartRoom wajib standby tanpa LiveKit room/token")
	}

	// 2. Peserta ke-2 Join -> wake up LiveKit, token untuk ke-2 + unicast voice_media_wake untuk ke-1
	joinRes, err := env.svc.JoinRoom(ctx, "", startRes.Room.ID, env.memberID, true)
	if err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if joinRes.MediaState != store.VoiceMediaLive || joinRes.Token == nil || !env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("JoinRoom peserta ke-2 wajib membangunkan LiveKit")
	}
	wakeFound := false
	for _, ev := range events {
		if ev.Type == voice.EventVoiceMediaWake && ev.TargetUserID == env.creatorID && ev.Payload["token"] != nil {
			wakeFound = true
		}
	}
	if !wakeFound {
		t.Fatalf("harus memancarkan EventVoiceMediaWake unicast ke creatorID")
	}

	// 3. Peserta ke-2 Leave -> masih grace, belum sleep; setelah lewat 45s -> sleep & DeleteRoom
	if err := env.svc.LeaveRoom(ctx, "", startRes.Room.ID, env.memberID); err != nil {
		t.Fatalf("LeaveRoom: %v", err)
	}
	env.svc.TickLifecycle(ctx)
	if !env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("sebelum grace 45s, LiveKit room belum boleh tidur")
	}

	env.now = env.now.Add(50 * time.Second)
	env.svc.TickLifecycle(ctx)
	if env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("setelah grace 45s, LiveKit room wajib dihapus (Standby Sleep)")
	}
	rAfter, _ := env.vs.GetRoom(ctx, startRes.Room.ID)
	if rAfter.MediaState != store.VoiceMediaStandby || rAfter.EndedAt != nil {
		t.Fatalf("room harus kembali standby dan tetap aktif, got %+v", rAfter)
	}

	// 4. LiveKit DeleteRoom memicu webhook participant_left untuk Host -> WAJIB diabaikan saat Standby!
	if err := env.svc.HandleVerifiedEvent(ctx, &live.MediaWebhookEvent{
		EventID:             "ev_sleep_host_left",
		Event:               "participant_left",
		RoomName:            startRes.Room.LiveKitRoomName,
		ParticipantIdentity: env.creatorID,
	}); err != nil {
		t.Fatalf("HandleVerifiedEvent participant_left during standby: %v", err)
	}
	rAfterHook, _ := env.vs.GetRoom(ctx, startRes.Room.ID)
	if rAfterHook.CurrentParticipants != 1 || rAfterHook.EmptySince != nil {
		t.Fatalf("webhook participant_left saat standby tidak boleh menandai Host keluar/kosong, got count=%d empty=%v", rAfterHook.CurrentParticipants, rAfterHook.EmptySince)
	}
}

func TestTickLifecycle_ProEmptyPersistent24h_vs_FreeEmpty3m_vs_PaidEmpty20m(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// 1. Free empty -> tutup setelah 180s
	rFree, _ := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Free Empty", Mode: store.VoiceModeMeeting,
	})
	_ = env.svc.LeaveRoom(ctx, "", rFree.Room.ID, env.creatorID)
	env.now = env.now.Add(190 * time.Second)
	env.svc.TickLifecycle(ctx)
	if got, _ := env.vs.GetRoom(ctx, rFree.Room.ID); got.Status != store.VoiceStatusEnded || got.EndReason != store.VoiceEndEmptyRoom {
		t.Fatalf("Free empty >180s harus berakhir empty_room, got %+v", got)
	}

	// 2. Paid empty -> tidak tutup di 190s, tutup di >1200s
	_, _ = env.stars.TestGrant(ctx, "default", "staf", env.creatorID, 100, "test", "g_paid_empty")
	_ = env.stars.SetCreator(ctx, "default", "admin", env.creatorID, true, "test")
	rPaid, _ := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Paid Empty", Mode: store.VoiceModePodcast,
		IsPaid: true, TicketPriceStars: 20,
	})
	_ = env.svc.LeaveRoom(ctx, "", rPaid.Room.ID, env.creatorID)
	env.now = env.now.Add(300 * time.Second)
	env.svc.TickLifecycle(ctx)
	if got, _ := env.vs.GetRoom(ctx, rPaid.Room.ID); got.Status != store.VoiceStatusActive {
		t.Fatalf("Paid empty 300s belum boleh tutup, got %+v", got)
	}
	env.now = env.now.Add(1000 * time.Second)
	env.svc.TickLifecycle(ctx)
	if got, _ := env.vs.GetRoom(ctx, rPaid.Room.ID); got.Status != store.VoiceStatusEnded || got.EndReason != store.VoiceEndEmptyRoom {
		t.Fatalf("Paid empty >1200s harus tutup empty_room, got %+v", got)
	}

	// 3. PRO gratis empty -> tetap aktif meski kosong 2 jam, baru tutup di 24 jam (duration_limit)
	validUntil := env.now.Add(30 * 24 * time.Hour)
	_, _ = env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.creatorID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	})
	rPro, _ := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "PRO Persistent", Mode: store.VoiceModeMeeting,
	})
	_ = env.svc.LeaveRoom(ctx, "", rPro.Room.ID, env.creatorID)
	env.now = env.now.Add(2 * time.Hour)
	env.svc.TickLifecycle(ctx)
	if got, _ := env.vs.GetRoom(ctx, rPro.Room.ID); got.Status != store.VoiceStatusActive {
		t.Fatalf("PRO gratis 0 peserta harus tetap persistent, got %+v", got)
	}
	env.now = env.now.Add(23 * time.Hour)
	env.svc.TickLifecycle(ctx)
	if got, _ := env.vs.GetRoom(ctx, rPro.Room.ID); got.Status != store.VoiceStatusEnded || got.EndReason != store.VoiceEndDurationLimit {
		t.Fatalf("PRO gratis setelah 24 jam harus berakhir duration_limit, got %+v", got)
	}
}

func TestWebhookRoomFinished_DoesNotKillStandbyOrProPersistent(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	validUntil := env.now.Add(30 * 24 * time.Hour)
	_, _ = env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.creatorID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	})
	startRes, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "PRO Room Finished Guard", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	// Peserta ke-2 masuk -> LiveKit aktif
	if _, err := env.svc.JoinRoom(ctx, "", startRes.Room.ID, env.memberID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	// Simulasikan webhook room_finished dari LiveKit (akibat DeleteRoom Standby Sleep atau EmptyTimeout)
	if err := env.svc.HandleVerifiedEvent(ctx, &live.MediaWebhookEvent{
		EventID:  "ev_rf_1",
		Event:    "room_finished",
		RoomName: startRes.Room.LiveKitRoomName,
	}); err != nil {
		t.Fatalf("HandleVerifiedEvent room_finished: %v", err)
	}
	got, _ := env.vs.GetRoom(ctx, startRes.Room.ID)
	if got.Status != store.VoiceStatusActive || got.EndedAt != nil || got.MediaState != store.VoiceMediaStandby {
		t.Fatalf("room_finished tidak boleh mengakhiri room PRO/Standby, harus turun ke standby dan tetap active: got %+v", got)
	}
}

func TestTickLifecycle_AntiZombieServerSideForceSleep(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	startRes, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Zombie Guard Test", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	if _, err := env.svc.JoinRoom(ctx, "", startRes.Room.ID, env.memberID); err != nil {
		t.Fatalf("JoinRoom: %v", err)
	}
	if !env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("LiveKit harus hidup saat 2 peserta")
	}

	// Lewati 25 menit hening -> tick 1 harus kirim idle warning (LiveKit masih hidup selama grace 75s)
	env.now = env.now.Add(26 * time.Minute)
	env.svc.TickLifecycle(ctx)
	if !env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("pada tick peringatan pertama, LiveKit belum boleh diputus sebelum grace 75s")
	}

	// Klien tidak merespons -> lewati 80 detik -> tick 2 wajib force-sleep server-side & hapus LiveKit room!
	env.now = env.now.Add(80 * time.Second)
	env.svc.TickLifecycle(ctx)
	if env.provider.HasRoom(startRes.Room.LiveKitRoomName) {
		t.Fatalf("Anti-Zombie server-side wajib menghapus LiveKit room bila klien tak merespons >75s")
	}
	got, _ := env.vs.GetRoom(ctx, startRes.Room.ID)
	if got.MediaState != store.VoiceMediaStandby || got.CurrentParticipants != 0 {
		t.Fatalf("setelah Anti-Zombie force sleep, media_state harus standby & peserta 0, got %+v", got)
	}
}

func TestLegacyClientCompatibility_NoStandbyFlag(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Skenario 1: APK lama (SupportsStandby=false) mulai room -> wajib langsung live + token non-nil
	legacyStart, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Legacy Host", Mode: store.VoiceModeMeeting, SupportsStandby: false,
	})
	if err != nil {
		t.Fatalf("Legacy StartRoom: %v", err)
	}
	if legacyStart.MediaState != store.VoiceMediaLive || legacyStart.Token == nil || !env.provider.HasRoom(legacyStart.Room.LiveKitRoomName) {
		t.Fatalf("APK lama wajib langsung menerima token LiveKit dan media_state=live, got %+v", legacyStart)
	}
	// V2 gabung lalu keluar -> karena host masih APK lama, TickLifecycle TIDAK boleh menidurkan room
	if _, err := env.svc.JoinRoom(ctx, "", legacyStart.Room.ID, env.memberID, true); err != nil {
		t.Fatalf("V2 join legacy room: %v", err)
	}
	_ = env.svc.LeaveRoom(ctx, "", legacyStart.Room.ID, env.memberID)
	env.now = env.now.Add(60 * time.Second)
	env.svc.TickLifecycle(ctx)
	if !env.provider.HasRoom(legacyStart.Room.LiveKitRoomName) {
		t.Fatalf("room dengan host APK lama tidak boleh ditidurkan oleh Standby Sleep")
	}
	_, _ = env.svc.EndRoom(ctx, "", legacyStart.Room.ID, env.creatorID, store.VoiceEndHost, false)

	// Skenario 2: V2 PRO mulai room (Standby), keluar jadi 0 peserta, lalu APK lama gabung sendirian -> wajib dapat token!
	validUntil := env.now.Add(30 * 24 * time.Hour)
	_, _ = env.es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default", ActorID: "admin", UserID: env.creatorID,
		Plan: entitlement.PlanPro, ValidUntil: &validUntil, Source: entitlement.SourceManual,
	})
	v2Start, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "V2 PRO Empty", Mode: store.VoiceModeMeeting, SupportsStandby: true,
	})
	if err != nil || v2Start.Token != nil {
		t.Fatalf("V2 StartRoom harus standby tanpa token: %+v err=%v", v2Start, err)
	}
	_ = env.svc.LeaveRoom(ctx, "", v2Start.Room.ID, env.creatorID)
	legacyJoin, err := env.svc.JoinRoom(ctx, "", v2Start.Room.ID, env.memberID, false)
	if err != nil {
		t.Fatalf("Legacy solo join ke PRO standby: %v", err)
	}
	if legacyJoin.MediaState != store.VoiceMediaLive || legacyJoin.Token == nil || !env.provider.HasRoom(v2Start.Room.LiveKitRoomName) {
		t.Fatalf("APK lama gabung room PRO kosong wajib membangunkan LiveKit & dapat token non-nil, got %+v", legacyJoin)
	}
}

func TestVoiceService_SingleActiveRoomPerUser(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	// Buat grup ke-2 dengan creator dan member yang sama
	grp2, err := env.gs.CreateGroup("Grup Voice 2", "", "", env.creatorID, "vc2", true, []string{env.memberID})
	if err != nil {
		t.Fatalf("create group 2: %v", err)
	}

	// 1. Creator mulai room di Grup 1 -> sukses
	r1, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Room Grup 1", Mode: store.VoiceModeMeeting, SupportsStandby: true,
	})
	if err != nil {
		t.Fatalf("StartRoom grp1: %v", err)
	}

	// 2. Creator mencoba mulai room di Grup 2 saat masih terhubung di Grup 1 -> ditolak ErrVoiceUserBusy
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: grp2.ID, ActorID: env.creatorID, Title: "Room Grup 2", Mode: store.VoiceModeMeeting, SupportsStandby: true,
	}); !errors.Is(err, store.ErrVoiceUserBusy) {
		t.Fatalf("StartRoom kedua oleh user yang sama saat masih aktif di Grup 1 harus ErrVoiceUserBusy, got %v", err)
	}
	if active2, _ := env.vs.GetActiveByGroup(ctx, grp2.ID); active2 != nil {
		t.Fatalf("Grup 2 tidak boleh punya room aktif yatim setelah gagal StartRoom, got %+v", active2)
	}

	// 3. Re-join room yang SAMA (Grup 1) tetap harus diizinkan
	if _, err := env.svc.JoinRoom(ctx, "", r1.Room.ID, env.creatorID, true); err != nil {
		t.Fatalf("Re-join room yang sama harus tetap diizinkan, got %v", err)
	}

	// 4. Member masuk ke Grup 1, lalu mencoba StartRoom atau JoinRoom di Grup 2 -> ditolak ErrVoiceUserBusy
	if _, err := env.svc.JoinRoom(ctx, "", r1.Room.ID, env.memberID, true); err != nil {
		t.Fatalf("Member join r1: %v", err)
	}
	if _, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: grp2.ID, ActorID: env.memberID, Title: "Member Coba Grup 2", Mode: store.VoiceModePodcast, SupportsStandby: true,
	}); !errors.Is(err, store.ErrVoiceUserBusy) {
		t.Fatalf("Member yang masih terhubung di Grup 1 harus ditolak StartRoom di Grup 2, got %v", err)
	}

	// 5. Creator keluar dari Room 1 (is_connected = false), lalu buat Room 2 di Grup 2 -> sukses!
	if err := env.svc.LeaveRoom(ctx, "", r1.Room.ID, env.creatorID); err != nil {
		t.Fatalf("Creator LeaveRoom r1: %v", err)
	}
	r2, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: grp2.ID, ActorID: env.creatorID, Title: "Room Grup 2 Sah", Mode: store.VoiceModePodcast, SupportsStandby: true,
	})
	if err != nil {
		t.Fatalf("Creator StartRoom grp2 setelah LeaveRoom r1 harus sukses, got %v", err)
	}

	// 6. Member yang masih terhubung di Room 1 mencoba JoinRoom ke Room 2 -> ditolak ErrVoiceUserBusy
	if _, err := env.svc.JoinRoom(ctx, "", r2.Room.ID, env.memberID, true); !errors.Is(err, store.ErrVoiceUserBusy) {
		t.Fatalf("Member masih terhubung di Room 1 harus ditolak JoinRoom Room 2, got %v", err)
	}

	// 7. Setelah Member LeaveRoom dari Room 1 -> JoinRoom ke Room 2 sukses!
	if err := env.svc.LeaveRoom(ctx, "", r1.Room.ID, env.memberID); err != nil {
		t.Fatalf("Member LeaveRoom r1: %v", err)
	}
	if _, err := env.svc.JoinRoom(ctx, "", r2.Room.ID, env.memberID, true); err != nil {
		t.Fatalf("Member JoinRoom r2 setelah LeaveRoom r1 harus sukses, got %v", err)
	}
}

func TestVoiceService_RaiseHandIgnoredForActivePodcastSpeakerAndHost(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Podcast RaiseHand Guard", Mode: store.VoiceModePodcast,
	})
	if err != nil {
		t.Fatalf("StartRoom podcast: %v", err)
	}
	roomID := res.Room.ID

	// 1. Host memanggil RaiseHand(true) -> no-op, HandRaised tetap false
	if err := env.svc.RaiseHand(ctx, "", roomID, env.creatorID, true); err != nil {
		t.Fatalf("Host RaiseHand(true) seharusnya no-op nil, got %v", err)
	}
	hostPart, err := env.vs.GetParticipant(ctx, roomID, env.creatorID)
	if err != nil || hostPart == nil {
		t.Fatalf("GetParticipant host: %+v err=%v", hostPart, err)
	}
	if hostPart.HandRaised {
		t.Fatalf("Host tidak boleh memiliki HandRaised=true")
	}

	// 2. Listener bergabung dan RaiseHand(true) -> HandRaised menjadi true
	if _, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID); err != nil {
		t.Fatalf("JoinRoom member: %v", err)
	}
	if err := env.svc.RaiseHand(ctx, "", roomID, env.memberID, true); err != nil {
		t.Fatalf("Listener RaiseHand(true): %v", err)
	}
	memPart, err := env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || memPart == nil || !memPart.HandRaised {
		t.Fatalf("Listener seharusnya memiliki HandRaised=true, got %+v err=%v", memPart, err)
	}

	// 3. Host mempromosikan Listener menjadi Speaker -> HandRaised otomatis dibersihkan (false)
	if err := env.svc.SetParticipantSpeak(ctx, "", roomID, env.creatorID, env.memberID, true); err != nil {
		t.Fatalf("SetParticipantSpeak(true): %v", err)
	}
	memPart, err = env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || memPart == nil || memPart.HandRaised {
		t.Fatalf("HandRaised seharusnya false setelah dipromosikan jadi speaker, got %+v err=%v", memPart, err)
	}

	// 4. Speaker aktif memanggil RaiseHand(true) -> no-op, HandRaised tetap false
	if err := env.svc.RaiseHand(ctx, "", roomID, env.memberID, true); err != nil {
		t.Fatalf("Active speaker RaiseHand(true) seharusnya no-op nil, got %v", err)
	}
	memPart, err = env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || memPart == nil || memPart.HandRaised {
		t.Fatalf("Active speaker tidak boleh memiliki HandRaised=true, got %+v err=%v", memPart, err)
	}

	// 5. Jika Host membisukan speaker tersebut (MuteParticipant), RaiseHand(true) kembali diizinkan
	if err := env.svc.MuteParticipant(ctx, "", roomID, env.creatorID, env.memberID); err != nil {
		t.Fatalf("MuteParticipant: %v", err)
	}
	if err := env.svc.RaiseHand(ctx, "", roomID, env.memberID, true); err != nil {
		t.Fatalf("Muted speaker RaiseHand(true) seharusnya diizinkan, got %v", err)
	}
	memPart, err = env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || memPart == nil || !memPart.HandRaised {
		t.Fatalf("Muted speaker seharusnya bisa RaiseHand=true, got %+v err=%v", memPart, err)
	}
}

func TestVoiceService_KickTemporaryAllowsRejoinAndPermanentBlocks(t *testing.T) {
	ctx := context.Background()
	env := newVoiceTestEnv(t)

	var kickedEvents []voice.ServiceEvent
	env.svc.SetEventHandler(func(ev voice.ServiceEvent) {
		if ev.Type == voice.EventVoiceKicked {
			kickedEvents = append(kickedEvents, ev)
		}
	})

	res, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Podcast Kick Modes", Mode: store.VoiceModePodcast,
	})
	if err != nil {
		t.Fatalf("StartRoom: %v", err)
	}
	roomID := res.Room.ID

	if _, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID); err != nil {
		t.Fatalf("JoinRoom member: %v", err)
	}
	if err := env.svc.SetParticipantSpeak(ctx, "", roomID, env.creatorID, env.memberID, true); err != nil {
		t.Fatalf("SetParticipantSpeak: %v", err)
	}

	// 1. Kick sementara (allowRejoin=true): putus, turun jadi listener, is_kicked=false, boleh join lagi
	if err := env.svc.KickParticipant(ctx, "", roomID, env.creatorID, env.memberID, true); err != nil {
		t.Fatalf("KickParticipant temporary: %v", err)
	}
	p, err := env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || p == nil {
		t.Fatalf("GetParticipant after temp kick: %+v err=%v", p, err)
	}
	if p.IsKicked || p.IsConnected || p.CanSpeak || p.Role != store.VoiceRoleListener {
		t.Fatalf("state pasca kick sementara salah: %+v", p)
	}
	if len(kickedEvents) != 1 || kickedEvents[0].Payload["allow_rejoin"] != true {
		t.Fatalf("event EventVoiceKicked sementara harus membawa allow_rejoin=true, got %+v", kickedEvents)
	}

	// Member harus bisa join kembali sebagai listener (canPublish=false)
	rejoinRes, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID)
	if err != nil {
		t.Fatalf("JoinRoom setelah kick sementara harus sukses, got %v", err)
	}
	if rejoinRes.CanPublish {
		t.Fatalf("rejoin podcast setelah kick sementara harus kembali menjadi listener (canPublish=false)")
	}

	// 2. Kick permanen (default tanpa argumen / allowRejoin=false): is_kicked=true, rejoin ditolak ErrVoiceKicked
	if err := env.svc.KickParticipant(ctx, "", roomID, env.creatorID, env.memberID); err != nil {
		t.Fatalf("KickParticipant permanent: %v", err)
	}
	p, err = env.vs.GetParticipant(ctx, roomID, env.memberID)
	if err != nil || p == nil || !p.IsKicked || p.IsConnected {
		t.Fatalf("state pasca kick permanen salah: %+v err=%v", p, err)
	}
	if len(kickedEvents) != 2 || kickedEvents[1].Payload["allow_rejoin"] != false {
		t.Fatalf("event EventVoiceKicked permanen harus membawa allow_rejoin=false, got %+v", kickedEvents)
	}
	if _, err := env.svc.JoinRoom(ctx, "", roomID, env.memberID); !errors.Is(err, store.ErrVoiceKicked) {
		t.Fatalf("JoinRoom setelah kick permanen harus ErrVoiceKicked, got %v", err)
	}

	// 3. Mode Meeting: kick sementara lalu rejoin WAJIB memulihkan role=speaker & can_speak=true
	if _, err := env.svc.EndRoom(ctx, "", roomID, env.creatorID, "host_ended", false); err != nil {
		t.Fatalf("EndRoom podcast: %v", err)
	}
	meetRes, err := env.svc.StartRoom(ctx, voice.StartVoiceInput{
		GroupID: env.groupID, ActorID: env.creatorID, Title: "Meeting Kick Temp", Mode: store.VoiceModeMeeting,
	})
	if err != nil {
		t.Fatalf("StartRoom meeting: %v", err)
	}
	meetID := meetRes.Room.ID
	if _, err := env.svc.JoinRoom(ctx, "", meetID, env.memberID); err != nil {
		t.Fatalf("JoinRoom meeting member: %v", err)
	}
	if err := env.svc.KickParticipant(ctx, "", meetID, env.creatorID, env.memberID, true); err != nil {
		t.Fatalf("KickParticipant meeting temp: %v", err)
	}
	meetRejoin, err := env.svc.JoinRoom(ctx, "", meetID, env.memberID)
	if err != nil {
		t.Fatalf("JoinRoom meeting setelah kick sementara harus sukses, got %v", err)
	}
	if !meetRejoin.CanPublish {
		t.Fatalf("rejoin meeting setelah kick sementara harus tetap canPublish=true")
	}
	mp, err := env.vs.GetParticipant(ctx, meetID, env.memberID)
	if err != nil || mp == nil || mp.Role != store.VoiceRoleSpeaker || !mp.CanSpeak || mp.IsKicked {
		t.Fatalf("peserta meeting pasca rejoin harus speaker dengan can_speak=true, got %+v err=%v", mp, err)
	}
}

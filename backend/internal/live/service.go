package live

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

const (
	EventLiveStarted      = "live_started"
	EventLivePaused       = "live_paused"
	EventLiveResumed      = "live_resumed"
	EventLiveEnded        = "live_ended"
	EventLiveViewerCount  = "live_viewer_count"
	EventLiveGiftSent     = "live_gift_sent"
	EventLiveStageUpdated = "live_stage_updated"
	EventLiveKicked       = "live_kicked"
)

// ServiceEvent disiarkan ke layer WebSocket/grup setiap kali status sesi Live berubah.
type ServiceEvent struct {
	Type    string             `json:"type"`
	Session *store.LiveSession `json:"session"`
	Reason  string             `json:"reason,omitempty"`
	Payload map[string]any     `json:"payload,omitempty"`
}

// PublicConfig adalah payload konfigurasi & katalog Gift dinamis untuk klien mobile.
type PublicConfig struct {
	LiveEnabled               bool             `json:"live_enabled"`
	PaidLiveEnabled           bool             `json:"paid_live_enabled"`
	LiveGiftsEnabled          bool             `json:"live_gifts_enabled"`
	StageGuestEnabled         bool             `json:"stage_guest_enabled"`
	PausedSlotPurchaseEnabled bool             `json:"paused_slot_purchase_enabled"`
	MaxDurationMinutes        int              `json:"max_duration_minutes"`
	MaxViewersPerLive         int              `json:"max_viewers_per_live"`
	MaxStageGuests            int              `json:"max_stage_guests"`
	FreePausedSlotLimit       int              `json:"free_paused_slot_limit"`
	ExtraPausedSlotPriceStars int              `json:"extra_paused_slot_price_stars"`
	TicketPriceMin            int              `json:"ticket_price_min"`
	TicketPriceMax            int              `json:"ticket_price_max"`
	VideoProfile              VideoProfile     `json:"video_profile"`
	Gifts                     []store.LiveGift `json:"gifts"`
}

type StartLiveInput struct {
	TenantID         string
	GroupID          string
	ActorID          string
	Title            string
	IsPaid           bool
	TicketPriceStars int
}

type StartLiveResult struct {
	Session      *store.LiveSession `json:"session"`
	Token        TokenResult        `json:"token"`
	VideoProfile VideoProfile       `json:"video_profile"`
	CanPublish   bool               `json:"can_publish"`
}

type ActiveLiveInfo struct {
	Session      *store.LiveSession `json:"session"`
	HasTicket    bool               `json:"has_ticket"`
	CanManage    bool               `json:"can_manage"`
	VideoProfile VideoProfile       `json:"video_profile"`
}

// Service mengatur logika inti Exclusive Group Live Streaming (RBAC, lifecycle, kuota, & sinkronisasi provider).
type Service struct {
	liveStore  *store.LiveStore
	groupStore store.GroupStore
	permStore  *store.GroupPermissionStore
	userStore  store.UserStore
	starStore  *store.StarStore
	provider   LiveMediaProvider

	now     func() time.Time
	onEvent func(ev ServiceEvent)

	mu                 sync.Mutex
	hostDisconnectDue  map[string]time.Time // liveID -> deadline auto-pause
	lastViewerEmitTime map[string]time.Time // throttle viewer count broadcast
	stageRequestLast   map[string]time.Time // cooldown stage/request per liveID:userID
	giftRateWindow     map[string][]time.Time
	seenWebhookEvents  map[string]time.Time // anti-replay event ID webhook LiveKit (bounded)
	lastPausedSweepAt  time.Time            // throttle sapuan sesi paused kedaluwarsa (tiap 5 menit)
}

func NewService(
	liveStore *store.LiveStore,
	groupStore store.GroupStore,
	permStore *store.GroupPermissionStore,
	userStore store.UserStore,
	provider LiveMediaProvider,
) *Service {
	return &Service{
		liveStore:          liveStore,
		groupStore:         groupStore,
		permStore:          permStore,
		userStore:          userStore,
		provider:           provider,
		now:                func() time.Time { return time.Now().UTC() },
		hostDisconnectDue:  make(map[string]time.Time),
		lastViewerEmitTime: make(map[string]time.Time),
		stageRequestLast:   make(map[string]time.Time),
		giftRateWindow:     make(map[string][]time.Time),
		seenWebhookEvents:  make(map[string]time.Time),
	}
}

func (s *Service) SetStarStore(ss *store.StarStore) {
	s.starStore = ss
}

func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func (s *Service) SetEventHook(fn func(ev ServiceEvent)) {
	s.onEvent = fn
}

func (s *Service) emit(ev ServiceEvent) {
	if s.onEvent != nil {
		s.onEvent(ev)
	}
}

func videoProfileFromSettings(cfg store.LiveSettings) VideoProfile {
	return VideoProfile{
		MaxResolution:  cfg.MaxVideoResolution,
		MaxBitrateKbps: cfg.MaxVideoBitrateKbps,
		MaxFPS:         cfg.MaxVideoFPS,
	}
}

func (s *Service) displayNameOf(userID string) string {
	if s.userStore != nil {
		if u, err := s.userStore.GetUserByID(userID); err == nil && u != nil {
			if strings.TrimSpace(u.DisplayName) != "" {
				return u.DisplayName
			}
			if strings.TrimSpace(u.Username) != "" {
				return u.Username
			}
		}
	}
	return userID
}

// GetPublicConfig mengembalikan konfigurasi publik & katalog Gift aktif secara dinamis.
func (s *Service) GetPublicConfig(ctx context.Context, tenantID string) (*PublicConfig, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return &PublicConfig{LiveEnabled: false, Gifts: []store.LiveGift{}}, nil
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	gifts, err := s.liveStore.ListGifts(ctx, true)
	if err != nil {
		return nil, err
	}
	return &PublicConfig{
		LiveEnabled:               cfg.LiveEnabled,
		PaidLiveEnabled:           cfg.LiveEnabled && cfg.PaidLiveEnabled,
		LiveGiftsEnabled:          cfg.LiveEnabled && cfg.LiveGiftsEnabled,
		StageGuestEnabled:         cfg.LiveEnabled && cfg.StageGuestEnabled,
		PausedSlotPurchaseEnabled: cfg.LiveEnabled && cfg.PausedSlotPurchaseEnabled,
		MaxDurationMinutes:        cfg.MaxDurationMinutes,
		MaxViewersPerLive:         cfg.MaxViewersPerLive,
		MaxStageGuests:            cfg.MaxStageGuests,
		FreePausedSlotLimit:       cfg.FreePausedSlotLimit,
		ExtraPausedSlotPriceStars: cfg.ExtraPausedSlotPriceStars,
		TicketPriceMin:            cfg.TicketPriceMin,
		TicketPriceMax:            cfg.TicketPriceMax,
		VideoProfile:              videoProfileFromSettings(cfg),
		Gifts:                     gifts,
	}, nil
}

// StartLive memulai sesi Live baru dalam grup induk (grp_*) oleh Creator atau Admin berizin StartLive.
func (s *Service) StartLive(ctx context.Context, in StartLiveInput) (*StartLiveResult, error) {
	if in.TenantID != "" && in.TenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled {
		return nil, store.ErrLiveDisabled
	}
	if s.provider == nil || !s.provider.Configured() {
		return nil, ErrProviderNotConfigured
	}
	if !strings.HasPrefix(in.GroupID, "grp_") {
		return nil, store.ErrGroupNotFound
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: judul live wajib diisi", store.ErrLiveSettingsInvalid)
	}
	if len(title) > 120 {
		title = title[:120]
	}

	// Validasi grup induk & RBAC Host (creator selalu boleh; admin butuh izin StartLive)
	grp, err := s.groupStore.GetGroupSummary(in.GroupID)
	if err != nil || grp == nil {
		return nil, store.ErrGroupNotFound
	}
	if grp.ParentID != "" {
		return nil, store.ErrGroupNotFound
	}
	if grp.TenantID != "" && grp.TenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}

	role, perms, err := s.permStore.EffectiveAdminPermissions(ctx, in.GroupID, in.ActorID)
	if err != nil {
		return nil, store.ErrLiveForbidden
	}
	if role != "creator" && !(role == "admin" && perms.StartLive) {
		return nil, store.ErrLiveForbidden
	}

	// Validasi Live Berbayar
	creatorID := grp.CreatedBy
	if creatorID == "" {
		creatorID = in.ActorID
	}
	if in.IsPaid {
		if !cfg.PaidLiveEnabled {
			return nil, store.ErrLiveDisabled
		}
		if in.TicketPriceStars < cfg.TicketPriceMin || in.TicketPriceStars > cfg.TicketPriceMax {
			return nil, store.ErrPaidPriceOutOfRange
		}
		if s.starStore != nil {
			elig, eErr := s.starStore.CheckCreatorEligibility(ctx, store.LiveTenantDefault, creatorID)
			if eErr != nil {
				return nil, eErr
			}
			if elig.Blocked {
				return nil, store.ErrCreatorBlocked
			}
			if !elig.Eligible {
				return nil, store.ErrCreatorNotEligible
			}
			if !elig.KYCVerified && cfg.NonKYCTicketPriceMax > 0 && in.TicketPriceStars > cfg.NonKYCTicketPriceMax {
				return nil, store.ErrPaidPriceOutOfRange
			}
		}
	} else {
		in.TicketPriceStars = 0
	}

	// Validasi kapasitas aktif grup & global
	groupActive, err := s.liveStore.CountActiveByGroup(ctx, in.GroupID)
	if err != nil {
		return nil, err
	}
	if groupActive >= cfg.MaxConcurrentLivesPerGroup {
		return nil, store.ErrLiveGroupBusy
	}
	globalActive, err := s.liveStore.CountActiveGlobal(ctx)
	if err != nil {
		return nil, err
	}
	if globalActive >= cfg.MaxConcurrentLivesGlobal {
		return nil, store.ErrLiveGlobalLimit
	}

	// Validasi kuota slot sesi paused milik Creator pemilik grup
	pausedCount, err := s.liveStore.CountPausedByCreator(ctx, creatorID)
	if err != nil {
		return nil, err
	}
	extraSlots, err := s.liveStore.GetCreatorExtraPausedSlots(ctx, creatorID)
	if err != nil {
		return nil, err
	}
	if pausedCount >= cfg.FreePausedSlotLimit+extraSlots {
		return nil, store.ErrLivePausedSlotLimit
	}

	liveID := "live_" + uuid.NewString()
	roomName := "wuzz_" + liveID
	maxParticipants := cfg.MaxViewersPerLive + cfg.MaxStageGuests + 1
	if err := s.provider.EnsureRoom(ctx, roomName, RoomOptions{
		MaxParticipants:     maxParticipants,
		EmptyTimeoutSeconds: cfg.ReconnectGraceSeconds + 60,
	}); err != nil {
		return nil, err
	}

	now := s.now()
	sess, err := s.liveStore.CreateSession(ctx, store.LiveSession{
		ID:                 liveID,
		TenantID:           store.LiveTenantDefault,
		GroupID:            in.GroupID,
		CreatorID:          creatorID,
		HostUserID:         in.ActorID,
		Title:              title,
		Status:             store.LiveStatusLive,
		IsPaid:             in.IsPaid,
		TicketPriceStars:   in.TicketPriceStars,
		MaxStageGuests:     cfg.MaxStageGuests,
		MaxDurationSeconds: cfg.MaxDurationMinutes * 60,
		MaxViewers:         cfg.MaxViewersPerLive,
		MediaProvider:      s.provider.Name(),
		MediaRoomName:      roomName,
		StartedAt:          now,
		ResumedAt:          &now,
	})
	if err != nil {
		_ = s.provider.DeleteRoom(ctx, roomName)
		return nil, err
	}

	tok, err := s.provider.IssueToken(ctx, TokenRequest{
		RoomName:     roomName,
		Identity:     in.ActorID,
		DisplayName:  s.displayNameOf(in.ActorID),
		CanPublish:   true,
		CanSubscribe: true,
		TTL:          15 * time.Minute,
	})
	if err != nil {
		return nil, err
	}

	s.emit(ServiceEvent{Type: EventLiveStarted, Session: sess})
	return &StartLiveResult{
		Session:      sess,
		Token:        tok,
		VideoProfile: videoProfileFromSettings(cfg),
		CanPublish:   true,
	}, nil
}

// GetGroupActiveLive memeriksa apakah grup memiliki sesi Live aktif atau terjeda (wajib anggota grup).
func (s *Service) GetGroupActiveLive(ctx context.Context, groupID, actorID, tenantID string) (*ActiveLiveInfo, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	role, err := s.groupStore.GetUserRoleInGroup(groupID, actorID)
	if err != nil || strings.TrimSpace(role) == "" {
		return nil, store.ErrLiveForbidden
	}
	sess, err := s.liveStore.GetActiveOrPausedByGroup(ctx, groupID)
	if err != nil || sess == nil {
		return nil, err
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	hasTicket := !sess.IsPaid || actorID == sess.HostUserID || actorID == sess.CreatorID
	if !hasTicket {
		hasTicket, err = s.liveStore.HasTicket(ctx, sess.ID, actorID)
		if err != nil {
			return nil, err
		}
	}
	return &ActiveLiveInfo{
		Session:      sess,
		HasTicket:    hasTicket,
		CanManage:    actorID == sess.HostUserID || actorID == sess.CreatorID,
		VideoProfile: videoProfileFromSettings(cfg),
	}, nil
}

// JoinLive menerbitkan token akses LiveKit untuk anggota grup secara fail-closed.
func (s *Service) JoinLive(ctx context.Context, liveID, actorID, tenantID string) (*StartLiveResult, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled {
		return nil, store.ErrLiveDisabled
	}
	if s.provider == nil || !s.provider.Configured() {
		return nil, ErrProviderNotConfigured
	}

	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if sess.Status == store.LiveStatusEnded || sess.EndedAt != nil {
		return nil, store.ErrLiveAlreadyEnded
	}
	if sess.Status != store.LiveStatusLive {
		return nil, store.ErrLiveNotActive
	}

	// Wajib anggota grup (fail-closed: role tidak boleh kosong)
	role, err := s.groupStore.GetUserRoleInGroup(sess.GroupID, actorID)
	if err != nil || strings.TrimSpace(role) == "" {
		return nil, store.ErrLiveForbidden
	}

	// Cek ban/kick sesi ini
	banType, err := s.liveStore.GetBanType(ctx, liveID, actorID)
	if err != nil {
		return nil, err
	}
	if banType == store.LiveBanKick {
		return nil, store.ErrLiveBanned
	}

	isHost := actorID == sess.HostUserID
	isCreator := actorID == sess.CreatorID

	// Cek tiket untuk Live Berbayar
	if sess.IsPaid && !isHost && !isCreator {
		hasTicket, err := s.liveStore.HasTicket(ctx, liveID, actorID)
		if err != nil {
			return nil, err
		}
		if !hasTicket {
			return nil, store.ErrLiveTicketRequired
		}
	}

	// Cek batas penonton (Host selalu boleh masuk ulang)
	if !isHost && sess.CurrentViewers >= sess.MaxViewers {
		return nil, store.ErrLiveViewerLimit
	}

	// Fail-closed: periksa status panggung penuh termasuk IsMutedByHost agar tamu yang di-mute
	// tidak dapat memperoleh ulang token publish via JoinLive (MED-08).
	canPublish := isHost
	if !isHost {
		participant, pErr := s.liveStore.GetStageParticipant(ctx, liveID, actorID)
		if pErr != nil {
			return nil, pErr
		}
		canPublish = participant != nil && participant.State == store.LiveStageOnStage && !participant.IsMutedByHost
	}

	tok, err := s.provider.IssueToken(ctx, TokenRequest{
		RoomName:     sess.MediaRoomName,
		Identity:     actorID,
		DisplayName:  s.displayNameOf(actorID),
		CanPublish:   canPublish,
		CanSubscribe: true,
		TTL:          15 * time.Minute,
	})
	if err != nil {
		return nil, err
	}

	return &StartLiveResult{
		Session:      sess,
		Token:        tok,
		VideoProfile: videoProfileFromSettings(cfg),
		CanPublish:   canPublish,
	}, nil
}

// CanReceiveLiveEvents menentukan apakah userID berhak menerima event live ephemeral
// (live_chat_message, live_gift_sent, live_stage_updated) — dipakai Hub filter sisi server (MED-09).
func (s *Service) CanReceiveLiveEvents(ctx context.Context, liveID, userID string) bool {
	if s == nil || s.liveStore == nil || liveID == "" || userID == "" {
		return false
	}
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil || sess == nil {
		return false
	}
	if userID == sess.HostUserID || userID == sess.CreatorID {
		return true
	}
	banType, err := s.liveStore.GetBanType(ctx, liveID, userID)
	if err != nil || banType == store.LiveBanKick {
		return false
	}
	if sess.IsPaid {
		hasTicket, err := s.liveStore.HasTicket(ctx, liveID, userID)
		if err != nil || !hasTicket {
			return false
		}
	}
	return true
}

// EvictViewerFromLive mengeluarkan peserta dari ruang LiveKit aktif (mis. saat tiket dibatalkan/void).
func (s *Service) EvictViewerFromLive(ctx context.Context, liveID, userID string) {
	if s == nil || s.liveStore == nil || s.provider == nil || !s.provider.Configured() || liveID == "" || userID == "" {
		return
	}
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil || sess == nil || sess.MediaRoomName == "" || sess.Status != store.LiveStatusLive {
		return
	}
	if err := s.provider.RemoveParticipant(ctx, sess.MediaRoomName, userID); err != nil {
		log.Printf("⚠️ [Live] gagal RemoveParticipant saat tiket void (%s/%s): %v", liveID, userID, err)
	}
}

// PauseLive menjeda sesi (ended_at tetap NULL) dan menghapus media room agar 0% beban server.
func (s *Service) PauseLive(ctx context.Context, liveID, actorID string) (*store.LiveSession, error) {
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if actorID != sess.HostUserID && actorID != sess.CreatorID {
		return nil, store.ErrLiveForbidden
	}
	// Tegakkan kuota slot paused agar host tidak bisa mengakumulasi sesi paused melampaui batas (MED-10).
	if sess.Status == store.LiveStatusLive {
		cfg, cfgErr := s.liveStore.GetSettings(ctx)
		if cfgErr != nil {
			return nil, cfgErr
		}
		pausedCount, pErr := s.liveStore.CountPausedByCreator(ctx, sess.CreatorID)
		if pErr != nil {
			return nil, pErr
		}
		extraSlots, eErr := s.liveStore.GetCreatorExtraPausedSlots(ctx, sess.CreatorID)
		if eErr != nil {
			return nil, eErr
		}
		if pausedCount >= cfg.FreePausedSlotLimit+extraSlots {
			return nil, store.ErrLivePausedSlotLimit
		}
	}
	return s.pauseInternal(ctx, sess, "host_paused")
}

func (s *Service) pauseInternal(ctx context.Context, sess *store.LiveSession, reason string) (*store.LiveSession, error) {
	s.clearDisconnectTimer(sess.ID)
	updated, err := s.liveStore.PauseSession(ctx, sess.ID, s.now())
	if err != nil {
		return nil, err
	}
	_ = s.liveStore.ResetStageParticipants(ctx, sess.ID)
	if s.provider != nil && s.provider.Configured() {
		if delErr := s.provider.DeleteRoom(ctx, sess.MediaRoomName); delErr != nil {
			log.Printf("⚠️ [Live] gagal DeleteRoom saat pause (%s): %v", sess.ID, delErr)
		}
	}
	s.emit(ServiceEvent{Type: EventLivePaused, Session: updated, Reason: reason})
	return updated, nil
}

// ResumeLive melanjutkan sesi berstatus 'paused' (ended_at IS NULL) tanpa menagih ulang tiket penonton lama.
func (s *Service) ResumeLive(ctx context.Context, liveID, actorID string) (*StartLiveResult, error) {
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled {
		return nil, store.ErrLiveDisabled
	}
	if s.provider == nil || !s.provider.Configured() {
		return nil, ErrProviderNotConfigured
	}
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	if actorID != sess.HostUserID && actorID != sess.CreatorID {
		return nil, store.ErrLiveForbidden
	}
	if sess.Status == store.LiveStatusEnded || sess.EndedAt != nil {
		return nil, store.ErrLiveAlreadyEnded
	}
	if sess.Status != store.LiveStatusPaused {
		return nil, store.ErrLiveNotPaused
	}

	// Bila sisa durasi aktif sudah habis, tutup permanen secara bersih
	if sess.ActiveDurationSeconds >= sess.MaxDurationSeconds {
		_, _ = s.endInternal(ctx, sess, store.LiveEndDurationLimit)
		return nil, store.ErrLiveAlreadyEnded
	}

	groupActive, err := s.liveStore.CountActiveByGroup(ctx, sess.GroupID)
	if err != nil {
		return nil, err
	}
	if groupActive >= cfg.MaxConcurrentLivesPerGroup {
		return nil, store.ErrLiveGroupBusy
	}
	globalActive, err := s.liveStore.CountActiveGlobal(ctx)
	if err != nil {
		return nil, err
	}
	if globalActive >= cfg.MaxConcurrentLivesGlobal {
		return nil, store.ErrLiveGlobalLimit
	}

	if err := s.provider.EnsureRoom(ctx, sess.MediaRoomName, RoomOptions{
		MaxParticipants:     sess.MaxViewers + sess.MaxStageGuests + 1,
		EmptyTimeoutSeconds: cfg.ReconnectGraceSeconds + 60,
	}); err != nil {
		return nil, err
	}

	resumed, err := s.liveStore.ResumeSession(ctx, sess.ID, s.now())
	if err != nil {
		_ = s.provider.DeleteRoom(ctx, sess.MediaRoomName)
		return nil, err
	}
	s.clearDisconnectTimer(sess.ID)

	tok, err := s.provider.IssueToken(ctx, TokenRequest{
		RoomName:     resumed.MediaRoomName,
		Identity:     actorID,
		DisplayName:  s.displayNameOf(actorID),
		CanPublish:   true,
		CanSubscribe: true,
		TTL:          15 * time.Minute,
	})
	if err != nil {
		return nil, err
	}

	s.emit(ServiceEvent{Type: EventLiveResumed, Session: resumed})
	return &StartLiveResult{
		Session:      resumed,
		Token:        tok,
		VideoProfile: videoProfileFromSettings(cfg),
		CanPublish:   true,
	}, nil
}

// EndLive mengakhiri sesi secara permanen (ended_at = NOW()).
func (s *Service) EndLive(ctx context.Context, liveID, actorID string, forceAdmin bool) (*store.LiveSession, error) {
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	reason := store.LiveEndHost
	if forceAdmin {
		reason = store.LiveEndAdminForce
	} else if actorID != sess.HostUserID && actorID != sess.CreatorID {
		return nil, store.ErrLiveForbidden
	}
	return s.endInternal(ctx, sess, reason)
}

func (s *Service) endInternal(ctx context.Context, sess *store.LiveSession, reason string) (*store.LiveSession, error) {
	s.clearSessionRuntimeState(sess.ID)
	ended, err := s.liveStore.EndSession(ctx, sess.ID, reason, s.now())
	if err != nil {
		return nil, err
	}
	_ = s.liveStore.ResetStageParticipants(ctx, sess.ID)
	if s.provider != nil && s.provider.Configured() {
		if delErr := s.provider.DeleteRoom(ctx, sess.MediaRoomName); delErr != nil {
			log.Printf("⚠️ [Live] gagal DeleteRoom saat end (%s): %v", sess.ID, delErr)
		}
	}
	s.emit(ServiceEvent{Type: EventLiveEnded, Session: ended, Reason: reason})
	return ended, nil
}

const (
	maxSeenWebhookEvents = 5000
	webhookEventTTL      = 10 * time.Minute
)

func (s *Service) isDuplicateWebhookEvent(eventID string) bool {
	if eventID == "" {
		return false
	}
	now := s.now()
	cutoff := now.Add(-webhookEventTTL)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seenWebhookEvents == nil {
		s.seenWebhookEvents = make(map[string]time.Time)
	}
	if exp, ok := s.seenWebhookEvents[eventID]; ok && exp.After(cutoff) {
		return true
	}
	if len(s.seenWebhookEvents) >= maxSeenWebhookEvents {
		for k, ts := range s.seenWebhookEvents {
			if !ts.After(cutoff) {
				delete(s.seenWebhookEvents, k)
			}
		}
		if len(s.seenWebhookEvents) >= maxSeenWebhookEvents {
			s.seenWebhookEvents = make(map[string]time.Time)
		}
	}
	s.seenWebhookEvents[eventID] = now
	return false
}

// HandleWebhook memproses event dari LiveKit Cloud / Self-Hosted LiveKit secara terverifikasi.
func (s *Service) HandleWebhook(ctx context.Context, authHeader string, body []byte) error {
	if s.provider == nil || !s.provider.Configured() {
		return ErrProviderNotConfigured
	}
	ev, err := s.provider.VerifyWebhook(authHeader, body)
	if err != nil {
		return err
	}
	if ev.RoomName == "" {
		return nil
	}
	if s.isDuplicateWebhookEvent(ev.EventID) {
		return nil
	}
	sess, err := s.liveStore.GetSessionByRoomName(ctx, ev.RoomName)
	if err != nil {
		if errors.Is(err, store.ErrLiveNotFound) {
			return nil
		}
		return err
	}

	switch ev.Event {
	case "participant_joined":
		if ev.ParticipantIdentity == sess.HostUserID {
			s.clearDisconnectTimer(sess.ID)
		}
		s.updateViewersThrottled(ctx, sess, ev.NumParticipants)
	case "participant_left":
		if ev.ParticipantIdentity == sess.HostUserID && sess.Status == store.LiveStatusLive {
			cfg, _ := s.liveStore.GetSettings(ctx)
			grace := time.Duration(cfg.ReconnectGraceSeconds) * time.Second
			if grace <= 0 {
				grace = 30 * time.Second
			}
			s.mu.Lock()
			s.hostDisconnectDue[sess.ID] = s.now().Add(grace)
			s.mu.Unlock()
		}
		s.updateViewersThrottled(ctx, sess, ev.NumParticipants)
	case "room_finished":
		if sess.Status == store.LiveStatusLive && sess.EndedAt == nil {
			_, _ = s.pauseInternal(ctx, sess, "media_room_finished")
		}
	}
	return nil
}

func (s *Service) updateViewersThrottled(ctx context.Context, sess *store.LiveSession, totalParticipants int) {
	if sess.Status != store.LiveStatusLive {
		return
	}
	viewers := totalParticipants - 1 // kurangi Host
	if viewers < 0 {
		viewers = 0
	}
	if err := s.liveStore.UpdateViewerCount(ctx, sess.ID, viewers); err != nil {
		return
	}
	now := s.now()
	s.mu.Lock()
	last := s.lastViewerEmitTime[sess.ID]
	shouldEmit := now.Sub(last) >= 2*time.Second
	if shouldEmit {
		s.lastViewerEmitTime[sess.ID] = now
	}
	s.mu.Unlock()
	if shouldEmit {
		copySess := *sess
		copySess.CurrentViewers = viewers
		if viewers > copySess.PeakViewers {
			copySess.PeakViewers = viewers
		}
		s.emit(ServiceEvent{Type: EventLiveViewerCount, Session: &copySess})
	}
}

func (s *Service) clearDisconnectTimer(liveID string) {
	s.mu.Lock()
	delete(s.hostDisconnectDue, liveID)
	s.mu.Unlock()
}

func (s *Service) clearSessionRuntimeState(liveID string) {
	s.mu.Lock()
	delete(s.hostDisconnectDue, liveID)
	delete(s.lastViewerEmitTime, liveID)
	prefix := liveID + ":"
	for k := range s.stageRequestLast {
		if strings.HasPrefix(k, prefix) {
			delete(s.stageRequestLast, k)
		}
	}
	chatPrefix := "chat:" + liveID + ":"
	for k := range s.giftRateWindow {
		if strings.HasPrefix(k, chatPrefix) {
			delete(s.giftRateWindow, k)
		}
	}
	s.mu.Unlock()
}

// ProcessLifecycleTick dipanggil berkala oleh LiveLifecycleWorker (dan tes deterministik) untuk:
// 1. Auto-pause sesi yang Host-nya terputus melampaui reconnect_grace_seconds (+ tutup room media).
// 2. Mengakhiri sesi 'live' yang mencapai batas durasi aktif (max_duration_seconds).
// 3. Mengakhiri sesi 'paused' yang melampaui paused_retention_hours (anti-zombie).
func (s *Service) ProcessLifecycleTick(ctx context.Context) {
	now := s.now()
	s.pruneRateLimitMaps(now)
	s.mu.Lock()
	cutoffWebhook := now.Add(-webhookEventTTL)
	for k, ts := range s.seenWebhookEvents {
		if !ts.After(cutoffWebhook) {
			delete(s.seenWebhookEvents, k)
		}
	}
	s.mu.Unlock()

	// 1. Host disconnect grace period -> auto-pause
	var duePause []string
	s.mu.Lock()
	for liveID, due := range s.hostDisconnectDue {
		if !now.Before(due) {
			duePause = append(duePause, liveID)
			delete(s.hostDisconnectDue, liveID)
		}
	}
	s.mu.Unlock()

	for _, liveID := range duePause {
		sess, err := s.liveStore.GetSession(ctx, liveID)
		if err != nil || sess == nil || sess.Status != store.LiveStatusLive || sess.EndedAt != nil {
			continue
		}
		_, _ = s.pauseInternal(ctx, sess, "host_disconnected")
	}

	cfg, cfgErr := s.liveStore.GetSettings(ctx)

	s.mu.Lock()
	duePausedSweep := s.lastPausedSweepAt.IsZero() || now.Sub(s.lastPausedSweepAt) >= 5*time.Minute
	if duePausedSweep {
		s.lastPausedSweepAt = now
	}
	s.mu.Unlock()

	// 2. Batas durasi aktif sesi live -> end (duration_limit).
	// Saat fitur live_enabled=false, cukup sapu tiap 5 menit agar hemat round-trip DB saat idle.
	if (cfgErr == nil && cfg.LiveEnabled) || duePausedSweep {
		activeList, err := s.liveStore.ListLiveSessions(ctx)
		if err == nil {
			for _, sess := range activeList {
				if sess.MaxDurationSeconds > 0 && sess.EffectiveActiveSeconds(now) >= sess.MaxDurationSeconds {
					_, _ = s.endInternal(ctx, sess, store.LiveEndDurationLimit)
				}
			}
		}
	}

	// 3. Retensi sesi paused kedaluwarsa -> end (paused_expired), disapu tiap 5 menit.
	if !duePausedSweep || cfgErr != nil || cfg.PausedRetentionHours <= 0 {
		return
	}
	cutoff := now.Add(-time.Duration(cfg.PausedRetentionHours) * time.Hour)
	expiredPaused, err := s.liveStore.ListExpiredPausedSessions(ctx, cutoff)
	if err == nil {
		for _, sess := range expiredPaused {
			_, _ = s.endInternal(ctx, sess, store.LiveEndPausedExpired)
		}
	}
}

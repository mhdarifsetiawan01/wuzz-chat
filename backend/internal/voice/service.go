package voice

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

var audioOnlySources = []string{"microphone"}

type Service struct {
	voiceStore       *store.VoiceStore
	groupStore       store.GroupStore
	permStore        *store.GroupPermissionStore
	userStore        store.UserStore
	starStore        *store.StarStore
	entitlementStore store.EntitlementStore
	provider         live.LiveMediaProvider

	now     func() time.Time
	onEvent func(ev ServiceEvent)

	mu            sync.Mutex
	seenWebhooks  map[string]time.Time
	webhookOrder  []string
	rateLimitHits map[string][]time.Time
}

func NewService(
	vs *store.VoiceStore,
	gs store.GroupStore,
	ps *store.GroupPermissionStore,
	us store.UserStore,
	ss *store.StarStore,
	es store.EntitlementStore,
	provider live.LiveMediaProvider,
) *Service {
	return &Service{
		voiceStore:       vs,
		groupStore:       gs,
		permStore:        ps,
		userStore:        us,
		starStore:        ss,
		entitlementStore: es,
		provider:         provider,
		now:              func() time.Time { return time.Now().UTC() },
		seenWebhooks:     make(map[string]time.Time),
		rateLimitHits:    make(map[string][]time.Time),
	}
}

func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func (s *Service) SetEventHandler(fn func(ev ServiceEvent)) {
	s.onEvent = fn
}

func (s *Service) emit(ev ServiceEvent) {
	if s.onEvent != nil {
		s.onEvent(ev)
	}
}

func (s *Service) displayName(userID string) string {
	if s.userStore != nil {
		if u, err := s.userStore.GetUserByID(userID); err == nil && u != nil {
			if strings.TrimSpace(u.DisplayName) != "" {
				return u.DisplayName
			}
			if strings.TrimSpace(u.Username) != "" {
				return "@" + u.Username
			}
		}
	}
	return userID
}

func (s *Service) hostHandle(userID string) string {
	if s.userStore != nil {
		if u, err := s.userStore.GetUserByID(userID); err == nil && u != nil {
			if strings.TrimSpace(u.Username) != "" {
				return "@" + u.Username
			}
			if strings.TrimSpace(u.DisplayName) != "" {
				return u.DisplayName
			}
		}
	}
	return userID
}

func (s *Service) checkRateLimit(actorID, action string, maxHits int, window time.Duration) error {
	now := s.now()
	key := actorID + ":" + action
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rateLimitHits) > 4096 {
		for k, hits := range s.rateLimitHits {
			if len(hits) == 0 || now.Sub(hits[len(hits)-1]) >= 5*time.Minute {
				delete(s.rateLimitHits, k)
			}
		}
	}
	prev := s.rateLimitHits[key]
	kept := prev[:0]
	for _, ts := range prev {
		if now.Sub(ts) < window {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxHits {
		s.rateLimitHits[key] = kept
		return store.ErrVoiceRateLimited
	}
	kept = append(kept, now)
	s.rateLimitHits[key] = kept
	return nil
}

func (s *Service) GetPublicConfig(ctx context.Context, tenantID string) (*PublicConfig, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &PublicConfig{
		VoiceEnabled:                 cfg.VoiceEnabled,
		PaidVoiceEnabled:             cfg.VoiceEnabled && cfg.PaidVoiceEnabled,
		VoiceExtendEnabled:           cfg.VoiceEnabled && cfg.VoiceExtendEnabled,
		VoiceExtendAllowParticipants: cfg.VoiceEnabled && cfg.VoiceExtendAllowParticipants,
		FreeBaseDurationMinutes:      cfg.FreeBaseDurationMinutes,
		ProBaseDurationMinutes:       cfg.ProBaseDurationMinutes,
		FreeMaxParticipants:          cfg.FreeMaxParticipants,
		ProMaxParticipants:           cfg.ProMaxParticipants,
		ExtendStepMinutes:            cfg.ExtendStepMinutes,
		ExtendPriceStars:             cfg.ExtendPriceStars,
		MaxTotalDurationMinutes:      cfg.MaxTotalDurationMinutes,
		TicketPriceMin:               cfg.TicketPriceMin,
		TicketPriceMax:               cfg.TicketPriceMax,
	}, nil
}

// ResolveVoiceQuota mengambil paket efektif tertinggi antara pemilik grup (creatorID) dan Host.
func (s *Service) ResolveVoiceQuota(ctx context.Context, creatorID, hostID string, cfg store.VoiceSettings) VoiceQuota {
	now := s.now()
	isPro := false
	if s.entitlementStore != nil {
		for _, uid := range []string{creatorID, hostID} {
			if uid == "" {
				continue
			}
			ent, err := s.entitlementStore.GetEntitlement(ctx, store.VoiceTenantDefault, uid)
			if err == nil && ent != nil && ent.EffectivePlan(now) == entitlement.PlanPro {
				isPro = true
				break
			}
		}
	}
	if isPro {
		return VoiceQuota{
			PlanTier:            store.VoicePlanPro,
			BaseDurationMinutes: cfg.ProBaseDurationMinutes,
			MaxParticipants:     cfg.ProMaxParticipants,
		}
	}
	return VoiceQuota{
		PlanTier:            store.VoicePlanFree,
		BaseDurationMinutes: cfg.FreeBaseDurationMinutes,
		MaxParticipants:     cfg.FreeMaxParticipants,
	}
}

func (s *Service) StartRoom(ctx context.Context, in StartVoiceInput) (*StartVoiceResult, error) {
	if in.TenantID != "" && in.TenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.VoiceEnabled {
		return nil, store.ErrVoiceDisabled
	}
	if s.provider == nil || !s.provider.Configured() {
		return nil, live.ErrProviderNotConfigured
	}
	if !strings.HasPrefix(in.GroupID, "grp_") {
		return nil, store.ErrGroupNotFound
	}
	if err := s.checkRateLimit(in.ActorID, "start", 5, time.Minute); err != nil {
		return nil, err
	}

	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = store.VoiceModeMeeting
	}
	if mode != store.VoiceModeMeeting && mode != store.VoiceModePodcast {
		return nil, fmt.Errorf("%w: mode harus meeting atau podcast", store.ErrVoiceSettingsInvalid)
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: judul obrolan suara wajib diisi", store.ErrVoiceSettingsInvalid)
	}
	if runes := []rune(title); len(runes) > 120 {
		title = string(runes[:120])
	}

	grp, err := s.groupStore.GetGroupSummary(in.GroupID)
	if err != nil || grp == nil {
		return nil, store.ErrGroupNotFound
	}
	if grp.ParentID != "" {
		return nil, store.ErrGroupNotFound
	}
	if grp.TenantID != "" && grp.TenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}

	role, perms, err := s.permStore.EffectiveAdminPermissions(ctx, in.GroupID, in.ActorID)
	if err != nil {
		return nil, store.ErrVoiceForbidden
	}
	if role != "creator" && !(role == "admin" && perms.StartVoiceRoom) {
		return nil, store.ErrVoiceForbidden
	}

	creatorID := grp.CreatedBy
	if creatorID == "" {
		creatorID = in.ActorID
	}
	if in.IsPaid {
		if !cfg.PaidVoiceEnabled {
			return nil, store.ErrVoiceDisabled
		}
		if in.TicketPriceStars < cfg.TicketPriceMin || in.TicketPriceStars > cfg.TicketPriceMax {
			return nil, store.ErrPaidPriceOutOfRange
		}
		if s.starStore != nil {
			elig, eErr := s.starStore.CheckCreatorEligibility(ctx, store.VoiceTenantDefault, creatorID)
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

	quota := s.ResolveVoiceQuota(ctx, creatorID, in.ActorID, cfg)
	roomID := "vrm_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	lkRoomName := "voice_" + roomID
	now := s.now()
	scheduledEnd := now.Add(time.Duration(quota.BaseDurationMinutes) * time.Minute)

	room, err := s.voiceStore.CreateRoom(ctx, store.VoiceRoom{
		ID:                  roomID,
		TenantID:            store.VoiceTenantDefault,
		GroupID:             in.GroupID,
		CreatorID:           creatorID,
		HostUserID:          in.ActorID,
		Title:               title,
		Mode:                mode,
		Status:              store.VoiceStatusActive,
		IsPaid:              in.IsPaid,
		TicketPriceStars:    in.TicketPriceStars,
		PlanTier:            quota.PlanTier,
		BaseDurationMinutes: quota.BaseDurationMinutes,
		ExtendedMinutes:     0,
		MaxParticipants:     quota.MaxParticipants,
		CurrentParticipants: 1,
		PeakParticipants:    1,
		LiveKitRoomName:     lkRoomName,
		StartedAt:           now,
		ScheduledEndAt:      scheduledEnd,
	}, cfg.MaxConcurrentRoomsGlobal)
	if err != nil {
		return nil, err
	}

	if err := s.provider.EnsureRoom(ctx, lkRoomName, live.RoomOptions{
		MaxParticipants:     quota.MaxParticipants,
		EmptyTimeoutSeconds: cfg.EmptyRoomGraceSeconds + 60,
	}); err != nil {
		_, _ = s.voiceStore.EndRoom(ctx, roomID, "provider_init_failed")
		return nil, err
	}

	ttl := scheduledEnd.Sub(now) + 5*time.Minute
	if ttl < 15*time.Minute {
		ttl = 15 * time.Minute
	}
	tok, err := s.provider.IssueToken(ctx, live.TokenRequest{
		RoomName:          lkRoomName,
		Identity:          in.ActorID,
		DisplayName:       s.displayName(in.ActorID),
		CanPublish:        true,
		CanSubscribe:      true,
		CanPublishSources: audioOnlySources,
		TTL:               ttl,
	})
	if err != nil {
		_ = s.provider.DeleteRoom(ctx, lkRoomName)
		_, _ = s.voiceStore.EndRoom(ctx, roomID, "token_init_failed")
		return nil, err
	}

	s.emit(ServiceEvent{
		Type:       EventVoiceStarted,
		Room:       room,
		GroupID:    room.GroupID,
		HostHandle: s.hostHandle(room.HostUserID),
	})

	return &StartVoiceResult{
		Room:       room,
		Token:      tok,
		CanPublish: true,
	}, nil
}

func (s *Service) requireGroupMember(groupID, userID string) error {
	role, err := s.groupStore.GetUserRoleInGroup(groupID, userID)
	if err != nil || strings.TrimSpace(role) == "" {
		return store.ErrVoiceForbidden
	}
	return nil
}

func (s *Service) GetActiveByGroup(ctx context.Context, tenantID, groupID, actorID string) (*ActiveVoiceInfo, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	if err := s.requireGroupMember(groupID, actorID); err != nil {
		return nil, err
	}
	room, err := s.voiceStore.GetActiveByGroup(ctx, groupID)
	if err != nil || room == nil {
		return nil, err
	}
	hasTicket := !room.IsPaid || actorID == room.HostUserID || actorID == room.CreatorID
	if !hasTicket {
		hasTicket, _ = s.voiceStore.HasVoiceTicket(ctx, room.ID, actorID)
	}
	canManage := actorID == room.HostUserID || actorID == room.CreatorID
	parts, _ := s.voiceStore.ListParticipants(ctx, room.ID)
	return &ActiveVoiceInfo{
		Room:         room,
		HasTicket:    hasTicket,
		CanManage:    canManage,
		Participants: parts,
	}, nil
}

func (s *Service) JoinRoom(ctx context.Context, tenantID, roomID, userID string) (*JoinVoiceResult, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	if err := s.checkRateLimit(userID, "join", 15, time.Minute); err != nil {
		return nil, err
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room.Status != store.VoiceStatusActive || room.EndedAt != nil {
		return nil, store.ErrVoiceAlreadyEnded
	}
	if err := s.requireGroupMember(room.GroupID, userID); err != nil {
		return nil, err
	}

	existing, err := s.voiceStore.GetParticipant(ctx, roomID, userID)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.IsKicked {
		return nil, store.ErrVoiceKicked
	}

	if room.IsPaid && userID != room.HostUserID && userID != room.CreatorID {
		ok, err := s.voiceStore.HasVoiceTicket(ctx, roomID, userID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, store.ErrVoiceTicketRequired
		}
	}

	parts, err := s.voiceStore.ListParticipants(ctx, roomID)
	if err != nil {
		return nil, err
	}
	alreadyConnected := existing != nil && existing.IsConnected
	if !alreadyConnected && len(parts) >= room.MaxParticipants {
		return nil, store.ErrVoiceFull
	}

	role := store.VoiceRoleListener
	canSpeak := false
	isMutedByHost := false
	if existing != nil {
		role = existing.Role
		canSpeak = existing.CanSpeak
		isMutedByHost = existing.IsMutedByHost
	} else if userID == room.HostUserID {
		role = store.VoiceRoleHost
		canSpeak = true
	} else if room.Mode == store.VoiceModeMeeting {
		role = store.VoiceRoleSpeaker
		canSpeak = true
	}

	if err := s.voiceStore.UpsertParticipant(ctx, store.VoiceParticipant{
		RoomID:        roomID,
		UserID:        userID,
		Role:          role,
		CanSpeak:      canSpeak,
		IsMutedByHost: isMutedByHost,
		IsConnected:   true,
	}); err != nil {
		return nil, err
	}

	canPublish := computeCanPublish(room.Mode, role, canSpeak, isMutedByHost)
	ttl := room.ScheduledEndAt.Sub(s.now()) + 5*time.Minute
	if ttl < 15*time.Minute {
		ttl = 15 * time.Minute
	}
	tok, err := s.provider.IssueToken(ctx, live.TokenRequest{
		RoomName:          room.LiveKitRoomName,
		Identity:          userID,
		DisplayName:       s.displayName(userID),
		CanPublish:        canPublish,
		CanSubscribe:      true,
		CanPublishSources: audioOnlySources,
		TTL:               ttl,
	})
	if err != nil {
		if !alreadyConnected {
			_ = s.voiceStore.MarkParticipantLeft(ctx, roomID, userID)
		}
		return nil, err
	}

	updatedRoom, _ := s.voiceStore.GetRoom(ctx, roomID)
	if updatedRoom == nil {
		updatedRoom = room
	}
	updatedParts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    updatedRoom,
		GroupID: updatedRoom.GroupID,
		Payload: map[string]any{"participants": updatedParts},
	})

	return &JoinVoiceResult{
		Room:         updatedRoom,
		Token:        tok,
		CanPublish:   canPublish,
		Participants: updatedParts,
	}, nil
}

func computeCanPublish(mode, role string, canSpeak, isMutedByHost bool) bool {
	if isMutedByHost {
		return false
	}
	if role == store.VoiceRoleHost || role == store.VoiceRoleCoHost {
		return true
	}
	if mode == store.VoiceModeMeeting {
		return true
	}
	return role == store.VoiceRoleSpeaker && canSpeak
}

func (s *Service) LeaveRoom(ctx context.Context, tenantID, roomID, userID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	if _, err := s.voiceStore.GetRoom(ctx, roomID); err != nil {
		return err
	}
	if err := s.voiceStore.MarkParticipantLeft(ctx, roomID, userID); err != nil {
		return err
	}
	updatedRoom, _ := s.voiceStore.GetRoom(ctx, roomID)
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	if updatedRoom != nil {
		s.emit(ServiceEvent{
			Type:    EventVoiceParticipantsUpdated,
			Room:    updatedRoom,
			GroupID: updatedRoom.GroupID,
			Payload: map[string]any{"participants": parts},
		})
	}
	return nil
}

func (s *Service) EndRoom(ctx context.Context, tenantID, roomID, actorID, reason string, isAdminForce bool) (*store.VoiceRoom, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if !isAdminForce && actorID != room.HostUserID && actorID != room.CreatorID {
		return nil, store.ErrVoiceForbidden
	}
	if reason == "" {
		reason = store.VoiceEndHost
	}
	ended, err := s.voiceStore.EndRoom(ctx, roomID, reason)
	if err != nil {
		return nil, err
	}
	if s.provider != nil && s.provider.Configured() {
		_ = s.provider.DeleteRoom(ctx, ended.LiveKitRoomName)
	}
	s.emit(ServiceEvent{
		Type:       EventVoiceEnded,
		Room:       ended,
		GroupID:    ended.GroupID,
		HostHandle: s.hostHandle(ended.HostUserID),
		Reason:     reason,
	})
	return ended, nil
}

func (s *Service) BuyTicket(ctx context.Context, tenantID, roomID, userID, idemKey string) (*store.VoiceTicketPurchaseResult, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if err := s.requireGroupMember(room.GroupID, userID); err != nil {
		return nil, err
	}
	if existing, err := s.voiceStore.GetParticipant(ctx, roomID, userID); err == nil && existing != nil && existing.IsKicked {
		return nil, store.ErrVoiceKicked
	}
	return s.voiceStore.PurchaseVoiceTicket(ctx, roomID, userID, idemKey)
}

func (s *Service) ExtendDuration(ctx context.Context, tenantID, roomID, actorID, idemKey string) (*store.VoiceExtendResult, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	if err := s.checkRateLimit(actorID, "extend", 5, time.Minute); err != nil {
		return nil, err
	}
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.VoiceEnabled || !cfg.VoiceExtendEnabled {
		return nil, store.ErrVoiceDisabled
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	allowed := actorID == room.HostUserID || actorID == room.CreatorID
	if !allowed && cfg.VoiceExtendAllowParticipants {
		if err := s.requireGroupMember(room.GroupID, actorID); err == nil {
			allowed = true
		}
	}
	if !allowed {
		return nil, store.ErrVoiceForbidden
	}
	res, err := s.voiceStore.ExtendVoiceDuration(ctx, roomID, actorID, idemKey, cfg.ExtendStepMinutes, cfg.ExtendPriceStars, cfg.MaxTotalDurationMinutes)
	if err != nil {
		return nil, err
	}
	updatedRoom, _ := s.voiceStore.GetRoom(ctx, roomID)
	if updatedRoom != nil && !res.AlreadyProcessed {
		s.emit(ServiceEvent{
			Type:    EventVoiceExtended,
			Room:    updatedRoom,
			GroupID: updatedRoom.GroupID,
			Payload: map[string]any{
				"added_minutes":    res.AddedMinutes,
				"extended_minutes": res.ExtendedMinutes,
				"scheduled_end_at": res.ScheduledEndAt,
			},
		})
	}
	return res, nil
}

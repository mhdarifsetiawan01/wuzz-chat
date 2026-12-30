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
	providerMode     string

	now     func() time.Time
	onEvent func(ev ServiceEvent)

	mu             sync.Mutex
	seenWebhooks   map[string]time.Time
	webhookOrder   []string
	rateLimitHits  map[string][]time.Time
	zombieWarned   map[string]time.Time
	standbyCapable map[string]bool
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
		zombieWarned:     make(map[string]time.Time),
		standbyCapable:   make(map[string]bool),
	}
}

func (s *Service) setStandbyCapable(roomID, userID string, capable bool) {
	s.mu.Lock()
	if s.standbyCapable == nil {
		s.standbyCapable = make(map[string]bool)
	}
	s.standbyCapable[roomID+":"+userID] = capable
	s.mu.Unlock()
}

func (s *Service) isStandbyCapable(roomID, userID string) bool {
	s.mu.Lock()
	v := s.standbyCapable[roomID+":"+userID]
	s.mu.Unlock()
	return v
}

func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func (s *Service) SetEventHandler(fn func(ev ServiceEvent)) {
	s.onEvent = fn
}

func (s *Service) SetProviderMode(mode string) {
	s.providerMode = strings.TrimSpace(mode)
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

func startOfWIBDayUTC(now time.Time) time.Time {
	wib := time.FixedZone("WIB", 7*3600)
	local := now.In(wib)
	startLocal := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, wib)
	return startLocal.UTC()
}

func (s *Service) GetPublicConfig(ctx context.Context, tenantID, userID, groupID string) (*PublicConfig, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	providerMode := s.providerMode
	if providerMode == "" {
		providerMode = "shared_cloud"
	}
	out := &PublicConfig{
		VoiceEnabled:                 cfg.VoiceEnabled,
		PaidVoiceEnabled:             cfg.VoiceEnabled && cfg.PaidVoiceEnabled,
		VoiceExtendEnabled:           cfg.VoiceEnabled && cfg.VoiceExtendEnabled,
		VoiceExtendAllowParticipants: cfg.VoiceEnabled && cfg.VoiceExtendAllowParticipants,
		FreeBaseDurationMinutes:      cfg.FreeBaseDurationMinutes,
		ProBaseDurationMinutes:       cfg.ProBaseDurationMinutes,
		FreeDailyQuotaMinutes:        cfg.FreeDailyQuotaMinutes,
		FreeGroupDailyLimitEnabled:   cfg.FreeGroupDailyLimitEnabled,
		FreeMaxParticipants:          cfg.FreeMaxParticipants,
		ProMaxParticipants:           cfg.ProMaxParticipants,
		FreeMeetingMaxParticipants:   cfg.FreeMeetingMaxParticipants,
		ProMeetingMaxParticipants:    cfg.ProMeetingMaxParticipants,
		FreePodcastMaxParticipants:   cfg.FreePodcastMaxParticipants,
		ProPodcastMaxParticipants:    cfg.ProPodcastMaxParticipants,
		FreePodcastMaxSpeakers:       cfg.FreePodcastMaxSpeakers,
		ProPodcastMaxSpeakers:        cfg.ProPodcastMaxSpeakers,
		ProEmptyPersistent:           cfg.ProEmptyPersistent,
		EmptyRoomGraceSeconds:        cfg.EmptyRoomGraceSeconds,
		PaidEmptyGraceSeconds:        cfg.PaidEmptyGraceSeconds,
		StandbySleepGraceSeconds:     cfg.StandbySleepGraceSeconds,
		AntiZombieSilenceMinutes:     cfg.AntiZombieSilenceMinutes,
		MemberStartCooldownSeconds:   cfg.MemberStartCooldownSeconds,
		ExtendStepMinutes:            cfg.ExtendStepMinutes,
		ExtendPriceStars:             cfg.ExtendPriceStars,
		MaxTotalDurationMinutes:      cfg.MaxTotalDurationMinutes,
		TicketPriceMin:               cfg.TicketPriceMin,
		TicketPriceMax:               cfg.TicketPriceMax,
		VoiceProviderMode:            providerMode,
	}
	if userID != "" {
		now := s.now()
		userPlan := store.VoicePlanFree
		if s.entitlementStore != nil {
			if ent, eErr := s.entitlementStore.GetEntitlement(ctx, store.VoiceTenantDefault, userID); eErr == nil && ent != nil && ent.EffectivePlan(now) == entitlement.PlanPro {
				userPlan = store.VoicePlanPro
			}
		}
		out.UserPlan = userPlan
		if userPlan == store.VoicePlanFree {
			userUsed, groupUsed, uErr := s.voiceStore.SumFreeUsedSecondsToday(ctx, userID, groupID, startOfWIBDayUTC(now), cfg.FreeGroupDailyLimitEnabled)
			if uErr == nil {
				dailyCap := cfg.FreeDailyQuotaMinutes * 60
				rem := dailyCap - userUsed
				if cfg.FreeGroupDailyLimitEnabled && dailyCap-groupUsed < rem {
					rem = dailyCap - groupUsed
				}
				if rem < 0 {
					rem = 0
				}
				out.FreeDailyRemainingSeconds = &rem
			}
		}
	}
	return out, nil
}

// ResolveVoiceQuota menghitung kuota Voice V2 murni berdasarkan entitlement hostID (user-bound) & mode.
func (s *Service) ResolveVoiceQuota(ctx context.Context, hostID, mode string, cfg store.VoiceSettings) VoiceQuota {
	now := s.now()
	isPro := false
	if s.entitlementStore != nil && hostID != "" {
		ent, err := s.entitlementStore.GetEntitlement(ctx, store.VoiceTenantDefault, hostID)
		if err == nil && ent != nil && ent.EffectivePlan(now) == entitlement.PlanPro {
			isPro = true
		}
	}
	if isPro {
		maxPart := cfg.ProMeetingMaxParticipants
		maxSpk := cfg.ProMeetingMaxParticipants
		if mode == store.VoiceModePodcast {
			maxPart = cfg.ProPodcastMaxParticipants
			maxSpk = cfg.ProPodcastMaxSpeakers
		}
		if maxPart < 2 {
			maxPart = cfg.ProMaxParticipants
		}
		return VoiceQuota{
			PlanTier:            store.VoicePlanPro,
			BaseDurationMinutes: cfg.ProBaseDurationMinutes,
			MaxParticipants:     maxPart,
			MaxSpeakers:         maxSpk,
		}
	}
	maxPart := cfg.FreeMeetingMaxParticipants
	maxSpk := cfg.FreeMeetingMaxParticipants
	if mode == store.VoiceModePodcast {
		maxPart = cfg.FreePodcastMaxParticipants
		maxSpk = cfg.FreePodcastMaxSpeakers
	}
	if maxPart < 2 {
		maxPart = cfg.FreeMaxParticipants
	}
	return VoiceQuota{
		PlanTier:            store.VoicePlanFree,
		BaseDurationMinutes: cfg.FreeBaseDurationMinutes,
		MaxParticipants:     maxPart,
		MaxSpeakers:         maxSpk,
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
		if role != "member" {
			return nil, store.ErrVoiceForbidden
		}
		gp, gerr := s.permStore.Get(ctx, in.GroupID)
		if gerr != nil || gp == nil || !gp.Member.StartVoiceRoom {
			return nil, store.ErrVoiceForbidden
		}
		if in.IsPaid {
			return nil, store.ErrVoiceForbidden
		}
		if cfg.MemberStartCooldownSeconds > 0 {
			if cerr := s.checkRateLimit(in.ActorID, "member_start:"+in.GroupID, 1, time.Duration(cfg.MemberStartCooldownSeconds)*time.Second); cerr != nil {
				return nil, cerr
			}
		}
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

	quota := s.ResolveVoiceQuota(ctx, in.ActorID, mode, cfg)
	roomID := "vrm_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	lkRoomName := "voice_" + roomID
	now := s.now()
	scheduledEnd := now.Add(time.Duration(quota.BaseDurationMinutes) * time.Minute)
	if quota.PlanTier == store.VoicePlanFree {
		userUsed, groupUsed, uErr := s.voiceStore.SumFreeUsedSecondsToday(ctx, in.ActorID, in.GroupID, startOfWIBDayUTC(now), cfg.FreeGroupDailyLimitEnabled)
		if uErr != nil {
			return nil, uErr
		}
		dailyCap := cfg.FreeDailyQuotaMinutes * 60
		rem := dailyCap - userUsed
		if cfg.FreeGroupDailyLimitEnabled && dailyCap-groupUsed < rem {
			rem = dailyCap - groupUsed
		}
		baseSec := quota.BaseDurationMinutes * 60
		if baseSec < rem {
			rem = baseSec
		}
		if rem <= 0 {
			return nil, store.ErrVoiceDailyQuotaExceeded
		}
		scheduledEnd = now.Add(time.Duration(rem) * time.Second)
	}

	initialMediaState := store.VoiceMediaLive
	if in.SupportsStandby {
		initialMediaState = store.VoiceMediaStandby
	}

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
		MediaState:          initialMediaState,
		LastAudioActivityAt: &now,
	}, cfg.MaxConcurrentRoomsGlobal)
	if err != nil {
		return nil, err
	}
	s.setStandbyCapable(room.ID, in.ActorID, in.SupportsStandby)

	var tokPtr *live.TokenResult
	if !in.SupportsStandby {
		// Backward-compatibility untuk APK existing (<= 1.55.0) yang belum mengenal Standby Mode:
		// langsung buat room LiveKit & kembalikan token valid agar klien lama 100% aman tanpa crash.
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
		tokPtr = &tok
	}

	s.emit(ServiceEvent{
		Type:       EventVoiceStarted,
		Room:       room,
		GroupID:    room.GroupID,
		HostHandle: s.hostHandle(room.HostUserID),
	})

	return &StartVoiceResult{
		Room:       room,
		MediaState: initialMediaState,
		Token:      tokPtr,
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
	canManage := s.canModerateRoom(ctx, room, actorID)
	parts, _ := s.voiceStore.ListParticipants(ctx, room.ID)
	return &ActiveVoiceInfo{
		Room:         room,
		HasTicket:    hasTicket,
		CanManage:    canManage,
		Participants: parts,
	}, nil
}

func (s *Service) JoinRoom(ctx context.Context, tenantID, roomID, userID string, supportsStandby ...bool) (*JoinVoiceResult, error) {
	canStandby := len(supportsStandby) > 0 && supportsStandby[0]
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
	if !alreadyConnected {
		busy, busyErr := s.voiceStore.HasOtherActiveRoomForUser(ctx, userID, roomID)
		if busyErr != nil {
			return nil, busyErr
		}
		if busy {
			return nil, store.ErrVoiceUserBusy
		}
	}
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
		if room.Mode == store.VoiceModeMeeting && role != store.VoiceRoleHost && role != store.VoiceRoleCoHost {
			role = store.VoiceRoleSpeaker
			canSpeak = true
		}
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

	s.setStandbyCapable(roomID, userID, canStandby)

	canPublish := computeCanPublish(room.Mode, role, canSpeak, isMutedByHost)
	updatedRoom, _ := s.voiceStore.GetRoom(ctx, roomID)
	if updatedRoom == nil {
		updatedRoom = room
	}
	updatedParts, _ := s.voiceStore.ListParticipants(ctx, roomID)

	if len(updatedParts) <= 1 && updatedRoom.MediaState == store.VoiceMediaStandby && canStandby {
		s.emit(ServiceEvent{
			Type:    EventVoiceParticipantsUpdated,
			Room:    updatedRoom,
			GroupID: updatedRoom.GroupID,
			Payload: map[string]any{"participants": updatedParts},
		})
		return &JoinVoiceResult{
			Room:         updatedRoom,
			MediaState:   store.VoiceMediaStandby,
			Token:        nil,
			CanPublish:   canPublish,
			Participants: updatedParts,
		}, nil
	}

	wokeUp := false
	if updatedRoom.MediaState == store.VoiceMediaStandby && (len(updatedParts) >= 2 || !canStandby) {
		claimed, serr := s.voiceStore.SetMediaLive(ctx, roomID)
		if serr != nil {
			if !alreadyConnected {
				_ = s.voiceStore.MarkParticipantLeft(ctx, roomID, userID)
			}
			return nil, serr
		}
		if claimed {
			if err := s.provider.EnsureRoom(ctx, updatedRoom.LiveKitRoomName, live.RoomOptions{
				MaxParticipants:     updatedRoom.MaxParticipants,
				EmptyTimeoutSeconds: 120,
			}); err != nil {
				_ = s.voiceStore.SetMediaStandby(ctx, roomID)
				if !alreadyConnected {
					_ = s.voiceStore.MarkParticipantLeft(ctx, roomID, userID)
				}
				return nil, err
			}
			wokeUp = true
		}
		if refreshed, gerr := s.voiceStore.GetRoom(ctx, roomID); gerr == nil && refreshed != nil {
			updatedRoom = refreshed
		} else {
			updatedRoom.MediaState = store.VoiceMediaLive
		}
	} else if updatedRoom.MediaSleepAt != nil {
		_ = s.voiceStore.SetMediaSleepAt(ctx, roomID, nil)
		updatedRoom.MediaSleepAt = nil
	}

	ttl := updatedRoom.ScheduledEndAt.Sub(s.now()) + 5*time.Minute
	if ttl < 15*time.Minute {
		ttl = 15 * time.Minute
	}
	tok, err := s.provider.IssueToken(ctx, live.TokenRequest{
		RoomName:          updatedRoom.LiveKitRoomName,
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

	if wokeUp {
		for _, p := range updatedParts {
			if p.UserID == userID {
				continue
			}
			pCanPub := computeCanPublish(updatedRoom.Mode, p.Role, p.CanSpeak, p.IsMutedByHost)
			pTok, pErr := s.provider.IssueToken(ctx, live.TokenRequest{
				RoomName:          updatedRoom.LiveKitRoomName,
				Identity:          p.UserID,
				DisplayName:       s.displayName(p.UserID),
				CanPublish:        pCanPub,
				CanSubscribe:      true,
				CanPublishSources: audioOnlySources,
				TTL:               ttl,
			})
			if pErr == nil {
				s.emit(ServiceEvent{
					Type:         EventVoiceMediaWake,
					Room:         updatedRoom,
					GroupID:      updatedRoom.GroupID,
					TargetUserID: p.UserID,
					Payload: map[string]any{
						"token":       pTok,
						"can_publish": pCanPub,
					},
				})
			}
		}
	}

	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    updatedRoom,
		GroupID: updatedRoom.GroupID,
		Payload: map[string]any{"participants": updatedParts},
	})

	return &JoinVoiceResult{
		Room:         updatedRoom,
		MediaState:   store.VoiceMediaLive,
		Token:        &tok,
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
		if updatedRoom.MediaState == store.VoiceMediaLive && len(parts) <= 1 && updatedRoom.MediaSleepAt == nil {
			t := s.now()
			_ = s.voiceStore.SetMediaSleepAt(ctx, roomID, &t)
		}
		s.emit(ServiceEvent{
			Type:    EventVoiceParticipantsUpdated,
			Room:    updatedRoom,
			GroupID: updatedRoom.GroupID,
			Payload: map[string]any{"participants": parts},
		})
	}
	return nil
}

// ReportActivity memperbarui last_audio_activity_at untuk Anti-Zombie Guard (rate limit 1 hit / 25 detik per user).
func (s *Service) ReportActivity(ctx context.Context, tenantID, roomID, userID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	if err := s.checkRateLimit(userID, "activity:"+roomID, 1, 25*time.Second); err != nil {
		return err
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if room.Status != store.VoiceStatusActive || room.EndedAt != nil {
		return store.ErrVoiceAlreadyEnded
	}
	existing, err := s.voiceStore.GetParticipant(ctx, roomID, userID)
	if err != nil {
		return err
	}
	if existing == nil || !existing.IsConnected || existing.IsKicked {
		return store.ErrVoiceForbidden
	}
	if err := s.voiceStore.TouchAudioActivity(ctx, roomID); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.zombieWarned, roomID)
	s.mu.Unlock()
	return nil
}

// EndActiveProRoomsForHost mengakhiri seluruh ruang suara PRO aktif milik host (mis. saat pembelian Play di-void).
func (s *Service) EndActiveProRoomsForHost(ctx context.Context, hostUserID, reason string) {
	if hostUserID == "" {
		return
	}
	rooms, err := s.voiceStore.ListActiveProRoomsByHost(ctx, hostUserID)
	if err != nil {
		return
	}
	for _, r := range rooms {
		_, _ = s.EndRoom(ctx, store.VoiceTenantDefault, r.ID, hostUserID, reason, true)
	}
}

// UpgradeActiveRoomsForHost meningkatkan seluruh ruang obrolan suara Free aktif milik host menjadi PRO (mid-session upgrade).
func (s *Service) UpgradeActiveRoomsForHost(ctx context.Context, hostUserID string) ([]*store.VoiceRoom, error) {
	if hostUserID == "" {
		return nil, nil
	}
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	rooms, err := s.voiceStore.ListActiveRoomsByHost(ctx, hostUserID)
	if err != nil {
		return nil, err
	}
	var upgraded []*store.VoiceRoom
	for _, r := range rooms {
		maxPart := cfg.ProMeetingMaxParticipants
		if r.Mode == store.VoiceModePodcast {
			maxPart = cfg.ProPodcastMaxParticipants
		}
		if maxPart < 2 {
			maxPart = cfg.ProMaxParticipants
		}
		newEnd := r.StartedAt.Add(time.Duration(cfg.ProBaseDurationMinutes)*time.Minute + time.Duration(r.ExtendedMinutes)*time.Minute)
		updated, uerr := s.voiceStore.UpgradeRoomToPro(ctx, r.ID, cfg.ProBaseDurationMinutes, maxPart, newEnd)
		if uerr != nil || updated == nil {
			continue
		}
		upgraded = append(upgraded, updated)
		s.emit(ServiceEvent{
			Type:    EventVoiceUpgradedPro,
			Room:    updated,
			GroupID: updated.GroupID,
		})
	}
	return upgraded, nil
}

func (s *Service) EndRoom(ctx context.Context, tenantID, roomID, actorID, reason string, isAdminForce bool) (*store.VoiceRoom, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if !isAdminForce && !s.canModerateRoom(ctx, room, actorID) {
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

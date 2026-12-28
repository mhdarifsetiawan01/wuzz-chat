package voice

import (
	"context"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/live"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func (s *Service) updateMediaPermission(ctx context.Context, roomName, identity string, canPublish bool) error {
	if s.provider == nil || !s.provider.Configured() {
		return nil
	}
	if ap, ok := s.provider.(live.AudioPermissionProvider); ok {
		return ap.UpdateParticipantPermissionsWithSources(ctx, roomName, identity, canPublish, audioOnlySources)
	}
	return s.provider.UpdateParticipantPermissions(ctx, roomName, identity, canPublish)
}

func (s *Service) requireHostOrCreator(ctx context.Context, roomID, actorID string) (*store.VoiceRoom, error) {
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room.Status != store.VoiceStatusActive || room.EndedAt != nil {
		return nil, store.ErrVoiceAlreadyEnded
	}
	if actorID != room.HostUserID && actorID != room.CreatorID {
		return nil, store.ErrVoiceForbidden
	}
	return room, nil
}

func (s *Service) RaiseHand(ctx context.Context, tenantID, roomID, userID string, raised bool) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	if err := s.checkRateLimit(userID, "raise_hand", 10, time.Minute); err != nil {
		return err
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return err
	}
	if room.Status != store.VoiceStatusActive || room.EndedAt != nil {
		return store.ErrVoiceAlreadyEnded
	}
	if err := s.requireGroupMember(room.GroupID, userID); err != nil {
		return err
	}
	existing, err := s.voiceStore.GetParticipant(ctx, roomID, userID)
	if err != nil {
		return err
	}
	if existing != nil && existing.IsKicked {
		return store.ErrVoiceKicked
	}
	if existing == nil || !existing.IsConnected {
		return store.ErrVoiceForbidden
	}
	if err := s.voiceStore.SetHandRaised(ctx, roomID, userID, raised); err != nil {
		return err
	}
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	s.emit(ServiceEvent{
		Type:    EventVoiceHandUpdated,
		Room:    room,
		GroupID: room.GroupID,
		Payload: map[string]any{"user_id": userID, "raised": raised, "participants": parts},
	})
	return nil
}

func (s *Service) SetParticipantSpeak(ctx context.Context, tenantID, roomID, actorID, targetUserID string, allow bool) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	room, err := s.requireHostOrCreator(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	role := store.VoiceRoleListener
	if allow {
		role = store.VoiceRoleSpeaker
	}
	if err := s.voiceStore.SetParticipantSpeak(ctx, roomID, targetUserID, role, allow, false); err != nil {
		return err
	}
	canPub := computeCanPublish(room.Mode, role, allow, false)
	_ = s.updateMediaPermission(ctx, room.LiveKitRoomName, targetUserID, canPub)
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    room,
		GroupID: room.GroupID,
		Payload: map[string]any{"participants": parts},
	})
	return nil
}

func (s *Service) MuteParticipant(ctx context.Context, tenantID, roomID, actorID, targetUserID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	room, err := s.requireHostOrCreator(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if targetUserID == room.HostUserID {
		return store.ErrVoiceForbidden
	}
	p, err := s.voiceStore.GetParticipant(ctx, roomID, targetUserID)
	if err != nil {
		return err
	}
	if p == nil {
		return store.ErrVoiceNotFound
	}
	if err := s.voiceStore.SetParticipantSpeak(ctx, roomID, targetUserID, p.Role, p.CanSpeak, true); err != nil {
		return err
	}
	_ = s.updateMediaPermission(ctx, room.LiveKitRoomName, targetUserID, false)
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    room,
		GroupID: room.GroupID,
		Payload: map[string]any{"participants": parts},
	})
	return nil
}

func (s *Service) MuteAll(ctx context.Context, tenantID, roomID, actorID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	room, err := s.requireHostOrCreator(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if err := s.voiceStore.MuteAllParticipants(ctx, roomID); err != nil {
		return err
	}
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	for _, p := range parts {
		if p.UserID == room.HostUserID || p.Role == store.VoiceRoleHost {
			continue
		}
		_ = s.updateMediaPermission(ctx, room.LiveKitRoomName, p.UserID, false)
	}
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    room,
		GroupID: room.GroupID,
		Payload: map[string]any{"participants": parts, "mute_all": true},
	})
	return nil
}

func (s *Service) UnmuteAll(ctx context.Context, tenantID, roomID, actorID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	room, err := s.requireHostOrCreator(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if err := s.voiceStore.UnmuteAllParticipants(ctx, roomID); err != nil {
		return err
	}
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	for _, p := range parts {
		if p.UserID == room.HostUserID || p.Role == store.VoiceRoleHost {
			continue
		}
		if computeCanPublish(room.Mode, p.Role, p.CanSpeak, p.IsMutedByHost) {
			_ = s.updateMediaPermission(ctx, room.LiveKitRoomName, p.UserID, true)
		}
	}
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    room,
		GroupID: room.GroupID,
		Payload: map[string]any{"participants": parts, "mute_all": false},
	})
	return nil
}

func (s *Service) KickParticipant(ctx context.Context, tenantID, roomID, actorID, targetUserID string) error {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return store.ErrVoiceTenant
	}
	room, err := s.requireHostOrCreator(ctx, roomID, actorID)
	if err != nil {
		return err
	}
	if targetUserID == room.HostUserID || targetUserID == room.CreatorID {
		return store.ErrVoiceForbidden
	}
	if err := s.voiceStore.KickParticipant(ctx, roomID, targetUserID); err != nil {
		return err
	}
	if s.provider != nil && s.provider.Configured() {
		_ = s.provider.RemoveParticipant(ctx, room.LiveKitRoomName, targetUserID)
	}
	updatedRoom, _ := s.voiceStore.GetRoom(ctx, roomID)
	if updatedRoom == nil {
		updatedRoom = room
	}
	parts, _ := s.voiceStore.ListParticipants(ctx, roomID)
	s.emit(ServiceEvent{
		Type:         EventVoiceKicked,
		Room:         updatedRoom,
		GroupID:      updatedRoom.GroupID,
		TargetUserID: targetUserID,
		Payload:      map[string]any{"participants": parts},
	})
	s.emit(ServiceEvent{
		Type:    EventVoiceParticipantsUpdated,
		Room:    updatedRoom,
		GroupID: updatedRoom.GroupID,
		Payload: map[string]any{"participants": parts},
	})
	return nil
}

func (s *Service) ListParticipants(ctx context.Context, tenantID, roomID, actorID string) ([]store.VoiceParticipant, error) {
	if tenantID != "" && tenantID != store.VoiceTenantDefault {
		return nil, store.ErrVoiceTenant
	}
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if err := s.requireGroupMember(room.GroupID, actorID); err != nil {
		return nil, err
	}
	return s.voiceStore.ListParticipants(ctx, roomID)
}

func (s *Service) ListActiveAdminRooms(ctx context.Context, limit int) ([]store.VoiceRoom, error) {
	return s.voiceStore.ListActiveRooms(ctx, limit)
}

func (s *Service) HandleWebhook(ctx context.Context, authHeader string, body []byte) error {
	if s.provider == nil || !s.provider.Configured() {
		return live.ErrProviderNotConfigured
	}
	ev, err := s.provider.VerifyWebhook(authHeader, body)
	if err != nil {
		return err
	}
	return s.HandleVerifiedEvent(ctx, ev)
}

func (s *Service) HandleVerifiedEvent(ctx context.Context, ev *live.MediaWebhookEvent) error {
	if ev == nil || !strings.HasPrefix(ev.RoomName, "voice_") {
		return nil
	}
	if ev.EventID != "" {
		s.mu.Lock()
		if _, dup := s.seenWebhooks[ev.EventID]; dup {
			s.mu.Unlock()
			return nil
		}
		if len(s.webhookOrder) >= 2048 {
			oldest := s.webhookOrder[0]
			s.webhookOrder = s.webhookOrder[1:]
			delete(s.seenWebhooks, oldest)
		}
		s.seenWebhooks[ev.EventID] = s.now()
		s.webhookOrder = append(s.webhookOrder, ev.EventID)
		s.mu.Unlock()
	}

	roomID := strings.TrimPrefix(ev.RoomName, "voice_")
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil || room.EndedAt != nil {
		return nil
	}

	switch ev.Event {
	case "participant_joined":
		// LiveKit Cloud sering tidak menyertakan room.numParticipants pada webhook participant_joined (terbaca 0).
		// Jangan pernah menandai empty_since saat peserta baru bergabung; minimal selalu 1 peserta aktif.
		if ev.NumParticipants > 0 {
			_ = s.voiceStore.MarkParticipantConnected(ctx, roomID, ev.ParticipantIdentity)
			_ = s.voiceStore.SyncParticipantCount(ctx, roomID, ev.NumParticipants)
		} else {
			_ = s.voiceStore.MarkParticipantConnected(ctx, roomID, ev.ParticipantIdentity)
		}
	case "participant_left":
		if ev.ParticipantIdentity != "" {
			_ = s.voiceStore.MarkParticipantLeft(ctx, roomID, ev.ParticipantIdentity)
		}
		// Hanya pakai ev.NumParticipants jika eksplisit > 0; jika 0/hilang dari payload ProtoJSON,
		// serahkan hitungan ke MarkParticipantLeft -> recomputeConnectedCount agar tidak salah menandai ruang kosong.
		if ev.NumParticipants > 0 {
			_ = s.voiceStore.SyncParticipantCount(ctx, roomID, ev.NumParticipants)
		} else if ev.ParticipantIdentity == "" {
			_ = s.voiceStore.SyncParticipantCount(ctx, roomID, 0)
		}
	case "room_finished":
		ended, err := s.voiceStore.EndRoom(ctx, roomID, store.VoiceEndEmptyRoom)
		if err == nil && ended != nil {
			s.emit(ServiceEvent{
				Type:       EventVoiceEnded,
				Room:       ended,
				GroupID:    ended.GroupID,
				HostHandle: s.hostHandle(ended.HostUserID),
				Reason:     store.VoiceEndEmptyRoom,
			})
		}
	}
	return nil
}

// TickLifecycle menutup otomatis sesi yang melewati scheduled_end_at atau empty_since + grace.
func (s *Service) TickLifecycle(ctx context.Context) {
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return
	}
	now := s.now()
	expired, err := s.voiceStore.ListExpiredOrEmptyRooms(ctx, now, cfg.EmptyRoomGraceSeconds)
	if err != nil {
		return
	}
	for _, r := range expired {
		reason := store.VoiceEndEmptyRoom
		if !now.Before(r.ScheduledEndAt) {
			reason = store.VoiceEndDurationLimit
		}
		ended, err := s.voiceStore.EndRoom(ctx, r.ID, reason)
		if err != nil {
			continue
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
	}
}

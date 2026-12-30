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

func (s *Service) canModerateRoom(ctx context.Context, room *store.VoiceRoom, actorID string) bool {
	if room == nil || actorID == "" {
		return false
	}
	if actorID == room.HostUserID || actorID == room.CreatorID {
		return true
	}
	if s.permStore != nil {
		role, perms, err := s.permStore.EffectiveAdminPermissions(ctx, room.GroupID, actorID)
		if err == nil && (role == "creator" || (role == "admin" && perms.StartVoiceRoom)) {
			return true
		}
	}
	return false
}

func (s *Service) requireHostOrCreator(ctx context.Context, roomID, actorID string) (*store.VoiceRoom, error) {
	room, err := s.voiceStore.GetRoom(ctx, roomID)
	if err != nil {
		return nil, err
	}
	if room.Status != store.VoiceStatusActive || room.EndedAt != nil {
		return nil, store.ErrVoiceAlreadyEnded
	}
	if !s.canModerateRoom(ctx, room, actorID) {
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
	// Pembicara aktif (host/co_host, atau speaker podcast yang sudah memiliki can_speak tanpa di-mute host)
	// tidak boleh menyalakan hand_raised agar tidak memunculkan badge ✋ usang di kartu pembicara.
	if raised {
		isActiveSpeaker := existing.Role == store.VoiceRoleHost ||
			existing.Role == store.VoiceRoleCoHost ||
			(room.Mode == store.VoiceModePodcast && existing.CanSpeak && !existing.IsMutedByHost)
		if isActiveSpeaker {
			return nil
		}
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
		if room.Mode == store.VoiceModePodcast {
			cfg, cfgErr := s.voiceStore.GetSettings(ctx)
			if cfgErr == nil {
				maxSpk := cfg.FreePodcastMaxSpeakers
				if room.PlanTier == store.VoicePlanPro {
					maxSpk = cfg.ProPodcastMaxSpeakers
				}
				if maxSpk > 0 {
					cnt, cerr := s.voiceStore.CountConnectedSpeakers(ctx, roomID, targetUserID)
					if cerr == nil && cnt >= maxSpk {
						return store.ErrVoiceSpeakerCapReached
					}
				}
			}
		}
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

func (s *Service) KickParticipant(ctx context.Context, tenantID, roomID, actorID, targetUserID string, allowRejoin ...bool) error {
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
	temporary := len(allowRejoin) > 0 && allowRejoin[0]
	if err := s.voiceStore.KickParticipant(ctx, roomID, targetUserID, temporary); err != nil {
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
		Payload:      map[string]any{"participants": parts, "allow_rejoin": temporary},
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
		// Jika room sudah dalam mode 'standby', webhook participant_left berasal dari DeleteRoom (Standby Sleep),
		// bukan peserta keluar dari ruang logis. Abaikan agar Host di Standby tidak ditandai keluar / empty_since.
		if cur, gerr := s.voiceStore.GetRoom(ctx, roomID); gerr == nil && cur != nil && cur.MediaState == store.VoiceMediaStandby {
			return nil
		}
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
		if updatedRoom, gerr := s.voiceStore.GetRoom(ctx, roomID); gerr == nil && updatedRoom != nil {
			if updatedRoom.MediaState == store.VoiceMediaLive && updatedRoom.CurrentParticipants <= 1 && updatedRoom.MediaSleepAt == nil {
				t := s.now()
				_ = s.voiceStore.SetMediaSleepAt(ctx, roomID, &t)
			}
		}
	case "room_finished":
		// LiveKit room bisa selesai akibat Standby Sleep (DeleteRoom) atau EmptyTimeout sementara room logis
		// (mis. Host di Standby atau PRO 24 jam persistent) masih aktif. Turunkan media_state ke 'standby'
		// dan serahkan penutupan permanen sepenuhnya kepada TickLifecycle.
		if cur, gerr := s.voiceStore.GetRoom(ctx, roomID); gerr == nil && cur != nil && cur.Status == store.VoiceStatusActive && cur.EndedAt == nil {
			if cur.MediaState == store.VoiceMediaLive {
				_ = s.voiceStore.SetMediaStandby(ctx, roomID)
			}
		}
	}
	return nil
}

// TickLifecycle mengevaluasi batas durasi, auto-tutup ruang kosong (Free/Paid vs PRO persistent),
// transisi Standby Sleep (<=1 peserta), dan Anti-Zombie Idle Warning + Server-Side Force Sleep.
func (s *Service) TickLifecycle(ctx context.Context) {
	cfg, err := s.voiceStore.GetSettings(ctx)
	if err != nil {
		return
	}
	now := s.now()
	rooms, err := s.voiceStore.ListRoomsForLifecycleTick(ctx)
	if err != nil {
		return
	}

	activeIDs := make(map[string]struct{}, len(rooms))
	for _, r := range rooms {
		activeIDs[r.ID] = struct{}{}
	}
	s.mu.Lock()
	for id := range s.zombieWarned {
		if _, ok := activeIDs[id]; !ok {
			delete(s.zombieWarned, id)
		}
	}
	for k := range s.standbyCapable {
		rid, _, _ := strings.Cut(k, ":")
		if _, ok := activeIDs[rid]; !ok {
			delete(s.standbyCapable, k)
		}
	}
	s.mu.Unlock()

	for _, r := range rooms {
		endReason := ""
		if !now.Before(r.ScheduledEndAt) {
			endReason = store.VoiceEndDurationLimit
		} else if r.EmptySince != nil {
			if r.IsPaid {
				if !now.Before(r.EmptySince.Add(time.Duration(cfg.PaidEmptyGraceSeconds) * time.Second)) {
					endReason = store.VoiceEndEmptyRoom
				}
			} else if r.PlanTier == store.VoicePlanPro {
				if !cfg.ProEmptyPersistent && !now.Before(r.EmptySince.Add(time.Duration(cfg.EmptyRoomGraceSeconds)*time.Second)) {
					endReason = store.VoiceEndEmptyRoom
				}
			} else {
				if !now.Before(r.EmptySince.Add(time.Duration(cfg.EmptyRoomGraceSeconds) * time.Second)) {
					endReason = store.VoiceEndEmptyRoom
				}
			}
		}

		if endReason != "" {
			ended, err := s.voiceStore.EndRoom(ctx, r.ID, endReason)
			if err != nil {
				continue
			}
			s.mu.Lock()
			delete(s.zombieWarned, r.ID)
			s.mu.Unlock()
			if s.provider != nil && s.provider.Configured() {
				_ = s.provider.DeleteRoom(ctx, ended.LiveKitRoomName)
			}
			s.emit(ServiceEvent{
				Type:       EventVoiceEnded,
				Room:       ended,
				GroupID:    ended.GroupID,
				HostHandle: s.hostHandle(ended.HostUserID),
				Reason:     endReason,
			})
			continue
		}

		if r.MediaState == store.VoiceMediaLive && r.CurrentParticipants <= 1 && r.MediaSleepAt != nil {
			if !now.Before(r.MediaSleepAt.Add(time.Duration(cfg.StandbySleepGraceSeconds) * time.Second)) {
				parts, _ := s.voiceStore.ListParticipants(ctx, r.ID)
				// Jangan tidurkan room bila peserta terakhir yang tersisa adalah APK lama tanpa dukungan Standby.
				allStandby := true
				for _, p := range parts {
					if !s.isStandbyCapable(r.ID, p.UserID) {
						allStandby = false
						break
					}
				}
				if !allStandby {
					continue
				}
				if err := s.voiceStore.SetMediaStandby(ctx, r.ID); err == nil {
					s.mu.Lock()
					delete(s.zombieWarned, r.ID)
					s.mu.Unlock()
					targets := make([]string, 0, len(parts))
					for _, p := range parts {
						targets = append(targets, p.UserID)
					}
					rCopy := r
					rCopy.MediaState = store.VoiceMediaStandby
					rCopy.MediaSleepAt = nil
					// Emit WS voice_media_sleep SEBELUM DeleteRoom agar klien tidak salah mengira putus paksa.
					s.emit(ServiceEvent{
						Type:          EventVoiceMediaSleep,
						Room:          &rCopy,
						GroupID:       rCopy.GroupID,
						TargetUserIDs: targets,
						Reason:        "standby_sleep",
					})
					if s.provider != nil && s.provider.Configured() {
						_ = s.provider.DeleteRoom(ctx, r.LiveKitRoomName)
					}
				}
				continue
			}
		}

		if cfg.AntiZombieSilenceMinutes > 0 && r.MediaState == store.VoiceMediaLive && r.LastAudioActivityAt != nil {
			if !now.Before(r.LastAudioActivityAt.Add(time.Duration(cfg.AntiZombieSilenceMinutes) * time.Minute)) {
				s.mu.Lock()
				firstWarned, seen := s.zombieWarned[r.ID]
				if seen && r.LastAudioActivityAt.After(firstWarned) {
					delete(s.zombieWarned, r.ID)
					seen = false
				}
				shouldWarn := !seen
				shouldForceSleep := seen && !now.Before(firstWarned.Add(75*time.Second))
				if shouldWarn {
					s.zombieWarned[r.ID] = now
				} else if shouldForceSleep {
					delete(s.zombieWarned, r.ID)
				}
				s.mu.Unlock()

				if shouldForceSleep {
					parts, _ := s.voiceStore.ListParticipants(ctx, r.ID)
					targets := make([]string, 0, len(parts))
					for _, p := range parts {
						targets = append(targets, p.UserID)
						_ = s.voiceStore.MarkParticipantLeft(ctx, r.ID, p.UserID)
					}
					_ = s.voiceStore.SetMediaStandby(ctx, r.ID)
					refreshed, _ := s.voiceStore.GetRoom(ctx, r.ID)
					if refreshed == nil {
						rCopy := r
						rCopy.MediaState = store.VoiceMediaStandby
						rCopy.CurrentParticipants = 0
						refreshed = &rCopy
					}
					s.emit(ServiceEvent{
						Type:          EventVoiceMediaSleep,
						Room:          refreshed,
						GroupID:       refreshed.GroupID,
						TargetUserIDs: targets,
						Reason:        "anti_zombie_sleep",
					})
					s.emit(ServiceEvent{
						Type:    EventVoiceParticipantsUpdated,
						Room:    refreshed,
						GroupID: refreshed.GroupID,
						Payload: map[string]any{"participants": []store.VoiceParticipant{}},
					})
					if s.provider != nil && s.provider.Configured() {
						_ = s.provider.DeleteRoom(ctx, r.LiveKitRoomName)
					}
					continue
				}

				if shouldWarn {
					parts, _ := s.voiceStore.ListParticipants(ctx, r.ID)
					targets := make([]string, 0, len(parts))
					for _, p := range parts {
						targets = append(targets, p.UserID)
					}
					if len(targets) > 0 {
						rCopy := r
						s.emit(ServiceEvent{
							Type:          EventVoiceIdleWarning,
							Room:          &rCopy,
							GroupID:       rCopy.GroupID,
							TargetUserIDs: targets,
							Payload:       map[string]any{"countdown_seconds": 60},
						})
					}
				}
			}
		}
	}
}

package live

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

const (
	stageRequestCooldown    = 15 * time.Second
	liveChatRateMaxCount    = 5
	liveChatAttemptMaxCount = 15
	liveChatRateWindow      = 10 * time.Second
	liveChatMaxRunes        = 300
	liveIDMaxLen            = 64
)

// LiveChatValidationResult adalah hasil validasi pesan live chat ephemeral sebelum disiarkan ke WS.
type LiveChatValidationResult struct {
	LiveID     string
	GroupID    string
	TenantID   string
	SenderID   string
	SenderName string
	Content    string
}

func (s *Service) allowStageRequest(liveID, userID string) bool {
	key := liveID + ":" + userID
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.stageRequestLast[key]; ok && now.Sub(last) < stageRequestCooldown {
		return false
	}
	s.stageRequestLast[key] = now
	return true
}

func (s *Service) allowLiveChat(liveID, userID string) bool {
	return s.allowWindowRate("chat:"+liveID+":"+userID, liveChatRateMaxCount, liveChatRateWindow)
}

// allowLiveChatAttempt menahan flood WebSocket per-user sebelum menyentuh database
// (mencegah spam liveID acak atau spam saat di-mute membebani pool koneksi DB).
func (s *Service) allowLiveChatAttempt(userID string) bool {
	return s.allowWindowRate("chat_try:"+userID, liveChatAttemptMaxCount, liveChatRateWindow)
}

func (s *Service) allowWindowRate(key string, maxCount int, window time.Duration) bool {
	now := s.now()
	cutoff := now.Add(-window)
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.giftRateWindow[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxCount {
		s.giftRateWindow[key] = kept
		return false
	}
	kept = append(kept, now)
	s.giftRateWindow[key] = kept
	return true
}

func isUnsafeLiveChatRune(r rune) bool {
	if unicode.IsControl(r) {
		return true
	}
	// Cegah Bidi override/isolate (RTL spoofing) dan BOM tersembunyi pada overlay chat.
	if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
		return true
	}
	switch r {
	case 0x200E, 0x200F, 0x061C, 0xFEFF:
		return true
	}
	return false
}

// sanitizeLiveChatContent membersihkan newline beruntun (anti vertical flood),
// karakter kontrol/bidi override, lalu memotong aman maksimal liveChatMaxRunes rune.
func sanitizeLiveChatContent(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	lastSpace := false
	for _, r := range raw {
		if r == '\r' || r == '\n' || r == '\t' || unicode.IsSpace(r) {
			if !lastSpace && b.Len() > 0 {
				b.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		if isUnsafeLiveChatRune(r) {
			continue
		}
		b.WriteRune(r)
		lastSpace = false
	}
	clean := strings.TrimSpace(b.String())
	if utf8.RuneCountInString(clean) > liveChatMaxRunes {
		runes := []rune(clean)
		clean = string(runes[:liveChatMaxRunes])
	}
	return clean
}

// ListStageParticipants mengembalikan daftar permintaan/tamu panggung aktif (wajib anggota grup).
func (s *Service) ListStageParticipants(ctx context.Context, liveID, actorID, tenantID string) ([]store.LiveStageParticipant, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return nil, err
	}
	role, err := s.groupStore.GetUserRoleInGroup(sess.GroupID, actorID)
	if err != nil || strings.TrimSpace(role) == "" {
		return nil, store.ErrLiveForbidden
	}
	return s.liveStore.ListStageParticipants(ctx, liveID)
}

// RequestStage memungkinkan penonton mengajukan permintaan naik panggung (cooldown 15 detik).
func (s *Service) RequestStage(ctx context.Context, liveID, actorID, tenantID string) (*store.LiveStageParticipant, error) {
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
	if !cfg.StageGuestEnabled {
		return nil, store.ErrLiveStageDisabled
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
	if actorID == sess.HostUserID {
		return nil, fmt.Errorf("%w: host sudah berada di panggung utama", store.ErrLiveSettingsInvalid)
	}

	role, err := s.groupStore.GetUserRoleInGroup(sess.GroupID, actorID)
	if err != nil || strings.TrimSpace(role) == "" {
		return nil, store.ErrLiveForbidden
	}

	banType, err := s.liveStore.GetBanType(ctx, liveID, actorID)
	if err != nil {
		return nil, err
	}
	if banType == store.LiveBanKick {
		return nil, store.ErrLiveBanned
	}

	if sess.IsPaid && actorID != sess.CreatorID {
		hasTicket, err := s.liveStore.HasTicket(ctx, liveID, actorID)
		if err != nil {
			return nil, err
		}
		if !hasTicket {
			return nil, store.ErrLiveTicketRequired
		}
	}

	if !s.allowStageRequest(liveID, actorID) {
		return nil, ErrLiveRateLimited
	}

	existing, err := s.liveStore.GetStageParticipant(ctx, liveID, actorID)
	if err != nil {
		return nil, err
	}
	if existing != nil && existing.State == store.LiveStageOnStage {
		return existing, nil
	}

	p, err := s.liveStore.UpsertStageParticipant(ctx, liveID, actorID, store.LiveStageRequested, false)
	if err != nil {
		return nil, err
	}
	s.emitStageUpdate(sess, p, "requested")
	return p, nil
}

// ManageStage melayani kontrol panggung oleh Host/Creator (invite|approve|reject|remove|mute|unmute),
// serta aksi 'accept' oleh penonton yang diundang sendiri oleh Host.
func (s *Service) ManageStage(ctx context.Context, liveID, actorID, targetUserID, action string) (*store.LiveStageParticipant, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" {
		return nil, fmt.Errorf("%w: target user wajib diisi", store.ErrLiveSettingsInvalid)
	}

	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled {
		return nil, store.ErrLiveDisabled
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

	// Khusus aksi 'accept': penonton yang berstatus 'invited' boleh menyetujui undangannya sendiri.
	if action == "accept" {
		if actorID != targetUserID {
			return nil, store.ErrLiveForbidden
		}
		if !cfg.StageGuestEnabled {
			return nil, store.ErrLiveStageDisabled
		}
		existing, err := s.liveStore.GetStageParticipant(ctx, liveID, targetUserID)
		if err != nil {
			return nil, err
		}
		if existing == nil || existing.State != store.LiveStageInvited {
			return nil, store.ErrLiveForbidden
		}
		// Verifikasi ulang kelayakan (keanggotaan grup, tidak di-kick, tiket live berbayar) saat menerima undangan (MED-08).
		targetRole, rErr := s.groupStore.GetUserRoleInGroup(sess.GroupID, targetUserID)
		if rErr != nil || strings.TrimSpace(targetRole) == "" {
			return nil, store.ErrLiveForbidden
		}
		banType, bErr := s.liveStore.GetBanType(ctx, liveID, targetUserID)
		if bErr != nil {
			return nil, bErr
		}
		if banType == store.LiveBanKick {
			return nil, store.ErrLiveBanned
		}
		if sess.IsPaid && targetUserID != sess.CreatorID {
			hasTicket, tErr := s.liveStore.HasTicket(ctx, liveID, targetUserID)
			if tErr != nil {
				return nil, tErr
			}
			if !hasTicket {
				return nil, store.ErrLiveTicketRequired
			}
		}
		return s.promoteToStage(ctx, sess, targetUserID)
	}

	// Seluruh aksi manajemen panggung lainnya hanya boleh oleh Host atau Creator pemilik grup.
	if actorID != sess.HostUserID && actorID != sess.CreatorID {
		return nil, store.ErrLiveForbidden
	}
	if targetUserID == sess.HostUserID {
		return nil, fmt.Errorf("%w: host utama tidak dapat diubah status panggungnya", store.ErrLiveSettingsInvalid)
	}

	// Target harus anggota grup & belum di-kick.
	targetRole, err := s.groupStore.GetUserRoleInGroup(sess.GroupID, targetUserID)
	if err != nil || strings.TrimSpace(targetRole) == "" {
		return nil, store.ErrLiveForbidden
	}
	banType, err := s.liveStore.GetBanType(ctx, liveID, targetUserID)
	if err != nil {
		return nil, err
	}
	if banType == store.LiveBanKick && (action == "invite" || action == "approve") {
		return nil, store.ErrLiveBanned
	}
	if sess.IsPaid && targetUserID != sess.CreatorID && (action == "invite" || action == "approve") {
		hasTicket, err := s.liveStore.HasTicket(ctx, liveID, targetUserID)
		if err != nil {
			return nil, err
		}
		if !hasTicket {
			return nil, store.ErrLiveTicketRequired
		}
	}

	switch action {
	case "invite":
		if !cfg.StageGuestEnabled {
			return nil, store.ErrLiveStageDisabled
		}
		onStageCount, err := s.liveStore.CountOnStage(ctx, liveID)
		if err != nil {
			return nil, err
		}
		if onStageCount >= sess.MaxStageGuests {
			return nil, store.ErrLiveStageFull
		}
		p, err := s.liveStore.UpsertStageParticipant(ctx, liveID, targetUserID, store.LiveStageInvited, false)
		if err != nil {
			return nil, err
		}
		s.emitStageUpdate(sess, p, "invite")
		return p, nil

	case "approve":
		if !cfg.StageGuestEnabled {
			return nil, store.ErrLiveStageDisabled
		}
		return s.promoteToStage(ctx, sess, targetUserID)

	case "reject":
		p, err := s.liveStore.UpsertStageParticipant(ctx, liveID, targetUserID, store.LiveStageRemoved, false)
		if err != nil {
			return nil, err
		}
		s.emitStageUpdate(sess, p, "reject")
		return p, nil

	case "remove":
		p, err := s.liveStore.UpsertStageParticipant(ctx, liveID, targetUserID, store.LiveStageRemoved, false)
		if err != nil {
			return nil, err
		}
		if s.provider != nil && s.provider.Configured() {
			if pErr := s.provider.UpdateParticipantPermissions(ctx, sess.MediaRoomName, targetUserID, false); pErr != nil {
				log.Printf("⚠️ [Live] gagal revoke publish panggung (%s/%s): %v", liveID, targetUserID, pErr)
			}
		}
		s.emitStageUpdate(sess, p, "remove")
		return p, nil

	case "mute", "unmute":
		existing, err := s.liveStore.GetStageParticipant(ctx, liveID, targetUserID)
		if err != nil {
			return nil, err
		}
		if existing == nil || existing.State != store.LiveStageOnStage {
			return nil, store.ErrLiveNotFound
		}
		muted := action == "mute"
		p, err := s.liveStore.UpsertStageParticipant(ctx, liveID, targetUserID, store.LiveStageOnStage, muted)
		if err != nil {
			return nil, err
		}
		if s.provider != nil && s.provider.Configured() {
			if pErr := s.provider.UpdateParticipantPermissions(ctx, sess.MediaRoomName, targetUserID, !muted); pErr != nil {
				log.Printf("⚠️ [Live] gagal ubah publish panggung saat %s (%s/%s): %v", action, liveID, targetUserID, pErr)
			}
		}
		s.emitStageUpdate(sess, p, action)
		return p, nil

	default:
		return nil, fmt.Errorf("%w: aksi panggung tidak dikenal", store.ErrLiveSettingsInvalid)
	}
}

func (s *Service) promoteToStage(ctx context.Context, sess *store.LiveSession, targetUserID string) (*store.LiveStageParticipant, error) {
	p, err := s.liveStore.ApproveStageParticipantAtomic(ctx, sess.ID, targetUserID, sess.MaxStageGuests)
	if err != nil {
		return nil, err
	}
	if s.provider != nil && s.provider.Configured() {
		if pErr := s.provider.UpdateParticipantPermissions(ctx, sess.MediaRoomName, targetUserID, true); pErr != nil {
			log.Printf("⚠️ [Live] gagal grant publish panggung (%s/%s): %v", sess.ID, targetUserID, pErr)
		}
	}
	s.emitStageUpdate(sess, p, "approve")
	return p, nil
}

func (s *Service) emitStageUpdate(sess *store.LiveSession, p *store.LiveStageParticipant, action string) {
	s.emit(ServiceEvent{
		Type:    EventLiveStageUpdated,
		Session: sess,
		Payload: map[string]any{
			"live_id":          sess.ID,
			"group_id":         sess.GroupID,
			"user_id":          p.UserID,
			"display_name":     s.displayNameOf(p.UserID),
			"state":            p.State,
			"is_muted_by_host": p.IsMutedByHost,
			"action":           action,
		},
	})
}

// ModerateViewer memungkinkan Host/Creator membisukan chat atau mengeluarkan (kick) penonton dari sesi Live.
func (s *Service) ModerateViewer(ctx context.Context, liveID, actorID, targetUserID, action string) error {
	action = strings.ToLower(strings.TrimSpace(action))
	targetUserID = strings.TrimSpace(targetUserID)
	if targetUserID == "" {
		return fmt.Errorf("%w: target user wajib diisi", store.ErrLiveSettingsInvalid)
	}

	sess, err := s.liveStore.GetSession(ctx, liveID)
	if err != nil {
		return err
	}
	if sess.Status == store.LiveStatusEnded || sess.EndedAt != nil {
		return store.ErrLiveAlreadyEnded
	}
	if actorID != sess.HostUserID && actorID != sess.CreatorID {
		return store.ErrLiveForbidden
	}
	// Host dan Creator pemilik grup tidak bisa dimoderasi/kick.
	if targetUserID == sess.HostUserID || targetUserID == sess.CreatorID {
		return store.ErrLiveForbidden
	}

	switch action {
	case "mute_chat":
		return s.liveStore.SetSessionBan(ctx, liveID, targetUserID, store.LiveBanMuteChat, actorID)
	case "unmute_chat":
		return s.liveStore.RemoveSessionBan(ctx, liveID, targetUserID, store.LiveBanMuteChat)
	case "kick":
		if err := s.liveStore.SetSessionBan(ctx, liveID, targetUserID, store.LiveBanKick, actorID); err != nil {
			return err
		}
		_, _ = s.liveStore.UpsertStageParticipant(ctx, liveID, targetUserID, store.LiveStageRemoved, false)
		if s.provider != nil && s.provider.Configured() {
			if rErr := s.provider.RemoveParticipant(ctx, sess.MediaRoomName, targetUserID); rErr != nil {
				log.Printf("⚠️ [Live] gagal RemoveParticipant saat kick (%s/%s): %v", liveID, targetUserID, rErr)
			}
		}
		s.emit(ServiceEvent{
			Type:    EventLiveKicked,
			Session: sess,
			Payload: map[string]any{
				"live_id":        liveID,
				"group_id":       sess.GroupID,
				"target_user_id": targetUserID,
				"kicked_by":      actorID,
			},
		})
		return nil
	default:
		return fmt.Errorf("%w: aksi moderasi tidak dikenal", store.ErrLiveSettingsInvalid)
	}
}

func (s *Service) pruneRateLimitMaps(now time.Time) {
	stageCutoff := now.Add(-stageRequestCooldown)
	rateCutoff := now.Add(-giftRateWindow)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, ts := range s.stageRequestLast {
		if ts.Before(stageCutoff) {
			delete(s.stageRequestLast, k)
		}
	}
	for k, list := range s.giftRateWindow {
		kept := list[:0]
		for _, ts := range list {
			if ts.After(rateCutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(s.giftRateWindow, k)
		} else {
			s.giftRateWindow[k] = kept
		}
	}
}

// ValidateLiveChatMessage memverifikasi izin, status mute/kick, tiket, sanitasi & panjang teks (maks 300 karakter),
// serta rate limit (maks 5 pesan valid / 10 detik + proteksi burst pra-DB) sebelum pesan live chat ephemeral disiarkan lewat WebSocket.
func (s *Service) ValidateLiveChatMessage(ctx context.Context, liveID, actorID, tenantID, content string) (*LiveChatValidationResult, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	liveID = strings.TrimPrefix(strings.TrimSpace(liveID), "live_room:")
	if liveID == "" || len(liveID) > liveIDMaxLen {
		return nil, store.ErrLiveNotFound
	}
	clean := sanitizeLiveChatContent(content)
	if clean == "" {
		return nil, fmt.Errorf("%w: pesan live chat tidak boleh kosong", store.ErrLiveSettingsInvalid)
	}
	if !s.allowLiveChatAttempt(actorID) {
		return nil, ErrLiveRateLimited
	}

	snap, err := s.liveStore.GetLiveChatAuthSnapshot(ctx, liveID, actorID)
	if err != nil {
		return nil, err
	}
	if snap.TenantID != "" && snap.TenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	if snap.Status == store.LiveStatusEnded || snap.HasEnded {
		return nil, store.ErrLiveAlreadyEnded
	}
	if snap.Status != store.LiveStatusLive {
		return nil, store.ErrLiveNotActive
	}
	if strings.TrimSpace(snap.GroupRole) == "" {
		return nil, store.ErrLiveForbidden
	}
	if snap.BanType == store.LiveBanKick {
		return nil, store.ErrLiveBanned
	}
	if snap.BanType == store.LiveBanMuteChat {
		return nil, store.ErrLiveChatMuted
	}
	if snap.IsPaid && actorID != snap.HostUserID && actorID != snap.CreatorID && !snap.HasTicket {
		return nil, store.ErrLiveTicketRequired
	}
	if !s.allowLiveChat(liveID, actorID) {
		return nil, ErrLiveRateLimited
	}

	senderName := strings.TrimSpace(snap.DisplayName)
	if senderName == "" {
		senderName = strings.TrimSpace(snap.Username)
	}
	if senderName == "" {
		senderName = actorID
	}

	return &LiveChatValidationResult{
		LiveID:     liveID,
		GroupID:    snap.GroupID,
		TenantID:   snap.TenantID,
		SenderID:   actorID,
		SenderName: senderName,
		Content:    clean,
	}, nil
}

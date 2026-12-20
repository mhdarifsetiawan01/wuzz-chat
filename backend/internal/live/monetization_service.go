package live

import (
	"context"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

var (
	// ErrLiveRateLimited dikembalikan bila pengguna melampaui batas frekuensi aksi Live (mis. kirim Gift / minta naik panggung / live chat).
	ErrLiveRateLimited = store.ErrLiveRateLimited
)

const (
	giftRateMaxCount = 10
	giftRateWindow   = 10 * time.Second
)

func (s *Service) allowGiftSend(userID string) bool {
	now := s.now()
	cutoff := now.Add(-giftRateWindow)
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.giftRateWindow[userID]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= giftRateMaxCount {
		s.giftRateWindow[userID] = kept
		return false
	}
	kept = append(kept, now)
	s.giftRateWindow[userID] = kept
	return true
}

// BuyTicket membeli tiket Live Berbayar secara atomik untuk anggota grup (hanya saat status == 'live').
func (s *Service) BuyTicket(ctx context.Context, liveID, actorID, tenantID, idemKey string) (*store.LiveTicketPurchaseResult, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled || !cfg.PaidLiveEnabled {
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

	// Wajib anggota grup (fail-closed)
	role, err := s.groupStore.GetUserRoleInGroup(sess.GroupID, actorID)
	if err != nil || strings.TrimSpace(role) == "" {
		return nil, store.ErrLiveForbidden
	}

	// Ditolak jika sudah di-kick dari sesi ini
	banType, err := s.liveStore.GetBanType(ctx, liveID, actorID)
	if err != nil {
		return nil, err
	}
	if banType == store.LiveBanKick {
		return nil, store.ErrLiveBanned
	}

	return s.liveStore.PurchaseTicket(ctx, liveID, actorID, idemKey)
}

// SendGift mengirim Gift Star secara atomik pada sesi Live aktif dan menyiarkan event live_gift_sent.
func (s *Service) SendGift(ctx context.Context, liveID, actorID, tenantID, giftCode string, quantity int, idemKey string) (*store.LiveGiftSendResult, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled || !cfg.LiveGiftsEnabled {
		return nil, store.ErrLiveDisabled
	}

	if !s.allowGiftSend(actorID) {
		return nil, ErrLiveRateLimited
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
	if actorID == sess.CreatorID || actorID == sess.HostUserID {
		return nil, store.ErrLiveSelfGift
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

	// Pada Live Berbayar, pengirim selain Host/Creator wajib memiliki tiket.
	if sess.IsPaid && actorID != sess.HostUserID && actorID != sess.CreatorID {
		hasTicket, err := s.liveStore.HasTicket(ctx, liveID, actorID)
		if err != nil {
			return nil, err
		}
		if !hasTicket {
			return nil, store.ErrLiveTicketRequired
		}
	}

	res, err := s.liveStore.SendGift(ctx, liveID, actorID, giftCode, quantity, idemKey)
	if err != nil {
		return nil, err
	}

	if !res.AlreadyProcessed {
		updatedSess, _ := s.liveStore.GetSession(ctx, liveID)
		if updatedSess == nil {
			updatedSess = sess
		}
		s.emit(ServiceEvent{
			Type:    EventLiveGiftSent,
			Session: updatedSess,
			Payload: map[string]any{
				"send_id":        res.SendID,
				"live_id":        liveID,
				"group_id":       sess.GroupID,
				"sender_user_id": actorID,
				"sender_name":    s.displayNameOf(actorID),
				"gift_id":        res.Gift.ID,
				"gift_code":      res.Gift.Code,
				"gift_name":      res.Gift.Name,
				"icon_key":       res.Gift.IconKey,
				"asset_url":      res.Gift.AssetURL,
				"animation_tier": res.Gift.AnimationTier,
				"price_stars":    res.Gift.PriceStars,
				"quantity":       res.Quantity,
				"total_stars":    res.TotalStars,
				"rules_json":     res.Gift.RulesJSON,
			},
		})
	}
	return res, nil
}

// PurchasePausedSlot membeli +N slot sesi terjeda tambahan milik Creator (100% pendapatan platform).
func (s *Service) PurchasePausedSlot(ctx context.Context, actorID, tenantID string, quantity int, idemKey string) (*store.LiveSlotPurchaseResult, error) {
	if tenantID != "" && tenantID != store.LiveTenantDefault {
		return nil, store.ErrLiveTenant
	}
	cfg, err := s.liveStore.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.LiveEnabled || !cfg.PausedSlotPurchaseEnabled {
		return nil, store.ErrLiveDisabled
	}
	return s.liveStore.PurchasePausedSlot(ctx, actorID, quantity, idemKey)
}

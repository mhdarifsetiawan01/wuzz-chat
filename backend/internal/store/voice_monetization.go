package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// VoiceTicketPurchaseResult adalah hasil transaksi atomik pembelian tiket ruang suara berbayar.
type VoiceTicketPurchaseResult struct {
	TicketID    string `json:"ticket_id"`
	RoomID      string `json:"room_id"`
	PriceStars  int    `json:"price_stars"`
	Balance     int    `json:"balance"`
	AlreadyPaid bool   `json:"already_paid"`
}

// VoiceExtendResult adalah hasil transaksi atomik perpanjangan durasi ruang suara (100% pendapatan platform).
type VoiceExtendResult struct {
	ExtensionID      string    `json:"extension_id"`
	RoomID           string    `json:"room_id"`
	AddedMinutes     int       `json:"added_minutes"`
	StarsSpent       int       `json:"stars_spent"`
	ExtendedMinutes  int       `json:"extended_minutes"`
	ScheduledEndAt   time.Time `json:"scheduled_end_at"`
	Balance          int       `json:"balance"`
	AlreadyProcessed bool      `json:"already_processed"`
}

func (s *VoiceStore) HasVoiceTicket(ctx context.Context, roomID, userID string) (bool, error) {
	var cnt int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COUNT(*) FROM voice_room_tickets WHERE room_id = ? AND user_id = ?`),
		roomID, userID).Scan(&cnt)
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// PurchaseVoiceTicket memotong saldo Star peserta secara atomik untuk membeli tiket Voice Room berbayar.
// Seluruh creator_earnings dikreditkan ke room.CreatorID pemilik grup.
func (s *VoiceStore) PurchaseVoiceTicket(ctx context.Context, roomID, userID, idemKey string) (*VoiceTicketPurchaseResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}
	ss := s.starHelper()
	key := "voice_ticket:" + userID + ":" + idemKey

	starCfg, err := ss.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, s.q(`SELECT `+voiceRoomSelectCols+` FROM voice_rooms WHERE id = ?`), roomID)
	room, err := scanVoiceRoom(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVoiceNotFound
	}
	if err != nil {
		return nil, err
	}
	if room.Status == VoiceStatusEnded || room.EndedAt != nil {
		return nil, ErrVoiceAlreadyEnded
	}
	if !room.IsPaid || room.TicketPriceStars <= 0 {
		return nil, fmt.Errorf("%w: ruang obrolan suara ini gratis", ErrVoiceSettingsInvalid)
	}
	if userID == room.HostUserID || userID == room.CreatorID {
		b, _ := ss.balance(ctx, tx, starTenantDefault, userID)
		return &VoiceTicketPurchaseResult{RoomID: roomID, PriceStars: 0, Balance: b, AlreadyPaid: true}, nil
	}

	now := s.now()
	ticketID := "vtk_" + uuid.NewString()
	res, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO voice_room_tickets (id, room_id, user_id, price_stars, ledger_id, created_at)
		VALUES (?, ?, ?, ?, '', ?)
		ON CONFLICT (room_id, user_id) DO NOTHING`),
		ticketID, roomID, userID, room.TicketPriceStars, now)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_ = tx.Rollback()
		return s.existingVoiceTicketResult(ctx, ss, roomID, userID)
	}

	ledgerID, err := ss.applySpendNoDebtTx(ctx, tx, ledgerInsert{
		tenantID:  starTenantDefault,
		userID:    userID,
		kind:      StarKindSpend,
		idemKey:   key,
		groupID:   room.GroupID,
		itemType:  StarItemVoiceTicket,
		itemID:    roomID,
		createdBy: userID,
		delta:     -room.TicketPriceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.replayVoiceTicketPurchase(ctx, ss, key, userID, roomID)
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE voice_room_tickets SET ledger_id = ? WHERE id = ?`), ledgerID, ticketID); err != nil {
		return nil, err
	}

	platformPct := s.creatorPlatformPctTx(ctx, tx, room.CreatorID, starCfg)
	gross, share := starCfg.CreatorShareMinorWithPct(room.TicketPriceStars, platformPct)
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO creator_earnings (
			id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars,
			gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, available_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		"earn_"+uuid.NewString(), starTenantDefault, room.CreatorID, room.GroupID,
		StarItemVoiceTicket, roomID, userID, ledgerID, room.TicketPriceStars,
		gross, share, starCfg.Currency, starCfg.StarValueMinor, starCfg.StoreFeePct,
		platformPct, EarningPending, now.Add(time.Duration(starCfg.HoldDays)*24*time.Hour), now,
	); err != nil {
		return nil, err
	}

	bal, err := ss.balance(ctx, tx, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &VoiceTicketPurchaseResult{
		TicketID:   ticketID,
		RoomID:     roomID,
		PriceStars: room.TicketPriceStars,
		Balance:    bal,
	}, nil
}

func (s *VoiceStore) existingVoiceTicketResult(ctx context.Context, ss *StarStore, roomID, userID string) (*VoiceTicketPurchaseResult, error) {
	var ticketID string
	var price int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id, price_stars FROM voice_room_tickets WHERE room_id = ? AND user_id = ?`), roomID, userID).Scan(&ticketID, &price)
	if err != nil {
		return nil, err
	}
	bal, err := ss.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	return &VoiceTicketPurchaseResult{
		TicketID:    ticketID,
		RoomID:      roomID,
		PriceStars:  price,
		Balance:     bal,
		AlreadyPaid: true,
	}, nil
}

func (s *VoiceStore) replayVoiceTicketPurchase(ctx context.Context, ss *StarStore, key, userID, roomID string) (*VoiceTicketPurchaseResult, error) {
	var delta int
	var itemID, itemType string
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT delta, COALESCE(item_id, ''), COALESCE(item_type, '')
		FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&delta, &itemID, &itemType)
	if err != nil {
		return nil, err
	}
	if itemType != StarItemVoiceTicket || itemID != roomID {
		return nil, ErrIdempotencyKeyMissing
	}
	return s.existingVoiceTicketResult(ctx, ss, roomID, userID)
}

// ExtendVoiceDuration memperpanjang durasi ruang suara secara atomik dengan Star (100% pendapatan platform, 0 creator_earnings).
func (s *VoiceStore) ExtendVoiceDuration(ctx context.Context, roomID, payerUserID, idemKey string, stepMinutes, priceStars, maxTotalMinutes int) (*VoiceExtendResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}
	if stepMinutes <= 0 || priceStars <= 0 {
		return nil, ErrVoiceSettingsInvalid
	}

	ss := s.starHelper()
	extIdemKey := "voice_ext:" + roomID + ":" + payerUserID + ":" + idemKey
	ledgerKey := "voice_duration_extend:" + payerUserID + ":" + idemKey

	// Cek idempotency terlebih dahulu agar replay tidak gagal meski batas total durasi sudah tercapai.
	if existing, ok, err := s.findExistingExtension(ctx, ss, extIdemKey, payerUserID); err != nil {
		return nil, err
	} else if ok {
		return existing, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	selectSQL := `SELECT ` + voiceRoomSelectCols + ` FROM voice_rooms WHERE id = ?`
	if s.driverName == "postgres" || s.driverName == "pgx" {
		selectSQL += ` FOR UPDATE`
	}
	room, err := scanVoiceRoom(tx.QueryRowContext(ctx, s.q(selectSQL), roomID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVoiceNotFound
	}
	if err != nil {
		return nil, err
	}
	if room.Status != VoiceStatusActive || room.EndedAt != nil {
		return nil, ErrVoiceAlreadyEnded
	}
	if room.BaseDurationMinutes+room.ExtendedMinutes+stepMinutes > maxTotalMinutes {
		return nil, ErrVoiceExtendCapReached
	}

	now := s.now()
	_, err = ss.applySpendNoDebtTx(ctx, tx, ledgerInsert{
		tenantID:  starTenantDefault,
		userID:    payerUserID,
		kind:      StarKindSpend,
		idemKey:   ledgerKey,
		groupID:   room.GroupID,
		itemType:  StarItemVoiceDurationExtend,
		itemID:    roomID,
		reason:    fmt.Sprintf("voice_duration_extend +%dm", stepMinutes),
		createdBy: payerUserID,
		delta:     -priceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		if existing, ok, ferr := s.findExistingExtension(ctx, ss, extIdemKey, payerUserID); ferr == nil && ok {
			return existing, nil
		}
		return nil, ErrIdempotencyKeyMissing
	}
	if err != nil {
		return nil, err
	}

	extID := "vext_" + uuid.NewString()
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO voice_room_extensions (id, room_id, payer_user_id, added_minutes, stars_spent, idempotency_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`),
		extID, roomID, payerUserID, stepMinutes, priceStars, extIdemKey, now,
	); err != nil {
		if isUniqueViolation(err) {
			_ = tx.Rollback()
			if existing, ok, ferr := s.findExistingExtension(ctx, ss, extIdemKey, payerUserID); ferr == nil && ok {
				return existing, nil
			}
		}
		return nil, err
	}

	newExtended := room.ExtendedMinutes + stepMinutes
	newEnd := room.ScheduledEndAt.Add(time.Duration(stepMinutes) * time.Minute)
	if _, err := tx.ExecContext(ctx, s.q(`
		UPDATE voice_rooms
		SET extended_minutes = ?, scheduled_end_at = ?
		WHERE id = ? AND status = 'active' AND ended_at IS NULL`),
		newExtended, newEnd, roomID,
	); err != nil {
		return nil, err
	}

	bal, err := ss.balance(ctx, tx, starTenantDefault, payerUserID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &VoiceExtendResult{
		ExtensionID:     extID,
		RoomID:          roomID,
		AddedMinutes:    stepMinutes,
		StarsSpent:      priceStars,
		ExtendedMinutes: newExtended,
		ScheduledEndAt:  newEnd.UTC(),
		Balance:         bal,
	}, nil
}

func (s *VoiceStore) findExistingExtension(ctx context.Context, ss *StarStore, extIdemKey, payerUserID string) (*VoiceExtendResult, bool, error) {
	var extID, roomID string
	var added, spent int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, room_id, added_minutes, stars_spent FROM voice_room_extensions WHERE idempotency_key = ?`),
		extIdemKey).Scan(&extID, &roomID, &added, &spent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	room, err := s.GetRoom(ctx, roomID)
	if err != nil {
		return nil, false, err
	}
	bal, err := ss.balance(ctx, s.db, starTenantDefault, payerUserID)
	if err != nil {
		return nil, false, err
	}
	return &VoiceExtendResult{
		ExtensionID:      extID,
		RoomID:           roomID,
		AddedMinutes:     added,
		StarsSpent:       spent,
		ExtendedMinutes:  room.ExtendedMinutes,
		ScheduledEndAt:   room.ScheduledEndAt.UTC(),
		Balance:          bal,
		AlreadyProcessed: true,
	}, true, nil
}

func (s *VoiceStore) creatorPlatformPctTx(ctx context.Context, tx *sql.Tx, creatorID string, st StarSettings) int {
	var customPct sql.NullInt64
	err := tx.QueryRowContext(ctx, s.q(`SELECT custom_platform_pct FROM paid_group_creators WHERE tenant_id = ? AND user_id = ?`),
		starTenantDefault, creatorID).Scan(&customPct)
	if err == nil && customPct.Valid && customPct.Int64 >= 0 && customPct.Int64 <= 90 {
		return int(customPct.Int64)
	}
	return st.PlatformPct
}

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

// LiveTicketPurchaseResult adalah hasil transaksi atomik pembelian tiket Live Berbayar.
type LiveTicketPurchaseResult struct {
	TicketID    string `json:"ticket_id"`
	LiveID      string `json:"live_id"`
	PriceStars  int    `json:"price_stars"`
	Balance     int    `json:"balance"`
	AlreadyPaid bool   `json:"already_paid"`
}

// LiveGiftSendResult adalah hasil transaksi atomik pengiriman Gift Star pada sesi Live.
type LiveGiftSendResult struct {
	SendID           string   `json:"send_id"`
	LiveID           string   `json:"live_id"`
	SenderUserID     string   `json:"sender_user_id"`
	Gift             LiveGift `json:"gift"`
	Quantity         int      `json:"quantity"`
	TotalStars       int      `json:"total_stars"`
	Balance          int      `json:"balance"`
	AlreadyProcessed bool     `json:"already_processed"`
}

// LiveSlotPurchaseResult adalah hasil pembelian kuota slot sesi Live terjeda (100% pendapatan platform).
type LiveSlotPurchaseResult struct {
	CreatorID        string `json:"creator_id"`
	Quantity         int    `json:"quantity"`
	TotalStars       int    `json:"total_stars"`
	FreeSlotLimit    int    `json:"free_slot_limit"`
	ExtraPausedSlots int    `json:"extra_paused_slots"`
	TotalSlotLimit   int    `json:"total_slot_limit"`
	Balance          int    `json:"balance"`
	AlreadyProcessed bool   `json:"already_processed"`
}

// PurchaseTicket memotong saldo Star penonton secara atomik untuk membeli tiket sesi Live Berbayar.
//
// Invarian:
//   - Hanya diizinkan saat sesi berstatus 'live' dan ended_at IS NULL (menolak paused/ended).
//   - Kunci unik (live_id, user_id) disisipkan lebih dulu sebagai pengunci konkurensi: permintaan bersamaan
//     dengan kunci idempoten berbeda tetap hanya memotong Star satu kali.
//   - 100% creator_earnings selalu dikreditkan ke creator_id pemilik grup meski Host adalah Admin.
//   - Menolak pengguna yang masih memiliki star_debts > 0 dengan ErrStarsDebt.
func (s *LiveStore) PurchaseTicket(ctx context.Context, liveID, userID, idemKey string) (*LiveTicketPurchaseResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" {
		return nil, ErrIdempotencyKeyMissing
	}
	ss := s.starHelper()
	key := "live_ticket:" + userID + ":" + idemKey

	starCfg, err := ss.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Cek utang Star (hasil voided Play Billing) sebelum belanja apapun.
	debt, err := ss.debt(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if debt > 0 {
		return nil, ErrStarsDebt
	}

	// Muat sesi di dalam transaksi.
	row := tx.QueryRowContext(ctx, s.q(`SELECT `+liveSessionSelectCols+` FROM live_sessions WHERE id = ?`), liveID)
	sess, err := scanLiveSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	if err != nil {
		return nil, err
	}
	if sess.Status == LiveStatusEnded || sess.EndedAt != nil {
		return nil, ErrLiveAlreadyEnded
	}
	if sess.Status != LiveStatusLive {
		return nil, ErrLiveNotActive
	}
	if !sess.IsPaid || sess.TicketPriceStars <= 0 {
		return nil, fmt.Errorf("%w: sesi live ini gratis dan tidak memerlukan tiket", ErrLiveSettingsInvalid)
	}
	if userID == sess.HostUserID || userID == sess.CreatorID {
		b, _ := ss.balance(ctx, tx, starTenantDefault, userID)
		return &LiveTicketPurchaseResult{LiveID: liveID, PriceStars: 0, Balance: b, AlreadyPaid: true}, nil
	}

	now := s.now()
	ticketID := "lvtk_" + uuid.NewString()

	// Sisipkan baris tiket lebih dulu (UNIQUE(live_id, user_id)) untuk mencegah double-pay lintas concurrency.
	res, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO live_session_tickets (id, live_id, user_id, price_stars, star_ledger_id, created_at)
		VALUES (?, ?, ?, ?, '', ?)
		ON CONFLICT (live_id, user_id) DO NOTHING`),
		ticketID, liveID, userID, sess.TicketPriceStars, now)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_ = tx.Rollback()
		return s.existingTicketResult(ctx, ss, liveID, userID)
	}

	// Potong saldo Star secara atomik lewat star_ledger + star_wallets.
	ledgerID, err := ss.applyLedger(ctx, tx, ledgerInsert{
		tenantID:  starTenantDefault,
		userID:    userID,
		kind:      StarKindSpend,
		idemKey:   key,
		groupID:   sess.GroupID,
		itemType:  StarItemLiveTicket,
		itemID:    liveID,
		createdBy: userID,
		delta:     -sess.TicketPriceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.replayTicketPurchase(ctx, ss, key, userID, liveID)
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`UPDATE live_session_tickets SET star_ledger_id = ? WHERE id = ?`), ledgerID, ticketID); err != nil {
		return nil, err
	}

	platformPct := s.creatorPlatformPctTx(ctx, tx, sess.CreatorID, starCfg)
	gross, share := starCfg.CreatorShareMinorWithPct(sess.TicketPriceStars, platformPct)
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO creator_earnings (
			id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars,
			gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, available_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		"earn_"+uuid.NewString(), starTenantDefault, sess.CreatorID, sess.GroupID,
		StarItemLiveTicket, liveID, userID, ledgerID, sess.TicketPriceStars,
		gross, share, starCfg.Currency, starCfg.StarValueMinor, starCfg.StoreFeePct,
		platformPct, EarningPending, now.Add(time.Duration(starCfg.HoldDays)*24*time.Hour), now,
	); err != nil {
		return nil, err
	}

	// Pastikan sesi masih berstatus 'live' saat memperbarui agregat tiket (cegah race pause/end).
	updRes, err := tx.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET total_tickets_sold = total_tickets_sold + 1, total_ticket_stars = total_ticket_stars + ?
		WHERE id = ? AND status = 'live' AND ended_at IS NULL`),
		sess.TicketPriceStars, liveID)
	if err != nil {
		return nil, err
	}
	if n, _ := updRes.RowsAffected(); n != 1 {
		return nil, ErrLiveNotActive
	}

	bal, err := ss.balance(ctx, tx, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LiveTicketPurchaseResult{
		TicketID:   ticketID,
		LiveID:     liveID,
		PriceStars: sess.TicketPriceStars,
		Balance:    bal,
	}, nil
}

func (s *LiveStore) existingTicketResult(ctx context.Context, ss *StarStore, liveID, userID string) (*LiveTicketPurchaseResult, error) {
	var ticketID string
	var price int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id, price_stars FROM live_session_tickets WHERE live_id = ? AND user_id = ?`), liveID, userID).Scan(&ticketID, &price)
	if err != nil {
		return nil, err
	}
	bal, err := ss.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	return &LiveTicketPurchaseResult{
		TicketID:    ticketID,
		LiveID:      liveID,
		PriceStars:  price,
		Balance:     bal,
		AlreadyPaid: true,
	}, nil
}

func (s *LiveStore) replayTicketPurchase(ctx context.Context, ss *StarStore, key, userID, liveID string) (*LiveTicketPurchaseResult, error) {
	var delta int
	var itemID, itemType string
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT delta, COALESCE(item_id, ''), COALESCE(item_type, '')
		FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&delta, &itemID, &itemType)
	if err != nil {
		return nil, err
	}
	if itemType != StarItemLiveTicket || itemID != liveID {
		return nil, ErrIdempotencyKeyMissing
	}
	var ticketID string
	_ = s.db.QueryRowContext(ctx, s.q(`SELECT id FROM live_session_tickets WHERE live_id = ? AND user_id = ?`), liveID, userID).Scan(&ticketID)
	bal, err := ss.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	return &LiveTicketPurchaseResult{
		TicketID:    ticketID,
		LiveID:      liveID,
		PriceStars:  -delta,
		Balance:     bal,
		AlreadyPaid: true,
	}, nil
}

// SendGift memotong saldo Star penonton secara atomik untuk mengirim Gift dari katalog dinamis live_gifts.
//
// Invarian:
//   - Wajib memakai Idempotency-Key agar retry jaringan lambat tidak memotong Star dua kali.
//   - 100% creator_earnings selalu masuk ke creator_id pemilik grup.
//   - Menolak pengguna dengan star_debts > 0 dengan ErrStarsDebt.
func (s *LiveStore) SendGift(ctx context.Context, liveID, senderID, giftCodeOrID string, quantity int, idemKey string) (*LiveGiftSendResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" {
		return nil, ErrIdempotencyKeyMissing
	}
	giftCodeOrID = strings.TrimSpace(giftCodeOrID)
	if giftCodeOrID == "" || quantity < 1 || quantity > 99 {
		return nil, ErrLiveGiftInvalid
	}

	ss := s.starHelper()
	key := "live_gift:" + senderID + ":" + idemKey

	starCfg, err := ss.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	debt, err := ss.debt(ctx, tx, senderID)
	if err != nil {
		return nil, err
	}
	if debt > 0 {
		return nil, ErrStarsDebt
	}

	row := tx.QueryRowContext(ctx, s.q(`SELECT `+liveSessionSelectCols+` FROM live_sessions WHERE id = ?`), liveID)
	sess, err := scanLiveSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveNotFound
	}
	if err != nil {
		return nil, err
	}
	if sess.Status == LiveStatusEnded || sess.EndedAt != nil {
		return nil, ErrLiveAlreadyEnded
	}
	if sess.Status != LiveStatusLive {
		return nil, ErrLiveNotActive
	}

	// Lookup katalog Gift aktif berdasarkan code atau id.
	var gift LiveGift
	err = tx.QueryRowContext(ctx, s.q(`
		SELECT id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at
		FROM live_gifts
		WHERE tenant_id = ? AND (code = ? OR id = ?) AND is_active = TRUE
		LIMIT 1`), LiveTenantDefault, giftCodeOrID, giftCodeOrID).Scan(
		&gift.ID, &gift.Code, &gift.Name, &gift.IconKey, &gift.AssetURL, &gift.AnimationTier,
		&gift.PriceStars, &gift.SortOrder, &gift.IsActive, &gift.RulesJSON, &gift.CreatedAt, &gift.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLiveGiftNotFound
	}
	if err != nil {
		return nil, err
	}

	totalStars := gift.PriceStars * quantity
	if totalStars <= 0 {
		return nil, ErrLiveGiftInvalid
	}

	now := s.now()
	ledgerID, err := ss.applyLedger(ctx, tx, ledgerInsert{
		tenantID:  starTenantDefault,
		userID:    senderID,
		kind:      StarKindSpend,
		idemKey:   key,
		groupID:   sess.GroupID,
		itemType:  StarItemLiveGift,
		itemID:    liveID,
		refID:     gift.Code,
		reason:    fmt.Sprintf("live_gift:%s x%d", gift.Code, quantity),
		createdBy: senderID,
		delta:     -totalStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.replayGiftSend(ctx, ss, key, senderID, liveID)
	}
	if err != nil {
		return nil, err
	}

	platformPct := s.creatorPlatformPctTx(ctx, tx, sess.CreatorID, starCfg)
	gross, share := starCfg.CreatorShareMinorWithPct(totalStars, platformPct)
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO creator_earnings (
			id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars,
			gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, available_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		"earn_"+uuid.NewString(), starTenantDefault, sess.CreatorID, sess.GroupID,
		StarItemLiveGift, liveID, senderID, ledgerID, totalStars,
		gross, share, starCfg.Currency, starCfg.StarValueMinor, starCfg.StoreFeePct,
		platformPct, EarningPending, now.Add(time.Duration(starCfg.HoldDays)*24*time.Hour), now,
	); err != nil {
		return nil, err
	}

	sendID := "lgft_" + uuid.NewString()
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO live_session_gifts (id, live_id, sender_user_id, gift_id, gift_code, quantity, total_stars, star_ledger_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		sendID, liveID, senderID, gift.ID, gift.Code, quantity, totalStars, ledgerID, now,
	); err != nil {
		return nil, err
	}

	updRes, err := tx.ExecContext(ctx, s.q(`
		UPDATE live_sessions
		SET total_gift_stars = total_gift_stars + ?
		WHERE id = ? AND status = 'live' AND ended_at IS NULL`),
		totalStars, liveID)
	if err != nil {
		return nil, err
	}
	if n, _ := updRes.RowsAffected(); n != 1 {
		return nil, ErrLiveNotActive
	}

	bal, err := ss.balance(ctx, tx, starTenantDefault, senderID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LiveGiftSendResult{
		SendID:       sendID,
		LiveID:       liveID,
		SenderUserID: senderID,
		Gift:         gift,
		Quantity:     quantity,
		TotalStars:   totalStars,
		Balance:      bal,
	}, nil
}

func (s *LiveStore) replayGiftSend(ctx context.Context, ss *StarStore, key, senderID, liveID string) (*LiveGiftSendResult, error) {
	var ledgerID, itemID, itemType string
	var delta int
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, delta, COALESCE(item_id, ''), COALESCE(item_type, '')
		FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&ledgerID, &delta, &itemID, &itemType)
	if err != nil {
		return nil, err
	}
	if itemType != StarItemLiveGift || itemID != liveID {
		return nil, ErrIdempotencyKeyMissing
	}

	var sendID, giftID, giftCode string
	var qty, totalStars int
	err = s.db.QueryRowContext(ctx, s.q(`
		SELECT id, gift_id, gift_code, quantity, total_stars
		FROM live_session_gifts WHERE star_ledger_id = ?`), ledgerID).Scan(&sendID, &giftID, &giftCode, &qty, &totalStars)
	if err != nil {
		return nil, err
	}
	var gift LiveGift
	_ = s.db.QueryRowContext(ctx, s.q(`
		SELECT id, code, name, icon_key, asset_url, animation_tier, price_stars, sort_order, is_active, rules_json, created_at, updated_at
		FROM live_gifts WHERE id = ?`), giftID).Scan(
		&gift.ID, &gift.Code, &gift.Name, &gift.IconKey, &gift.AssetURL, &gift.AnimationTier,
		&gift.PriceStars, &gift.SortOrder, &gift.IsActive, &gift.RulesJSON, &gift.CreatedAt, &gift.UpdatedAt,
	)
	if gift.ID == "" {
		gift.ID = giftID
		gift.Code = giftCode
	}
	bal, err := ss.balance(ctx, s.db, starTenantDefault, senderID)
	if err != nil {
		return nil, err
	}
	return &LiveGiftSendResult{
		SendID:           sendID,
		LiveID:           liveID,
		SenderUserID:     senderID,
		Gift:             gift,
		Quantity:         qty,
		TotalStars:       totalStars,
		Balance:          bal,
		AlreadyProcessed: true,
	}, nil
}

// PurchasePausedSlot memotong Star Creator untuk membeli slot sesi terjeda tambahan (100% pendapatan platform,
// tanpa baris creator_earnings).
func (s *LiveStore) PurchasePausedSlot(ctx context.Context, creatorID string, quantity int, idemKey string) (*LiveSlotPurchaseResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" {
		return nil, ErrIdempotencyKeyMissing
	}
	if quantity == 0 {
		quantity = 1
	}
	if quantity < 1 || quantity > 10 {
		return nil, fmt.Errorf("%w: jumlah slot tambahan harus 1-10", ErrLiveSettingsInvalid)
	}

	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	totalStars := cfg.ExtraPausedSlotPriceStars * quantity
	if totalStars <= 0 {
		return nil, ErrLiveSettingsInvalid
	}

	ss := s.starHelper()
	key := "live_paused_slot:" + creatorID + ":" + idemKey

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	debt, err := ss.debt(ctx, tx, creatorID)
	if err != nil {
		return nil, err
	}
	if debt > 0 {
		return nil, ErrStarsDebt
	}

	now := s.now()
	_, err = ss.applyLedger(ctx, tx, ledgerInsert{
		tenantID:  starTenantDefault,
		userID:    creatorID,
		kind:      StarKindSpend,
		idemKey:   key,
		itemType:  StarItemLivePausedSlot,
		itemID:    creatorID,
		reason:    fmt.Sprintf("live_paused_slot x%d", quantity),
		createdBy: creatorID,
		delta:     -totalStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.replayPausedSlotPurchase(ctx, ss, cfg, key, creatorID, quantity)
	}
	if err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO live_creator_slots (tenant_id, creator_id, extra_paused_slots, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (tenant_id, creator_id) DO UPDATE
		SET extra_paused_slots = live_creator_slots.extra_paused_slots + excluded.extra_paused_slots,
		    updated_at = excluded.updated_at`),
		LiveTenantDefault, creatorID, quantity, now,
	); err != nil {
		return nil, err
	}

	var extraSlots int
	if err := tx.QueryRowContext(ctx, s.q(`SELECT extra_paused_slots FROM live_creator_slots WHERE tenant_id = ? AND creator_id = ?`),
		LiveTenantDefault, creatorID).Scan(&extraSlots); err != nil {
		return nil, err
	}
	bal, err := ss.balance(ctx, tx, starTenantDefault, creatorID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &LiveSlotPurchaseResult{
		CreatorID:        creatorID,
		Quantity:         quantity,
		TotalStars:       totalStars,
		FreeSlotLimit:    cfg.FreePausedSlotLimit,
		ExtraPausedSlots: extraSlots,
		TotalSlotLimit:   cfg.FreePausedSlotLimit + extraSlots,
		Balance:          bal,
	}, nil
}

func (s *LiveStore) replayPausedSlotPurchase(ctx context.Context, ss *StarStore, cfg LiveSettings, key, creatorID string, fallbackQty int) (*LiveSlotPurchaseResult, error) {
	var delta int
	var itemType, itemID string
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT delta, COALESCE(item_type, ''), COALESCE(item_id, '')
		FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&delta, &itemType, &itemID)
	if err != nil {
		return nil, err
	}
	if itemType != StarItemLivePausedSlot || itemID != creatorID {
		return nil, ErrIdempotencyKeyMissing
	}
	extraSlots, err := s.GetCreatorExtraPausedSlots(ctx, creatorID)
	if err != nil {
		return nil, err
	}
	bal, err := ss.balance(ctx, s.db, starTenantDefault, creatorID)
	if err != nil {
		return nil, err
	}
	qty := fallbackQty
	if cfg.ExtraPausedSlotPriceStars > 0 && -delta > 0 {
		if calc := (-delta) / cfg.ExtraPausedSlotPriceStars; calc > 0 {
			qty = calc
		}
	}
	return &LiveSlotPurchaseResult{
		CreatorID:        creatorID,
		Quantity:         qty,
		TotalStars:       -delta,
		FreeSlotLimit:    cfg.FreePausedSlotLimit,
		ExtraPausedSlots: extraSlots,
		TotalSlotLimit:   cfg.FreePausedSlotLimit + extraSlots,
		Balance:          bal,
		AlreadyProcessed: true,
	}, nil
}

func (s *LiveStore) creatorPlatformPctTx(ctx context.Context, tx *sql.Tx, creatorID string, st StarSettings) int {
	var customPct sql.NullInt64
	err := tx.QueryRowContext(ctx, s.q(`SELECT custom_platform_pct FROM paid_group_creators WHERE tenant_id = ? AND user_id = ?`),
		starTenantDefault, creatorID).Scan(&customPct)
	if err == nil && customPct.Valid && customPct.Int64 >= 0 && customPct.Int64 <= 90 {
		return int(customPct.Int64)
	}
	return st.PlatformPct
}

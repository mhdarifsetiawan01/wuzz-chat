package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Mesin Escrow Star (Opsi C) untuk grup berbayar ber-approval (dan siap untuk item_type masa depan).
//
// Urutan kunci baris deterministik di seluruh transaksi escrow (anti-deadlock Postgres):
//   1. star_escrows  2. star_wallets  3. star_debts  4. creator_earnings  5. conversation_join_requests  6. conversation_members
//
// Invarian:
//   - Partial unique index uq_star_escrows_active_buyer(group_id, buyer_id) WHERE status='held'
//     menjamin satu pembeli tidak pernah punya dua escrow aktif di grup yang sama.
//   - Semua transisi akhir (captured / released / expired / voided_cancel) memakai UPDATE bersyarat
//     WHERE id = ? AND status = 'held' sehingga hanya tepat satu pemenang pada race condition.
//   - Setiap pengembalian escrow (escrow_refund) wajib melunasi star_debts terlebih dulu (debt_repay).

// ExpiredEscrowNotice dikirim ke pemanggil worker agar pembeli diberi notifikasi pengembalian otomatis.
type ExpiredEscrowNotice struct {
	EscrowID   string
	GroupID    string
	GroupTitle string
	BuyerID    string
	Stars      int
}

// activeEscrowsForBuyer memuat escrow yang sedang ditahan milik seorang pembeli beserta total Star tertahan.
func (s *StarStore) activeEscrowsForBuyer(ctx context.Context, buyerID string) ([]StarEscrowItem, int, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT e.id, e.group_id, COALESCE(c.title, ''), e.join_request_id, e.stars, e.status, e.expires_at, e.created_at
		FROM star_escrows e LEFT JOIN conversations c ON c.id = e.group_id
		WHERE e.tenant_id = ? AND e.buyer_id = ? AND e.status = ?
		ORDER BY e.created_at DESC`), starTenantDefault, buyerID, EscrowStatusHeld)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []StarEscrowItem{}
	total := 0
	for rows.Next() {
		var it StarEscrowItem
		if err := rows.Scan(&it.ID, &it.GroupID, &it.GroupTitle, &it.JoinRequestID, &it.Stars, &it.Status, &it.ExpiresAt, &it.CreatedAt); err != nil {
			return nil, 0, err
		}
		total += it.Stars
		out = append(out, it)
	}
	return out, total, rows.Err()
}

// ActiveEscrowForGroupBuyer mengembalikan escrow aktif (bila ada) untuk sepasang (groupID, buyerID).
func (s *StarStore) ActiveEscrowForGroupBuyer(ctx context.Context, groupID, buyerID string) (*StarEscrowItem, error) {
	var it StarEscrowItem
	err := s.db.QueryRowContext(ctx, s.q(`SELECT e.id, e.group_id, COALESCE(c.title, ''), e.join_request_id, e.stars, e.status, e.expires_at, e.created_at
		FROM star_escrows e LEFT JOIN conversations c ON c.id = e.group_id
		WHERE e.tenant_id = ? AND e.group_id = ? AND e.buyer_id = ? AND e.status = ?`),
		starTenantDefault, groupID, buyerID, EscrowStatusHeld).
		Scan(&it.ID, &it.GroupID, &it.GroupTitle, &it.JoinRequestID, &it.Stars, &it.Status, &it.ExpiresAt, &it.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &it, err
}

// ActiveEscrowCountForGroup mengembalikan jumlah escrow yang masih ditahan pada sebuah grup.
func (s *StarStore) ActiveEscrowCountForGroup(ctx context.Context, groupID string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(1) FROM star_escrows WHERE group_id = ? AND status = ?`),
		groupID, EscrowStatusHeld).Scan(&n)
	return n, err
}

// holdEscrowForGroup menahan Star pembeli di star_escrows dan membuat/mengaktifkan conversation_join_requests
// dalam satu transaksi atomik.
func (s *StarStore) holdEscrowForGroup(ctx context.Context, g *inviteGroup, linkID string, paid *PaidGroupInfo, settings StarSettings, userID, idemKey string) (*PurchaseResult, error) {
	// Cek sudah anggota atau masih dalam cooldown penolakan / batas antrean sebelum membuka transaksi.
	role, err := s.invites.roleIn(ctx, g.id, userID)
	if err != nil {
		return nil, err
	}
	if role != "" {
		b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
		return &PurchaseResult{GroupID: g.id, Status: InviteStatusMember, Balance: b, AlreadyPaid: true}, nil
	}

	key := "escrow_hold:" + userID + ":" + idemKey
	// Replay idempoten bila kunci sama sudah berhasil menahan escrow.
	if replay, ok := s.replayEscrowHold(ctx, key, userID, g.id); ok {
		return replay, nil
	}
	// Bila user sudah punya escrow aktif pada grup ini (kunci idempoten berbeda): kembalikan status pending tanpa potong ganda.
	if existing, err := s.ActiveEscrowForGroupBuyer(ctx, g.id, userID); err == nil && existing != nil {
		b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
		exp := existing.ExpiresAt
		return &PurchaseResult{
			GroupID: g.id, Status: InviteStatusPending, StarsPaid: existing.Stars,
			Balance: b, EscrowID: existing.ID, ExpiresAt: &exp, AlreadyPaid: true,
		}, nil
	}

	// Cek cooldown & batas antrean pending.
	row, err := s.invites.requestRow(ctx, g.id, userID)
	if err != nil {
		return nil, err
	}
	if left := s.invites.cooldownLeft(row); left > 0 {
		return nil, &RejoinCooldownError{RetryAfter: left}
	}
	var pending int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(*) FROM conversation_join_requests WHERE conversation_id = ? AND status = 'pending'`),
		g.id).Scan(&pending); err != nil {
		return nil, err
	}
	if pending >= InviteMaxPendingPerGroup {
		return nil, ErrTooManyPending
	}

	platformPct := s.creatorPlatformPct(ctx, paid.CreatorID, settings)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	expiresAt := now.Add(time.Duration(settings.EscrowExpireDays) * 24 * time.Hour)

	// Pastikan user belum masuk anggota di antara pemeriksaan dan transaksi.
	var alreadyRole string
	if err := tx.QueryRowContext(ctx, s.q(`SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`),
		g.id, userID).Scan(&alreadyRole); err == nil && alreadyRole != "" {
		_ = tx.Rollback()
		b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
		return &PurchaseResult{GroupID: g.id, Status: InviteStatusMember, Balance: b, AlreadyPaid: true}, nil
	}

	// 1. Potong dompet pembeli ke ledger escrow_hold + pastikan star_debts == 0 secara atomik.
	ledgerID, err := s.applySpendNoDebtTx(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: userID, kind: StarKindEscrowHold,
		idemKey: key, groupID: g.id, itemType: StarItemGroupAccess, itemID: g.id,
		reason: "Star ditahan sementara menunggu persetujuan admin grup", createdBy: userID, delta: -paid.PriceStars,
	}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		if replay, ok := s.replayEscrowHold(ctx, key, userID, g.id); ok {
			return replay, nil
		}
		return nil, ErrIdempotencyKeyMissing
	}
	if err != nil {
		return nil, err
	}

	// 2. Buat atau aktifkan baris conversation_join_requests.
	var reqID string
	var linkArg any
	if linkID != "" {
		linkArg = linkID
	}
	if row != nil {
		reqID = row.id
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE conversation_join_requests
			SET status = 'pending', reviewed_by = '', invite_link_id = ?, created_at = ?, updated_at = ?
			WHERE id = ?`), linkArg, now, now, reqID); err != nil {
			return nil, err
		}
	} else {
		reqID = "req_" + uuid.New().String()
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO conversation_join_requests
			(id, conversation_id, user_id, status, reviewed_by, invite_link_id, created_at, updated_at)
			VALUES (?, ?, ?, 'pending', '', ?, ?, ?)`), reqID, g.id, userID, linkArg, now, now); err != nil {
			if isUniqueViolation(err) {
				_ = tx.Rollback()
				if existing, eerr := s.ActiveEscrowForGroupBuyer(ctx, g.id, userID); eerr == nil && existing != nil {
					b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
					exp := existing.ExpiresAt
					return &PurchaseResult{
						GroupID: g.id, Status: InviteStatusPending, StarsPaid: existing.Stars,
						Balance: b, EscrowID: existing.ID, ExpiresAt: &exp, AlreadyPaid: true,
					}, nil
				}
			}
			return nil, err
		}
	}

	// 3. Sisipkan baris star_escrows (indeks unik parsial uq_star_escrows_active_buyer mencegah double-escrow).
	escrowID := "esc_" + uuid.New().String()
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_escrows
		(id, tenant_id, item_type, item_id, group_id, creator_id, buyer_id, join_request_id, stars, hold_ledger_id,
		status, star_value_minor, store_fee_pct, platform_pct, currency, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		escrowID, starTenantDefault, StarItemGroupAccess, g.id, g.id, paid.CreatorID, userID, reqID,
		paid.PriceStars, ledgerID, EscrowStatusHeld, settings.StarValueMinor, settings.StoreFeePct,
		platformPct, settings.Currency, expiresAt, now); err != nil {
		if isUniqueViolation(err) {
			_ = tx.Rollback()
			if existing, eerr := s.ActiveEscrowForGroupBuyer(ctx, g.id, userID); eerr == nil && existing != nil {
				b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
				exp := existing.ExpiresAt
				return &PurchaseResult{
					GroupID: g.id, Status: InviteStatusPending, StarsPaid: existing.Stars,
					Balance: b, EscrowID: existing.ID, ExpiresAt: &exp, AlreadyPaid: true,
				}, nil
			}
		}
		return nil, err
	}

	b, err := s.balance(ctx, tx, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &PurchaseResult{
		GroupID: g.id, Status: InviteStatusPending, StarsPaid: paid.PriceStars,
		Balance: b, EscrowID: escrowID, ExpiresAt: &expiresAt, CreatedRequest: true,
	}, nil
}

func (s *StarStore) replayEscrowHold(ctx context.Context, key, userID, groupID string) (*PurchaseResult, bool) {
	var ledgerID, ledgerGroup string
	var delta int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id, delta, COALESCE(group_id, '') FROM star_ledger WHERE idempotency_key = ?`), key).
		Scan(&ledgerID, &delta, &ledgerGroup)
	if err != nil || ledgerGroup != groupID {
		return nil, false
	}
	var escrowID, status string
	var expiresAt time.Time
	err = s.db.QueryRowContext(ctx, s.q(`SELECT id, status, expires_at FROM star_escrows WHERE hold_ledger_id = ?`), ledgerID).
		Scan(&escrowID, &status, &expiresAt)
	if err != nil {
		return nil, false
	}
	b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
	st := InviteStatusPending
	if status == EscrowStatusCaptured {
		st = InviteStatusMember
	}
	return &PurchaseResult{
		GroupID: groupID, Status: st, StarsPaid: -delta, Balance: b,
		EscrowID: escrowID, ExpiresAt: &expiresAt, AlreadyPaid: true,
	}, true
}

// CaptureEscrowForJoinRequestTx dipanggil di dalam transaksi persetujuan admin (InviteLinkStore.Respond).
// Bila tidak ada escrow held untuk requestID ini, langsung kembali nil (request gratis biasa).
func (s *StarStore) CaptureEscrowForJoinRequestTx(ctx context.Context, tx *sql.Tx, joinRequestID, actorID string, now time.Time) (bool, error) {
	var eID, groupID, creatorID, buyerID, holdLedgerID, currency, itemType, itemID string
	var stars, storeFeePct, platformPct int
	var starVal int64
	err := tx.QueryRowContext(ctx, s.q(`SELECT id, group_id, creator_id, buyer_id, hold_ledger_id, stars,
		star_value_minor, store_fee_pct, platform_pct, currency, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		FROM star_escrows WHERE join_request_id = ? AND status = ?`), joinRequestID, EscrowStatusHeld).
		Scan(&eID, &groupID, &creatorID, &buyerID, &holdLedgerID, &stars, &starVal, &storeFeePct, &platformPct, &currency, &itemType, &itemID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Klaim eksklusif baris escrow (mencegah balapan dengan cancel/expire).
	res, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET status = ?, resolved_at = ?, resolved_by = ?, resolve_reason = ?
		WHERE id = ? AND status = ?`), EscrowStatusCaptured, now, actorID, "permohonan disetujui admin", eID, EscrowStatusHeld)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, ErrJoinRequestProcessed
	}

	st, err := s.GetSettings(ctx)
	if err != nil {
		return false, err
	}
	gross := int64(stars) * starVal
	share := gross * int64(100-storeFeePct) * int64(100-platformPct) / 10000
	earnID := "earn_" + uuid.New().String()
	if itemID == "" {
		itemID = groupID
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO creator_earnings (id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars,
		gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, available_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
		earnID, starTenantDefault, creatorID, groupID, itemType, itemID, buyerID, holdLedgerID, stars,
		gross, share, currency, starVal, storeFeePct, platformPct, EarningPending,
		now.Add(time.Duration(st.HoldDays)*24*time.Hour), now); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET earning_id = ? WHERE id = ?`), earnID, eID); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO paid_group_access (group_id, user_id, ledger_id, stars_paid, created_at)
		VALUES (?, ?, ?, ?, ?)`), groupID, buyerID, holdLedgerID, stars, now); err != nil {
		return false, err
	}
	return true, nil
}

// ReleaseEscrowForJoinRequestTx melepaskan escrow saat permohonan ditolak atau dibatalkan, mengembalikan Star ke
// dompet pembeli, dan melunasi star_debts terlebih dulu bila pembeli punya utang (anti-eksploitasi refund Play).
func (s *StarStore) ReleaseEscrowForJoinRequestTx(ctx context.Context, tx *sql.Tx, joinRequestID, nextStatus, actorID, reason string, now time.Time) (int, error) {
	var eID, groupID, buyerID, itemType, itemID string
	var stars int
	err := tx.QueryRowContext(ctx, s.q(`SELECT id, group_id, buyer_id, stars, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		FROM star_escrows WHERE join_request_id = ? AND status = ?`), joinRequestID, EscrowStatusHeld).
		Scan(&eID, &groupID, &buyerID, &stars, &itemType, &itemID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return s.releaseEscrowRowTx(ctx, tx, eID, groupID, buyerID, itemType, itemID, stars, nextStatus, actorID, reason, now)
}

func (s *StarStore) releaseEscrowRowTx(ctx context.Context, tx *sql.Tx, eID, groupID, buyerID, itemType, itemID string, stars int, nextStatus, actorID, reason string, now time.Time) (int, error) {
	res, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET status = ?, resolved_at = ?, resolved_by = ?, resolve_reason = ?
		WHERE id = ? AND status = ?`), nextStatus, now, actorID, reason, eID, EscrowStatusHeld)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrEscrowAlreadyResolved
	}
	if itemID == "" {
		itemID = groupID
	}
	refundLedgerID, err := s.applyLedger(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: buyerID, kind: StarKindEscrowRefund,
		idemKey: "escrow_refund:" + eID, groupID: groupID, itemType: itemType, itemID: itemID,
		refID: eID, reason: reason, createdBy: actorID, delta: stars,
	}, now)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET refund_ledger_id = ? WHERE id = ?`), refundLedgerID, eID); err != nil {
		return 0, err
	}
	// Wajib melunasi star_debts terlebih dulu bila pembeli punya utang dari pembatalan Google Play.
	if err := s.repayDebtTx(ctx, tx, buyerID, stars, "debt_repay:escrow:"+eID, eID, now); err != nil {
		return 0, err
	}
	return stars, nil
}

// repayDebtTx memotong saldo untuk melunasi star_debts (maksimal sebesar availableAmount) dalam transaksi yang sama.
func (s *StarStore) repayDebtTx(ctx context.Context, tx *sql.Tx, userID string, availableAmount int, idemKey, refID string, now time.Time) error {
	_, err := s.repayDebtWithActorTx(ctx, tx, userID, availableAmount, idemKey, refID, "system", now)
	return err
}

// repayDebtWithActorTx mengunci baris star_debts (FOR UPDATE di Postgres) lalu melunasi utang secara atomik
// (guard amount >= pay) agar dua pelunasan paralel (mis. top-up ganda atau top-up + refund escrow) tidak pernah
// memotong utang dua kali atau gagal melanggar CHECK (amount >= 0). Mengembalikan sisa utang setelah pelunasan.
func (s *StarStore) repayDebtWithActorTx(ctx context.Context, tx *sql.Tx, userID string, availableAmount int, idemKey, refID, createdBy string, now time.Time) (int, error) {
	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE"
	}
	var debt int
	err := tx.QueryRowContext(ctx, s.q(`SELECT amount FROM star_debts WHERE tenant_id = ? AND user_id = ?`+lockClause),
		starTenantDefault, userID).Scan(&debt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if debt <= 0 || availableAmount <= 0 {
		return debt, nil
	}
	pay := min(debt, availableAmount)
	if _, err := s.applyLedger(ctx, tx, ledgerInsert{
		tenantID: starTenantDefault, userID: userID, kind: StarKindDebtRepay,
		idemKey: idemKey, refID: refID, reason: "pelunasan Star dari pembelian yang dibatalkan",
		createdBy: createdBy, delta: -pay,
	}, now); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, s.q(`UPDATE star_debts SET amount = amount - ?, updated_at = ?
		WHERE tenant_id = ? AND user_id = ? AND amount >= ?`), pay, now, starTenantDefault, userID, pay)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, errors.New("gagal memperbarui utang Star secara atomik")
	}
	return debt - pay, nil
}

// refundCreatorHeldEscrowsTx melepaskan semua escrow held pada seluruh grup milik creator (dipakai blokir darurat admin).
func (s *StarStore) refundCreatorHeldEscrowsTx(ctx context.Context, tx *sql.Tx, creatorID, actorID, reason string, now time.Time) (int, error) {
	type escRow struct {
		id, groupID, buyerID, joinReqID, itemType, itemID string
		stars                                             int
	}
	rows, err := tx.QueryContext(ctx, s.q(`SELECT id, group_id, buyer_id, join_request_id, stars, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		FROM star_escrows WHERE tenant_id = ? AND creator_id = ? AND status = ?`),
		starTenantDefault, creatorID, EscrowStatusHeld)
	if err != nil {
		return 0, err
	}
	var list []escRow
	for rows.Next() {
		var r escRow
		if err := rows.Scan(&r.id, &r.groupID, &r.buyerID, &r.joinReqID, &r.stars, &r.itemType, &r.itemID); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	count := 0
	for _, r := range list {
		if _, err := s.releaseEscrowRowTx(ctx, tx, r.id, r.groupID, r.buyerID, r.itemType, r.itemID, r.stars, EscrowStatusReleased, actorID, reason, now); err != nil {
			if errors.Is(err, ErrEscrowAlreadyResolved) {
				continue
			}
			return count, err
		}
		if r.joinReqID != "" {
			_, _ = tx.ExecContext(ctx, s.q(`UPDATE conversation_join_requests SET status = 'cancelled', updated_at = ? WHERE id = ? AND status = 'pending'`), now, r.joinReqID)
		}
		count++
	}
	return count, nil
}

// ExpireEscrowsBatch memproses hingga `limit` escrow held yang telah melewati expires_at,
// mengembalikan Star penuh ke pembeli (+ debt_repay) dan menandai join_request sebagai expired.
func (s *StarStore) ExpireEscrowsBatch(ctx context.Context, limit int) ([]ExpiredEscrowNotice, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	now := s.now()

	// Ambil kandidat ID terlebih dulu, lalu proses tiap escrow dalam transaksi terisolasi (mencegah lock panjang).
	// Escrow verified_badge dikelola oleh VerificationStore.ExpireOverdueApplicationsBatch agar status aplikasi & audit ikut tersinkron.
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT id FROM star_escrows WHERE status = ? AND expires_at <= ? AND COALESCE(item_type, 'group_access') <> ? ORDER BY expires_at ASC LIMIT ?`),
		EscrowStatusHeld, now, StarItemVerifiedBadge, limit)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	notices := make([]ExpiredEscrowNotice, 0, len(ids))
	for _, id := range ids {
		notice, ok, err := s.expireSingleEscrow(ctx, id, now)
		if err != nil {
			return notices, err
		}
		if ok {
			notices = append(notices, notice)
		}
	}
	return notices, nil
}

func (s *StarStore) expireSingleEscrow(ctx context.Context, escrowID string, now time.Time) (ExpiredEscrowNotice, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ExpiredEscrowNotice{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE SKIP LOCKED"
	}
	var groupID, buyerID, joinReqID, itemType, itemID string
	var stars int
	err = tx.QueryRowContext(ctx, s.q(`SELECT group_id, buyer_id, join_request_id, stars, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		FROM star_escrows WHERE id = ? AND status = ? AND expires_at <= ?`+lockClause),
		escrowID, EscrowStatusHeld, now).Scan(&groupID, &buyerID, &joinReqID, &stars, &itemType, &itemID)
	if errors.Is(err, sql.ErrNoRows) {
		return ExpiredEscrowNotice{}, false, nil
	}
	if err != nil {
		return ExpiredEscrowNotice{}, false, err
	}
	if _, err := s.releaseEscrowRowTx(ctx, tx, escrowID, groupID, buyerID, itemType, itemID, stars, EscrowStatusExpired, "system", "permohonan gabung kedaluwarsa (tidak ditanggapi admin)", now); err != nil {
		if errors.Is(err, ErrEscrowAlreadyResolved) {
			return ExpiredEscrowNotice{}, false, nil
		}
		return ExpiredEscrowNotice{}, false, err
	}
	if joinReqID != "" {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE conversation_join_requests SET status = 'expired', updated_at = ? WHERE id = ? AND status = 'pending'`), now, joinReqID); err != nil {
			return ExpiredEscrowNotice{}, false, err
		}
	}
	var title string
	_ = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(title, '') FROM conversations WHERE id = ?`), groupID).Scan(&title)
	if err := tx.Commit(); err != nil {
		return ExpiredEscrowNotice{}, false, err
	}
	return ExpiredEscrowNotice{EscrowID: escrowID, GroupID: groupID, GroupTitle: title, BuyerID: buyerID, Stars: stars}, true, nil
}

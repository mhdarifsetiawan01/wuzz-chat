package store

// Pembelian Star lewat Google Play (V2 Tahap 2b, docs/plans/backlog/STARS_PLAY_BILLING.md).
//
// Invarian tambahan:
//   - Satu token pembelian Play = satu baris play_purchases (PK token_hash) = paling banyak satu kredit dan satu
//     pembalikan. Token milik pengguna lain ditolak.
//   - Pembalikan (voided) mengurangi saldo paling banyak sampai 0; sisanya menjadi utang Star (star_debts). Selama
//     utang > 0 belanja Star ditolak; kredit pembelian berikutnya melunasi utang lebih dulu (entri debt_repay).
//   - Saldo tetap tidak pernah negatif.

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	StarKindReversal  = "reversal"   // pembelian Play dibatalkan/direfund Google
	StarKindDebtRepay = "debt_repay" // pelunasan utang Star dari kredit pembelian

	PlayStateCredited = "credited"
	PlayStateVoided   = "voided"

	playVoidedCursorKey = "play_voided_cursor_ms"
	playProductPrefix   = "star_"
)

var (
	ErrPlayPurchaseOtherUser = errors.New("pembelian ini milik akun lain")
	ErrPlayUnknownProduct    = errors.New("produk Star tidak dikenal")
	ErrStarsDebt             = errors.New("ada utang Star dari pembelian yang dibatalkan")
)

// PlayProductID mengembalikan ID produk Play untuk paket berisi n Star ("star_50"). ID produk permanen di Play Console.
func PlayProductID(stars int) string { return playProductPrefix + strconv.Itoa(stars) }

// PlayProductStars memetakan ID produk ke jumlah Star bila paketnya terdaftar di pengaturan.
func (st StarSettings) PlayProductStars(productID string) (int, bool) {
	if !strings.HasPrefix(productID, playProductPrefix) {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(productID, playProductPrefix))
	if err != nil {
		return 0, false
	}
	if slices.Contains(st.Packages, n) {
		return n, true
	}
	return 0, false
}

// PlayProductStarsWithExtras memetakan ID produk Play reguler (star_<N>) maupun SKU tambahan
// seperti paket khusus verifikasi (mis. star_verified_30d) ke jumlah Star.
func (st StarSettings) PlayProductStarsWithExtras(productID string, extras map[string]int) (int, bool) {
	if n, ok := st.PlayProductStars(productID); ok {
		return n, true
	}
	pid := strings.TrimSpace(productID)
	if pid != "" && len(extras) > 0 {
		if n, ok := extras[pid]; ok && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// PlayPurchase adalah satu pembelian Star lewat Play.
type PlayPurchase struct {
	TokenHash        string     `json:"token_hash"`
	PurchaseToken    string     `json:"-"`
	OrderID          string     `json:"order_id"`
	ProductID        string     `json:"product_id"`
	UserID           string     `json:"user_id"`
	Stars            int        `json:"stars"`
	State            string     `json:"state"`
	Consumed         bool       `json:"consumed"`
	IsTest           bool       `json:"is_test"`
	PurchaseTime     *time.Time `json:"purchase_time,omitempty"`
	LedgerID         string     `json:"ledger_id"`
	ReversalLedgerID string     `json:"reversal_ledger_id,omitempty"`
	VoidedReason     int        `json:"voided_reason"`
	CreatedAt        time.Time  `json:"created_at"`
}

// PlayCreditInput adalah pembelian yang sudah diverifikasi ke Google dan siap dikreditkan.
type PlayCreditInput struct {
	UserID, TokenHash, PurchaseToken, OrderID, ProductID string
	Stars                                                int
	IsTest                                               bool
	PurchaseTime                                         time.Time
}

// PlayCreditResult adalah hasil kredit.
type PlayCreditResult struct {
	Purchase        *PlayPurchase
	StarsAdded      int
	Balance         int
	Debt            int
	AlreadyCredited bool
}

const playPurchaseCols = `token_hash, purchase_token, order_id, product_id, user_id, stars, state, consumed, is_test,
	purchase_time, ledger_id, reversal_ledger_id, voided_reason, created_at`

func scanPlayPurchase(sc interface{ Scan(...any) error }) (*PlayPurchase, error) {
	var p PlayPurchase
	var pt sql.NullTime
	if err := sc.Scan(&p.TokenHash, &p.PurchaseToken, &p.OrderID, &p.ProductID, &p.UserID, &p.Stars, &p.State, &p.Consumed,
		&p.IsTest, &pt, &p.LedgerID, &p.ReversalLedgerID, &p.VoidedReason, &p.CreatedAt); err != nil {
		return nil, err
	}
	if pt.Valid {
		t := pt.Time
		p.PurchaseTime = &t
	}
	return &p, nil
}

// PlayPurchaseByHash mengembalikan pembelian berdasarkan hash token, atau (nil, nil) bila belum ada.
func (s *StarStore) PlayPurchaseByHash(ctx context.Context, tokenHash string) (*PlayPurchase, error) {
	p, err := scanPlayPurchase(s.db.QueryRowContext(ctx, s.q(`SELECT `+playPurchaseCols+` FROM play_purchases WHERE token_hash = ?`), tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (s *StarStore) debt(ctx context.Context, ex starQueryer, userID string) (int, error) {
	var d int
	err := ex.QueryRowContext(ctx, s.q(`SELECT amount FROM star_debts WHERE tenant_id = ? AND user_id = ?`), starTenantDefault, userID).Scan(&d)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return d, err
}

// ensureNoDebtTx menolak belanja baru di dalam transaksi bila pengguna masih memiliki star_debts > 0.
// Dipanggil SETELAH applyLedger (yang sudah mengunci baris star_wallets) agar terserialisasi penuh terhadap
// VoidPlayPurchaseDetailed tanpa membalik urutan kunci deterministik (star_wallets -> star_debts).
func (s *StarStore) ensureNoDebtTx(ctx context.Context, tx *sql.Tx, userID string) error {
	debt, err := s.debt(ctx, tx, userID)
	if err != nil {
		return err
	}
	if debt > 0 {
		return ErrStarsDebt
	}
	return nil
}

// applySpendNoDebtTx memotong saldo via applyLedger lalu memastikan star_debts == 0 dalam satu transaksi
// (1 round-trip star_debts pada jalur normal, menghemat ~171ms RTT Supabase dibanding cek ganda).
// Bila saldo tidak cukup tetapi pengguna memang berutang, tetap mengembalikan ErrStarsDebt.
func (s *StarStore) applySpendNoDebtTx(ctx context.Context, tx *sql.Tx, e ledgerInsert, now time.Time) (string, error) {
	ledgerID, err := s.applyLedger(ctx, tx, e, now)
	if err != nil {
		if errors.Is(err, ErrInsufficientStars) {
			if derr := s.ensureNoDebtTx(ctx, tx, e.userID); derr != nil {
				return "", derr
			}
		}
		return "", err
	}
	if err := s.ensureNoDebtTx(ctx, tx, e.userID); err != nil {
		return "", err
	}
	return ledgerID, nil
}

// lockWalletForUpdate memastikan baris dompet tersedia lalu menguncinya (FOR UPDATE di Postgres) agar
// pembacaan saldo + pemotongan berikutnya bersifat serial terhadap transaksi belanja/kredit bersamaan.
func (s *StarStore) lockWalletForUpdate(ctx context.Context, tx *sql.Tx, tenantID, userID string, now time.Time) (int, error) {
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_wallets (tenant_id, user_id, balance, updated_at) VALUES (?, ?, 0, ?)
		ON CONFLICT (tenant_id, user_id) DO NOTHING`), tenantID, userID, now); err != nil {
		return 0, err
	}
	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE"
	}
	var b int
	err := tx.QueryRowContext(ctx, s.q(`SELECT balance FROM star_wallets WHERE tenant_id = ? AND user_id = ?`+lockClause), tenantID, userID).Scan(&b)
	return b, err
}

// Debt mengembalikan utang Star pengguna (0 bila tidak ada).
func (s *StarStore) Debt(ctx context.Context, userID string) (int, error) {
	return s.debt(ctx, s.db, userID)
}

// CreditPlayPurchase mencatat pembelian yang sudah diverifikasi lalu mengkreditkan Star, dalam satu transaksi.
// Idempoten per token: token yang sudah tercatat untuk pengguna yang sama mengembalikan hasil lama tanpa kredit baru.
func (s *StarStore) CreditPlayPurchase(ctx context.Context, in PlayCreditInput) (*PlayCreditResult, error) {
	if in.Stars < 1 || in.TokenHash == "" || in.UserID == "" {
		return nil, ErrStarInvalidAmount
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if existing, err := s.PlayPurchaseByHash(ctx, in.TokenHash); err != nil {
		return nil, err
	} else if existing != nil {
		return s.existingCredit(ctx, existing, in.UserID)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	var pt any
	if !in.PurchaseTime.IsZero() {
		pt = in.PurchaseTime.UTC()
	}
	// Baris pembelian disisipkan lebih dulu: dua permintaan bersamaan dengan token yang sama tidak bisa sama-sama
	// mengkreditkan (PK token_hash).
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO play_purchases (token_hash, purchase_token, order_id, product_id, tenant_id,
		user_id, stars, state, consumed, is_test, purchase_time, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), in.TokenHash, in.PurchaseToken, in.OrderID, in.ProductID, starTenantDefault,
		in.UserID, in.Stars, PlayStateCredited, false, in.IsTest, pt, now, now); err != nil {
		if isUniqueViolation(err) {
			_ = tx.Rollback()
			existing, rerr := s.PlayPurchaseByHash(ctx, in.TokenHash)
			if rerr != nil || existing == nil {
				return nil, err
			}
			return s.existingCredit(ctx, existing, in.UserID)
		}
		return nil, err
	}
	reason := ""
	if in.IsTest {
		reason = "pembelian uji (penguji lisensi)"
	}
	ledgerID, err := s.applyLedger(ctx, tx, ledgerInsert{tenantID: starTenantDefault, userID: in.UserID, kind: StarKindPurchase,
		idemKey: "purchase:" + in.TokenHash, refID: in.TokenHash, reason: reason, createdBy: in.UserID, delta: in.Stars}, now)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE play_purchases SET ledger_id = ? WHERE token_hash = ?`), ledgerID, in.TokenHash); err != nil {
		return nil, err
	}
	// Utang dari pembalikan sebelumnya dilunasi lebih dulu dari kredit ini (dengan lock baris star_debts FOR UPDATE).
	debt, err := s.repayDebtWithActorTx(ctx, tx, in.UserID, in.Stars, "debt_repay:"+in.TokenHash, in.TokenHash, in.UserID, now)
	if err != nil {
		return nil, err
	}
	b, err := s.balance(ctx, tx, starTenantDefault, in.UserID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p, err := s.PlayPurchaseByHash(ctx, in.TokenHash)
	if err != nil {
		return nil, err
	}
	return &PlayCreditResult{Purchase: p, StarsAdded: in.Stars, Balance: b, Debt: debt}, nil
}

func (s *StarStore) existingCredit(ctx context.Context, p *PlayPurchase, userID string) (*PlayCreditResult, error) {
	if p.UserID != userID {
		return nil, ErrPlayPurchaseOtherUser
	}
	b, err := s.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	d, err := s.debt(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	return &PlayCreditResult{Purchase: p, Balance: b, Debt: d, AlreadyCredited: true}, nil
}

// MarkPlayConsumed menandai pembelian sudah dikonsumsi di Google.
func (s *StarStore) MarkPlayConsumed(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, s.q(`UPDATE play_purchases SET consumed = ?, updated_at = ? WHERE token_hash = ?`), true, s.now(), tokenHash)
	return err
}

// PlayConsumePending mengembalikan pembelian yang sudah dikreditkan tetapi belum dikonsumsi (untuk dicoba ulang).
func (s *StarStore) PlayConsumePending(ctx context.Context, limit int) ([]PlayPurchase, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+playPurchaseCols+` FROM play_purchases
		WHERE consumed = ? AND state = ? ORDER BY created_at LIMIT ?`), false, PlayStateCredited, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlayPurchase
	for rows.Next() {
		p, err := scanPlayPurchase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// VoidKickInfo mencatat anggota yang dikeluarkan otomatis akibat pembayaran Star dibatalkan Google Play.
type VoidKickInfo struct {
	GroupID string
	UserID  string
}

// VoidPlayResult merangkum dampak 4-lapis dari pembalikan pembelian Google Play (voided).
// RevokedLiveTicket menyimpan tuple tiket live yang dicabut saat pembelian Google Play pembeli dibatalkan.
type RevokedLiveTicket struct {
	LiveID string
	UserID string
}

type VoidPlayResult struct {
	Voided                    bool
	CancelledEscrows          int
	DisputedEarnings          int
	RevokedLiveTickets        int
	RevokedLiveTicketsList    []RevokedLiveTicket
	RevokedVerificationUserID string
	RevokedProUserID          string
	Kicked                    []VoidKickInfo
}

// DisputedEarning adalah baris creator_earnings berstatus disputed untuk panel moderasi /admin/stars.
type DisputedEarning struct {
	ID            string    `json:"id"`
	CreatorID     string    `json:"creator_id"`
	CreatorName   string    `json:"creator_username"`
	BuyerID       string    `json:"buyer_id"`
	BuyerName     string    `json:"buyer_username"`
	GroupID       string    `json:"group_id"`
	GroupTitle    string    `json:"group_title"`
	ItemType      string    `json:"item_type"`
	ItemID        string    `json:"item_id"`
	Stars         int       `json:"stars"`
	AmountMinor   int64     `json:"amount_minor"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
	DisputeReason string    `json:"dispute_reason"`
	CreatedAt     time.Time `json:"created_at"`
}

// VoidPlayPurchase membalik Star sebuah pembelian yang dibatalkan Google (wrapper kompatibel mundur).
func (s *StarStore) VoidPlayPurchase(ctx context.Context, tokenHash string, voidedReason int) (bool, error) {
	res, err := s.VoidPlayPurchaseDetailed(ctx, tokenHash, voidedReason)
	return res.Voided, err
}

// VoidPlayPurchaseDetailed menjalankan pertahanan anti-fraud 4-lapis saat Google membatalkan pembelian Star:
//  1. Potong saldo dompet (reversal) hingga paling rendah 0.
//  2. Bila masih kurang: batalkan escrow 'held' milik pembeli (voided_cancel) untuk menutup kekurangan sebelum admin approve.
//  3. Catat sisa kekurangan sebagai star_debts (blokir belanja Star berikutnya).
//  4. Tandai creator_earnings 'pending' milik pembeli (LIFO hingga menutup kekurangan) menjadi 'disputed' (tutup self-dealing),
//     dan bila auto_kick_on_void=true, keluarkan pembeli otomatis dari grup berbayar terkait.
func (s *StarStore) VoidPlayPurchaseDetailed(ctx context.Context, tokenHash string, voidedReason int) (VoidPlayResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, err := s.PlayPurchaseByHash(ctx, tokenHash)
	if err != nil || p == nil || p.State == PlayStateVoided {
		return VoidPlayResult{}, err
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return VoidPlayResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return VoidPlayResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	// Klaim baris lebih dulu agar dua putaran worker bersamaan tidak membalik dua kali.
	res, err := tx.ExecContext(ctx, s.q(`UPDATE play_purchases SET state = ?, voided_reason = ?, updated_at = ?
		WHERE token_hash = ? AND state = ?`), PlayStateVoided, voidedReason, now, tokenHash, PlayStateCredited)
	if err != nil {
		return VoidPlayResult{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return VoidPlayResult{}, nil
	}

	out := VoidPlayResult{Voided: true}
	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE"
	}

	// Urutan kunci deterministik anti-deadlock: play_purchases -> star_escrows -> star_wallets -> star_debts -> creator_earnings -> conversation_join_requests -> conversation_members.
	// Kunci kandidat escrow 'held' lebih dulu SEBELUM mengunci star_wallets agar tidak terjadi AB-BA deadlock
	// dengan Respond/Cancel/ExpireEscrow yang mengunci star_escrows -> star_wallets.
	type heldRow struct {
		id, groupID, joinReqID, itemType, itemID string
		stars                                    int
	}
	rows, qerr := tx.QueryContext(ctx, s.q(`SELECT id, group_id, join_request_id, stars, COALESCE(item_type, 'group_access'), COALESCE(item_id, '')
		FROM star_escrows WHERE tenant_id = ? AND buyer_id = ? AND status = ? ORDER BY created_at DESC, id ASC`+lockClause),
		starTenantDefault, p.UserID, EscrowStatusHeld)
	if qerr != nil {
		return VoidPlayResult{}, qerr
	}
	var heldList []heldRow
	for rows.Next() {
		var r heldRow
		if serr := rows.Scan(&r.id, &r.groupID, &r.joinReqID, &r.stars, &r.itemType, &r.itemID); serr != nil {
			rows.Close()
			return VoidPlayResult{}, serr
		}
		heldList = append(heldList, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return VoidPlayResult{}, err
	}

	// Kunci baris star_wallets (FOR UPDATE di Postgres) agar pembacaan bal dan pemotongan reversal bersifat serial
	// terhadap belanja bersamaan dan tidak pernah gagal ErrInsufficientStars di bawah READ COMMITTED.
	bal, err := s.lockWalletForUpdate(ctx, tx, starTenantDefault, p.UserID, now)
	if err != nil {
		return VoidPlayResult{}, err
	}
	remaining := p.Stars
	take := min(remaining, bal)

	// Lapis 1: bila saldo tidak cukup, batalkan escrow 'held' milik pembeli (LIFO) agar Star-nya langsung ditarik balik.
	if remaining > take {
		for _, hr := range heldList {
			if remaining <= take {
				break
			}
			ures, uerr := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET status = ?, resolved_at = ?, resolved_by = 'system', resolve_reason = ?
				WHERE id = ? AND status = ?`), EscrowStatusVoidedCancel, now, "pembelian Star pembeli dibatalkan Google Play", hr.id, EscrowStatusHeld)
			if uerr != nil {
				return VoidPlayResult{}, uerr
			}
			if n, _ := ures.RowsAffected(); n != 1 {
				continue
			}
			if hr.itemID == "" {
				hr.itemID = hr.groupID
			}
			refID, lerr := s.applyLedger(ctx, tx, ledgerInsert{
				tenantID: starTenantDefault, userID: p.UserID, kind: StarKindEscrowRefund,
				idemKey: "escrow_refund:" + hr.id, groupID: hr.groupID, itemType: hr.itemType, itemID: hr.itemID,
				refID: hr.id, reason: "escrow dibatalkan otomatis akibat refund Google Play", createdBy: "system", delta: hr.stars,
			}, now)
			if lerr != nil {
				return VoidPlayResult{}, lerr
			}
			if _, err := tx.ExecContext(ctx, s.q(`UPDATE star_escrows SET refund_ledger_id = ? WHERE id = ?`), refID, hr.id); err != nil {
				return VoidPlayResult{}, err
			}
			if hr.joinReqID != "" {
				_, _ = tx.ExecContext(ctx, s.q(`UPDATE conversation_join_requests SET status = 'cancelled', updated_at = ? WHERE id = ? AND status = 'pending'`), now, hr.joinReqID)
			}
			if hr.itemType == StarItemVerifiedBadge && hr.itemID != "" {
				_, _ = tx.ExecContext(ctx, s.q(`UPDATE verification_applications
					SET status = ?, reviewed_by = 'system', review_note = ?, reviewed_at = ?, updated_at = ?
					WHERE id = ? AND status = ?`),
					VerifAppStatusCancelled, "buyer_play_voided", now, now, hr.itemID, VerifAppStatusPending)
			}
			bal += hr.stars
			take = min(remaining, bal)
			out.CancelledEscrows++
		}
	}

	ledgerID, err := s.applyLedger(ctx, tx, ledgerInsert{tenantID: starTenantDefault, userID: p.UserID, kind: StarKindReversal,
		idemKey: "reversal:" + tokenHash, refID: tokenHash, reason: "pembelian Star dibatalkan/direfund Google Play",
		createdBy: "system", delta: -take}, now)
	if err != nil {
		return VoidPlayResult{}, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE play_purchases SET reversal_ledger_id = ? WHERE token_hash = ?`), ledgerID, tokenHash); err != nil {
		return VoidPlayResult{}, err
	}

	if short := remaining - take; short > 0 {
		// Lapis 2: catat sisa kekurangan sebagai utang star_debts.
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_debts (tenant_id, user_id, amount, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET amount = star_debts.amount + excluded.amount, updated_at = excluded.updated_at`),
			starTenantDefault, p.UserID, short, now); err != nil {
			return VoidPlayResult{}, err
		}

		// Lapis 3 & 4: tandai creator_earnings 'pending' terbaru milik pembeli sebagai 'disputed' (LIFO hingga menutup short),
		// cabut tiket Live terkait, dan keluarkan otomatis dari grup berbayar terkait bila auto_kick_on_void=true.
		type earnRow struct {
			id, groupID, itemType, itemID string
			stars                         int
		}
		erows, qerr := tx.QueryContext(ctx, s.q(`SELECT id, group_id, COALESCE(item_type, 'group_access'), COALESCE(item_id, ''), stars
			FROM creator_earnings WHERE tenant_id = ? AND buyer_id = ? AND status = ?
			ORDER BY created_at DESC`+lockClause), starTenantDefault, p.UserID, EarningPending)
		if qerr != nil {
			return VoidPlayResult{}, qerr
		}
		var earns []earnRow
		for erows.Next() {
			var er earnRow
			if serr := erows.Scan(&er.id, &er.groupID, &er.itemType, &er.itemID, &er.stars); serr != nil {
				erows.Close()
				return VoidPlayResult{}, serr
			}
			earns = append(earns, er)
		}
		erows.Close()
		if err := erows.Err(); err != nil {
			return VoidPlayResult{}, err
		}
		covered := 0
		kickedGroups := map[string]bool{}
		for _, er := range earns {
			if covered >= short {
				break
			}
			ures, uerr := tx.ExecContext(ctx, s.q(`UPDATE creator_earnings SET status = ?, dispute_reason = ? WHERE id = ? AND status = ?`),
				EarningDisputed, "buyer_play_voided:"+tokenHash[:min(12, len(tokenHash))], er.id, EarningPending)
			if uerr != nil {
				return VoidPlayResult{}, uerr
			}
			if n, _ := ures.RowsAffected(); n == 1 {
				out.DisputedEarnings++
				covered += er.stars
				if er.itemType == StarItemLiveTicket && er.itemID != "" {
					tres, terr := tx.ExecContext(ctx, s.q(`DELETE FROM live_session_tickets WHERE live_id = ? AND user_id = ?`),
						er.itemID, p.UserID)
					if terr != nil {
						return VoidPlayResult{}, terr
					}
					if tn, _ := tres.RowsAffected(); tn > 0 {
						out.RevokedLiveTickets += int(tn)
						out.RevokedLiveTicketsList = append(out.RevokedLiveTicketsList, RevokedLiveTicket{
							LiveID: er.itemID,
							UserID: p.UserID,
						})
					}
				}
				if st.AutoKickOnVoid && er.itemType == StarItemGroupAccess && er.groupID != "" && !kickedGroups[er.groupID] {
					kres, kerr := tx.ExecContext(ctx, s.q(`DELETE FROM conversation_members WHERE conversation_id = ? AND user_id = ? AND role = 'member'`),
						er.groupID, p.UserID)
					if kerr != nil {
						return VoidPlayResult{}, kerr
					}
					if kn, _ := kres.RowsAffected(); kn > 0 {
						kickedGroups[er.groupID] = true
						out.Kicked = append(out.Kicked, VoidKickInfo{GroupID: er.groupID, UserID: p.UserID})
					}
				}
			}
		}

		// Lapis 4 (Verifikasi Akun): pembelian verifikasi adalah 100% pendapatan platform (0 baris creator_earnings),
		// sehingga cek langsung account_verifications dengan source = 'paid_star' saat terjadi kekurangan (short > 0).
		// Urutan lock ketat: verification_applications -> account_verifications -> users.
		var verifStatus string
		verifCheckErr := tx.QueryRowContext(ctx, s.q(`SELECT status FROM account_verifications
			WHERE user_id = ? AND source = ? AND status IN (?, ?)`),
			p.UserID, VerifSourcePaidStar, VerifStatusActive, VerifStatusPendingReReview).Scan(&verifStatus)
		if verifCheckErr != nil && !errors.Is(verifCheckErr, sql.ErrNoRows) {
			return VoidPlayResult{}, verifCheckErr
		}
		if verifCheckErr == nil {
			if _, err := tx.ExecContext(ctx, s.q(`UPDATE verification_applications
				SET status = ?, reviewed_by = 'system', review_note = ?, reviewed_at = ?, updated_at = ?
				WHERE user_id = ? AND kind = ? AND status = ?`),
				VerifAppStatusCancelled, "buyer_play_voided", now, now,
				p.UserID, VerifAppProfileReReview, VerifAppStatusPending); err != nil {
				return VoidPlayResult{}, err
			}
			vres, verr := tx.ExecContext(ctx, s.q(`UPDATE account_verifications
				SET status = ?, revoke_reason = ?, revoked_by = 'system', revoked_at = ?, updated_at = ?
				WHERE user_id = ? AND source = ? AND status IN (?, ?)`),
				VerifStatusRevoked, "buyer_play_voided", now, now,
				p.UserID, VerifSourcePaidStar, VerifStatusActive, VerifStatusPendingReReview)
			if verr != nil {
				return VoidPlayResult{}, verr
			}
			if vn, _ := vres.RowsAffected(); vn == 1 {
				if _, err := tx.ExecContext(ctx, s.q(`UPDATE users SET is_verified = ? WHERE id = ?`), false, p.UserID); err != nil {
					return VoidPlayResult{}, err
				}
				auditID := "vaud_" + uuid.New().String()
				if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO verification_audit_logs
					(id, tenant_id, target_user_id, actor_user_id, action, application_id, reason, meta_json, created_at)
					VALUES (?, ?, ?, 'system', ?, '', ?, '{}', ?)`),
					auditID, starTenantDefault, p.UserID, VerifAuditVoidedRevoke, "buyer_play_voided:"+tokenHash[:min(12, len(tokenHash))], now); err != nil {
					return VoidPlayResult{}, err
				}
				out.RevokedVerificationUserID = p.UserID
			}
		}

		// Lapis 5 (Paket PRO self-service): cabut PRO secara ATOMIK di dalam transaksi saat pembelian Play di-void.
		// Tidak pernah mencabut grant manual dari admin (hanya source star_purchase/play_purchase).
		proRes, perr := tx.ExecContext(ctx, s.q(`
			UPDATE user_entitlements
			SET status = 'revoked', note = 'buyer_play_voided', updated_at = ?
			WHERE tenant_id = 'default' AND user_id = ? AND plan = 'pro' AND status = 'active' AND source IN (?, ?)`),
			now, p.UserID, ProPayMethodStar, ProPayMethodPlay)
		if perr != nil {
			return VoidPlayResult{}, perr
		}
		if pn, _ := proRes.RowsAffected(); pn > 0 {
			_ = insertEntitlementEvent(ctx, tx, s.driverName, starTenantDefault, p.UserID, "system", "revoke", "pro", nil, "", "buyer_play_voided", now)
			if _, err := tx.ExecContext(ctx, s.q(`
				UPDATE pro_purchases
				SET status = 'revoked', revoked_at = ?, revoke_reason = 'buyer_play_voided'
				WHERE user_id = ? AND status = 'active'`),
				now, p.UserID); err != nil {
				return VoidPlayResult{}, err
			}
			out.RevokedProUserID = p.UserID
		}
	}

	if err := tx.Commit(); err != nil {
		return VoidPlayResult{}, err
	}
	return out, nil
}

// ListDisputedEarnings mengembalikan daftar creator_earnings yang berstatus disputed untuk panel /admin/stars.
func (s *StarStore) ListDisputedEarnings(ctx context.Context, tenantID string, limit int) ([]DisputedEarning, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT e.id, e.creator_id, COALESCE(uc.username, ''), e.buyer_id, COALESCE(ub.username, ''),
		e.group_id, COALESCE(c.title, ''), COALESCE(e.item_type, 'group_access'), COALESCE(e.item_id, ''),
		e.stars, e.amount_minor, e.currency, e.status, COALESCE(e.dispute_reason, ''), e.created_at
		FROM creator_earnings e
		LEFT JOIN users uc ON uc.id = e.creator_id
		LEFT JOIN users ub ON ub.id = e.buyer_id
		LEFT JOIN conversations c ON c.id = e.group_id
		WHERE e.tenant_id = ? AND e.status = ?
		ORDER BY e.created_at DESC LIMIT ?`), starTenantDefault, EarningDisputed, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DisputedEarning{}
	for rows.Next() {
		var d DisputedEarning
		if err := rows.Scan(&d.ID, &d.CreatorID, &d.CreatorName, &d.BuyerID, &d.BuyerName, &d.GroupID, &d.GroupTitle,
			&d.ItemType, &d.ItemID, &d.Stars, &d.AmountMinor, &d.Currency, &d.Status, &d.DisputeReason, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolveDisputedEarning menyelesaikan baris disputed oleh admin:
// action="reverse" -> ubah ke reversed (batal dibayar ke kreator); action="release" -> kembalikan ke pending.
func (s *StarStore) ResolveDisputedEarning(ctx context.Context, tenantID, actorID, earningID, action, reason string) error {
	if err := requireDefaultTenant(tenantID); err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrStarReasonRequired
	}
	now := s.now()
	var res sql.Result
	var err error
	switch action {
	case "reverse":
		res, err = s.db.ExecContext(ctx, s.q(`UPDATE creator_earnings SET status = ?, reversed_at = ?, dispute_reason = ?
			WHERE id = ? AND tenant_id = ? AND status = ?`),
			EarningReversed, now, "resolved_reverse("+actorID+"): "+reason, earningID, starTenantDefault, EarningDisputed)
	case "release":
		res, err = s.db.ExecContext(ctx, s.q(`UPDATE creator_earnings SET status = ?, dispute_reason = ?
			WHERE id = ? AND tenant_id = ? AND status = ?`),
			EarningPending, "resolved_release("+actorID+"): "+reason, earningID, starTenantDefault, EarningDisputed)
	default:
		return ErrStarSettingsInvalid
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrStarLedgerNotFound
	}
	return nil
}

// PlayPurchasesForUser mengembalikan pembelian Play terbaru pengguna (alat admin).
func (s *StarStore) PlayPurchasesForUser(ctx context.Context, userID string, limit int) ([]PlayPurchase, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT `+playPurchaseCols+` FROM play_purchases
		WHERE tenant_id = ? AND user_id = ? ORDER BY created_at DESC LIMIT ?`), starTenantDefault, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlayPurchase{}
	for rows.Next() {
		p, err := scanPlayPurchase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// StarDebtor adalah akun dengan utang Star (alat admin).
type StarDebtor struct {
	UserID    string    `json:"user_id"`
	Username  string    `json:"username"`
	Amount    int       `json:"amount"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ListDebtors mengembalikan akun dengan utang Star > 0.
func (s *StarStore) ListDebtors(ctx context.Context, limit int) ([]StarDebtor, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT d.user_id, COALESCE(u.username, ''), d.amount, d.updated_at
		FROM star_debts d LEFT JOIN users u ON u.id = d.user_id
		WHERE d.tenant_id = ? AND d.amount > 0 ORDER BY d.amount DESC LIMIT ?`), starTenantDefault, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StarDebtor{}
	for rows.Next() {
		var d StarDebtor
		if err := rows.Scan(&d.UserID, &d.Username, &d.Amount, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// PlayVoidedCursor mengembalikan batas waktu terakhir pemeriksaan voided (nol bila belum pernah).
func (s *StarStore) PlayVoidedCursor(ctx context.Context) (time.Time, error) {
	var v string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT setting_value FROM star_settings WHERE tenant_id = ? AND setting_key = ?`),
		starTenantDefault, playVoidedCursorKey).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	if n <= 0 {
		return time.Time{}, nil
	}
	return time.UnixMilli(n).UTC(), nil
}

// SetPlayVoidedCursor menyimpan batas waktu pemeriksaan voided berikutnya.
func (s *StarStore) SetPlayVoidedCursor(ctx context.Context, t time.Time) error {
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO star_settings (tenant_id, setting_key, setting_value, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant_id, setting_key) DO UPDATE SET setting_value = excluded.setting_value,
		updated_at = excluded.updated_at`), starTenantDefault, playVoidedCursorKey, strconv.FormatInt(t.UnixMilli(), 10), "system", s.now())
	return err
}

// AdminPlayPurchase adalah baris pembelian untuk daftar admin (dengan username pembeli).
type AdminPlayPurchase struct {
	PlayPurchase
	Username string `json:"username"`
}

// PlayPurchaseSummary meringkas pembelian non-uji dalam daftar (untuk rekonsiliasi kasar dengan laporan Play Console).
type PlayPurchaseSummary struct {
	Count       int `json:"count"`
	Stars       int `json:"stars"`
	VoidedCount int `json:"voided_count"`
	TestCount   int `json:"test_count"`
}

// ListPlayPurchases mengembalikan pembelian Play terbaru semua pengguna (alat admin). state kosong = semua;
// includeTest=false menyembunyikan pembelian penguji lisensi.
func (s *StarStore) ListPlayPurchases(ctx context.Context, state string, includeTest bool, limit int) ([]AdminPlayPurchase, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	query := `SELECT p.token_hash, p.purchase_token, p.order_id, p.product_id, p.user_id, p.stars, p.state, p.consumed, p.is_test,
		p.purchase_time, p.ledger_id, p.reversal_ledger_id, p.voided_reason, p.created_at, COALESCE(u.username, '')
		FROM play_purchases p LEFT JOIN users u ON u.id = p.user_id WHERE p.tenant_id = ?`
	args := []any{starTenantDefault}
	if state != "" {
		query += ` AND p.state = ?`
		args = append(args, state)
	}
	if !includeTest {
		query += ` AND p.is_test = ?`
		args = append(args, false)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, s.q(query+` ORDER BY p.created_at DESC LIMIT ?`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminPlayPurchase{}
	for rows.Next() {
		var a AdminPlayPurchase
		var pt sql.NullTime
		if err := rows.Scan(&a.TokenHash, &a.PurchaseToken, &a.OrderID, &a.ProductID, &a.UserID, &a.Stars, &a.State, &a.Consumed,
			&a.IsTest, &pt, &a.LedgerID, &a.ReversalLedgerID, &a.VoidedReason, &a.CreatedAt, &a.Username); err != nil {
			return nil, err
		}
		if pt.Valid {
			t := pt.Time
			a.PurchaseTime = &t
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SummarizePlayPurchases menghitung ringkasan dari daftar pembelian.
func SummarizePlayPurchases(list []AdminPlayPurchase) PlayPurchaseSummary {
	var sum PlayPurchaseSummary
	for _, p := range list {
		if p.IsTest {
			sum.TestCount++
			continue
		}
		if p.State == PlayStateVoided {
			sum.VoidedCount++
			continue
		}
		sum.Count++
		sum.Stars += p.Stars
	}
	return sum
}

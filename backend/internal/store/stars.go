package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Star & grup privat berbayar (Wuzz Chat V2 Tahap 2a, docs/plans/backlog/STARS_PAID_GROUPS.md).
//
// Invarian:
//   - star_ledger hanya ditambah (tidak pernah UPDATE/DELETE); koreksi lewat entri baru.
//   - star_wallets.balance = SUM(star_ledger.delta) per pengguna, diperbarui dalam transaksi yang sama, dan tidak pernah
//     negatif: perubahan saldo memakai UPDATE bersyarat "balance + delta >= 0" (atomik di Postgres dan SQLite).
//   - Setiap entri punya idempotency_key unik; mengulang permintaan dengan kunci yang sama tidak memotong saldo dua kali.
//   - Star yang diterima kreator disimpan sebagai uang (creator_earnings), dengan snapshot tarif per baris.
// Star hanya bisa dibelanjakan di aplikasi; tidak ada transfer antarpengguna maupun penarikan (kebijakan Play).

const (
	StarKindPurchase     = "purchase" // Tahap 2b (Play Billing)
	StarKindSpend        = "spend"
	StarKindRefund       = "refund"
	StarKindTestGrant    = "test_grant"
	StarKindAdjustment   = "adjustment"
	StarKindEscrowHold   = "escrow_hold"
	StarKindEscrowRefund = "escrow_refund"

	EarningPending  = "pending"
	EarningDisputed = "disputed"
	EarningReversed = "reversed"
	EarningPaid     = "paid" // Tahap 3

	CreatorStatusActive  = "active"
	CreatorStatusRevoked = "revoked"
	CreatorStatusBlocked = "blocked"

	StarItemGroupAccess         = "group_access"
	StarItemLiveTicket          = "live_ticket"
	StarItemLiveGift            = "live_gift"
	StarItemLivePausedSlot      = "live_paused_slot"
	StarItemVoiceTicket         = "voice_ticket"
	StarItemVoiceDurationExtend = "voice_duration_extend"

	EscrowStatusHeld         = "held"
	EscrowStatusCaptured     = "captured"
	EscrowStatusReleased     = "released"
	EscrowStatusExpired      = "expired"
	EscrowStatusVoidedCancel = "voided_cancel"

	// Mode tautan undangan grup privat (lihat InviteModeApproval).
	InviteModeDirect       = "direct"
	InviteModePaid         = "paid"
	InviteModePaidApproval = "paid_approval"

	starTenantDefault  = "default"
	starTestGrantMax   = 10000
	starHistoryLimit   = 50
	starDefaultCurrent = "IDR"
)

var (
	ErrStarsTenant           = errors.New("Star hanya tersedia untuk tenant default")
	ErrInsufficientStars     = errors.New("saldo Star tidak cukup")
	ErrPriceChanged          = errors.New("harga grup berubah")
	ErrNotPaidCreator        = errors.New("akun belum terdaftar sebagai mitra kreator")
	ErrCreatorBlocked        = errors.New("fitur grup berbayar diblokir pada akun ini")
	ErrCreatorNotEligible    = errors.New("akun belum memenuhi syarat untuk mengaktifkan grup berbayar")
	ErrPublicPaidDisabled    = errors.New("grup publik berbayar belum diaktifkan")
	ErrPaidPriceOutOfRange   = errors.New("harga di luar rentang yang diizinkan")
	ErrPaidGroupNotPrivate   = errors.New("grup berbayar harus privat")
	ErrPaidGroupPublic       = errors.New("nonaktifkan grup berbayar sebelum menjadikan grup publik")
	ErrNotGroupCreator       = errors.New("hanya pembuat grup yang dapat mengatur harga")
	ErrStarLedgerNotFound    = errors.New("entri Star tidak ditemukan")
	ErrStarAlreadyRefunded   = errors.New("pembayaran ini sudah dikembalikan")
	ErrEarningAlreadyPaid    = errors.New("Star diterima kreator sudah diselesaikan; refund ditangani manual")
	ErrStarInvalidAmount     = errors.New("jumlah Star tidak valid")
	ErrStarReasonRequired    = errors.New("alasan wajib diisi")
	ErrStarSettingsInvalid   = errors.New("pengaturan Star tidak valid")
	ErrIdempotencyKeyMissing = errors.New("Idempotency-Key wajib diisi")
	ErrEscrowNotFound        = errors.New("escrow Star tidak ditemukan")
	ErrEscrowAlreadyResolved = errors.New("escrow Star sudah diselesaikan")
)

// StarSettings adalah angka yang bisa diubah tanpa deploy (tabel star_settings).
type StarSettings struct {
	StarValueMinor          int64  `json:"star_value_minor"`
	Currency                string `json:"currency"`
	Packages                []int  `json:"packages"`
	GroupPriceMin           int    `json:"group_price_min"`
	GroupPriceMax           int    `json:"group_price_max"`
	StoreFeePct             int    `json:"store_fee_pct"`
	PlatformPct             int    `json:"platform_pct"`
	HoldDays                int    `json:"hold_days"`
	OpenCreatorsEnabled     bool   `json:"open_creators_enabled"`
	PublicPaidGroupsEnabled bool   `json:"public_paid_groups_enabled"`
	CreatorMinAccountDays   int    `json:"creator_min_account_days"`
	UnverifiedPriceMax      int    `json:"unverified_price_max"`
	EscrowExpireDays        int    `json:"escrow_expire_days"`
	AutoKickOnVoid          bool   `json:"auto_kick_on_void"`
}

func DefaultStarSettings() StarSettings {
	return StarSettings{
		StarValueMinor: 100, Currency: starDefaultCurrent, Packages: []int{50, 100, 500},
		GroupPriceMin: 10, GroupPriceMax: 5000, StoreFeePct: 15, PlatformPct: 20, HoldDays: 14,
		OpenCreatorsEnabled: false, PublicPaidGroupsEnabled: false,
		CreatorMinAccountDays: 7, UnverifiedPriceMax: 100, EscrowExpireDays: 7, AutoKickOnVoid: true,
	}
}

func (s *StarSettings) normalize() {
	if s.EscrowExpireDays == 0 {
		s.EscrowExpireDays = 7
	}
}

func (s StarSettings) validate() error {
	s.normalize()
	if s.StarValueMinor <= 0 || s.StarValueMinor > 1_000_000 || len(s.Currency) != 3 || s.GroupPriceMin < 1 || s.GroupPriceMax < s.GroupPriceMin ||
		s.GroupPriceMax > 1_000_000 || s.StoreFeePct < 0 || s.StoreFeePct > 50 || s.PlatformPct < 0 || s.PlatformPct > 90 ||
		s.HoldDays < 0 || s.HoldDays > 365 || len(s.Packages) == 0 || len(s.Packages) > 10 ||
		s.CreatorMinAccountDays < 0 || s.CreatorMinAccountDays > 365 ||
		s.UnverifiedPriceMax < 0 || s.UnverifiedPriceMax > 1_000_000 ||
		s.EscrowExpireDays < 1 || s.EscrowExpireDays > 30 {
		return ErrStarSettingsInvalid
	}
	for _, p := range s.Packages {
		if p < 1 || p > 1_000_000 {
			return ErrStarSettingsInvalid
		}
	}
	return nil
}

// CreatorShareMinor menghitung bagian kreator dalam satuan minor: harga × nilai Star, dipotong biaya toko lalu bagian
// platform, dibulatkan ke bawah.
func (s StarSettings) CreatorShareMinor(stars int) (gross, share int64) {
	return s.CreatorShareMinorWithPct(stars, s.PlatformPct)
}

// CreatorShareMinorWithPct menghitung bagian kreator dengan override persen platform tertentu.
func (s StarSettings) CreatorShareMinorWithPct(stars, platformPct int) (gross, share int64) {
	if platformPct < 0 || platformPct > 90 {
		platformPct = s.PlatformPct
	}
	gross = int64(stars) * s.StarValueMinor
	share = gross * int64(100-s.StoreFeePct) * int64(100-platformPct) / 10000
	return gross, share
}

type StarLedgerEntry struct {
	ID         string    `json:"id"`
	Delta      int       `json:"delta"`
	Kind       string    `json:"kind"`
	GroupID    string    `json:"group_id,omitempty"`
	GroupTitle string    `json:"group_title,omitempty"`
	ItemType   string    `json:"item_type,omitempty"`
	ItemID     string    `json:"item_id,omitempty"`
	RefID      string    `json:"ref_id,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	CreatedBy  string    `json:"created_by,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// StarEscrowItem merangkum satu escrow aktif (ditahan sementara menunggu persetujuan admin).
type StarEscrowItem struct {
	ID            string    `json:"id"`
	GroupID       string    `json:"group_id"`
	GroupTitle    string    `json:"group_title"`
	JoinRequestID string    `json:"join_request_id"`
	Stars         int       `json:"stars"`
	Status        string    `json:"status"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
}

type StarWallet struct {
	Balance   int `json:"balance"`
	// Debt: utang Star dari pembelian Play yang dibatalkan (0 bila tidak ada). Selama > 0 belanja Star ditolak.
	Debt      int               `json:"debt"`
	HeldStars int               `json:"held_stars"`
	Escrows   []StarEscrowItem  `json:"escrows,omitempty"`
	History   []StarLedgerEntry `json:"history"`
}

// StarsReceivedGroup merangkum Star yang diterima kreator per grup (UI netral: "Star diterima").
type StarsReceivedGroup struct {
	GroupID        string `json:"group_id"`
	GroupTitle     string `json:"group_title"`
	Purchases      int    `json:"purchases"`
	Stars          int    `json:"stars"`
	PendingStars   int    `json:"pending_stars"`
	DisputedStars  int    `json:"disputed_stars,omitempty"`
	AvailableStars int    `json:"available_stars"`
	AmountMinor    int64  `json:"amount_minor"`
	Currency       string `json:"currency"`
}

type PaidGroupInfo struct {
	GroupID    string `json:"group_id"`
	CreatorID  string `json:"creator_id"`
	PriceStars int    `json:"price_stars"`
	Enabled    bool   `json:"enabled"`
}

// CreatorEligibility memuat hasil pemeriksaan kelayakan seorang pembuat grup untuk mengaktifkan fitur berbayar.
type CreatorEligibility struct {
	Eligible          bool   `json:"eligible"`
	Reason            string `json:"ineligible_reason,omitempty"`
	KYCVerified       bool   `json:"kyc_verified"`
	Blocked           bool   `json:"blocked,omitempty"`
	PriceMax          int    `json:"price_max_for_me"`
	PlatformPct       int    `json:"platform_pct"`
	OpenCreatorsMode  bool   `json:"open_creators_enabled"`
	PublicPaidEnabled bool   `json:"public_paid_groups_enabled"`
}

type PaidCreator struct {
	UserID            string    `json:"user_id"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"display_name"`
	Status            string    `json:"status"`
	KYCVerified       bool      `json:"kyc_verified"`
	CustomPriceMax    *int      `json:"custom_price_max,omitempty"`
	CustomPlatformPct *int      `json:"custom_platform_pct,omitempty"`
	GrantedBy         string    `json:"granted_by"`
	Note              string    `json:"note"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// PurchaseResult adalah hasil pembayaran akses grup (langsung masuk atau ditahan di escrow).
type PurchaseResult struct {
	GroupID     string     `json:"group_id"`
	Status      string     `json:"status"` // member | pending
	StarsPaid   int        `json:"stars_paid"`
	Balance     int        `json:"balance"`
	EscrowID    string     `json:"escrow_id,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	AlreadyPaid bool       `json:"-"`
	// CreatedRequest bernilai true bila pembayaran ini baru membuat antrean izin (perlu notif admin).
	CreatedRequest bool `json:"-"`
}

// StarStore menyimpan dompet, buku besar, profil kreator, grup berbayar, dan escrow Star.
type StarStore struct {
	db         *sql.DB
	driverName string
	invites    *InviteLinkStore
	perms      *GroupPermissionStore
	now        func() time.Time
}

func NewStarStore(db *sql.DB, driverName string, invites *InviteLinkStore) *StarStore {
	return &StarStore{
		db:         db,
		driverName: driverName,
		invites:    invites,
		perms:      NewGroupPermissionStore(db, driverName),
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *StarStore) SetClock(now func() time.Time) { s.now = now }

func (s *StarStore) q(query string) string { return rebindQuery(s.driverName, query) }

type starQueryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func normTenant(t string) string {
	if strings.TrimSpace(t) == "" {
		return starTenantDefault
	}
	return t
}

// RequireStarsTenant: Star hanya untuk tenant default (dipakai handler sebelum memanggil layanan Play).
func RequireStarsTenant(t string) error { return requireDefaultTenant(t) }

func requireDefaultTenant(t string) error {
	if normTenant(t) != starTenantDefault {
		return ErrStarsTenant
	}
	return nil
}

// ── Pengaturan ────────────────────────────────────────────────────────────────

var starSettingKeys = []string{
	"star_value_minor", "currency", "packages", "group_price_min", "group_price_max",
	"store_fee_pct", "platform_pct", "hold_days",
	"open_creators_enabled", "public_paid_groups_enabled", "creator_min_account_days",
	"unverified_price_max", "escrow_expire_days", "auto_kick_on_void",
}

func (s *StarStore) GetSettings(ctx context.Context) (StarSettings, error) {
	return s.settings(ctx, s.db)
}

func (s *StarStore) settings(ctx context.Context, ex interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}) (StarSettings, error) {
	st := DefaultStarSettings()
	rows, err := ex.QueryContext(ctx, s.q(`SELECT setting_key, setting_value FROM star_settings WHERE tenant_id = ?`), starTenantDefault)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return st, err
		}
		n, _ := strconv.ParseInt(v, 10, 64)
		switch k {
		case "star_value_minor":
			st.StarValueMinor = n
		case "currency":
			st.Currency = v
		case "packages":
			var ps []int
			for _, p := range strings.Split(v, ",") {
				if x, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
					ps = append(ps, x)
				}
			}
			if len(ps) > 0 {
				st.Packages = ps
			}
		case "group_price_min":
			st.GroupPriceMin = int(n)
		case "group_price_max":
			st.GroupPriceMax = int(n)
		case "store_fee_pct":
			st.StoreFeePct = int(n)
		case "platform_pct":
			st.PlatformPct = int(n)
		case "hold_days":
			st.HoldDays = int(n)
		case "open_creators_enabled":
			st.OpenCreatorsEnabled = v == "true" || v == "1"
		case "public_paid_groups_enabled":
			st.PublicPaidGroupsEnabled = v == "true" || v == "1"
		case "creator_min_account_days":
			st.CreatorMinAccountDays = int(n)
		case "unverified_price_max":
			st.UnverifiedPriceMax = int(n)
		case "escrow_expire_days":
			if int(n) > 0 {
				st.EscrowExpireDays = int(n)
			}
		case "auto_kick_on_void":
			st.AutoKickOnVoid = v == "true" || v == "1"
		}
	}
	return st, rows.Err()
}

// UpdateSettings menyimpan seluruh pengaturan (staf; peran diperiksa handler). Tidak mengubah baris yang sudah ada.
func (s *StarStore) UpdateSettings(ctx context.Context, actorID string, st StarSettings) error {
	st.normalize()
	if err := st.validate(); err != nil {
		return err
	}
	pk := make([]string, len(st.Packages))
	for i, p := range st.Packages {
		pk[i] = strconv.Itoa(p)
	}
	vals := map[string]string{
		"star_value_minor":           strconv.FormatInt(st.StarValueMinor, 10),
		"currency":                   strings.ToUpper(st.Currency),
		"packages":                   strings.Join(pk, ","),
		"group_price_min":            strconv.Itoa(st.GroupPriceMin),
		"group_price_max":            strconv.Itoa(st.GroupPriceMax),
		"store_fee_pct":              strconv.Itoa(st.StoreFeePct),
		"platform_pct":               strconv.Itoa(st.PlatformPct),
		"hold_days":                  strconv.Itoa(st.HoldDays),
		"open_creators_enabled":      strconv.FormatBool(st.OpenCreatorsEnabled),
		"public_paid_groups_enabled": strconv.FormatBool(st.PublicPaidGroupsEnabled),
		"creator_min_account_days":   strconv.Itoa(st.CreatorMinAccountDays),
		"unverified_price_max":       strconv.Itoa(st.UnverifiedPriceMax),
		"escrow_expire_days":         strconv.Itoa(st.EscrowExpireDays),
		"auto_kick_on_void":          strconv.FormatBool(st.AutoKickOnVoid),
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	for _, k := range starSettingKeys {
		if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_settings (tenant_id, setting_key, setting_value, updated_by, updated_at)
			VALUES (?, ?, ?, ?, ?) ON CONFLICT (tenant_id, setting_key) DO UPDATE SET setting_value = excluded.setting_value,
			updated_by = excluded.updated_by, updated_at = excluded.updated_at`), starTenantDefault, k, vals[k], actorID, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ── Buku besar & dompet ───────────────────────────────────────────────────────

type ledgerInsert struct {
	tenantID, userID, kind, idemKey, groupID, itemType, itemID, refID, reason, createdBy string
	delta                                                                                int
}

// applyLedger menulis satu entri dan menyesuaikan saldo dalam transaksi tx. Mengembalikan ID entri.
// ErrInsufficientStars bila saldo akan negatif; galat unik (isUniqueViolation) bila kunci idempoten sudah dipakai.
func (s *StarStore) applyLedger(ctx context.Context, tx *sql.Tx, e ledgerInsert, now time.Time) (string, error) {
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_wallets (tenant_id, user_id, balance, updated_at) VALUES (?, ?, 0, ?)
		ON CONFLICT (tenant_id, user_id) DO NOTHING`), e.tenantID, e.userID, now); err != nil {
		return "", err
	}
	id := "stl_" + uuid.New().String()
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO star_ledger (id, tenant_id, user_id, delta, kind, idempotency_key, group_id, item_type, item_id, ref_id, reason, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), id, e.tenantID, e.userID, e.delta, e.kind, e.idemKey, e.groupID, e.itemType, e.itemID, e.refID, e.reason, e.createdBy, now); err != nil {
		return "", err
	}
	res, err := tx.ExecContext(ctx, s.q(`UPDATE star_wallets SET balance = balance + ?, updated_at = ?
		WHERE tenant_id = ? AND user_id = ? AND balance + ? >= 0`), e.delta, now, e.tenantID, e.userID, e.delta)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrInsufficientStars
	}
	return id, nil
}

func (s *StarStore) balance(ctx context.Context, ex starQueryer, tenantID, userID string) (int, error) {
	var b int
	err := ex.QueryRowContext(ctx, s.q(`SELECT balance FROM star_wallets WHERE tenant_id = ? AND user_id = ?`), tenantID, userID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return b, err
}

// Wallet mengembalikan saldo dan riwayat terbaru pengguna.
func (s *StarStore) Wallet(ctx context.Context, tenantID, userID string) (*StarWallet, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := s.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	d, err := s.debt(ctx, s.db, userID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT l.id, l.delta, l.kind, COALESCE(l.group_id, ''), COALESCE(c.title, ''),
		COALESCE(l.item_type, ''), COALESCE(l.item_id, ''),
		COALESCE(l.ref_id, ''), COALESCE(l.reason, ''), COALESCE(l.created_by, ''), l.created_at
		FROM star_ledger l LEFT JOIN conversations c ON c.id = l.group_id
		WHERE l.tenant_id = ? AND l.user_id = ? ORDER BY l.created_at DESC, l.id DESC LIMIT ?`), starTenantDefault, userID, starHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	w := &StarWallet{Balance: b, Debt: d, History: []StarLedgerEntry{}}
	for rows.Next() {
		var e StarLedgerEntry
		if err := rows.Scan(&e.ID, &e.Delta, &e.Kind, &e.GroupID, &e.GroupTitle, &e.ItemType, &e.ItemID, &e.RefID, &e.Reason, &e.CreatedBy, &e.CreatedAt); err != nil {
			return nil, err
		}
		w.History = append(w.History, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	escrows, held, err := s.activeEscrowsForBuyer(ctx, userID)
	if err != nil {
		return nil, err
	}
	w.HeldStars = held
	if len(escrows) > 0 {
		w.Escrows = escrows
	}
	return w, nil
}

// TestGrant mengkreditkan Star uji (staf; sakelar STARS_TEST_GRANTS diperiksa handler).
func (s *StarStore) TestGrant(ctx context.Context, tenantID, actorID, userID string, stars int, reason, idemKey string) (int, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return 0, err
	}
	if stars < 1 || stars > starTestGrantMax {
		return 0, ErrStarInvalidAmount
	}
	if strings.TrimSpace(reason) == "" {
		return 0, ErrStarReasonRequired
	}
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return 0, ErrIdempotencyKeyMissing
	}
	if _, err := s.invites.userTenant(ctx, userID); err != nil {
		return 0, err
	}
	return s.adminApply(ctx, ledgerInsert{tenantID: starTenantDefault, userID: userID, kind: StarKindTestGrant,
		idemKey: "test_grant:" + idemKey, reason: strings.TrimSpace(reason), createdBy: actorID, delta: stars})
}

func (s *StarStore) adminApply(ctx context.Context, e ledgerInsert) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := s.applyLedger(ctx, tx, e, s.now()); err != nil {
		if isUniqueViolation(err) {
			// Klik ganda dengan kunci yang sama: tidak ada perubahan kedua.
			_ = tx.Rollback()
			return s.balance(ctx, s.db, e.tenantID, e.userID)
		}
		return 0, err
	}
	b, err := s.balance(ctx, tx, e.tenantID, e.userID)
	if err != nil {
		return 0, err
	}
	return b, tx.Commit()
}

// RefundSpend mengembalikan Star sebuah pembayaran akses grup ke pembelinya dan membalik Star yang diterima kreator
// (bila belum diselesaikan). Keanggotaan tidak diubah. Satu pembayaran hanya bisa dikembalikan sekali.
func (s *StarStore) RefundSpend(ctx context.Context, tenantID, actorID, spendID, reason string) (int, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return 0, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return 0, ErrStarReasonRequired
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var userID, kind, groupID, itemType, itemID string
	var delta int
	err := s.db.QueryRowContext(ctx, s.q(`SELECT user_id, kind, delta, COALESCE(group_id, ''), COALESCE(item_type, ''), COALESCE(item_id, '') FROM star_ledger WHERE id = ? AND tenant_id = ?`),
		spendID, starTenantDefault).Scan(&userID, &kind, &delta, &groupID, &itemType, &itemID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && kind != StarKindSpend && kind != StarKindEscrowHold) {
		return 0, ErrStarLedgerNotFound
	}
	if err != nil {
		return 0, err
	}
	var earnStatus string
	err = s.db.QueryRowContext(ctx, s.q(`SELECT status FROM creator_earnings WHERE ledger_id = ?`), spendID).Scan(&earnStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	// Untuk escrow_hold yang belum di-capture (tidak ada creator_earnings), gunakan alur cancel/reject escrow.
	if kind == StarKindEscrowHold && earnStatus == "" {
		return 0, ErrStarLedgerNotFound
	}
	if earnStatus == EarningPaid {
		return 0, ErrEarningAlreadyPaid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	if _, err := s.applyLedger(ctx, tx, ledgerInsert{tenantID: starTenantDefault, userID: userID, kind: StarKindRefund,
		idemKey: "refund:" + spendID, groupID: groupID, itemType: itemType, itemID: itemID, refID: spendID, reason: reason, createdBy: actorID, delta: -delta}, now); err != nil {
		if isUniqueViolation(err) {
			return 0, ErrStarAlreadyRefunded
		}
		return 0, err
	}
	// Bila pembeli punya utang star_debts, refund langsung melunasi utang dulu.
	if err := s.repayDebtTx(ctx, tx, userID, -delta, "debt_repay:refund:"+spendID, spendID, now); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, s.q(`UPDATE creator_earnings SET status = ?, reversed_at = ? WHERE ledger_id = ? AND status IN (?, ?)`),
		EarningReversed, now, spendID, EarningPending, EarningDisputed)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 && earnStatus != "" {
		return 0, ErrEarningAlreadyPaid // berubah di antara pembacaan dan transaksi
	}
	b, err := s.balance(ctx, tx, starTenantDefault, userID)
	if err != nil {
		return 0, err
	}
	return b, tx.Commit()
}

// ── Mitra kreator ─────────────────────────────────────────────────────────────

func (s *StarStore) IsCreator(ctx context.Context, tenantID, userID string) (bool, error) {
	if normTenant(tenantID) != starTenantDefault {
		return false, nil
	}
	var st string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT status FROM paid_group_creators WHERE tenant_id = ? AND user_id = ?`), starTenantDefault, userID).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return st == "active", err
}

// SetCreator memberi (active=true) atau mencabut hak mitra kreator. Mencabut juga menonaktifkan grup berbayarnya.
func (s *StarStore) SetCreator(ctx context.Context, tenantID, actorID, userID string, active bool, note string) error {
	if err := requireDefaultTenant(tenantID); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tenant, err := s.invites.userTenant(ctx, userID)
	if err != nil {
		return err
	}
	if tenant != starTenantDefault {
		return ErrStarsTenant
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.setCreatorTx(ctx, tx, actorID, userID, active, note); err != nil {
		return err
	}
	return tx.Commit()
}

// setCreatorTx menulis status mitra di dalam transaksi pemanggil. Memberi hak juga menandai permohonan Creator yang
// masih menunggu sebagai disetujui (admin bisa memberi hak lewat formulir manual tanpa membuka permohonannya).
func (s *StarStore) setCreatorTx(ctx context.Context, tx *sql.Tx, actorID, userID string, active bool, note string) error {
	status, granted, revoked := "active", actorID, ""
	if !active {
		status, granted, revoked = "revoked", "", actorID
	}
	now := s.now()
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO paid_group_creators (tenant_id, user_id, status, granted_by, revoked_by, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (tenant_id, user_id) DO UPDATE SET status = excluded.status,
		granted_by = CASE WHEN excluded.status = 'active' THEN excluded.granted_by ELSE paid_group_creators.granted_by END,
		revoked_by = excluded.revoked_by, note = excluded.note, updated_at = excluded.updated_at`),
		starTenantDefault, userID, status, granted, revoked, strings.TrimSpace(note), now, now); err != nil {
		return err
	}
	if active {
		_, err := tx.ExecContext(ctx, s.q(`UPDATE creator_applications SET status = ?, decided_by = ?, decided_at = ?, updated_at = ?
			WHERE tenant_id = ? AND user_id = ? AND status = ?`),
			CreatorAppApproved, actorID, now, now, starTenantDefault, userID, CreatorAppPending)
		return err
	}
	_, err := tx.ExecContext(ctx, s.q(`UPDATE paid_groups SET enabled = ?, updated_by = ?, updated_at = ? WHERE creator_id = ? AND enabled = ?`),
		false, actorID, now, userID, true)
	return err
}

func (s *StarStore) ListCreators(ctx context.Context, tenantID string) ([]PaidCreator, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT p.user_id, COALESCE(u.username, ''), COALESCE(u.display_name, ''), p.status,
		COALESCE(p.kyc_verified, false), p.custom_price_max, p.custom_platform_pct,
		p.granted_by, p.note, p.updated_at FROM paid_group_creators p LEFT JOIN users u ON u.id = p.user_id
		WHERE p.tenant_id = ? ORDER BY p.updated_at DESC`), starTenantDefault)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaidCreator{}
	for rows.Next() {
		var c PaidCreator
		var cMax, cPct sql.NullInt64
		if err := rows.Scan(&c.UserID, &c.Username, &c.DisplayName, &c.Status, &c.KYCVerified, &cMax, &cPct, &c.GrantedBy, &c.Note, &c.UpdatedAt); err != nil {
			return nil, err
		}
		if cMax.Valid {
			v := int(cMax.Int64)
			c.CustomPriceMax = &v
		}
		if cPct.Valid {
			v := int(cPct.Int64)
			c.CustomPlatformPct = &v
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CheckCreatorEligibility memeriksa kelayakan pembuat grup mengaktifkan fitur berbayar + batas harga & persen platform.
func (s *StarStore) CheckCreatorEligibility(ctx context.Context, tenantID, userID string) (*CreatorEligibility, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	return s.checkCreatorEligibilityWithSettings(ctx, userID, st)
}

func (s *StarStore) checkCreatorEligibilityWithSettings(ctx context.Context, userID string, st StarSettings) (*CreatorEligibility, error) {
	el := &CreatorEligibility{
		PriceMax:          st.GroupPriceMax,
		PlatformPct:       st.PlatformPct,
		OpenCreatorsMode:  st.OpenCreatorsEnabled,
		PublicPaidEnabled: st.PublicPaidGroupsEnabled,
	}
	var status string
	var kyc bool
	var customMax, customPct sql.NullInt64
	err := s.db.QueryRowContext(ctx, s.q(`SELECT status, COALESCE(kyc_verified, false), custom_price_max, custom_platform_pct
		FROM paid_group_creators WHERE tenant_id = ? AND user_id = ?`), starTenantDefault, userID).
		Scan(&status, &kyc, &customMax, &customPct)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	el.KYCVerified = kyc
	if customPct.Valid && customPct.Int64 >= 0 && customPct.Int64 <= 90 {
		el.PlatformPct = int(customPct.Int64)
	}
	if status == CreatorStatusBlocked {
		el.Blocked = true
		el.Reason = "Fitur grup berbayar diblokir pada akun ini"
		return el, nil
	}
	// Hitung batas harga maksimum efektif untuk kreator ini.
	if customMax.Valid && customMax.Int64 >= int64(st.GroupPriceMin) {
		el.PriceMax = int(customMax.Int64)
	} else if !kyc && st.OpenCreatorsEnabled && st.UnverifiedPriceMax > 0 && st.UnverifiedPriceMax < st.GroupPriceMax {
		el.PriceMax = st.UnverifiedPriceMax
	}

	if !st.OpenCreatorsEnabled {
		if status != CreatorStatusActive {
			el.Reason = "Akun belum terdaftar sebagai mitra kreator"
			return el, nil
		}
		el.Eligible = true
		return el, nil
	}

	// Mode terbuka untuk semua pembuat grup: wajib tautkan Google + umur akun minimal.
	var createdAt time.Time
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT created_at FROM users WHERE id = ? AND COALESCE(tenant_id, 'default') = ?`),
		userID, starTenantDefault).Scan(&createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	var hasGoogle int
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COUNT(1) FROM user_credentials WHERE user_id = ? AND type = 'oauth' AND identifier LIKE 'google:%'`),
		userID).Scan(&hasGoogle); err != nil {
		return nil, err
	}
	if hasGoogle == 0 {
		el.Reason = "Tautkan akun Google terlebih dahulu untuk mengaktifkan grup berbayar"
		return el, nil
	}
	if st.CreatorMinAccountDays > 0 {
		minAge := time.Duration(st.CreatorMinAccountDays) * 24 * time.Hour
		if s.now().Sub(createdAt) < minAge {
			el.Reason = fmt.Sprintf("Umur akun minimal %d hari untuk mengaktifkan grup berbayar", st.CreatorMinAccountDays)
			return el, nil
		}
	}
	el.Eligible = true
	return el, nil
}

// SetCreatorKYC menandai/mencabut status KYC terverifikasi kreator (membuka limit harga penuh & persiapan withdraw).
func (s *StarStore) SetCreatorKYC(ctx context.Context, tenantID, actorID, userID string, verified bool, note string) error {
	if err := requireDefaultTenant(tenantID); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tenant, err := s.invites.userTenant(ctx, userID)
	if err != nil {
		return err
	}
	if tenant != starTenantDefault {
		return ErrStarsTenant
	}
	now := s.now()
	_, err = s.db.ExecContext(ctx, s.q(`INSERT INTO paid_group_creators (tenant_id, user_id, status, kyc_verified, granted_by, note, created_at, updated_at)
		VALUES (?, ?, 'active', ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET kyc_verified = excluded.kyc_verified,
		note = CASE WHEN excluded.note <> '' THEN excluded.note ELSE paid_group_creators.note END,
		updated_at = excluded.updated_at`),
		starTenantDefault, userID, verified, actorID, strings.TrimSpace(note), now, now)
	return err
}

// SetCreatorOverrides mengatur override batas harga atau komisi platform opsional untuk kreator strategis (nil = ikut global).
func (s *StarStore) SetCreatorOverrides(ctx context.Context, tenantID, actorID, userID string, priceMax, platformPct *int, note string) error {
	if err := requireDefaultTenant(tenantID); err != nil {
		return err
	}
	if priceMax != nil && (*priceMax < 1 || *priceMax > 1_000_000) {
		return ErrPaidPriceOutOfRange
	}
	if platformPct != nil && (*platformPct < 0 || *platformPct > 90) {
		return ErrStarSettingsInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if tenant, err := s.invites.userTenant(ctx, userID); err != nil {
		return err
	} else if tenant != starTenantDefault {
		return ErrStarsTenant
	}
	now := s.now()
	_, err := s.db.ExecContext(ctx, s.q(`INSERT INTO paid_group_creators (tenant_id, user_id, status, custom_price_max, custom_platform_pct, granted_by, note, created_at, updated_at)
		VALUES (?, ?, 'active', ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET custom_price_max = excluded.custom_price_max,
		custom_platform_pct = excluded.custom_platform_pct,
		note = CASE WHEN excluded.note <> '' THEN excluded.note ELSE paid_group_creators.note END,
		updated_at = excluded.updated_at`),
		starTenantDefault, userID, priceMax, platformPct, actorID, strings.TrimSpace(note), now, now)
	return err
}

// SetCreatorBlocked adalah rem darurat admin: memblokir akun dari fitur berbayar, menonaktifkan semua grup berbayar
// miliknya, dan mengembalikan seluruh escrow yang masih tertahan pada grup-grupnya dalam satu transaksi atomik.
func (s *StarStore) SetCreatorBlocked(ctx context.Context, tenantID, actorID, userID string, blocked bool, reason string) (int, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return 0, err
	}
	reason = strings.TrimSpace(reason)
	if blocked && reason == "" {
		return 0, ErrStarReasonRequired
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if tenant, err := s.invites.userTenant(ctx, userID); err != nil {
		return 0, err
	} else if tenant != starTenantDefault {
		return 0, ErrStarsTenant
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	nextStatus := CreatorStatusRevoked
	if blocked {
		nextStatus = CreatorStatusBlocked
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO paid_group_creators (tenant_id, user_id, status, revoked_by, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET status = excluded.status, revoked_by = excluded.revoked_by,
		note = excluded.note, updated_at = excluded.updated_at`),
		starTenantDefault, userID, nextStatus, actorID, reason, now, now); err != nil {
		return 0, err
	}
	refundedEscrows := 0
	if blocked {
		if _, err := tx.ExecContext(ctx, s.q(`UPDATE paid_groups SET enabled = ?, updated_by = ?, updated_at = ? WHERE creator_id = ? AND enabled = ?`),
			false, actorID, now, userID, true); err != nil {
			return 0, err
		}
		n, err := s.refundCreatorHeldEscrowsTx(ctx, tx, userID, actorID, "fitur berbayar pemilik grup dinonaktifkan admin: "+reason, now)
		if err != nil {
			return 0, err
		}
		refundedEscrows = n
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return refundedEscrows, nil
}

// ── Grup berbayar ─────────────────────────────────────────────────────────────

// activePaidGroup mengembalikan info grup berbayar yang BERLAKU: diaktifkan, pembuat tidak diblokir,
// dan (bila open_creators_enabled=false) pembuatnya masih mitra aktif. Untuk grup publik butuh public_paid_groups_enabled=true.
func (s *StarStore) activePaidGroup(ctx context.Context, ex starQueryer, groupID string) (*PaidGroupInfo, error) {
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	return s.activePaidGroupWithSettings(ctx, ex, groupID, st)
}

func (s *StarStore) activePaidGroupWithSettings(ctx context.Context, ex starQueryer, groupID string, st StarSettings) (*PaidGroupInfo, error) {
	var p PaidGroupInfo
	var creatorStatus sql.NullString
	var isPublic bool
	var tenantID string
	err := ex.QueryRowContext(ctx, s.q(`SELECT g.group_id, g.creator_id, g.price_stars, g.enabled, c.status, cv.is_public, COALESCE(cv.tenant_id, 'default')
		FROM paid_groups g
		JOIN conversations cv ON cv.id = g.group_id
		LEFT JOIN paid_group_creators c ON c.tenant_id = ? AND c.user_id = g.creator_id
		WHERE g.group_id = ?`), starTenantDefault, groupID).Scan(&p.GroupID, &p.CreatorID, &p.PriceStars, &p.Enabled, &creatorStatus, &isPublic, &tenantID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !p.Enabled || tenantID != starTenantDefault || creatorStatus.String == CreatorStatusBlocked {
		return nil, nil
	}
	if !st.OpenCreatorsEnabled && creatorStatus.String != CreatorStatusActive {
		return nil, nil
	}
	if isPublic && !st.PublicPaidGroupsEnabled {
		return nil, nil
	}
	return &p, nil
}

// ActivePaidGroup adalah wrapper publik untuk memeriksa apakah suatu grup sedang berbayar aktif.
func (s *StarStore) ActivePaidGroup(ctx context.Context, groupID string) (*PaidGroupInfo, error) {
	return s.activePaidGroup(ctx, s.db, groupID)
}

// ActivePaidPrices memuat harga grup berbayar aktif untuk banyak groupID dalam satu query (zero N+1 di SearchPublicGroups).
func (s *StarStore) ActivePaidPrices(ctx context.Context, groupIDs []string) (map[string]int, error) {
	out := map[string]int{}
	if len(groupIDs) == 0 {
		return out, nil
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	placeholders := make([]string, len(groupIDs))
	args := make([]any, 0, len(groupIDs)+1)
	args = append(args, starTenantDefault)
	for i, id := range groupIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT g.group_id, g.price_stars, COALESCE(c.status, ''), cv.is_public, COALESCE(cv.tenant_id, 'default')
		FROM paid_groups g
		JOIN conversations cv ON cv.id = g.group_id
		LEFT JOIN paid_group_creators c ON c.tenant_id = ? AND c.user_id = g.creator_id
		WHERE g.enabled = true AND g.group_id IN (`+strings.Join(placeholders, ",")+`)`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var gid, cStatus, tid string
		var price int
		var isPublic bool
		if err := rows.Scan(&gid, &price, &cStatus, &isPublic, &tid); err != nil {
			return nil, err
		}
		if tid != starTenantDefault || cStatus == CreatorStatusBlocked {
			continue
		}
		if !st.OpenCreatorsEnabled && cStatus != CreatorStatusActive {
			continue
		}
		if isPublic && !st.PublicPaidGroupsEnabled {
			continue
		}
		out[gid] = price
	}
	return out, rows.Err()
}

// PaidGroup mengembalikan pengaturan berbayar grup apa adanya (untuk layar kreator), nil bila belum pernah diatur.
func (s *StarStore) PaidGroup(ctx context.Context, groupID string) (*PaidGroupInfo, error) {
	var p PaidGroupInfo
	err := s.db.QueryRowContext(ctx, s.q(`SELECT group_id, creator_id, price_stars, enabled FROM paid_groups WHERE group_id = ?`), groupID).
		Scan(&p.GroupID, &p.CreatorID, &p.PriceStars, &p.Enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// RequireGroupPaidViewer memastikan pemanggil adalah creator atau admin grup utama di tenant default
// sebelum boleh membaca pengaturan berbayar & jumlah escrow aktif grup (mencegah IDOR grup privat, 1 query JOIN).
func (s *StarStore) RequireGroupPaidViewer(ctx context.Context, tenantID, actorID, groupID string) error {
	if err := requireDefaultTenant(tenantID); err != nil {
		return err
	}
	if !strings.HasPrefix(groupID, "grp_") {
		return ErrGroupNotFound
	}
	var gTenant, parentID, role string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COALESCE(c.tenant_id, 'default'), COALESCE(c.parent_id, ''), COALESCE(m.role, '')
		FROM conversations c
		LEFT JOIN conversation_members m ON m.conversation_id = c.id AND m.user_id = ?
		WHERE c.id = ? AND c.type = 'group'`), actorID, groupID).Scan(&gTenant, &parentID, &role)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && parentID != "") {
		return ErrGroupNotFound
	}
	if err != nil {
		return err
	}
	if gTenant != starTenantDefault {
		return ErrStarsTenant
	}
	if role != "creator" && role != "admin" {
		return ErrUnauthorizedGroup
	}
	return nil
}

// IsPaidGroup dipakai GroupService untuk mengecek status berbayar; bila public_paid_groups_enabled=true,
// grup berbayar diizinkan beralih ke publik (mengembalikan false untuk larangan ubah ke publik).
func (s *StarStore) IsPaidGroup(ctx context.Context, groupID string) (bool, error) {
	p, err := s.PaidGroup(ctx, groupID)
	return p != nil && p.Enabled, err
}

// CanMakePaidGroupPublic mengembalikan true bila sakelar grup publik berbayar menyala.
func (s *StarStore) CanMakePaidGroupPublic(ctx context.Context) (bool, error) {
	st, err := s.GetSettings(ctx)
	if err != nil {
		return false, err
	}
	return st.PublicPaidGroupsEnabled, nil
}

// SetGroupPaid mengatur harga dan status berbayar grup. Hanya pembuat grup (role creator).
// Mendukung grup publik bila public_paid_groups_enabled=true, dan semua pembuat grup yang lolos pagar otomatis
// bila open_creators_enabled=true.
func (s *StarStore) SetGroupPaid(ctx context.Context, tenantID, actorID, groupID string, price int, enabled bool) (*PaidGroupInfo, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	g, err := s.invites.loadMainGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if g.tenantID != starTenantDefault {
		return nil, ErrStarsTenant
	}
	role, err := s.invites.roleIn(ctx, groupID, actorID)
	if err != nil {
		return nil, err
	}
	if role != "creator" {
		return nil, ErrNotGroupCreator
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if g.isPublic && !st.PublicPaidGroupsEnabled {
		return nil, ErrPaidGroupNotPrivate
	}
	priceMax := st.GroupPriceMax
	if enabled {
		el, err := s.checkCreatorEligibilityWithSettings(ctx, actorID, st)
		if err != nil {
			return nil, err
		}
		if el.Blocked {
			return nil, ErrCreatorBlocked
		}
		if !el.Eligible {
			if !st.OpenCreatorsEnabled {
				return nil, ErrNotPaidCreator
			}
			return nil, fmt.Errorf("%w: %s", ErrCreatorNotEligible, el.Reason)
		}
		priceMax = el.PriceMax
	}
	if price < st.GroupPriceMin || price > priceMax {
		return nil, ErrPaidPriceOutOfRange
	}
	prev, err := s.activePaidGroupWithSettings(ctx, s.db, groupID, st)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if _, err := s.db.ExecContext(ctx, s.q(`INSERT INTO paid_groups (group_id, creator_id, price_stars, enabled, updated_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (group_id) DO UPDATE SET creator_id = excluded.creator_id,
		price_stars = excluded.price_stars, enabled = excluded.enabled, updated_by = excluded.updated_by, updated_at = excluded.updated_at`),
		groupID, actorID, price, enabled, actorID, now, now); err != nil {
		return nil, err
	}
	if !g.isPublic && (prev != nil) != enabled {
		if l, err := s.invites.activeLink(ctx, groupID); err == nil && l != nil {
			if _, err := s.invites.CreateOrReset(ctx, groupID, actorID, true); err != nil {
				return nil, fmt.Errorf("harga tersimpan, tetapi tautan undangan gagal direset: %w", err)
			}
		}
	}
	return &PaidGroupInfo{GroupID: groupID, CreatorID: actorID, PriceStars: price, Enabled: enabled}, nil
}

// PurchaseAccess membayar akses grup privat berbayar lewat token undangan.
// Bila require_approval=false -> langsung masuk instan; bila require_approval=true -> tahan di Escrow (Opsi C).
func (s *StarStore) PurchaseAccess(ctx context.Context, token, userID string, expectedPrice int, idemKey string) (*PurchaseResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	g, linkID, err := s.invites.resolveToken(ctx, token, userID, false)
	if err != nil {
		return nil, err
	}
	if g.tenantID != starTenantDefault {
		return nil, ErrInviteNotFound
	}
	return s.purchaseOrEscrowGroup(ctx, g, linkID, userID, expectedPrice, idemKey)
}

// PurchasePublicGroup membayar akses grup PUBLIK berbayar secara langsung lewat ID grup.
// Bila require_approval=false -> langsung masuk instan; bila require_approval=true -> tahan di Escrow (Opsi C).
func (s *StarStore) PurchasePublicGroup(ctx context.Context, groupID, userID string, expectedPrice int, idemKey string) (*PurchaseResult, error) {
	idemKey = strings.TrimSpace(idemKey)
	if idemKey == "" || len(idemKey) > 100 {
		return nil, ErrIdempotencyKeyMissing
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	g, err := s.invites.loadMainGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if !g.isPublic {
		return nil, ErrNotPublicGroup
	}
	if g.tenantID != starTenantDefault {
		return nil, ErrGroupNotFound
	}
	uTenant, err := s.invites.userTenant(ctx, userID)
	if err != nil {
		return nil, err
	}
	if uTenant != starTenantDefault {
		return nil, ErrGroupNotFound
	}
	return s.purchaseOrEscrowGroup(ctx, g, "", userID, expectedPrice, idemKey)
}

func (s *StarStore) purchaseOrEscrowGroup(ctx context.Context, g *inviteGroup, linkID, userID string, expectedPrice int, idemKey string) (*PurchaseResult, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	paid, err := s.activePaidGroupWithSettings(ctx, s.db, g.id, settings)
	if err != nil {
		return nil, err
	}
	if paid == nil {
		if g.isPublic {
			return nil, ErrPublicPaidDisabled
		}
		return nil, ErrInviteNotFound
	}
	if paid.PriceStars != expectedPrice {
		return nil, ErrPriceChanged
	}

	// Cek apakah grup memerlukan persetujuan admin (pengecekan star_debts dilakukan atomik di dalam transaksi
	// lewat applySpendNoDebtTx agar bebas TOCTOU dan hemat 1 round-trip DB).
	// PERHATIAN: grup privat berbayar lama tanpa baris di group_permissions tetap langsung masuk kecuali
	// pembuat grup menyalakan require_approval secara eksplisit — atau pakai aturan group_permissions!).
	reqApproval, err := s.paidGroupRequiresApproval(ctx, g.id)
	if err != nil {
		return nil, err
	}
	if reqApproval {
		return s.holdEscrowForGroup(ctx, g, linkID, paid, settings, userID, idemKey)
	}
	return s.purchaseInstantGroup(ctx, g, paid, settings, userID, idemKey)
}

// paidGroupRequiresApproval mengecek apakah grup berbayar mengaktifkan persetujuan admin.
// Bila belum pernah disimpan di group_permissions, default untuk grup berbayar adalah false (langsung masuk)
// agar perilaku grup privat berbayar yang sudah live tidak berubah mendadak sebelum pembuat grup mengaktifkannya.
func (s *StarStore) paidGroupRequiresApproval(ctx context.Context, groupID string) (bool, error) {
	var reqApp sql.NullBool
	err := s.db.QueryRowContext(ctx, s.q(`SELECT require_approval FROM group_permissions WHERE group_id = ?`), groupID).Scan(&reqApp)
	if errors.Is(err, sql.ErrNoRows) || !reqApp.Valid {
		return false, nil
	}
	return reqApp.Bool, err
}

func (s *StarStore) creatorPlatformPct(ctx context.Context, creatorID string, st StarSettings) int {
	var customPct sql.NullInt64
	err := s.db.QueryRowContext(ctx, s.q(`SELECT custom_platform_pct FROM paid_group_creators WHERE tenant_id = ? AND user_id = ?`),
		starTenantDefault, creatorID).Scan(&customPct)
	if err == nil && customPct.Valid && customPct.Int64 >= 0 && customPct.Int64 <= 90 {
		return int(customPct.Int64)
	}
	return st.PlatformPct
}

func (s *StarStore) purchaseInstantGroup(ctx context.Context, g *inviteGroup, paid *PaidGroupInfo, settings StarSettings, userID, idemKey string) (*PurchaseResult, error) {
	key := "spend:" + userID + ":" + idemKey
	platformPct := s.creatorPlatformPct(ctx, paid.CreatorID, settings)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	// Keanggotaan disisipkan LEBIH DULU dan menjadi kunci: dua pembayaran bersamaan dari pengguna yang sama ke grup yang
	// sama (kunci idempoten berbeda) tidak bisa sama-sama memotong saldo. Sisipan kedua menunggu baris yang pertama
	// (Postgres) atau terserialisasi (SQLite), lalu tidak menambah baris = sudah anggota, tanpa potongan.
	res, err := tx.ExecContext(ctx, s.q(`INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
		VALUES (?, ?, 'member', ?) ON CONFLICT (conversation_id, user_id) DO NOTHING`), g.id, userID, now)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		_ = tx.Rollback()
		if replay, rerr := s.replayPurchase(ctx, key, userID, g.id); rerr == nil {
			return replay, nil
		}
		b, _ := s.balance(ctx, s.db, starTenantDefault, userID)
		return &PurchaseResult{GroupID: g.id, Status: InviteStatusMember, Balance: b, AlreadyPaid: true}, nil
	}
	ledgerID, err := s.applySpendNoDebtTx(ctx, tx, ledgerInsert{tenantID: starTenantDefault, userID: userID, kind: StarKindSpend,
		idemKey: key, groupID: g.id, itemType: StarItemGroupAccess, itemID: g.id, createdBy: userID, delta: -paid.PriceStars}, now)
	if isUniqueViolation(err) {
		_ = tx.Rollback()
		return s.replayPurchase(ctx, key, userID, g.id)
	}
	if err != nil {
		return nil, err
	}
	gross, share := settings.CreatorShareMinorWithPct(paid.PriceStars, platformPct)
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO creator_earnings (id, tenant_id, creator_id, group_id, item_type, item_id, buyer_id, ledger_id, stars,
		gross_minor, amount_minor, currency, star_value_minor, store_fee_pct, platform_pct, status, available_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), "earn_"+uuid.New().String(), starTenantDefault, paid.CreatorID, g.id,
		StarItemGroupAccess, g.id, userID, ledgerID, paid.PriceStars, gross, share, settings.Currency, settings.StarValueMinor, settings.StoreFeePct,
		platformPct, EarningPending, now.Add(time.Duration(settings.HoldDays)*24*time.Hour), now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`INSERT INTO paid_group_access (group_id, user_id, ledger_id, stars_paid, created_at)
		VALUES (?, ?, ?, ?, ?)`), g.id, userID, ledgerID, paid.PriceStars, now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, s.q(`UPDATE conversations SET updated_at = ? WHERE id = ?`), now, g.id); err != nil {
		return nil, err
	}
	b, err := s.balance(ctx, tx, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &PurchaseResult{GroupID: g.id, Status: InviteStatusMember, StarsPaid: paid.PriceStars, Balance: b}, nil
}

// replayPurchase menjawab permintaan ulang dengan kunci idempoten yang sudah dipakai: hasil sama, tanpa potongan baru.
func (s *StarStore) replayPurchase(ctx context.Context, key, userID, groupID string) (*PurchaseResult, error) {
	var delta int
	var ledgerGroup string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT delta, COALESCE(group_id, '') FROM star_ledger WHERE idempotency_key = ?`), key).Scan(&delta, &ledgerGroup)
	if err != nil {
		return nil, err
	}
	if ledgerGroup != groupID {
		return nil, ErrIdempotencyKeyMissing // kunci dipakai ulang untuk grup lain: tolak
	}
	b, err := s.balance(ctx, s.db, starTenantDefault, userID)
	if err != nil {
		return nil, err
	}
	return &PurchaseResult{GroupID: groupID, Status: InviteStatusMember, StarsPaid: -delta, Balance: b, AlreadyPaid: true}, nil
}

// StarsReceived merangkum Star yang diterima kreator per grup. Baris pending yang sudah melewati masa tahan dihitung
// sebagai available (tanpa worker).
func (s *StarStore) StarsReceived(ctx context.Context, tenantID, creatorID string) ([]StarsReceivedGroup, error) {
	if err := requireDefaultTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT e.group_id, COALESCE(c.title, ''), e.stars, e.amount_minor, e.currency, e.status, e.available_at
		FROM creator_earnings e LEFT JOIN conversations c ON c.id = e.group_id
		WHERE e.tenant_id = ? AND e.creator_id = ? AND e.status <> ? ORDER BY e.created_at`), starTenantDefault, creatorID, EarningReversed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	byGroup := map[string]*StarsReceivedGroup{}
	order := []string{}
	for rows.Next() {
		var gid, title, cur, status string
		var stars int
		var amount int64
		var availableAt time.Time
		if err := rows.Scan(&gid, &title, &stars, &amount, &cur, &status, &availableAt); err != nil {
			return nil, err
		}
		g := byGroup[gid]
		if g == nil {
			g = &StarsReceivedGroup{GroupID: gid, GroupTitle: title, Currency: cur}
			byGroup[gid] = g
			order = append(order, gid)
		}
		g.Purchases++
		g.Stars += stars
		switch {
		case status == EarningDisputed:
			g.DisputedStars += stars
		case status == EarningPending && availableAt.After(now):
			g.PendingStars += stars
			g.AmountMinor += amount
		case status == EarningPending:
			g.AvailableStars += stars
			g.AmountMinor += amount
		default:
			g.AmountMinor += amount
		}
	}
	out := make([]StarsReceivedGroup, 0, len(order))
	for _, id := range order {
		out = append(out, *byGroup[id])
	}
	return out, rows.Err()
}

// SumLedger mengembalikan SUM(delta) pengguna; dipakai tes invarian saldo dan rekonsiliasi admin.
func (s *StarStore) SumLedger(ctx context.Context, userID string) (int, error) {
	var sum sql.NullInt64
	err := s.db.QueryRowContext(ctx, s.q(`SELECT SUM(delta) FROM star_ledger WHERE tenant_id = ? AND user_id = ?`), starTenantDefault, userID).Scan(&sum)
	return int(sum.Int64), err
}

// ResolveUserRef mengembalikan ID pengguna tenant default dari ID atau @username (alat admin).
func (s *StarStore) ResolveUserRef(ctx context.Context, ref string) (string, error) {
	ref = strings.TrimPrefix(strings.TrimSpace(ref), "@")
	if ref == "" {
		return "", ErrUserNotFound
	}
	var id string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT id FROM users WHERE (id = ? OR LOWER(username) = LOWER(?)) AND COALESCE(tenant_id, 'default') = ?`),
		ref, ref, starTenantDefault).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrUserNotFound
	}
	return id, err
}

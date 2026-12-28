package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	ProPayMethodStar = "star_purchase"
	ProPayMethodPlay = "play_purchase"
)

var (
	ErrProPurchaseDisabled = errors.New("pembelian paket PRO sedang dinonaktifkan oleh admin")
	ErrProSettingsInvalid  = errors.New("pengaturan paket PRO tidak valid")
)

// ProSettings menyimpan konfigurasi Paket PRO Self-Service di tabel pro_plan_settings.
type ProSettings struct {
	PurchaseEnabled  bool   `json:"pro_purchase_enabled"`
	PriceStars       int    `json:"pro_price_stars"`
	DurationDays     int    `json:"pro_duration_days"`
	PlayProductID    string `json:"pro_play_product_id"`
	PlayProductStars int    `json:"pro_play_product_stars"`
}

func DefaultProSettings() ProSettings {
	return ProSettings{
		PurchaseEnabled:  false,
		PriceStars:       300,
		DurationDays:     30,
		PlayProductID:    "star_pro_30d",
		PlayProductStars: 300,
	}
}

func ValidateProSettings(cfg ProSettings) error {
	if cfg.PriceStars < 1 || cfg.PriceStars > 100000 {
		return fmt.Errorf("%w: pro_price_stars harus 1-100000", ErrProSettingsInvalid)
	}
	if cfg.DurationDays < 1 || cfg.DurationDays > 365 {
		return fmt.Errorf("%w: pro_duration_days harus 1-365", ErrProSettingsInvalid)
	}
	if cfg.PlayProductStars < 0 || cfg.PlayProductStars > 100000 {
		return fmt.Errorf("%w: pro_play_product_stars harus 0-100000", ErrProSettingsInvalid)
	}
	pid := strings.TrimSpace(cfg.PlayProductID)
	if pid != "" && !strings.HasPrefix(pid, "star_") {
		return fmt.Errorf("%w: pro_play_product_id wajib berawalan 'star_'", ErrProSettingsInvalid)
	}
	return nil
}

type ProPurchase struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	UserID        string     `json:"user_id"`
	Username      string     `json:"username,omitempty"`
	PaymentMethod string     `json:"payment_method"`
	StarsSpent    int        `json:"stars_spent"`
	DurationDays  int        `json:"duration_days"`
	Idempotency   string     `json:"idempotency_key"`
	Status        string     `json:"status"`
	ValidFrom     time.Time  `json:"valid_from"`
	ValidUntil    time.Time  `json:"valid_until"`
	RevokedAt     *time.Time `json:"revoked_at,omitempty"`
	RevokeReason  string     `json:"revoke_reason,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type ProPurchaseResult struct {
	Purchase         ProPurchase `json:"purchase"`
	NewBalance       int         `json:"new_balance"`
	ValidUntil       time.Time   `json:"valid_until"`
	AlreadyProcessed bool        `json:"already_processed"`
}

type ProStore struct {
	db         *sql.DB
	driverName string
	now        func() time.Time

	mu               sync.RWMutex
	cachedSettings   *ProSettings
	cachedSettingsAt time.Time
}

const proSettingsCacheTTL = 15 * time.Second

func NewProStore(db *sql.DB, driverName string) *ProStore {
	return &ProStore{
		db:         db,
		driverName: driverName,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *ProStore) SetClock(fn func() time.Time) {
	if fn != nil {
		s.mu.Lock()
		s.now = fn
		s.cachedSettings = nil
		s.cachedSettingsAt = time.Time{}
		s.mu.Unlock()
	}
}

func (s *ProStore) q(query string) string { return rebindQuery(s.driverName, query) }

func (s *ProStore) GetSettings(ctx context.Context) (ProSettings, error) {
	s.mu.RLock()
	if s.cachedSettings != nil && s.now().Sub(s.cachedSettingsAt) < proSettingsCacheTTL {
		out := *s.cachedSettings
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	cfg := DefaultProSettings()
	rows, err := s.db.QueryContext(ctx, s.q(`SELECT setting_key, setting_value FROM pro_plan_settings`))
	if err != nil {
		return cfg, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return cfg, err
		}
		v = strings.TrimSpace(v)
		switch k {
		case "pro_purchase_enabled":
			cfg.PurchaseEnabled = v == "true" || v == "1"
		case "pro_price_stars":
			if n, err := strconv.Atoi(v); err == nil {
				cfg.PriceStars = n
			}
		case "pro_duration_days":
			if n, err := strconv.Atoi(v); err == nil {
				cfg.DurationDays = n
			}
		case "pro_play_product_id":
			cfg.PlayProductID = v
		case "pro_play_product_stars":
			if n, err := strconv.Atoi(v); err == nil {
				cfg.PlayProductStars = n
			}
		}
	}
	if err := rows.Err(); err != nil {
		return cfg, err
	}
	s.mu.Lock()
	s.cachedSettings = &cfg
	s.cachedSettingsAt = s.now()
	s.mu.Unlock()
	return cfg, nil
}

func (s *ProStore) UpdateSettings(ctx context.Context, cfg ProSettings, updatedBy string) error {
	cfg.PlayProductID = strings.TrimSpace(cfg.PlayProductID)
	if err := ValidateProSettings(cfg); err != nil {
		return err
	}
	pairs := map[string]string{
		"pro_purchase_enabled":   strconv.FormatBool(cfg.PurchaseEnabled),
		"pro_price_stars":        strconv.Itoa(cfg.PriceStars),
		"pro_duration_days":      strconv.Itoa(cfg.DurationDays),
		"pro_play_product_id":    cfg.PlayProductID,
		"pro_play_product_stars": strconv.Itoa(cfg.PlayProductStars),
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now()
	for k, v := range pairs {
		if _, err := tx.ExecContext(ctx, s.q(`
			INSERT INTO pro_plan_settings (setting_key, setting_value, updated_by, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT (setting_key) DO UPDATE SET
				setting_value = excluded.setting_value,
				updated_by = excluded.updated_by,
				updated_at = excluded.updated_at`),
			k, v, updatedBy, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.mu.Lock()
	s.cachedSettings = &cfg
	s.cachedSettingsAt = now
	s.mu.Unlock()
	return nil
}

func (s *ProStore) PurchaseProWithStars(ctx context.Context, tenantID, userID, idempotencyKey, paymentMethod string) (*ProPurchaseResult, error) {
	if tenantID == "" {
		tenantID = "default"
	}
	if tenantID != "default" {
		return nil, ErrStarsTenant
	}
	idem := strings.TrimSpace(idempotencyKey)
	if idem == "" {
		return nil, ErrIdempotencyKeyMissing
	}
	if paymentMethod != ProPayMethodPlay {
		paymentMethod = ProPayMethodStar
	}
	cfg, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !cfg.PurchaseEnabled {
		return nil, ErrProPurchaseDisabled
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Idempotency check
	var existing ProPurchase
	var revAt sql.NullTime
	err = tx.QueryRowContext(ctx, s.q(`
		SELECT id, tenant_id, user_id, payment_method, stars_spent, duration_days, idempotency_key,
		       status, valid_from, valid_until, revoked_at, revoke_reason, created_at
		FROM pro_purchases WHERE user_id = ? AND idempotency_key = ?`),
		userID, idem).Scan(
		&existing.ID, &existing.TenantID, &existing.UserID, &existing.PaymentMethod,
		&existing.StarsSpent, &existing.DurationDays, &existing.Idempotency,
		&existing.Status, &existing.ValidFrom, &existing.ValidUntil, &revAt, &existing.RevokeReason, &existing.CreatedAt,
	)
	if err == nil {
		if revAt.Valid {
			t := revAt.Time.UTC()
			existing.RevokedAt = &t
		}
		existing.ValidFrom = existing.ValidFrom.UTC()
		existing.ValidUntil = existing.ValidUntil.UTC()
		existing.CreatedAt = existing.CreatedAt.UTC()
		var bal int
		_ = tx.QueryRowContext(ctx, s.q(`SELECT COALESCE(balance, 0) FROM star_wallets WHERE tenant_id = ? AND user_id = ?`), tenantID, userID).Scan(&bal)
		return &ProPurchaseResult{
			Purchase:         existing,
			NewBalance:       bal,
			ValidUntil:       existing.ValidUntil,
			AlreadyProcessed: true,
		}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	// Lock wallet & verify star_debts == 0 + balance >= harga PRO (cegah user berutang chargeback Play membeli PRO)
	var balance int
	lockClause := ""
	if s.driverName == "postgres" {
		lockClause = " FOR UPDATE"
	}
	var debt int
	if derr := tx.QueryRowContext(ctx, s.q(`SELECT amount FROM star_debts WHERE tenant_id = ? AND user_id = ?`+lockClause), tenantID, userID).Scan(&debt); derr != nil && !errors.Is(derr, sql.ErrNoRows) {
		return nil, derr
	}
	if debt > 0 {
		return nil, ErrStarsDebt
	}
	err = tx.QueryRowContext(ctx, s.q(`SELECT balance FROM star_wallets WHERE tenant_id = ? AND user_id = ?`+lockClause), tenantID, userID).Scan(&balance)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInsufficientStars
	}
	if err != nil {
		return nil, err
	}
	if balance < cfg.PriceStars {
		return nil, ErrInsufficientStars
	}

	now := s.now()
	res, err := tx.ExecContext(ctx, s.q(`
		UPDATE star_wallets
		SET balance = balance - ?, updated_at = ?
		WHERE tenant_id = ? AND user_id = ? AND balance >= ?`),
		cfg.PriceStars, now, tenantID, userID, cfg.PriceStars)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrInsufficientStars
	}
	newBalance := balance - cfg.PriceStars

	purchaseID := "pro_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	ledgerID := "stl_" + uuid.NewString()
	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO star_ledger (id, tenant_id, user_id, delta, kind, idempotency_key, group_id, item_type, item_id, ref_id, reason, created_by, created_at)
		VALUES (?, ?, ?, ?, 'pro_purchase', ?, '', 'pro_plan', ?, ?, ?, ?, ?)`),
		ledgerID, tenantID, userID, -cfg.PriceStars, "pro:"+userID+":"+idem, purchaseID, purchaseID,
		fmt.Sprintf("Aktivasi Paket PRO %d hari", cfg.DurationDays), userID, now); err != nil {
		return nil, err
	}

	// Stack duration jika saat ini PRO masih aktif
	baseTime := now
	var curPlan, curStatus string
	var curValid sql.NullTime
	if err := tx.QueryRowContext(ctx, s.q(`
		SELECT plan, status, valid_until FROM user_entitlements WHERE tenant_id = ? AND user_id = ?`),
		tenantID, userID).Scan(&curPlan, &curStatus, &curValid); err == nil {
		if curPlan == "pro" && curStatus == "active" && curValid.Valid && curValid.Time.UTC().After(now) {
			baseTime = curValid.Time.UTC()
		}
	}
	validUntil := baseTime.Add(time.Duration(cfg.DurationDays) * 24 * time.Hour)

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO user_entitlements (tenant_id, user_id, plan, status, valid_until, source, granted_by, note, created_at, updated_at)
		VALUES (?, ?, 'pro', 'active', ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id, user_id) DO UPDATE SET
			plan = excluded.plan, status = 'active', valid_until = excluded.valid_until, source = excluded.source,
			granted_by = excluded.granted_by, note = excluded.note, updated_at = excluded.updated_at`),
		tenantID, userID, validUntil, paymentMethod, userID, "self_service_pro", now, now); err != nil {
		return nil, err
	}

	_ = insertEntitlementEvent(ctx, tx, s.driverName, tenantID, userID, userID, "set", "pro", validUntil, paymentMethod, "self_service_pro", now)

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO pro_purchases (
			id, tenant_id, user_id, payment_method, stars_spent, duration_days, idempotency_key,
			play_purchase_token_hash, status, valid_from, valid_until, revoked_at, revoke_reason, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, '', 'active', ?, ?, NULL, '', ?)`),
		purchaseID, tenantID, userID, paymentMethod, cfg.PriceStars, cfg.DurationDays, idem,
		baseTime, validUntil, now); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &ProPurchaseResult{
		Purchase: ProPurchase{
			ID:            purchaseID,
			TenantID:      tenantID,
			UserID:        userID,
			PaymentMethod: paymentMethod,
			StarsSpent:    cfg.PriceStars,
			DurationDays:  cfg.DurationDays,
			Idempotency:   idem,
			Status:        "active",
			ValidFrom:     baseTime,
			ValidUntil:    validUntil,
			CreatedAt:     now,
		},
		NewBalance:       newBalance,
		ValidUntil:       validUntil,
		AlreadyProcessed: false,
	}, nil
}

// RevokeProOnPlayVoid mencabut paket PRO hasil pembelian self-service saat Google Play voided.
// Tidak pernah mencabut grant manual dari admin.
func (s *ProStore) RevokeProOnPlayVoid(ctx context.Context, userID, reason string) error {
	now := s.now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, s.q(`
		UPDATE user_entitlements
		SET status = 'revoked', note = ?, updated_at = ?
		WHERE tenant_id = 'default' AND user_id = ? AND plan = 'pro' AND source IN (?, ?)`),
		reason, now, userID, ProPayMethodStar, ProPayMethodPlay)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		_ = insertEntitlementEvent(ctx, tx, s.driverName, "default", userID, "system", "revoke", "pro", nil, "", reason, now)
	}
	if _, err := tx.ExecContext(ctx, s.q(`
		UPDATE pro_purchases
		SET status = 'revoked', revoked_at = ?, revoke_reason = ?
		WHERE user_id = ? AND status = 'active'`),
		now, reason, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *ProStore) ListPurchases(ctx context.Context, limit int) ([]ProPurchase, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT p.id, p.tenant_id, p.user_id, COALESCE(u.username, ''), p.payment_method,
		       p.stars_spent, p.duration_days, p.idempotency_key, p.status,
		       p.valid_from, p.valid_until, p.revoked_at, p.revoke_reason, p.created_at
		FROM pro_purchases p
		LEFT JOIN users u ON u.id = p.user_id
		ORDER BY p.created_at DESC LIMIT ?`), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProPurchase
	for rows.Next() {
		var p ProPurchase
		var revAt sql.NullTime
		if err := rows.Scan(
			&p.ID, &p.TenantID, &p.UserID, &p.Username, &p.PaymentMethod,
			&p.StarsSpent, &p.DurationDays, &p.Idempotency, &p.Status,
			&p.ValidFrom, &p.ValidUntil, &revAt, &p.RevokeReason, &p.CreatedAt,
		); err != nil {
			return nil, err
		}
		if revAt.Valid {
			t := revAt.Time.UTC()
			p.RevokedAt = &t
		}
		p.ValidFrom = p.ValidFrom.UTC()
		p.ValidUntil = p.ValidUntil.UTC()
		p.CreatedAt = p.CreatedAt.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

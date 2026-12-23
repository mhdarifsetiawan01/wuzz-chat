package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

const (
	// UploadSettingsRowID adalah ID tunggal baris konfigurasi global upload.
	UploadSettingsRowID = 1

	// Batas validasi keamanan untuk nilai pengaturan admin.
	MaxDailyUploadFilesLimit = 100000
	MaxDailyUploadMBLimit    = 1048576 // 1 TB

	uploadSettingsCacheTTL = 30 * time.Second
)

// ErrInvalidUploadSettings dikembalikan saat input pengaturan upload tidak valid.
var ErrInvalidUploadSettings = errors.New("pengaturan upload tidak valid")

// UploadSettings menyimpan kebijakan dinamis kuota upload harian & keamanan file.
// Seluruh perubahan melalui Web Admin (/admin/uploads) langsung efektif tanpa redeploy/restart VPS.
type UploadSettings struct {
	DailyQuotaEnabled bool      `json:"daily_quota_enabled"`
	DailyMaxFiles     int       `json:"daily_max_files"`   // 0 = tanpa batas jumlah file
	DailyMaxMB        int       `json:"daily_max_mb"`      // 0 = tanpa batas ukuran MB
	ExemptAdmin       bool      `json:"exempt_admin"`      // true = wuzz_admin bebas kuota harian
	BlockAPKUploads   bool      `json:"block_apk_uploads"` // true = blokir file installer .apk (default 1A)
	UpdatedBy         string    `json:"updated_by,omitempty"`
	UpdatedAt         time.Time `json:"updated_at,omitempty"`
}

// DefaultUploadSettings mengembalikan konfigurasi bawaan produksi.
func DefaultUploadSettings() UploadSettings {
	return UploadSettings{
		DailyQuotaEnabled: true,
		DailyMaxFiles:     100,
		DailyMaxMB:        250,
		ExemptAdmin:       true,
		BlockAPKUploads:   true,
	}
}

// Validate memeriksa rentang aman input UploadSettings.
func (s UploadSettings) Validate() error {
	if s.DailyMaxFiles < 0 || s.DailyMaxFiles > MaxDailyUploadFilesLimit {
		return fmt.Errorf("%w: batas jumlah file harian harus antara 0 dan %d", ErrInvalidUploadSettings, MaxDailyUploadFilesLimit)
	}
	if s.DailyMaxMB < 0 || s.DailyMaxMB > MaxDailyUploadMBLimit {
		return fmt.Errorf("%w: batas volume harian harus antara 0 dan %d MB", ErrInvalidUploadSettings, MaxDailyUploadMBLimit)
	}
	return nil
}

// UploadSettingsStore mengelola baris tunggal upload_settings dengan RAM cache TTL 30 detik & instant invalidation.
type UploadSettingsStore struct {
	db         *sql.DB
	driverName string

	mu        sync.RWMutex
	cached    *UploadSettings
	expiresAt time.Time
}

// NewUploadSettingsStore membuat instance baru UploadSettingsStore.
func NewUploadSettingsStore(db *sql.DB, driverName string) *UploadSettingsStore {
	return &UploadSettingsStore{db: db, driverName: driverName}
}

func (s *UploadSettingsStore) rebind(q string) string {
	return rebindQuery(s.driverName, q)
}

func (s *UploadSettingsStore) invalidate() {
	s.mu.Lock()
	s.cached = nil
	s.expiresAt = time.Time{}
	s.mu.Unlock()
}

// Get mengembalikan pengaturan upload terkini (cache in-memory 30 dtk; auto-seed jika baris belum ada).
func (s *UploadSettingsStore) Get(ctx context.Context) (*UploadSettings, error) {
	if s == nil || s.db == nil {
		d := DefaultUploadSettings()
		return &d, nil
	}

	now := time.Now()
	s.mu.RLock()
	if s.cached != nil && now.Before(s.expiresAt) {
		copyVal := *s.cached
		s.mu.RUnlock()
		return &copyVal, nil
	}
	s.mu.RUnlock()

	var (
		out      UploadSettings
		updBy    sql.NullString
		updAt    sql.NullTime
		updAtRaw any
	)
	q := s.rebind(`SELECT daily_quota_enabled, daily_max_files, daily_max_mb, exempt_admin, block_apk_uploads, updated_by, updated_at FROM upload_settings WHERE id = ?`)
	err := s.db.QueryRowContext(ctx, q, UploadSettingsRowID).Scan(
		&out.DailyQuotaEnabled,
		&out.DailyMaxFiles,
		&out.DailyMaxMB,
		&out.ExemptAdmin,
		&out.BlockAPKUploads,
		&updBy,
		&updAtRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		def := DefaultUploadSettings()
		def.UpdatedAt = time.Now().UTC()
		seedQ := s.rebind(`INSERT INTO upload_settings (id, daily_quota_enabled, daily_max_files, daily_max_mb, exempt_admin, block_apk_uploads, updated_by, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING`)
		if _, serr := s.db.ExecContext(ctx, seedQ, UploadSettingsRowID, def.DailyQuotaEnabled, def.DailyMaxFiles, def.DailyMaxMB, def.ExemptAdmin, def.BlockAPKUploads, "", def.UpdatedAt); serr != nil {
			log.Printf("⚠️ [UploadSettings] Gagal seed baris bawaan: %v", serr)
		}
		out = def
	} else if err != nil {
		return nil, fmt.Errorf("gagal membaca upload_settings: %w", err)
	} else {
		if updBy.Valid {
			out.UpdatedBy = updBy.String
		}
		if t, ok := updAtRaw.(time.Time); ok {
			out.UpdatedAt = t
		} else if updAt.Valid {
			out.UpdatedAt = updAt.Time
		} else if str, ok := updAtRaw.(string); ok && str != "" {
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
				if parsed, perr := time.Parse(layout, str); perr == nil {
					out.UpdatedAt = parsed
					break
				}
			}
		}
	}

	copyForCache := out
	s.mu.Lock()
	s.cached = &copyForCache
	s.expiresAt = now.Add(uploadSettingsCacheTTL)
	s.mu.Unlock()

	return &out, nil
}

// Update memvalidasi dan menyimpan pengaturan upload lalu langsung mengosongkan RAM cache.
func (s *UploadSettingsStore) Update(ctx context.Context, input UploadSettings, updatedBy string) (*UploadSettings, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("upload settings store tidak terkonfigurasi")
	}
	if err := input.Validate(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	input.UpdatedBy = updatedBy
	input.UpdatedAt = now

	q := s.rebind(`INSERT INTO upload_settings (id, daily_quota_enabled, daily_max_files, daily_max_mb, exempt_admin, block_apk_uploads, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			daily_quota_enabled = excluded.daily_quota_enabled,
			daily_max_files = excluded.daily_max_files,
			daily_max_mb = excluded.daily_max_mb,
			exempt_admin = excluded.exempt_admin,
			block_apk_uploads = excluded.block_apk_uploads,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at`)

	if _, err := s.db.ExecContext(ctx, q,
		UploadSettingsRowID,
		input.DailyQuotaEnabled,
		input.DailyMaxFiles,
		input.DailyMaxMB,
		input.ExemptAdmin,
		input.BlockAPKUploads,
		updatedBy,
		now,
	); err != nil {
		return nil, fmt.Errorf("gagal memperbarui upload_settings: %w", err)
	}

	s.invalidate()
	copyOut := input
	return &copyOut, nil
}

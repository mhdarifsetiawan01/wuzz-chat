package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxGroupRoleLabels membatasi jumlah definisi role yang dikirim melalui /api/config.
	MaxGroupRoleLabels = 30
	// MaxGroupRoleLabelLength membatasi panjang teks pil badge agar tidak merusak tata letak bubble HP.
	MaxGroupRoleLabelLength = 24
	// MaxGroupRoleMetadataBytes membatasi ukuran JSON metadata ekstensi per role.
	MaxGroupRoleMetadataBytes = 2048

	roleLabelCacheTTL = 5 * time.Minute
)

var (
	ErrInvalidRoleKey        = errors.New("role_key tidak valid (2–32 huruf kecil/angka/underscore, diawali huruf)")
	ErrInvalidRoleLabel      = errors.New("display_label wajib 1–24 karakter yang terbaca")
	ErrInvalidRoleLabelEN    = errors.New("display_label_en maksimal 24 karakter yang terbaca")
	ErrInvalidBadgeVariant   = errors.New("badge_variant tidak valid (pilih: amber, blue, purple, emerald, rose, slate, none)")
	ErrInvalidRoleMetadata   = errors.New("metadata harus berupa objek JSON valid (maks 2 KB)")
	ErrGroupRoleLimitReached = errors.New("batas maksimal 30 label role grup telah tercapai")
	ErrCoreRoleProtected     = errors.New("role inti (creator, admin, member) tidak dapat dihapus")
	ErrGroupRoleNotFound     = errors.New("label role tidak ditemukan")

	roleKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

	validBadgeVariants = map[string]bool{
		"amber":   true,
		"blue":    true,
		"purple":  true,
		"emerald": true,
		"rose":    true,
		"slate":   true,
		"none":    true,
	}

	coreRoleKeys = map[string]bool{
		"creator": true,
		"admin":   true,
		"member":  true,
	}
)

// GroupRoleLabel mendefinisikan tampilan visual satu role grup yang dikendalikan server.
// Kode role (RoleKey) tetap terpisah dari label tampilan agar RBAC tidak pernah berubah saat label diedit.
type GroupRoleLabel struct {
	RoleKey        string          `json:"role_key"`
	DisplayLabel   string          `json:"display_label"`
	DisplayLabelEN string          `json:"display_label_en,omitempty"`
	BadgeVariant   string          `json:"badge_variant"`
	ShowInChat     bool            `json:"show_in_chat"`
	SortOrder      int             `json:"sort_order"`
	IsCore         bool            `json:"is_core"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	UpdatedBy      string          `json:"updated_by,omitempty"`
	UpdatedAt      time.Time       `json:"updated_at,omitempty"`
}

// UpsertGroupRoleLabelInput adalah input tervalidasi untuk membuat atau memperbarui label role grup.
type UpsertGroupRoleLabelInput struct {
	RoleKey      string `json:"role_key"`
	DisplayLabel string `json:"display_label"`
	// Nil pada update mempertahankan label lama. String kosong menghapus terjemahan.
	DisplayLabelEN *string         `json:"display_label_en,omitempty"`
	BadgeVariant   string          `json:"badge_variant"`
	ShowInChat     bool            `json:"show_in_chat"`
	SortOrder      int             `json:"sort_order"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
}

// DefaultGroupRoleLabels mengembalikan daftar bawaan awal jika tabel masih kosong / fallback offline.
func DefaultGroupRoleLabels() []GroupRoleLabel {
	return []GroupRoleLabel{
		{
			RoleKey:      "creator",
			DisplayLabel: "Creator",
			BadgeVariant: "amber",
			ShowInChat:   true,
			SortOrder:    10,
			IsCore:       true,
			Metadata:     json.RawMessage(`{}`),
		},
		{
			RoleKey:      "admin",
			DisplayLabel: "Admin",
			BadgeVariant: "blue",
			ShowInChat:   true,
			SortOrder:    20,
			IsCore:       true,
			Metadata:     json.RawMessage(`{}`),
		},
		{
			RoleKey:      "member",
			DisplayLabel: "Anggota",
			BadgeVariant: "none",
			ShowInChat:   false,
			SortOrder:    90,
			IsCore:       true,
			Metadata:     json.RawMessage(`{}`),
		},
	}
}

// SanitizeRoleDisplayLabel membersihkan karakter kontrol, zero-width, dan Unicode bidi-override
// untuk mencegah spoofing arah teks (Trojan Source) pada nama role di chat grup.
func SanitizeRoleDisplayLabel(raw string) string {
	var b strings.Builder
	prevSpace := false
	for _, r := range raw {
		if unicode.IsControl(r) ||
			(r >= 0x200B && r <= 0x200F) ||
			(r >= 0x202A && r <= 0x202E) ||
			(r >= 0x2066 && r <= 0x2069) ||
			r == 0xFEFF {
			continue
		}
		if unicode.IsSpace(r) {
			if b.Len() > 0 && !prevSpace {
				b.WriteRune(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimSpace(b.String())
}

// ValidateGroupRoleLabelInput memvalidasi & menormalisasi input upsert label role grup.
func ValidateGroupRoleLabelInput(in UpsertGroupRoleLabelInput) (UpsertGroupRoleLabelInput, error) {
	in.RoleKey = strings.ToLower(strings.TrimSpace(in.RoleKey))
	if !roleKeyPattern.MatchString(in.RoleKey) {
		return in, ErrInvalidRoleKey
	}

	in.DisplayLabel = SanitizeRoleDisplayLabel(in.DisplayLabel)
	n := utf8.RuneCountInString(in.DisplayLabel)
	if n < 1 || n > MaxGroupRoleLabelLength {
		return in, ErrInvalidRoleLabel
	}
	if in.DisplayLabelEN != nil {
		labelEN := SanitizeRoleDisplayLabel(*in.DisplayLabelEN)
		if utf8.RuneCountInString(labelEN) > MaxGroupRoleLabelLength {
			return in, ErrInvalidRoleLabelEN
		}
		in.DisplayLabelEN = &labelEN
	}

	in.BadgeVariant = strings.ToLower(strings.TrimSpace(in.BadgeVariant))
	if in.BadgeVariant == "" {
		in.BadgeVariant = "purple"
	}
	if !validBadgeVariants[in.BadgeVariant] {
		return in, ErrInvalidBadgeVariant
	}

	if in.SortOrder < 0 {
		in.SortOrder = 0
	} else if in.SortOrder > 9999 {
		in.SortOrder = 9999
	}

	metaTrim := strings.TrimSpace(string(in.Metadata))
	if metaTrim == "" || metaTrim == "null" {
		in.Metadata = json.RawMessage(`{}`)
	} else {
		if len(metaTrim) > MaxGroupRoleMetadataBytes || !strings.HasPrefix(metaTrim, "{") || !json.Valid([]byte(metaTrim)) {
			return in, ErrInvalidRoleMetadata
		}
		in.Metadata = json.RawMessage(metaTrim)
	}
	return in, nil
}

// GroupRoleLabelStore mengelola tabel group_role_labels dengan cache in-memory ber-TTL
// sehingga GET /api/config melayani 0 query DB pada jalur panas (hot path).
type GroupRoleLabelStore struct {
	db         *sql.DB
	driverName string

	cacheMu         sync.RWMutex
	cachedItems     []GroupRoleLabel
	cachedVersion   string
	cacheExpiry     time.Time
	cacheGeneration uint64
}

// NewGroupRoleLabelStore membuat store baru dan memastikan seed bawaan tersedia secara idempoten.
func NewGroupRoleLabelStore(db *sql.DB, driverName string) *GroupRoleLabelStore {
	s := &GroupRoleLabelStore{
		db:         db,
		driverName: driverName,
	}
	_ = s.EnsureDefaults(context.Background())
	return s
}

func (s *GroupRoleLabelStore) rebind(q string) string {
	if s.driverName != "postgres" {
		return q
	}
	var b strings.Builder
	idx := 1
	for _, ch := range q {
		if ch == '?' {
			fmt.Fprintf(&b, "$%d", idx)
			idx++
		} else {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func (s *GroupRoleLabelStore) invalidateCache() {
	s.cacheMu.Lock()
	s.cachedItems = nil
	s.cachedVersion = ""
	s.cacheExpiry = time.Time{}
	s.cacheGeneration++
	s.cacheMu.Unlock()
}

func computeRoleLabelsVersion(items []GroupRoleLabel) string {
	// Hash deterministik atas field publik agar berubah setiap kali label/warna/visibilitas diubah.
	type sig struct {
		K string `json:"k"`
		L string `json:"l"`
		E string `json:"en,omitempty"`
		V string `json:"v"`
		S bool   `json:"s"`
		O int    `json:"o"`
		M string `json:"m"`
	}
	payload := make([]sig, 0, len(items))
	for _, it := range items {
		payload = append(payload, sig{
			K: it.RoleKey,
			L: it.DisplayLabel,
			E: it.DisplayLabelEN,
			V: it.BadgeVariant,
			S: it.ShowInChat,
			O: it.SortOrder,
			M: string(it.Metadata),
		})
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// EnsureDefaults mengisi 3 role inti (creator, admin, member) jika belum ada di DB tanpa menimpa editan admin.
func (s *GroupRoleLabelStore) EnsureDefaults(ctx context.Context) error {
	if s == nil || s.db == nil {
		return nil
	}
	now := time.Now().UTC()
	for _, d := range DefaultGroupRoleLabels() {
		q := s.rebind(`
			INSERT INTO group_role_labels (role_key, display_label, badge_variant, show_in_chat, sort_order, metadata, updated_by, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, 'system', ?)
			ON CONFLICT (role_key) DO NOTHING;`)
		if _, err := s.db.ExecContext(ctx, q, d.RoleKey, d.DisplayLabel, d.BadgeVariant, d.ShowInChat, d.SortOrder, string(d.Metadata), now); err != nil {
			return err
		}
	}
	s.invalidateCache()
	return nil
}

// List mengembalikan seluruh label role terurut berdasarkan sort_order, lalu role_key (dengan RAM cache 5 menit).
func (s *GroupRoleLabelStore) List(ctx context.Context) ([]GroupRoleLabel, string, error) {
	if s == nil || s.db == nil {
		defaults := DefaultGroupRoleLabels()
		return defaults, computeRoleLabelsVersion(defaults), nil
	}

	now := time.Now()
	s.cacheMu.RLock()
	if s.cachedItems != nil && now.Before(s.cacheExpiry) {
		out := make([]GroupRoleLabel, len(s.cachedItems))
		copy(out, s.cachedItems)
		ver := s.cachedVersion
		s.cacheMu.RUnlock()
		return out, ver, nil
	}
	generation := s.cacheGeneration
	s.cacheMu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT role_key, display_label, COALESCE(display_label_en, ''), badge_variant, show_in_chat, sort_order, COALESCE(metadata, '{}'), COALESCE(updated_by, ''), updated_at
		FROM group_role_labels
		ORDER BY sort_order ASC, role_key ASC;`)
	if err != nil {
		return nil, "", fmt.Errorf("gagal memuat label role grup: %w", err)
	}
	defer rows.Close()

	items := make([]GroupRoleLabel, 0, 8)
	for rows.Next() {
		var item GroupRoleLabel
		var metaStr string
		if err := rows.Scan(
			&item.RoleKey,
			&item.DisplayLabel,
			&item.DisplayLabelEN,
			&item.BadgeVariant,
			&item.ShowInChat,
			&item.SortOrder,
			&metaStr,
			&item.UpdatedBy,
			&item.UpdatedAt,
		); err != nil {
			return nil, "", fmt.Errorf("gagal membaca baris label role grup: %w", err)
		}
		item.IsCore = coreRoleKeys[item.RoleKey]
		if metaStr == "" || !json.Valid([]byte(metaStr)) {
			item.Metadata = json.RawMessage(`{}`)
		} else {
			item.Metadata = json.RawMessage(metaStr)
		}
		item.UpdatedAt = item.UpdatedAt.UTC()
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(items) == 0 {
		items = DefaultGroupRoleLabels()
	}

	ver := computeRoleLabelsVersion(items)
	s.cacheMu.Lock()
	if s.cacheGeneration == generation {
		s.cachedItems = make([]GroupRoleLabel, len(items))
		copy(s.cachedItems, items)
		s.cachedVersion = ver
		s.cacheExpiry = time.Now().Add(roleLabelCacheTTL)
	}
	s.cacheMu.Unlock()

	return items, ver, nil
}

// GetPublicMap mengembalikan peta publik (ringan, tanpa UpdatedBy/UpdatedAt) dan versi hash-nya untuk GET /api/config.
func (s *GroupRoleLabelStore) GetPublicConfig(ctx context.Context) ([]GroupRoleLabel, string) {
	items, ver, err := s.List(ctx)
	if err != nil || len(items) == 0 {
		defaults := DefaultGroupRoleLabels()
		return defaults, computeRoleLabelsVersion(defaults)
	}
	pub := make([]GroupRoleLabel, 0, len(items))
	for _, it := range items {
		pub = append(pub, GroupRoleLabel{
			RoleKey:        it.RoleKey,
			DisplayLabel:   it.DisplayLabel,
			DisplayLabelEN: it.DisplayLabelEN,
			BadgeVariant:   it.BadgeVariant,
			ShowInChat:     it.ShowInChat,
			SortOrder:      it.SortOrder,
			IsCore:         it.IsCore,
			Metadata:       it.Metadata,
		})
	}
	return pub, ver
}

// Upsert membuat role baru atau memperbarui label/warna/visibilitas role yang sudah ada.
func (s *GroupRoleLabelStore) Upsert(ctx context.Context, raw UpsertGroupRoleLabelInput, actorID string) (*GroupRoleLabel, error) {
	in, err := ValidateGroupRoleLabelInput(raw)
	if err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return nil, errors.New("store tidak tersedia")
	}

	// Cek apakah role sudah ada; jika belum, tegakkan batas maksimal MaxGroupRoleLabels.
	var exists int
	err = s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(1) FROM group_role_labels WHERE role_key = ?`), in.RoleKey).Scan(&exists)
	if err != nil {
		return nil, err
	}
	if exists == 0 {
		var total int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM group_role_labels`).Scan(&total); err != nil {
			return nil, err
		}
		if total >= MaxGroupRoleLabels {
			return nil, ErrGroupRoleLimitReached
		}
	}

	now := time.Now().UTC()
	q := s.rebind(`
		INSERT INTO group_role_labels (role_key, display_label, display_label_en, badge_variant, show_in_chat, sort_order, metadata, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (role_key) DO UPDATE SET
			display_label = excluded.display_label,
			display_label_en = COALESCE(excluded.display_label_en, group_role_labels.display_label_en),
			badge_variant = excluded.badge_variant,
			show_in_chat  = excluded.show_in_chat,
			sort_order    = excluded.sort_order,
			metadata      = excluded.metadata,
			updated_by    = excluded.updated_by,
			updated_at    = excluded.updated_at
		RETURNING COALESCE(display_label_en, '');`)
	var labelEN string
	if err := s.db.QueryRowContext(ctx, q, in.RoleKey, in.DisplayLabel, in.DisplayLabelEN, in.BadgeVariant, in.ShowInChat, in.SortOrder, string(in.Metadata), actorID, now).Scan(&labelEN); err != nil {
		return nil, fmt.Errorf("gagal menyimpan label role grup: %w", err)
	}

	s.invalidateCache()
	return &GroupRoleLabel{
		RoleKey:        in.RoleKey,
		DisplayLabel:   in.DisplayLabel,
		DisplayLabelEN: labelEN,
		BadgeVariant:   in.BadgeVariant,
		ShowInChat:     in.ShowInChat,
		SortOrder:      in.SortOrder,
		IsCore:         coreRoleKeys[in.RoleKey],
		Metadata:       in.Metadata,
		UpdatedBy:      actorID,
		UpdatedAt:      now,
	}, nil
}

// Delete menghapus label role kustom. Role inti (creator, admin, member) selalu ditolak.
func (s *GroupRoleLabelStore) Delete(ctx context.Context, roleKey string) error {
	key := strings.ToLower(strings.TrimSpace(roleKey))
	if !roleKeyPattern.MatchString(key) {
		return ErrInvalidRoleKey
	}
	if coreRoleKeys[key] {
		return ErrCoreRoleProtected
	}
	if s == nil || s.db == nil {
		return errors.New("store tidak tersedia")
	}
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM group_role_labels WHERE role_key = ?`), key)
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrGroupRoleNotFound
	}
	s.invalidateCache()
	return nil
}

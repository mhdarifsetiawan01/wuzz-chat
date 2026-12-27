package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
)

// SQLGroupStore adalah implementasi GroupStore berbasis SQL.
// Dipisahkan dari SQLUserStore untuk membangun domain boundary yang jelas
// antara Identity/Auth domain dan Group domain.
type SQLGroupStore struct {
	db         *sql.DB
	driverName string // "sqlite" atau "postgres"

	// forumLimits menyalakan penegakan batas forum aktif per paket (env FORUM_LIMITS_ENABLED). Mati = perilaku lama.
	forumLimits atomic.Bool
	// createMu menyerialkan pembuatan forum di SQLite (satu proses). Di Postgres dipakai advisory lock per user.
	createMu sync.Mutex
}

// SetForumLimitsEnabled menyalakan/mematikan penegakan batas forum aktif per paket.
func (s *SQLGroupStore) SetForumLimitsEnabled(enabled bool) { s.forumLimits.Store(enabled) }

// NewSQLGroupStore membuat instance baru SQLGroupStore menggunakan *sql.DB yang sudah ada.
// DB yang digunakan adalah koneksi yang sama dengan SQLMessageStore sehingga tidak membuka
// koneksi database tambahan.
func NewSQLGroupStore(db *sql.DB, driverName string) *SQLGroupStore {
	return &SQLGroupStore{
		db:         db,
		driverName: driverName,
	}
}

// groupGroupID adalah helper internal (no-op saat ini, disiapkan untuk normalisasi ID di masa depan).
func (s *SQLGroupStore) groupGroupID(id string) string {
	return id
}

// touchConversation memperbarui timestamp updated_at pada percakapan.
func (s *SQLGroupStore) touchConversation(ctx context.Context, conversationID string, now time.Time) {
	var query string
	if s.driverName == "postgres" {
		query = `UPDATE conversations SET updated_at = $1 WHERE id = $2`
	} else {
		query = `UPDATE conversations SET updated_at = ? WHERE id = ?`
	}
	_, _ = s.db.ExecContext(ctx, query, now, conversationID)
}

// CreateGroup membuat entitas grup baru secara atomik di dalam 1 transaksi database.
func (s *SQLGroupStore) CreateGroup(title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error) {
	return s.CreateGroupWithContext(context.Background(), title, description, avatarURL, creatorID, groupUsername, isPublic, memberIDs)
}

// CreateGroupWithContext membuat entitas grup baru dengan tenant context propagation.
func (s *SQLGroupStore) CreateGroupWithContext(ctx context.Context, title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("nama grup tidak boleh kosong")
	}
	groupUsername = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(groupUsername, "@")))

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tenantID := tenantshared.MustFromContext(ctx).TenantID()
	if tenantID == "default" && creatorID != "" {
		var userTenant string
		var checkUserQuery string
		if s.driverName == "postgres" {
			checkUserQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $1`
		} else {
			checkUserQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?`
		}
		if err := s.db.QueryRowContext(ctx, checkUserQuery, creatorID).Scan(&userTenant); err == nil && userTenant != "" {
			tenantID = userTenant
		}
	}

	// Jika publik dan ada group_username, pastikan unik per tenant
	if isPublic && groupUsername != "" {
		var checkQuery string
		if s.driverName == "postgres" {
			checkQuery = `SELECT COUNT(*) FROM conversations WHERE LOWER(group_username) = $1 AND tenant_id = $2`
		} else {
			checkQuery = `SELECT COUNT(*) FROM conversations WHERE LOWER(group_username) = ? AND tenant_id = ?`
		}
		var exists int
		if err := s.db.QueryRowContext(ctx, checkQuery, groupUsername, tenantID).Scan(&exists); err == nil && exists > 0 {
			return nil, ErrGroupUsernameTaken
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi database: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	groupID := fmt.Sprintf("grp_%s", uuid.New().String())
	now := time.Now().UTC()

	// 1. Insert ke tabel conversations
	var insertConvQuery string
	if s.driverName == "postgres" {
		insertConvQuery = `
			INSERT INTO conversations (
				id, type, title, is_public, group_username, parent_id, expires_at,
				created_by, avatar_url, description, is_e2ee, created_at, updated_at, tenant_id
			) VALUES ($1, 'group', $2, $3, $4, NULL, NULL, $5, $6, $7, false, $8, $9, $10)
		`
	} else {
		insertConvQuery = `
			INSERT INTO conversations (
				id, type, title, is_public, group_username, parent_id, expires_at,
				created_by, avatar_url, description, is_e2ee, created_at, updated_at, tenant_id
			) VALUES (?, 'group', ?, ?, ?, NULL, NULL, ?, ?, ?, false, ?, ?, ?)
		`
	}

	_, err = tx.ExecContext(ctx, insertConvQuery,
		groupID, title, isPublic, groupUsername, creatorID, avatarURL, description, now, now, tenantID,
	)
	if err != nil {
		if isUniqueViolation(err) && groupUsername != "" {
			return nil, ErrGroupUsernameTaken
		}
		return nil, fmt.Errorf("gagal membuat entitas grup: %w", err)
	}

	// 2. Masukkan creator sebagai 'creator'
	var insertMemberQuery string
	if s.driverName == "postgres" {
		insertMemberQuery = `
			INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`
	} else {
		insertMemberQuery = `
			INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES (?, ?, ?, ?)
		`
	}

	_, err = tx.ExecContext(ctx, insertMemberQuery, s.groupGroupID(groupID), creatorID, "creator", now)
	if err != nil {
		return nil, fmt.Errorf("gagal mendaftarkan pembuat grup: %w", err)
	}

	// 3. Masukkan initial members yang dipilih
	memberCount := 1
	for _, mID := range memberIDs {
		mID = strings.TrimSpace(mID)
		if mID == "" || mID == creatorID {
			continue
		}
		// Anggota awal wajib satu tenant dengan grup; user lintas tenant atau tak dikenal diabaikan.
		var memberTenantID string
		var memberTenantQuery string
		if s.driverName == "postgres" {
			memberTenantQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $1`
		} else {
			memberTenantQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?`
		}
		if err := tx.QueryRowContext(ctx, memberTenantQuery, mID).Scan(&memberTenantID); err != nil || memberTenantID != tenantID {
			continue
		}
		if _, err := tx.ExecContext(ctx, insertMemberQuery, groupID, mID, "member", now); err == nil {
			memberCount++
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal komit transaksi grup: %w", err)
	}

	return &GroupDetails{
		ID:            groupID,
		Title:         title,
		Description:   description,
		AvatarURL:     avatarURL,
		IsPublic:      isPublic,
		GroupUsername: groupUsername,
		CreatedBy:     creatorID,
		CreatedAt:     now,
		UpdatedAt:     now,
		MemberCount:   memberCount,
		MyRole:        "creator",
	}, nil
}

// GetUserRoleInGroup memeriksa role user dalam grup tertentu ('creator', 'admin', 'member', atau '' jika bukan member).
func (s *SQLGroupStore) GetUserRoleInGroup(conversationID, userID string) (string, error) {
	var query string
	if s.driverName == "postgres" {
		query = `SELECT COALESCE(role, 'member') FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
	} else {
		query = `SELECT COALESCE(role, 'member') FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
	}

	var role string
	err := s.db.QueryRow(query, conversationID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return role, nil
}

// GetGroupDetails mengambil detail informasi grup.
func (s *SQLGroupStore) GetGroupSummary(conversationID string) (*GroupDetails, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := `
		SELECT
			id, COALESCE(tenant_id, 'default'), title, description, avatar_url, is_public,
			COALESCE(group_username, ''), COALESCE(parent_id, ''),
			created_by, created_at, updated_at,
			COALESCE(status, 'active'), expires_at, COALESCE(ai_summary, '')
		FROM conversations
		WHERE id = ? AND type = 'group'`
	if s.driverName == "postgres" {
		query = strings.Replace(query, "id = ?", "id = $1", 1)
	}

	var g GroupDetails
	err := s.db.QueryRowContext(ctx, query, conversationID).Scan(
		&g.ID, &g.TenantID, &g.Title, &g.Description, &g.AvatarURL, &g.IsPublic,
		&g.GroupUsername, &g.ParentID, &g.CreatedBy, &g.CreatedAt, &g.UpdatedAt,
		&g.Status, &g.ExpiresAt, &g.AISummary,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *SQLGroupStore) GetGroupDetails(conversationID, currentUserID string) (*GroupDetails, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var convQuery string
	if s.driverName == "postgres" {
		convQuery = `
			SELECT 
				c.id, COALESCE(c.tenant_id, 'default'), c.title, c.description, c.avatar_url, c.is_public, 
				COALESCE(c.group_username, ''), COALESCE(c.parent_id, ''),
				c.created_by, c.created_at, c.updated_at,
				COALESCE(c.status, 'active'), c.deleted_at, c.purge_after, c.expires_at, COALESCE(c.ai_summary, ''),
				gp.require_approval, gp.member_permissions, pg.enabled
			FROM conversations c
			LEFT JOIN group_permissions gp ON gp.group_id = c.id
			LEFT JOIN paid_groups pg ON pg.group_id = c.id
			WHERE c.id = $1 AND c.type = 'group'
		`
	} else {
		convQuery = `
			SELECT 
				c.id, COALESCE(c.tenant_id, 'default'), c.title, c.description, c.avatar_url, c.is_public, 
				COALESCE(c.group_username, ''), COALESCE(c.parent_id, ''),
				c.created_by, c.created_at, c.updated_at,
				COALESCE(c.status, 'active'), c.deleted_at, c.purge_after, c.expires_at, COALESCE(c.ai_summary, ''),
				gp.require_approval, gp.member_permissions, pg.enabled
			FROM conversations c
			LEFT JOIN group_permissions gp ON gp.group_id = c.id
			LEFT JOIN paid_groups pg ON pg.group_id = c.id
			WHERE c.id = ? AND c.type = 'group'
		`
	}

	var g GroupDetails
	var reqApp, paidEnabled sql.NullBool
	var memPermsRaw sql.NullString
	err := s.db.QueryRowContext(ctx, convQuery, conversationID).Scan(
		&g.ID, &g.TenantID, &g.Title, &g.Description, &g.AvatarURL, &g.IsPublic,
		&g.GroupUsername, &g.ParentID, &g.CreatedBy, &g.CreatedAt, &g.UpdatedAt,
		&g.Status, &g.DeletedAt, &g.PurgeAfter, &g.ExpiresAt, &g.AISummary, &reqApp, &memPermsRaw, &paidEnabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	if g.ParentID == "" {
		g.RequireApproval = !g.IsPublic
		if reqApp.Valid {
			g.RequireApproval = reqApp.Bool
		} else if paidEnabled.Valid && paidEnabled.Bool {
			g.RequireApproval = false
		}
		mp := decodeMemberPerms(memPermsRaw.String)
		g.MemberPermissions = &mp
	}

	// Strict Tenant Isolation Gate: Pemanggil (jika user ada) WAJIB berasal dari tenant yang sama dengan grup
	if currentUserID != "" {
		var callerTenantID string
		var userQuery string
		if s.driverName == "postgres" {
			userQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $1`
		} else {
			userQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?`
		}
		if err := s.db.QueryRowContext(ctx, userQuery, currentUserID).Scan(&callerTenantID); err == nil {
			if g.TenantID != callerTenantID {
				return nil, ErrGroupNotFound
			}
		}
	}

	// Strict Parent-Membership Gate: Jika ini subgrup, pemanggil WAJIB anggota aktif grup induk
	if g.ParentID != "" {
		isParentMember, err := s.IsParentMember(g.ParentID, currentUserID)
		if err != nil || !isParentMember {
			return nil, ErrUnauthorizedGroup
		}
	}

	// Cek role pemanggil
	myRole, _ := s.GetUserRoleInGroup(conversationID, currentUserID)
	g.MyRole = myRole

	// Proteksi BOLA: Jika grup privat dan pemanggil bukan anggota -> tolak akses!
	if !g.IsPublic && myRole == "" && g.ParentID == "" {
		return nil, ErrUnauthorizedGroup
	}

	// Hitung total member
	var countQuery string
	if s.driverName == "postgres" {
		countQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = $1`
	} else {
		countQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = ?`
	}
	_ = s.db.QueryRowContext(ctx, countQuery, conversationID).Scan(&g.MemberCount)

	// Muat status bisu pemanggil dari grup induk (berlaku untuk grp_ maupun sub_)
	if currentUserID != "" {
		muteGroupID := conversationID
		if g.ParentID != "" {
			muteGroupID = g.ParentID
		}
		if strings.HasPrefix(muteGroupID, "grp_") {
			var muteQ string
			if s.driverName == "postgres" {
				muteQ = `SELECT COALESCE(role, 'member'), muted_until, COALESCE(mute_reason, '') FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
			} else {
				muteQ = `SELECT COALESCE(role, 'member'), muted_until, COALESCE(mute_reason, '') FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
			}
			var parentRole string
			var mu sql.NullTime
			var mr string
			if err := s.db.QueryRowContext(ctx, muteQ, muteGroupID, currentUserID).Scan(&parentRole, &mu, &mr); err == nil {
				if parentRole != "creator" && mu.Valid && mu.Time.UTC().After(time.Now().UTC()) {
					t := mu.Time.UTC()
					g.MyMutedUntil = &t
					g.MyIsMuted = true
					g.MyIsMutedPerm = IsPermanentMute(&t)
					g.MyMuteReason = mr
				}
			}
		}
	}

	return &g, nil
}

// GetGroupMembers mengambil daftar seluruh anggota dalam suatu grup.
func (s *SQLGroupStore) GetGroupMembers(conversationID string) ([]GroupMemberItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string
	if s.driverName == "postgres" {
		query = `
			SELECT 
				u.id, 
				u.username, 
				u.display_name, 
				COALESCE(u.avatar_url, '') AS avatar_url, 
				COALESCE(cm.role, 'member') AS role,
				COALESCE(u.is_verified, false) AS is_verified,
				cm.joined_at,
				cm.muted_until,
				COALESCE(cm.mute_reason, '') AS mute_reason
			FROM conversation_members cm
			JOIN users u ON cm.user_id = u.id
			WHERE cm.conversation_id = $1
			ORDER BY 
				CASE 
					WHEN cm.role = 'creator' THEN 1
					WHEN cm.role = 'admin' THEN 2
					ELSE 3
				END ASC,
				cm.joined_at ASC
		`
	} else {
		query = `
			SELECT 
				u.id, 
				u.username, 
				u.display_name, 
				COALESCE(u.avatar_url, '') AS avatar_url, 
				COALESCE(cm.role, 'member') AS role,
				COALESCE(u.is_verified, false) AS is_verified,
				cm.joined_at,
				cm.muted_until,
				COALESCE(cm.mute_reason, '') AS mute_reason
			FROM conversation_members cm
			JOIN users u ON cm.user_id = u.id
			WHERE cm.conversation_id = ?
			ORDER BY 
				CASE 
					WHEN cm.role = 'creator' THEN 1
					WHEN cm.role = 'admin' THEN 2
					ELSE 3
				END ASC,
				cm.joined_at ASC
		`
	}

	rows, err := s.db.QueryContext(ctx, query, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	now := time.Now().UTC()
	var members []GroupMemberItem
	for rows.Next() {
		var m GroupMemberItem
		var mu sql.NullTime
		var mr string
		if err := rows.Scan(
			&m.UserID, &m.Username, &m.DisplayName, &m.AvatarURL,
			&m.Role, &m.IsVerified, &m.JoinedAt, &mu, &mr,
		); err != nil {
			continue
		}
		if m.Role != "creator" && mu.Valid && mu.Time.UTC().After(now) {
			t := mu.Time.UTC()
			m.MutedUntil = &t
			m.IsMuted = true
			m.IsMutedPermanent = IsPermanentMute(&t)
			m.MuteReason = mr
		}
		members = append(members, m)
	}

	return members, nil
}

// JoinPublicGroup mengizinkan pengguna umum melakukan self-join ke grup publik.
func (s *SQLGroupStore) JoinPublicGroup(conversationID, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Pastikan grup ada, aktif, dan bersifat publik, sekaligus ambil tenant_id & require_approval grup
	var isPublic bool
	var groupTenantID, convStatus string
	var reqApp sql.NullBool
	var checkQuery string
	if s.driverName == "postgres" {
		checkQuery = `SELECT c.is_public, COALESCE(c.tenant_id, 'default'), COALESCE(c.status, 'active'), gp.require_approval
			FROM conversations c LEFT JOIN group_permissions gp ON gp.group_id = c.id
			WHERE c.id = $1 AND c.type = 'group'`
	} else {
		checkQuery = `SELECT c.is_public, COALESCE(c.tenant_id, 'default'), COALESCE(c.status, 'active'), gp.require_approval
			FROM conversations c LEFT JOIN group_permissions gp ON gp.group_id = c.id
			WHERE c.id = ? AND c.type = 'group'`
	}

	err := s.db.QueryRowContext(ctx, checkQuery, conversationID).Scan(&isPublic, &groupTenantID, &convStatus, &reqApp)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGroupNotFound
	}
	if err != nil {
		return err
	}
	if convStatus == "pending_deletion" {
		return ErrGroupPendingDeletion
	}
	if !isPublic {
		return ErrNotPublicGroup
	}
	if reqApp.Valid && reqApp.Bool {
		return ErrApprovalRequired
	}

	// 1b. Strict Tenant Gate: Pastikan user berasal dari tenant yang sama dengan grup publik
	var userTenantID string
	var userQuery string
	if s.driverName == "postgres" {
		userQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $1`
	} else {
		userQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?`
	}
	if err := s.db.QueryRowContext(ctx, userQuery, userID).Scan(&userTenantID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUserNotFound
		}
		return err
	}
	if groupTenantID != userTenantID {
		return ErrGroupNotFound // jangan bocorkan grup milik tenant lain
	}

	// 2. Periksa apakah sudah menjadi anggota
	role, err := s.GetUserRoleInGroup(conversationID, userID)
	if err == nil && role != "" {
		return ErrAlreadyGroupMember
	}

	// 3. Masukkan sebagai member baru
	now := time.Now().UTC()
	var insertQuery string
	if s.driverName == "postgres" {
		insertQuery = `
			INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, 'member', $3)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`
	} else {
		insertQuery = `
			INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES (?, ?, 'member', ?)
		`
	}

	if _, err := s.db.ExecContext(ctx, insertQuery, conversationID, userID, now); err != nil {
		return fmt.Errorf("gagal bergabung ke grup: %w", err)
	}

	// Update timestamp obrolan
	s.touchConversation(ctx, conversationID, now)
	return nil
}

// AddGroupMembers menambahkan anggota-anggota baru oleh Creator atau Admin.
func (s *SQLGroupStore) AddGroupMembers(conversationID, actorUserID string, userIDs []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	actorRole, err := s.GetUserRoleInGroup(conversationID, actorUserID)
	if err != nil || (actorRole != "creator" && actorRole != "admin") {
		return ErrUnauthorizedGroup
	}

	// Ambil tenant_id & status grup untuk mencegah injeksi anggota lintas tenant atau ke grup pending_deletion
	var groupTenantID, convStatus string
	var convQuery string
	if s.driverName == "postgres" {
		convQuery = `SELECT COALESCE(tenant_id, 'default'), COALESCE(status, 'active') FROM conversations WHERE id = $1`
	} else {
		convQuery = `SELECT COALESCE(tenant_id, 'default'), COALESCE(status, 'active') FROM conversations WHERE id = ?`
	}
	if err := s.db.QueryRowContext(ctx, convQuery, conversationID).Scan(&groupTenantID, &convStatus); err != nil {
		return ErrGroupNotFound
	}
	if convStatus == "pending_deletion" {
		return ErrGroupPendingDeletion
	}

	now := time.Now().UTC()
	var insertQuery string
	var userTenantQuery string
	if s.driverName == "postgres" {
		insertQuery = `
			INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, 'member', $3)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`
		userTenantQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $1`
	} else {
		insertQuery = `
			INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES (?, ?, 'member', ?)
		`
		userTenantQuery = `SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?`
	}

	for _, uID := range userIDs {
		uID = strings.TrimSpace(uID)
		if uID == "" {
			continue
		}

		// Validasi tenant anggota
		var memberTenantID string
		if err := s.db.QueryRowContext(ctx, userTenantQuery, uID).Scan(&memberTenantID); err != nil {
			continue // user tidak ditemukan
		}
		if memberTenantID != groupTenantID {
			continue // abaikan user lintas tenant untuk mencegah cross-tenant data leakage
		}

		_, _ = s.db.ExecContext(ctx, insertQuery, conversationID, uID, now)
	}

	s.touchConversation(ctx, conversationID, now)
	return nil
}

// RemoveGroupMember mengeluarkan anggota dari grup (Kick oleh Admin/Creator, atau Self-Leave).
// Berjalan atomik dalam satu transaksi dengan penguncian baris conversations (FOR UPDATE di Postgres)
// untuk mencegah grup induk (grp_) menjadi yatim tanpa pemilik akibat error query atau race condition.
func (s *SQLGroupStore) RemoveGroupMember(conversationID, actorUserID, targetUserID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi keluar grup: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Kunci baris percakapan paling awal (urutan kunci deterministik: conversations -> ... -> conversation_members).
	var convType, convStatus, parentID string
	var lockQuery string
	if s.driverName == "postgres" {
		lockQuery = `SELECT COALESCE(type, ''), COALESCE(status, 'active'), COALESCE(parent_id, '') FROM conversations WHERE id = $1 FOR UPDATE`
	} else {
		lockQuery = `SELECT COALESCE(type, ''), COALESCE(status, 'active'), COALESCE(parent_id, '') FROM conversations WHERE id = ?`
	}
	if err := tx.QueryRowContext(ctx, lockQuery, conversationID).Scan(&convType, &convStatus, &parentID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGroupNotFound
		}
		return fmt.Errorf("gagal membaca status percakapan: %w", err)
	}

	var roleQuery string
	if s.driverName == "postgres" {
		roleQuery = `SELECT role FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
	} else {
		roleQuery = `SELECT role FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
	}

	var targetRole string
	if err := tx.QueryRowContext(ctx, roleQuery, conversationID, targetUserID).Scan(&targetRole); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("pengguna bukan anggota grup")
		}
		return fmt.Errorf("gagal membaca status keanggotaan target: %w", err)
	}

	isMainGroup := !strings.HasPrefix(conversationID, "sub_") && strings.TrimSpace(parentID) == "" &&
		(strings.HasPrefix(conversationID, "grp_") || convType == "group")

	// Skenario 1: Self-Leave (pengguna keluar secara mandiri)
	if actorUserID == targetUserID {
		if isMainGroup && targetRole == "creator" {
			// Fail-closed: pemilik grup induk TIDAK boleh keluar langsung agar grup tidak pernah menjadi yatim.
			var memberCount int
			var cQuery string
			if s.driverName == "postgres" {
				cQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = $1`
			} else {
				cQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = ?`
			}
			if err := tx.QueryRowContext(ctx, cQuery, conversationID).Scan(&memberCount); err != nil {
				return fmt.Errorf("gagal memeriksa jumlah anggota grup: %w", err)
			}
			if memberCount > 1 {
				return ErrCreatorMustTransfer
			}
			return ErrCreatorMustDelete
		}
	} else {
		// Skenario 2: Kick oleh user lain — ditolak bila grup sedang dijadwalkan dihapus.
		if convStatus == "pending_deletion" {
			return ErrGroupPendingDeletion
		}
		var actorRole string
		if err := tx.QueryRowContext(ctx, roleQuery, conversationID, actorUserID).Scan(&actorRole); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrUnauthorizedGroup
			}
			return fmt.Errorf("gagal membaca peran pelaku: %w", err)
		}
		if actorRole != "creator" && actorRole != "admin" {
			return ErrUnauthorizedGroup
		}
		// Admin/Creator tidak boleh menendang Creator
		if targetRole == "creator" {
			return ErrCannotKickCreator
		}
		// Admin biasa tidak boleh menendang sesama Admin (hanya Creator yang boleh)
		if actorRole == "admin" && targetRole == "admin" {
			return errors.New("admin tidak dapat mengeluarkan sesama admin")
		}
	}

	var delQuery string
	if s.driverName == "postgres" {
		delQuery = `DELETE FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
	} else {
		delQuery = `DELETE FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
	}

	res, err := tx.ExecContext(ctx, delQuery, conversationID, targetUserID)
	if err != nil {
		return fmt.Errorf("gagal mengeluarkan anggota dari grup: %w", err)
	}
	if affected, aerr := res.RowsAffected(); aerr == nil && affected == 0 {
		return errors.New("pengguna bukan anggota grup")
	}

	now := time.Now().UTC()
	var touchQuery string
	if s.driverName == "postgres" {
		touchQuery = `UPDATE conversations SET updated_at = $1 WHERE id = $2`
	} else {
		touchQuery = `UPDATE conversations SET updated_at = ? WHERE id = ?`
	}
	if _, err := tx.ExecContext(ctx, touchQuery, now, conversationID); err != nil {
		return fmt.Errorf("gagal memperbarui waktu grup: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gagal menyelesaikan transaksi keluar grup: %w", err)
	}
	return nil
}

// UpdateMemberRole mengubah role seorang anggota ('admin' atau 'member').
func (s *SQLGroupStore) UpdateMemberRole(conversationID, actorUserID, targetUserID, newRole string) error {
	newRole = strings.ToLower(strings.TrimSpace(newRole))
	if newRole != "admin" && newRole != "member" {
		return errors.New("role tidak valid (hanya 'admin' atau 'member')")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if status, serr := s.conversationStatus(ctx, conversationID); serr == nil && status == "pending_deletion" {
		return ErrGroupPendingDeletion
	}

	actorRole, err := s.GetUserRoleInGroup(conversationID, actorUserID)
	if err != nil || (actorRole != "creator" && actorRole != "admin") {
		return ErrUnauthorizedGroup
	}

	targetRole, err := s.GetUserRoleInGroup(conversationID, targetUserID)
	if err != nil || targetRole == "" {
		return errors.New("pengguna bukan anggota grup")
	}

	if targetRole == "creator" {
		return ErrCannotDemoteCreator
	}

	var updateQuery string
	if s.driverName == "postgres" {
		updateQuery = `UPDATE conversation_members SET role = $1 WHERE conversation_id = $2 AND user_id = $3`
	} else {
		updateQuery = `UPDATE conversation_members SET role = ? WHERE conversation_id = ? AND user_id = ?`
	}

	if _, err := s.db.ExecContext(ctx, updateQuery, newRole, conversationID, targetUserID); err != nil {
		return fmt.Errorf("gagal memperbarui role anggota: %w", err)
	}

	return nil
}

// UpdateGroupInfo memperbarui informasi profil grup (nama, deskripsi, avatar, visibilitas).
func (s *SQLGroupStore) UpdateGroupInfo(conversationID, actorUserID, title, description, avatarURL string, isPublic *bool, groupUsername *string) error {
	return s.UpdateGroupInfoEx(context.Background(), UpdateGroupInfoOptions{
		ConversationID: conversationID,
		ActorUserID:    actorUserID,
		Title:          title,
		Description:    description,
		DescriptionSet: true,
		AvatarURL:      avatarURL,
		IsPublic:       isPublic,
		GroupUsername:  groupUsername,
	})
}

// UpdateGroupInfoEx memperbarui info grup secara fleksibel: mendukung mode avatar-only dan remove_avatar eksplisit.
func (s *SQLGroupStore) UpdateGroupInfoEx(ctx context.Context, opts UpdateGroupInfoOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if status, serr := s.conversationStatus(ctx, opts.ConversationID); serr == nil && status == "pending_deletion" {
		return ErrGroupPendingDeletion
	}

	actorRole, err := s.GetUserRoleInGroup(opts.ConversationID, opts.ActorUserID)
	if err != nil || (actorRole != "creator" && actorRole != "admin") {
		return ErrUnauthorizedGroup
	}

	trimmedTitle := strings.TrimSpace(opts.Title)
	avatarOnly := trimmedTitle == "" && !opts.DescriptionSet && opts.IsPublic == nil && opts.GroupUsername == nil && (opts.AvatarURL != "" || opts.RemoveAvatar)
	if !avatarOnly && trimmedTitle == "" {
		return errors.New("nama grup tidak boleh kosong")
	}

	now := time.Now().UTC()
	if avatarOnly {
		if opts.RemoveAvatar {
			var q string
			if s.driverName == "postgres" {
				q = `UPDATE conversations SET avatar_url = '', updated_at = $1 WHERE id = $2 AND type = 'group'`
			} else {
				q = `UPDATE conversations SET avatar_url = '', updated_at = ? WHERE id = ? AND type = 'group'`
			}
			_, err = s.db.ExecContext(ctx, q, now, opts.ConversationID)
			return err
		}
		var q string
		if s.driverName == "postgres" {
			q = `UPDATE conversations SET avatar_url = $1, updated_at = $2 WHERE id = $3 AND type = 'group'`
		} else {
			q = `UPDATE conversations SET avatar_url = ?, updated_at = ? WHERE id = ? AND type = 'group'`
		}
		_, err = s.db.ExecContext(ctx, q, opts.AvatarURL, now, opts.ConversationID)
		return err
	}

	var cleanUsername string
	if opts.GroupUsername != nil {
		cleanUsername = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(*opts.GroupUsername, "@")))
		if cleanUsername != "" {
			var checkQuery string
			if s.driverName == "postgres" {
				checkQuery = `SELECT COUNT(*) FROM conversations WHERE LOWER(group_username) = $1 AND id != $2`
			} else {
				checkQuery = `SELECT COUNT(*) FROM conversations WHERE LOWER(group_username) = ? AND id != ?`
			}
			var exists int
			if err := s.db.QueryRowContext(ctx, checkQuery, cleanUsername, opts.ConversationID).Scan(&exists); err == nil && exists > 0 {
				return ErrGroupUsernameTaken
			}
		}
	}

	var pubVal interface{}
	if opts.IsPublic != nil {
		pubVal = *opts.IsPublic
	}
	var uVal interface{}
	if opts.GroupUsername != nil {
		uVal = cleanUsername
	}

	var updateQuery string
	var args []interface{}
	if s.driverName == "postgres" {
		avatarExpr := "COALESCE(NULLIF($%d, ''), avatar_url)"
		descClause := ""
		idx := 2
		args = append(args, trimmedTitle)
		if opts.DescriptionSet {
			descClause = fmt.Sprintf(", description = $%d", idx)
			args = append(args, opts.Description)
			idx++
		}
		if opts.RemoveAvatar {
			avatarExpr = "''"
		} else {
			avatarExpr = fmt.Sprintf(avatarExpr, idx)
			args = append(args, opts.AvatarURL)
			idx++
		}
		pubIdx := idx
		idx++
		userIdx := idx
		idx++
		nowIdx := idx
		idx++
		idIdx := idx
		args = append(args, pubVal, uVal, now, opts.ConversationID)
		updateQuery = fmt.Sprintf(`
			UPDATE conversations
			SET title = $1%s, avatar_url = %s,
			    is_public = COALESCE($%d::boolean, is_public),
			    group_username = COALESCE($%d::text, group_username),
			    updated_at = $%d
			WHERE id = $%d AND type = 'group'
		`, descClause, avatarExpr, pubIdx, userIdx, nowIdx, idIdx)
	} else {
		avatarExpr := "COALESCE(NULLIF(?, ''), avatar_url)"
		descClause := ""
		args = append(args, trimmedTitle)
		if opts.DescriptionSet {
			descClause = ", description = ?"
			args = append(args, opts.Description)
		}
		if opts.RemoveAvatar {
			avatarExpr = "''"
		} else {
			args = append(args, opts.AvatarURL)
		}
		args = append(args, pubVal, uVal, now, opts.ConversationID)
		updateQuery = fmt.Sprintf(`
			UPDATE conversations
			SET title = ?%s, avatar_url = %s,
			    is_public = COALESCE(?, is_public),
			    group_username = COALESCE(?, group_username),
			    updated_at = ?
			WHERE id = ? AND type = 'group'
		`, descClause, avatarExpr)
	}

	_, err = s.db.ExecContext(ctx, updateQuery, args...)
	if isUniqueViolation(err) {
		return ErrGroupUsernameTaken
	}
	return err
}

// SearchPublicGroups mencari grup publik yang cocok dengan query nama atau @username.
func (s *SQLGroupStore) SearchPublicGroups(query string, limit int) ([]GroupDetails, error) {
	return s.SearchPublicGroupsWithContext(context.Background(), query, limit)
}

// SearchPublicGroupsWithContext mencari grup publik dengan tenant filtering.
func (s *SQLGroupStore) SearchPublicGroupsWithContext(ctx context.Context, query string, limit int) ([]GroupDetails, error) {
	query = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(query, "@")))
	if query == "" {
		return []GroupDetails{}, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tenantID := tenantshared.MustFromContext(ctx).TenantID()

	pattern := "%" + escapeLikePattern(query) + "%"
	var sqlQuery string
	if s.driverName == "postgres" {
		sqlQuery = `
			SELECT 
				c.id, c.title, c.description, c.avatar_url, c.is_public,
				COALESCE(c.group_username, ''), c.created_by, c.created_at, c.updated_at,
				(SELECT COUNT(*) FROM conversation_members cm WHERE cm.conversation_id = c.id) AS member_count,
				COALESCE(gp.require_approval, false)
			FROM conversations c
			LEFT JOIN group_permissions gp ON gp.group_id = c.id
			WHERE c.type = 'group' AND c.is_public = true AND c.tenant_id = $3
			  AND COALESCE(c.status, 'active') = 'active'
			  AND (LOWER(c.title) LIKE $1 ESCAPE '\' OR LOWER(c.group_username) LIKE $1 ESCAPE '\')
			ORDER BY c.updated_at DESC
			LIMIT $2
		`
	} else {
		sqlQuery = `
			SELECT 
				c.id, c.title, c.description, c.avatar_url, c.is_public,
				COALESCE(c.group_username, ''), c.created_by, c.created_at, c.updated_at,
				(SELECT COUNT(*) FROM conversation_members cm WHERE cm.conversation_id = c.id) AS member_count,
				COALESCE(gp.require_approval, 0)
			FROM conversations c
			LEFT JOIN group_permissions gp ON gp.group_id = c.id
			WHERE c.type = 'group' AND c.is_public = true AND c.tenant_id = ?
			  AND COALESCE(c.status, 'active') = 'active'
			  AND (LOWER(c.title) LIKE ? ESCAPE '\' OR LOWER(c.group_username) LIKE ? ESCAPE '\')
			ORDER BY c.updated_at DESC
			LIMIT ?
		`
	}

	var rows *sql.Rows
	var err error
	if s.driverName == "postgres" {
		rows, err = s.db.QueryContext(ctx, sqlQuery, pattern, limit, tenantID)
	} else {
		rows, err = s.db.QueryContext(ctx, sqlQuery, tenantID, pattern, pattern, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []GroupDetails
	for rows.Next() {
		var g GroupDetails
		if err := rows.Scan(
			&g.ID, &g.Title, &g.Description, &g.AvatarURL, &g.IsPublic,
			&g.GroupUsername, &g.CreatedBy, &g.CreatedAt, &g.UpdatedAt,
			&g.MemberCount, &g.RequireApproval,
		); err != nil {
			continue
		}
		groups = append(groups, g)
	}

	return groups, nil
}

// CreateSubGroup membuat subgrup topik baru di bawah grup induk secara atomik.
func (s *SQLGroupStore) CreateSubGroup(parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error) {
	return s.CreateSubGroupWithContext(context.Background(), parentID, title, description, creatorID, duration, isPublic)
}

// CreateSubGroupWithContext membuat subgrup topik baru dengan context tenant.
func (s *SQLGroupStore) CreateSubGroupWithContext(ctx context.Context, parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, errors.New("nama subgrup tidak boleh kosong")
	}
	if len(title) > 128 {
		return nil, errors.New("nama subgrup maksimal 128 karakter")
	}
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return nil, errors.New("parent_id grup utama wajib disertakan")
	}
	creatorID = strings.TrimSpace(creatorID)
	if creatorID == "" {
		return nil, errors.New("creator_id tidak valid")
	}

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tenantID := tenantshared.MustFromContext(ctx).TenantID()
	if tenantID == "default" && parentID != "" {
		var parentTenant string
		var checkParentQuery string
		if s.driverName == "postgres" {
			checkParentQuery = `SELECT COALESCE(tenant_id, 'default') FROM conversations WHERE id = $1`
		} else {
			checkParentQuery = `SELECT COALESCE(tenant_id, 'default') FROM conversations WHERE id = ?`
		}
		if err := s.db.QueryRowContext(ctx, checkParentQuery, parentID).Scan(&parentTenant); err == nil && parentTenant != "" {
			tenantID = parentTenant
		}
	}

	// 1. Verifikasi bahwa parent group ada, aktif, dan bertipe 'group'
	var parentType, parentStatus string
	var parentCheckQuery string
	if s.driverName == "postgres" {
		parentCheckQuery = `SELECT type, COALESCE(status, 'active') FROM conversations WHERE id = $1`
	} else {
		parentCheckQuery = `SELECT type, COALESCE(status, 'active') FROM conversations WHERE id = ?`
	}
	err := s.db.QueryRowContext(ctx, parentCheckQuery, parentID).Scan(&parentType, &parentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("grup utama tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if parentStatus == "pending_deletion" {
		return nil, ErrGroupPendingDeletion
	}

	// 2. Strict Parent-Membership Gate & RBAC: Pastikan creator adalah admin atau pembuat di parent group (UUID check)
	role, err := s.GetUserRoleInGroup(parentID, creatorID)
	if err != nil {
		return nil, err
	}
	if role != "creator" && role != "admin" {
		return nil, ErrUnauthorizedGroup
	}

	// 3. Validasi & Kalkulasi TTL Server-Side secara deterministik
	now := time.Now().UTC()
	durationDays, ok := SubGroupDurationDays(duration)
	if !ok {
		return nil, errors.New("durasi tidak valid: hanya mendukung 1 minggu (7_days) atau 1 bulan (30_days)")
	}
	expiresAt := now.AddDate(0, 0, 7)
	if durationDays == 30 {
		expiresAt = now.AddDate(0, 1, 0) // satu bulan kalender, bukan 30 x 24 jam
	}

	// Batas paket hanya ditegakkan di tenant publik; tenant B2B belum punya paket (Business ditunda).
	enforceLimit := s.forumLimits.Load() && tenantID == entitlement.DefaultTenant
	if enforceLimit && s.driverName != "postgres" {
		s.createMu.Lock()
		defer s.createMu.Unlock()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi database: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if enforceLimit {
		if err := s.enforceForumLimit(ctx, tx, tenantID, creatorID, durationDays, now); err != nil {
			return nil, err
		}
	}

	subGroupID := fmt.Sprintf("sub_%s", uuid.New().String())

	// 4. Insert ke tabel conversations
	var insertConvQuery string
	if s.driverName == "postgres" {
		insertConvQuery = `
			INSERT INTO conversations (
				id, type, title, is_public, group_username, parent_id, expires_at,
				created_by, avatar_url, description, is_e2ee, status, ai_summary, created_at, updated_at, tenant_id
			) VALUES ($1, 'group', $2, $3, '', $4, $5, $6, '', $7, false, 'active', '', $8, $9, $10)
		`
	} else {
		insertConvQuery = `
			INSERT INTO conversations (
				id, type, title, is_public, group_username, parent_id, expires_at,
				created_by, avatar_url, description, is_e2ee, status, ai_summary, created_at, updated_at, tenant_id
			) VALUES (?, 'group', ?, ?, '', ?, ?, ?, '', ?, false, 'active', '', ?, ?, ?)
		`
	}

	_, err = tx.ExecContext(ctx, insertConvQuery,
		subGroupID, title, isPublic, parentID, expiresAt, creatorID, description, now, now, tenantID,
	)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat entitas subgrup: %w", err)
	}

	// 5. Masukkan creator sebagai member 'creator'
	var insertMemberQuery string
	if s.driverName == "postgres" {
		insertMemberQuery = `
			INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, 'creator', $3)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`
	} else {
		insertMemberQuery = `
			INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES (?, ?, 'creator', ?)
		`
	}
	_, err = tx.ExecContext(ctx, insertMemberQuery, subGroupID, creatorID, now)
	if err != nil {
		return nil, fmt.Errorf("gagal mendaftarkan pembuat subgrup: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal commit transaksi subgrup: %w", err)
	}

	return &GroupDetails{
		ID:          subGroupID,
		Title:       title,
		Description: description,
		IsPublic:    isPublic,
		ParentID:    parentID,
		CreatedBy:   creatorID,
		CreatedAt:   now,
		UpdatedAt:   now,
		MemberCount: 1,
		MyRole:      "creator",
		Status:      "active",
		ExpiresAt:   &expiresAt,
	}, nil
}

// forumLimitAfterCountHook hanya dipasang oleh tes (export_test.go) untuk memperlebar jendela antara menghitung forum
// aktif dan menyimpan forum baru, sehingga tes konkurensi benar-benar mendeteksi hilangnya penguncian.
var forumLimitAfterCountHook func()

// enforceForumLimit memeriksa paket pembuat di dalam transaksi pembuatan forum: durasi harus termasuk paket dan jumlah
// forum aktif belum mencapai batas. Di Postgres, advisory lock per (tenant, user) menyerialkan dua request bersamaan
// dari user yang sama sampai commit/rollback, sehingga keduanya tidak bisa sama-sama lolos di ambang batas.
func (s *SQLGroupStore) enforceForumLimit(ctx context.Context, tx *sql.Tx, tenantID, creatorID string, durationDays int, now time.Time) error {
	if s.driverName == "postgres" {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "forum_limit:"+tenantID+":"+creatorID); err != nil {
			return fmt.Errorf("gagal mengunci pembuatan forum: %w", err)
		}
	}
	ent, err := readEntitlement(ctx, tx, s.driverName, tenantID, creatorID)
	if err != nil {
		return fmt.Errorf("gagal membaca paket pengguna: %w", err)
	}
	plan := ent.EffectivePlan(now)
	limits := entitlement.LimitsFor(plan)
	if !limits.AllowsDuration(durationDays) {
		return ErrDurationNotInPlan
	}
	active, err := activeForumCount(ctx, tx, s.driverName, tenantID, creatorID, now)
	if err != nil {
		return fmt.Errorf("gagal menghitung forum aktif: %w", err)
	}
	if forumLimitAfterCountHook != nil {
		forumLimitAfterCountHook()
	}
	if active >= limits.MaxActiveForums {
		return &ForumLimitError{Plan: plan, Limit: limits.MaxActiveForums, Active: active}
	}
	return nil
}

// IsParentMember memeriksa apakah user_id adalah anggota aktif dari grup induk parent_id (UUID-based).
func (s *SQLGroupStore) IsParentMember(parentID, userID string) (bool, error) {
	parentID = strings.TrimSpace(parentID)
	userID = strings.TrimSpace(userID)
	if parentID == "" || userID == "" {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string
	if s.driverName == "postgres" {
		query = `SELECT 1 FROM conversation_members WHERE conversation_id = $1 AND user_id = $2 LIMIT 1`
	} else {
		query = `SELECT 1 FROM conversation_members WHERE conversation_id = ? AND user_id = ? LIMIT 1`
	}

	var dummy int
	err := s.db.QueryRowContext(ctx, query, parentID, userID).Scan(&dummy)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetActiveSubGroups mengambil forum aktif dan berakhir di grup induk (nama metode dipertahankan untuk kompatibilitas).
func (s *SQLGroupStore) GetActiveSubGroups(parentID, currentUserID string) ([]SubGroupItem, error) {
	return s.GetActiveSubGroupsWithContext(context.Background(), parentID, currentUserID)
}

// GetActiveSubGroupsWithContext mengambil forum aktif dan berakhir dengan context; akses riwayat tetap memerlukan keanggotaan forum.
func (s *SQLGroupStore) GetActiveSubGroupsWithContext(ctx context.Context, parentID, currentUserID string) ([]SubGroupItem, error) {
	parentID = strings.TrimSpace(parentID)
	currentUserID = strings.TrimSpace(currentUserID)
	if parentID == "" {
		return nil, errors.New("parent_id wajib diisi")
	}

	// Strict Parent-Membership Gate: Pemanggil WAJIB member aktif grup induk (UUID)
	isMember, err := s.IsParentMember(parentID, currentUserID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrUnauthorizedGroup
	}

	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	now := time.Now().UTC()

	var query string
	if s.driverName == "postgres" {
		query = `
			SELECT 
				c.id, c.parent_id, c.title, COALESCE(c.description, ''),
				c.expires_at, c.created_by, c.created_at, COALESCE(c.status, 'active'),
				COALESCE(c.is_public, true) AS is_public, COALESCE(c.extended_days, 0),
				COUNT(DISTINCT cm.user_id) AS member_count,
				BOOL_OR(cm.user_id = $2) AS is_member,
				BOOL_OR(cjr.id IS NOT NULL) AS has_pending_request,
				(SELECT COUNT(*) FROM conversation_join_requests WHERE conversation_id = c.id AND status = 'pending') AS pending_requests_count
			FROM conversations c
			LEFT JOIN conversation_members cm ON c.id = cm.conversation_id
			LEFT JOIN conversation_join_requests cjr ON c.id = cjr.conversation_id AND cjr.user_id = $2 AND cjr.status = 'pending'
			WHERE c.parent_id = $1
			  AND (c.status IS NULL OR c.status IN ('active', 'expired'))
			  AND COALESCE(c.tenant_id, 'default') = (SELECT COALESCE(tenant_id, 'default') FROM conversations WHERE id = $1)
			  AND COALESCE(c.tenant_id, 'default') = (SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = $2)
			GROUP BY c.id, c.parent_id, c.title, c.description, c.expires_at, c.created_by, c.created_at, c.status, c.is_public, c.extended_days
			ORDER BY c.created_at DESC
		`
	} else {
		query = `
			SELECT 
				c.id, c.parent_id, c.title, COALESCE(c.description, ''),
				c.expires_at, c.created_by, c.created_at, COALESCE(c.status, 'active'),
				COALESCE(c.is_public, 1) AS is_public, COALESCE(c.extended_days, 0),
				COUNT(DISTINCT cm.user_id) AS member_count,
				MAX(CASE WHEN cm.user_id = ? THEN 1 ELSE 0 END) AS is_member,
				MAX(CASE WHEN cjr.id IS NOT NULL THEN 1 ELSE 0 END) AS has_pending_request,
				(SELECT COUNT(*) FROM conversation_join_requests WHERE conversation_id = c.id AND status = 'pending') AS pending_requests_count
			FROM conversations c
			LEFT JOIN conversation_members cm ON c.id = cm.conversation_id
			LEFT JOIN conversation_join_requests cjr ON c.id = cjr.conversation_id AND cjr.user_id = ? AND cjr.status = 'pending'
			WHERE c.parent_id = ?
			  AND (c.status IS NULL OR c.status IN ('active', 'expired'))
			  AND COALESCE(c.tenant_id, 'default') = (SELECT COALESCE(tenant_id, 'default') FROM conversations WHERE id = ?)
			  AND COALESCE(c.tenant_id, 'default') = (SELECT COALESCE(tenant_id, 'default') FROM users WHERE id = ?)
			GROUP BY c.id, c.parent_id, c.title, c.description, c.expires_at, c.created_by, c.created_at, c.status, c.is_public, c.extended_days
			ORDER BY c.created_at DESC
		`
	}

	var rows *sql.Rows
	if s.driverName == "postgres" {
		rows, err = s.db.QueryContext(ctx, query, parentID, currentUserID)
	} else {
		rows, err = s.db.QueryContext(ctx, query, currentUserID, currentUserID, parentID, parentID, currentUserID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subGroups []SubGroupItem
	for rows.Next() {
		var item SubGroupItem
		var expiresAt *time.Time
		var isMemberVal sql.NullBool
		var hasPendingVal sql.NullBool
		var isPublicVal sql.NullBool

		if s.driverName == "postgres" {
			if err := rows.Scan(
				&item.ID, &item.ParentID, &item.Title, &item.Description,
				&expiresAt, &item.CreatedBy, &item.CreatedAt, &item.Status,
				&isPublicVal, &item.ExtendedDays, &item.MemberCount, &isMemberVal, &hasPendingVal,
				&item.PendingRequestsCount,
			); err != nil {
				continue
			}
			item.IsPublic = !isPublicVal.Valid || isPublicVal.Bool
			item.IsMember = isMemberVal.Valid && isMemberVal.Bool
			item.HasPendingRequest = hasPendingVal.Valid && hasPendingVal.Bool
		} else {
			var isMemberInt sql.NullInt64
			var hasPendingInt sql.NullInt64
			var isPublicInt sql.NullInt64
			if err := rows.Scan(
				&item.ID, &item.ParentID, &item.Title, &item.Description,
				&expiresAt, &item.CreatedBy, &item.CreatedAt, &item.Status,
				&isPublicInt, &item.ExtendedDays, &item.MemberCount, &isMemberInt, &hasPendingInt,
				&item.PendingRequestsCount,
			); err != nil {
				continue
			}
			item.IsPublic = !isPublicInt.Valid || isPublicInt.Int64 == 1
			item.IsMember = isMemberInt.Valid && isMemberInt.Int64 == 1
			item.HasPendingRequest = hasPendingInt.Valid && hasPendingInt.Int64 == 1
		}

		item.ExpiresAt = expiresAt
		if expiresAt != nil {
			rem := int64(expiresAt.Sub(now).Seconds())
			if rem < 0 {
				rem = 0
			}
			item.RemainingSeconds = rem
		}

		subGroups = append(subGroups, item)
	}

	return subGroups, nil
}

// JoinSubGroup memasukkan pengguna ke subgrup setelah memvalidasi bahwa pengguna adalah anggota aktif grup induk
// dan subgrup bertipe publik (atau pengguna telah diundang).
func (s *SQLGroupStore) JoinSubGroup(subGroupID, userID string) error {
	subGroupID = strings.TrimSpace(subGroupID)
	userID = strings.TrimSpace(userID)
	if subGroupID == "" || userID == "" {
		return errors.New("subGroupID dan userID wajib diisi")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Ambil parent_id, status, expires_at, is_public dari subgrup
	var parentID string
	var status string
	var expiresAt *time.Time
	var isPublic bool
	var query string
	if s.driverName == "postgres" {
		query = `SELECT COALESCE(parent_id, ''), COALESCE(status, 'active'), expires_at, COALESCE(is_public, true) FROM conversations WHERE id = $1`
	} else {
		query = `SELECT COALESCE(parent_id, ''), COALESCE(status, 'active'), expires_at, COALESCE(is_public, 1) FROM conversations WHERE id = ?`
	}

	err := s.db.QueryRowContext(ctx, query, subGroupID).Scan(&parentID, &status, &expiresAt, &isPublic)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGroupNotFound
	}
	if err != nil {
		return err
	}
	if parentID == "" {
		return errors.New("grup ini bukan subgrup")
	}

	// 2. Cek apakah subgrup sudah kedaluwarsa
	now := time.Now().UTC()
	if status == "expired" || (expiresAt != nil && expiresAt.Before(now)) {
		return errors.New("subgrup telah kedaluwarsa dan terkunci")
	}

	// 3. Strict Parent-Membership Gate: Pengguna WAJIB anggota aktif di grup induk
	isParentMember, err := s.IsParentMember(parentID, userID)
	if err != nil {
		return err
	}
	if !isParentMember {
		return ErrUnauthorizedGroup
	}

	// 4. Access Control: Jika subgrup privat, tolak direct join dan instruksikan meminta izin
	if !isPublic {
		var isMemberCount int
		var checkQ string
		if s.driverName == "postgres" {
			checkQ = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
		} else {
			checkQ = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
		}
		_ = s.db.QueryRowContext(ctx, checkQ, subGroupID, userID).Scan(&isMemberCount)
		if isMemberCount > 0 {
			return ErrAlreadyGroupMember
		}
		return errors.New("subgrup ini bersifat privat. Silakan ajukan izin bergabung")
	}

	// 5. Masukkan ke conversation_members subgrup
	var insertQuery string
	if s.driverName == "postgres" {
		insertQuery = `
			INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES ($1, $2, 'member', $3)
			ON CONFLICT (conversation_id, user_id) DO NOTHING
		`
	} else {
		insertQuery = `
			INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
			VALUES (?, ?, 'member', ?)
		`
	}

	_, err = s.db.ExecContext(ctx, insertQuery, subGroupID, userID, now)
	return err
}

// RequestToJoinSubGroup mengajukan permohonan bergabung ke subgrup privat.
func (s *SQLGroupStore) RequestToJoinSubGroup(subGroupID, userID string) error {
	subGroupID = strings.TrimSpace(subGroupID)
	userID = strings.TrimSpace(userID)
	if subGroupID == "" || userID == "" {
		return errors.New("subGroupID dan userID wajib diisi")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Cek subgrup (parent_id, status, expires_at, is_public)
	var parentID string
	var status string
	var expiresAt *time.Time
	var isPublic bool
	var query string
	if s.driverName == "postgres" {
		query = `SELECT COALESCE(parent_id, ''), COALESCE(status, 'active'), expires_at, COALESCE(is_public, true) FROM conversations WHERE id = $1`
	} else {
		query = `SELECT COALESCE(parent_id, ''), COALESCE(status, 'active'), expires_at, COALESCE(is_public, 1) FROM conversations WHERE id = ?`
	}

	err := s.db.QueryRowContext(ctx, query, subGroupID).Scan(&parentID, &status, &expiresAt, &isPublic)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGroupNotFound
	}
	if err != nil {
		return err
	}
	if parentID == "" {
		return errors.New("grup ini bukan subgrup")
	}

	// 2. Cek apakah subgrup expired
	now := time.Now().UTC()
	if status == "expired" || (expiresAt != nil && expiresAt.Before(now)) {
		return errors.New("subgrup telah kedaluwarsa dan terkunci")
	}

	// 3. Strict Parent-Membership Gate: Pemohon WAJIB anggota aktif grup induk
	isParentMember, err := s.IsParentMember(parentID, userID)
	if err != nil {
		return err
	}
	if !isParentMember {
		return ErrUnauthorizedGroup
	}

	// 4. Jika subgrup publik, user bisa langsung join
	if isPublic {
		return errors.New("subgrup ini bersifat terbuka, Anda dapat langsung bergabung")
	}

	// 5. Cek apakah user sudah menjadi anggota subgrup
	var isMemberCount int
	var memberCheckQuery string
	if s.driverName == "postgres" {
		memberCheckQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = $1 AND user_id = $2`
	} else {
		memberCheckQuery = `SELECT COUNT(*) FROM conversation_members WHERE conversation_id = ? AND user_id = ?`
	}
	_ = s.db.QueryRowContext(ctx, memberCheckQuery, subGroupID, userID).Scan(&isMemberCount)
	if isMemberCount > 0 {
		return ErrAlreadyGroupMember
	}

	// 6. Cek status permohonan yang ada di conversation_join_requests
	var existingStatus string
	var reqCheckQuery string
	if s.driverName == "postgres" {
		reqCheckQuery = `SELECT status FROM conversation_join_requests WHERE conversation_id = $1 AND user_id = $2`
	} else {
		reqCheckQuery = `SELECT status FROM conversation_join_requests WHERE conversation_id = ? AND user_id = ?`
	}
	err = s.db.QueryRowContext(ctx, reqCheckQuery, subGroupID, userID).Scan(&existingStatus)
	if err == nil {
		if existingStatus == "pending" {
			return errors.New("permohonan bergabung Anda masih menunggu persetujuan admin")
		}
		// Jika statusnya sebelumnya 'rejected', perbarui kembali jadi 'pending'
		var updateReqQuery string
		if s.driverName == "postgres" {
			updateReqQuery = `UPDATE conversation_join_requests SET status = 'pending', updated_at = $1 WHERE conversation_id = $2 AND user_id = $3`
		} else {
			updateReqQuery = `UPDATE conversation_join_requests SET status = 'pending', updated_at = ? WHERE conversation_id = ? AND user_id = ?`
		}
		_, err = s.db.ExecContext(ctx, updateReqQuery, now, subGroupID, userID)
		return err
	}

	// 7. Insert permohonan baru
	reqID := fmt.Sprintf("req_%s", uuid.New().String())
	var insertReqQuery string
	if s.driverName == "postgres" {
		insertReqQuery = `
			INSERT INTO conversation_join_requests (id, conversation_id, user_id, status, reviewed_by, created_at, updated_at)
			VALUES ($1, $2, $3, 'pending', '', $4, $5)
			ON CONFLICT (conversation_id, user_id) DO UPDATE SET status = 'pending', updated_at = $5
		`
	} else {
		insertReqQuery = `
			INSERT OR REPLACE INTO conversation_join_requests (id, conversation_id, user_id, status, reviewed_by, created_at, updated_at)
			VALUES (?, ?, ?, 'pending', '', ?, ?)
		`
	}
	_, err = s.db.ExecContext(ctx, insertReqQuery, reqID, subGroupID, userID, now, now)
	return err
}

// GetPendingJoinRequests mengambil permohonan bergabung subgrup yang masih pending bagi admin/creator.
func (s *SQLGroupStore) GetPendingJoinRequests(subGroupID, adminUserID string) ([]JoinRequestItem, error) {
	subGroupID = strings.TrimSpace(subGroupID)
	adminUserID = strings.TrimSpace(adminUserID)
	if subGroupID == "" || adminUserID == "" {
		return nil, errors.New("subGroupID dan adminUserID wajib diisi")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Ambil parent_id dari subgrup
	var parentID string
	var q string
	if s.driverName == "postgres" {
		q = `SELECT COALESCE(parent_id, '') FROM conversations WHERE id = $1`
	} else {
		q = `SELECT COALESCE(parent_id, '') FROM conversations WHERE id = ?`
	}
	err := s.db.QueryRowContext(ctx, q, subGroupID).Scan(&parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}

	// 2. Cek otorisasi: apakah adminUserID adalah creator/admin di subGroupID atau di parentID
	subRole, _ := s.GetUserRoleInGroup(subGroupID, adminUserID)
	parentRole, _ := s.GetUserRoleInGroup(parentID, adminUserID)
	isAuth := subRole == "creator" || subRole == "admin" || parentRole == "creator" || parentRole == "admin"
	if !isAuth {
		return nil, ErrUnauthorizedGroup
	}

	// 3. Query pending requests dengan identitas user pemohon
	var query string
	if s.driverName == "postgres" {
		query = `
			SELECT 
				cjr.id, cjr.conversation_id, cjr.user_id,
				u.username, COALESCE(u.display_name, u.username), COALESCE(u.avatar_url, ''),
				COALESCE(u.is_verified, false), cjr.status, cjr.created_at
			FROM conversation_join_requests cjr
			JOIN users u ON cjr.user_id = u.id
			WHERE cjr.conversation_id = $1 AND cjr.status = 'pending'
			ORDER BY cjr.created_at ASC
		`
	} else {
		query = `
			SELECT 
				cjr.id, cjr.conversation_id, cjr.user_id,
				u.username, COALESCE(u.display_name, u.username), COALESCE(u.avatar_url, ''),
				COALESCE(u.is_verified, 0), cjr.status, cjr.created_at
			FROM conversation_join_requests cjr
			JOIN users u ON cjr.user_id = u.id
			WHERE cjr.conversation_id = ? AND cjr.status = 'pending'
			ORDER BY cjr.created_at ASC
		`
	}

	rows, err := s.db.QueryContext(ctx, query, subGroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []JoinRequestItem
	for rows.Next() {
		var item JoinRequestItem
		var isVerifiedVal sql.NullBool
		var isVerifiedInt sql.NullInt64

		if s.driverName == "postgres" {
			if err := rows.Scan(
				&item.ID, &item.ConversationID, &item.UserID,
				&item.Username, &item.DisplayName, &item.AvatarURL,
				&isVerifiedVal, &item.Status, &item.CreatedAt,
			); err != nil {
				continue
			}
			item.IsVerified = isVerifiedVal.Valid && isVerifiedVal.Bool
		} else {
			if err := rows.Scan(
				&item.ID, &item.ConversationID, &item.UserID,
				&item.Username, &item.DisplayName, &item.AvatarURL,
				&isVerifiedInt, &item.Status, &item.CreatedAt,
			); err != nil {
				continue
			}
			item.IsVerified = isVerifiedInt.Valid && isVerifiedInt.Int64 == 1
		}
		requests = append(requests, item)
	}

	return requests, nil
}

// RespondJoinRequest menyetujui (approve) atau menolak (reject) permohonan bergabung ke subgrup privat.
// Mengembalikan targetUserID dari pemohon agar sistem dapat mengirimkan notifikasi balik.
func (s *SQLGroupStore) RespondJoinRequest(subGroupID, requestID, adminUserID string, approve bool) (string, error) {
	subGroupID = strings.TrimSpace(subGroupID)
	requestID = strings.TrimSpace(requestID)
	adminUserID = strings.TrimSpace(adminUserID)
	if subGroupID == "" || requestID == "" || adminUserID == "" {
		return "", errors.New("subGroupID, requestID, dan adminUserID wajib diisi")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Ambil parent_id dari subgrup
	var parentID string
	var q string
	if s.driverName == "postgres" {
		q = `SELECT COALESCE(parent_id, '') FROM conversations WHERE id = $1`
	} else {
		q = `SELECT COALESCE(parent_id, '') FROM conversations WHERE id = ?`
	}
	err := s.db.QueryRowContext(ctx, q, subGroupID).Scan(&parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGroupNotFound
	}
	if err != nil {
		return "", err
	}

	// 2. Cek otorisasi admin/creator
	subRole, _ := s.GetUserRoleInGroup(subGroupID, adminUserID)
	parentRole, _ := s.GetUserRoleInGroup(parentID, adminUserID)
	isAuth := subRole == "creator" || subRole == "admin" || parentRole == "creator" || parentRole == "admin"
	if !isAuth {
		return "", ErrUnauthorizedGroup
	}

	// 3. Ambil data request
	var reqConvID, targetUserID, currentStatus string
	var reqQuery string
	if s.driverName == "postgres" {
		reqQuery = `SELECT conversation_id, user_id, status FROM conversation_join_requests WHERE id = $1 AND conversation_id = $2`
	} else {
		reqQuery = `SELECT conversation_id, user_id, status FROM conversation_join_requests WHERE id = ? AND conversation_id = ?`
	}
	err = s.db.QueryRowContext(ctx, reqQuery, requestID, subGroupID).Scan(&reqConvID, &targetUserID, &currentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("permohonan bergabung tidak ditemukan")
	}
	if err != nil {
		return "", err
	}
	if currentStatus != "pending" {
		return "", fmt.Errorf("permohonan bergabung sudah diproses sebelumnya (status: %s)", currentStatus)
	}

	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("gagal memulai transaksi: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	newStatus := "rejected"
	if approve {
		newStatus = "approved"
	}

	// 4. Update status request
	var updateReqQ string
	if s.driverName == "postgres" {
		updateReqQ = `UPDATE conversation_join_requests SET status = $1, reviewed_by = $2, updated_at = $3 WHERE id = $4`
	} else {
		updateReqQ = `UPDATE conversation_join_requests SET status = ?, reviewed_by = ?, updated_at = ? WHERE id = ?`
	}
	_, err = tx.ExecContext(ctx, updateReqQ, newStatus, adminUserID, now, requestID)
	if err != nil {
		return "", fmt.Errorf("gagal update status permohonan: %w", err)
	}

	// 5. Jika disetujui, masukkan ke conversation_members
	if approve {
		var insertMemberQ string
		if s.driverName == "postgres" {
			insertMemberQ = `
				INSERT INTO conversation_members (conversation_id, user_id, role, joined_at)
				VALUES ($1, $2, 'member', $3)
				ON CONFLICT (conversation_id, user_id) DO NOTHING
			`
		} else {
			insertMemberQ = `
				INSERT OR IGNORE INTO conversation_members (conversation_id, user_id, role, joined_at)
				VALUES (?, ?, 'member', ?)
			`
		}
		_, err = tx.ExecContext(ctx, insertMemberQ, subGroupID, targetUserID, now)
		if err != nil {
			return "", fmt.Errorf("gagal menambahkan anggota ke subgrup: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return targetUserID, nil
}

// GetSubGroupAdmins mengembalikan daftar userID dari pembuat (creator) dan admin yang terdaftar sebagai anggota subgrup tersebut.
// Pengecekan ini strictly scoped: admin grup induk yang tidak bergabung ke subgrup TIDAK akan masuk ke daftar ini.
func (s *SQLGroupStore) GetSubGroupAdmins(subGroupID string) ([]string, error) {
	subGroupID = strings.TrimSpace(subGroupID)
	if subGroupID == "" {
		return nil, errors.New("subGroupID tidak boleh kosong")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var query string
	if s.driverName == "postgres" {
		query = `
			SELECT user_id FROM conversation_members 
			WHERE conversation_id = $1 AND role IN ('creator', 'admin')
			UNION
			SELECT created_by FROM conversations 
			WHERE id = $1 AND created_by IS NOT NULL AND created_by != ''
		`
	} else {
		query = `
			SELECT user_id FROM conversation_members 
			WHERE conversation_id = ? AND role IN ('creator', 'admin')
			UNION
			SELECT created_by FROM conversations 
			WHERE id = ? AND created_by IS NOT NULL AND created_by != ''
		`
	}

	var rows *sql.Rows
	var err error
	if s.driverName == "postgres" {
		rows, err = s.db.QueryContext(ctx, query, subGroupID)
	} else {
		rows, err = s.db.QueryContext(ctx, query, subGroupID, subGroupID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var adminIDs []string
	seen := make(map[string]bool)
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err == nil && uid != "" {
			if !seen[uid] {
				seen[uid] = true
				adminIDs = append(adminIDs, uid)
			}
		}
	}
	return adminIDs, nil
}

// ExpireSubGroupsBatchDetailed mencari dan memperbarui seluruh subgrup yang kedaluwarsa menjadi 'expired',
// mengembalikan daftar ID dan parent_id (group_id) yang terdampak, serta membersihkan join request.
func (s *SQLGroupStore) ExpireSubGroupsBatchDetailed() ([]ExpiredSubGroupItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	now := time.Now().UTC()
	var selectQuery string
	if s.driverName == "postgres" {
		selectQuery = `
			SELECT id, parent_id FROM conversations
			WHERE parent_id IS NOT NULL 
			  AND parent_id != ''
			  AND (status = 'active' OR status IS NULL)
			  AND expires_at IS NOT NULL 
			  AND expires_at <= $1
		`
	} else {
		selectQuery = `
			SELECT id, parent_id FROM conversations
			WHERE parent_id IS NOT NULL 
			  AND parent_id != ''
			  AND (status = 'active' OR status IS NULL)
			  AND expires_at IS NOT NULL 
			  AND expires_at <= ?
		`
	}

	rows, err := s.db.QueryContext(ctx, selectQuery, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expiredList []ExpiredSubGroupItem
	for rows.Next() {
		var item ExpiredSubGroupItem
		if err := rows.Scan(&item.ID, &item.ParentID); err != nil {
			return nil, err
		}
		expiredList = append(expiredList, item)
	}

	if len(expiredList) == 0 {
		return nil, nil
	}

	var updateQuery string
	if s.driverName == "postgres" {
		updateQuery = `
			UPDATE conversations
			SET status = 'expired', updated_at = $1
			WHERE parent_id IS NOT NULL 
			  AND parent_id != ''
			  AND (status = 'active' OR status IS NULL)
			  AND expires_at IS NOT NULL 
			  AND expires_at <= $1
		`
	} else {
		updateQuery = `
			UPDATE conversations
			SET status = 'expired', updated_at = ?
			WHERE parent_id IS NOT NULL 
			  AND parent_id != ''
			  AND (status = 'active' OR status IS NULL)
			  AND expires_at IS NOT NULL 
			  AND expires_at <= ?
		`
	}

	if s.driverName == "postgres" {
		_, err = s.db.ExecContext(ctx, updateQuery, now)
	} else {
		_, err = s.db.ExecContext(ctx, updateQuery, now, now)
	}
	if err != nil {
		return nil, err
	}

	// Purge seluruh permohonan join request dari subgrup yang berstatus 'expired'
	purgeQuery := `
		DELETE FROM conversation_join_requests 
		WHERE conversation_id IN (
			SELECT id FROM conversations WHERE parent_id IS NOT NULL AND parent_id != '' AND status = 'expired'
		)
	`
	_, _ = s.db.ExecContext(ctx, purgeQuery)

	return expiredList, nil
}

// ExpireSubGroupsBatch memperbarui seluruh subgrup yang telah melewati masa expires_at menjadi status 'expired'
// dan otomatis menghapus seluruh permohonan join request dari subgrup yang telah kedaluwarsa.
func (s *SQLGroupStore) ExpireSubGroupsBatch() (int, error) {
	list, err := s.ExpireSubGroupsBatchDetailed()
	return len(list), err
}

// ExpireSubGroupNow mengatur expires_at suatu subgrup ke waktu lampau untuk memfasilitasi bypass TTL testing / admin force expire.
func (s *SQLGroupStore) ExpireSubGroupNow(subGroupID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	past := time.Now().UTC().Add(-1 * time.Second)
	var query string
	if s.driverName == "postgres" {
		query = `UPDATE conversations SET expires_at = $1 WHERE id = $2 AND type = 'group' AND parent_id IS NOT NULL AND parent_id != '' AND COALESCE(is_e2ee, FALSE) = FALSE`
	} else {
		query = `UPDATE conversations SET expires_at = ? WHERE id = ? AND type = 'group' AND parent_id IS NOT NULL AND parent_id != '' AND COALESCE(is_e2ee, 0) = 0`
	}
	res, err := s.db.ExecContext(ctx, query, past, subGroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrGroupNotFound
	}
	return nil
}

// isUniqueViolation mendeteksi pelanggaran UNIQUE untuk Postgres (23505) dan SQLite.
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") ||
		strings.Contains(msg, "duplicate key value") ||
		strings.Contains(msg, "UNIQUE constraint failed")
}

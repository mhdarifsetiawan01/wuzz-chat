package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// MemberPermissions mendefinisikan izin bawaan untuk anggota biasa di grup induk (grp_).
// Disimpan sebagai JSON di group_permissions.member_permissions agar mudah ditambah tanpa ALTER TABLE.
type MemberPermissions struct {
	SendMessages  bool `json:"send_messages"`
	SendMedia     bool `json:"send_media"`
	InviteMembers bool `json:"invite_members"`
	PinMessages   bool `json:"pin_messages"`
}

// AdminPermissions mendefinisikan izin untuk peran admin (default grup maupun override per-admin).
// Pembuat grup (role=creator) selalu memiliki seluruh izin termasuk hak tunggal mengatur monetisasi grup.
type AdminPermissions struct {
	ApproveJoinRequests bool `json:"approve_join_requests"`
	InviteMembers       bool `json:"invite_members"`
	RemoveMembers       bool `json:"remove_members"`
	EditInfo            bool `json:"edit_info"`
	CreateForum         bool `json:"create_forum"`
	PinMessages         bool `json:"pin_messages"`
	SellPaidMedia       bool `json:"sell_paid_media"`
	StartLive           bool `json:"start_live"`
}

// GroupPermissions adalah kebijakan izin lengkap untuk satu grup induk (grp_).
type GroupPermissions struct {
	GroupID         string            `json:"group_id"`
	RequireApproval bool              `json:"require_approval"`
	Member          MemberPermissions `json:"member_permissions"`
	DefaultAdmin    AdminPermissions  `json:"default_admin_permissions"`
	UpdatedBy       string            `json:"updated_by,omitempty"`
	UpdatedAt       *time.Time        `json:"updated_at,omitempty"`
}

// GroupPermissionsPatch adalah pembaruan parsial atas kebijakan izin grup.
type GroupPermissionsPatch struct {
	RequireApproval *bool              `json:"require_approval,omitempty"`
	Member          *MemberPermissions `json:"member_permissions,omitempty"`
	DefaultAdmin    *AdminPermissions  `json:"default_admin_permissions,omitempty"`
}

var (
	ErrGroupPermForbidden = errors.New("tidak memiliki izin untuk mengubah pengaturan grup ini")
	ErrGroupPermCreator   = errors.New("hanya pembuat grup yang dapat mengubah izin admin")
)

// DefaultMemberPermissions mengembalikan izin bawaan anggota grup baru.
func DefaultMemberPermissions() MemberPermissions {
	return MemberPermissions{
		SendMessages:  true,
		SendMedia:     true,
		InviteMembers: false,
		PinMessages:   false,
	}
}

// DefaultAdminPermissions mengembalikan izin bawaan peran admin grup baru.
func DefaultAdminPermissions() AdminPermissions {
	return AdminPermissions{
		ApproveJoinRequests: true,
		InviteMembers:       true,
		RemoveMembers:       true,
		EditInfo:            true,
		CreateForum:         true,
		PinMessages:         true,
		SellPaidMedia:       false,
		StartLive:           false,
	}
}

// AllAdminPermissions mengembalikan hak penuh (untuk pembuat grup / creator).
func AllAdminPermissions() AdminPermissions {
	return AdminPermissions{
		ApproveJoinRequests: true,
		InviteMembers:       true,
		RemoveMembers:       true,
		EditInfo:            true,
		CreateForum:         true,
		PinMessages:         true,
		SellPaidMedia:       true,
		StartLive:           true,
	}
}

func decodeMemberPerms(raw string) MemberPermissions {
	p := DefaultMemberPermissions()
	if strings.TrimSpace(raw) == "" || raw == "{}" {
		return p
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

func decodeAdminPerms(raw string) AdminPermissions {
	p := DefaultAdminPermissions()
	if strings.TrimSpace(raw) == "" || raw == "{}" {
		return p
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

// GroupPermissionStore mengelola tabel group_permissions dan override conversation_members.admin_permissions.
type GroupPermissionStore struct {
	db         *sql.DB
	driverName string
	now        func() time.Time
}

func NewGroupPermissionStore(db *sql.DB, driverName string) *GroupPermissionStore {
	return &GroupPermissionStore{
		db:         db,
		driverName: driverName,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

func (s *GroupPermissionStore) q(query string) string { return rebindQuery(s.driverName, query) }

// Get mengembalikan kebijakan izin efektif untuk grup induk. Bila belum pernah disimpan,
// default require_approval: grup berbayar aktif = false (langsung masuk, selaras dengan
// paidGroupRequiresApproval), selain itu mengikuti visibilitas lama (privat = true, publik = false).
func (s *GroupPermissionStore) Get(ctx context.Context, groupID string) (*GroupPermissions, error) {
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, ErrGroupNotFound
	}
	var isPublic bool
	var reqApp, paidEnabled sql.NullBool
	var memRaw, admRaw, updBy sql.NullString
	var updAt sql.NullTime
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT c.is_public, gp.require_approval, gp.member_permissions, gp.default_admin_permissions, gp.updated_by, gp.updated_at,
		       pg.enabled
		FROM conversations c
		LEFT JOIN group_permissions gp ON gp.group_id = c.id
		LEFT JOIN paid_groups pg ON pg.group_id = c.id
		WHERE c.id = ? AND c.type = 'group' AND c.parent_id IS NULL`), groupID).
		Scan(&isPublic, &reqApp, &memRaw, &admRaw, &updBy, &updAt, &paidEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	effectiveReqApproval := !isPublic
	if reqApp.Valid {
		effectiveReqApproval = reqApp.Bool
	} else if paidEnabled.Valid && paidEnabled.Bool {
		effectiveReqApproval = false
	}
	out := &GroupPermissions{
		GroupID:         groupID,
		RequireApproval: effectiveReqApproval,
		Member:          decodeMemberPerms(memRaw.String),
		DefaultAdmin:    decodeAdminPerms(admRaw.String),
		UpdatedBy:       updBy.String,
	}
	if updAt.Valid {
		t := updAt.Time
		out.UpdatedAt = &t
	}
	return out, nil
}

// RequireApproval adalah helper ringan untuk mengecek apakah grup induk butuh persetujuan admin.
func (s *GroupPermissionStore) RequireApproval(ctx context.Context, groupID string) (bool, error) {
	p, err := s.Get(ctx, groupID)
	if err != nil {
		return false, err
	}
	return p.RequireApproval, nil
}

// Update memperbarui kebijakan izin grup induk.
// - Mengubah default_admin_permissions hanya boleh oleh pembuat grup (role=creator).
// - Mengubah require_approval / member_permissions boleh oleh creator atau admin yang punya izin edit_info.
func (s *GroupPermissionStore) Update(ctx context.Context, groupID, actorID string, patch GroupPermissionsPatch) (*GroupPermissions, error) {
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, ErrGroupNotFound
	}
	role, overrideRaw, err := s.memberRoleAndOverride(ctx, groupID, actorID)
	if err != nil {
		return nil, err
	}
	if role != "creator" && role != "admin" {
		return nil, ErrGroupPermForbidden
	}
	if patch.DefaultAdmin != nil && role != "creator" {
		return nil, ErrGroupPermCreator
	}
	cur, err := s.Get(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if role == "admin" {
		eff := cur.DefaultAdmin
		if overrideRaw.Valid && strings.TrimSpace(overrideRaw.String) != "" {
			eff = decodeAdminPerms(overrideRaw.String)
		}
		if !eff.EditInfo {
			return nil, ErrGroupPermForbidden
		}
	}
	next := *cur
	if patch.RequireApproval != nil {
		next.RequireApproval = *patch.RequireApproval
	}
	if patch.Member != nil {
		next.Member = *patch.Member
	}
	if patch.DefaultAdmin != nil {
		next.DefaultAdmin = *patch.DefaultAdmin
	}
	memJSON, err := json.Marshal(next.Member)
	if err != nil {
		return nil, err
	}
	admJSON, err := json.Marshal(next.DefaultAdmin)
	if err != nil {
		return nil, err
	}
	now := s.now()
	if _, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO group_permissions (group_id, require_approval, member_permissions, default_admin_permissions, updated_by, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (group_id) DO UPDATE SET
			require_approval = excluded.require_approval,
			member_permissions = excluded.member_permissions,
			default_admin_permissions = excluded.default_admin_permissions,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at`),
		groupID, next.RequireApproval, string(memJSON), string(admJSON), actorID, now); err != nil {
		return nil, err
	}
	next.UpdatedBy = actorID
	next.UpdatedAt = &now
	return &next, nil
}

// SetAdminOverride mengatur izin khusus untuk seorang admin tertentu (hanya creator; nil = kembali ke bawaan grup).
func (s *GroupPermissionStore) SetAdminOverride(ctx context.Context, groupID, actorID, targetUserID string, perms *AdminPermissions) error {
	role, _, err := s.memberRoleAndOverride(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if role != "creator" {
		return ErrGroupPermCreator
	}
	targetRole, _, err := s.memberRoleAndOverride(ctx, groupID, targetUserID)
	if err != nil {
		return err
	}
	if targetRole != "admin" {
		return ErrGroupPermForbidden
	}
	var raw any
	if perms != nil {
		b, err := json.Marshal(perms)
		if err != nil {
			return err
		}
		raw = string(b)
	}
	_, err = s.db.ExecContext(ctx, s.q(`UPDATE conversation_members SET admin_permissions = ? WHERE conversation_id = ? AND user_id = ?`),
		raw, groupID, targetUserID)
	return err
}

// EffectiveAdminPermissions menghitung hak admin efektif untuk user pada grup induk.
func (s *GroupPermissionStore) EffectiveAdminPermissions(ctx context.Context, groupID, userID string) (role string, perms AdminPermissions, err error) {
	role, overrideRaw, err := s.memberRoleAndOverride(ctx, groupID, userID)
	if err != nil {
		return "", AdminPermissions{}, err
	}
	if role == "creator" {
		return role, AllAdminPermissions(), nil
	}
	if role != "admin" {
		return role, AdminPermissions{}, nil
	}
	if overrideRaw.Valid && strings.TrimSpace(overrideRaw.String) != "" {
		return role, decodeAdminPerms(overrideRaw.String), nil
	}
	gp, err := s.Get(ctx, groupID)
	if err != nil {
		return "", AdminPermissions{}, err
	}
	return role, gp.DefaultAdmin, nil
}

func (s *GroupPermissionStore) memberRoleAndOverride(ctx context.Context, groupID, userID string) (string, sql.NullString, error) {
	var role string
	var override sql.NullString
	err := s.db.QueryRowContext(ctx, s.q(`SELECT role, admin_permissions FROM conversation_members WHERE conversation_id = ? AND user_id = ?`),
		groupID, userID).Scan(&role, &override)
	if errors.Is(err, sql.ErrNoRows) {
		return "", sql.NullString{}, ErrUnauthorizedGroup
	}
	return role, override, err
}

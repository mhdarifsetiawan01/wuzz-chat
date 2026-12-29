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
	SendMessages    bool `json:"send_messages"`
	SendMedia       bool `json:"send_media"`
	SendLinks       bool `json:"send_links"`
	SlowModeSeconds int  `json:"slow_mode_seconds"`
	InviteMembers   bool `json:"invite_members"`
	PinMessages     bool `json:"pin_messages"`
	StartVoiceRoom  bool `json:"start_voice_room"`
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
	MuteMembers         bool `json:"mute_members"`
	DeleteMessages      bool `json:"delete_messages"`
	SellPaidMedia       bool `json:"sell_paid_media"`
	StartLive           bool `json:"start_live"`
	StartVoiceRoom      bool `json:"start_voice_room"`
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

// MemberMuteStatus merepresentasikan status pembisuan seorang anggota pada grup induk.
type MemberMuteStatus struct {
	UserID      string     `json:"user_id"`
	GroupID     string     `json:"group_id"`
	IsMuted     bool       `json:"is_muted"`
	IsPermanent bool       `json:"is_permanent"`
	MutedUntil  *time.Time `json:"muted_until,omitempty"`
	MutedBy     string     `json:"muted_by,omitempty"`
	Reason      string     `json:"reason,omitempty"`
}

// PermanentMuteTime adalah sentinel UTC untuk pembisuan permanen tanpa batas waktu.
var PermanentMuteTime = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)

var (
	ErrGroupPermForbidden  = errors.New("tidak memiliki izin untuk mengubah pengaturan grup ini")
	ErrGroupPermCreator    = errors.New("hanya pembuat grup yang dapat mengubah izin admin")
	ErrInvalidSlowMode     = errors.New("durasi mode lambat tidak valid (pilihan: 0, 10, 30, 60, 300 detik)")
	ErrInvalidMuteDuration = errors.New("durasi bisukan tidak valid (pilihan: 15m, 1h, 24h, 7d, permanent)")
	ErrCannotMuteSelf      = errors.New("tidak dapat membisukan diri sendiri")
	ErrMuteTargetNotFound  = errors.New("anggota tidak ditemukan di grup ini")
)

// IsPermanentMute mengembalikan true jika timestamp mute menandakan bisu permanen.
func IsPermanentMute(t *time.Time) bool {
	return t != nil && t.UTC().Year() >= 9999
}

// IsValidSlowModeSeconds memeriksa apakah nilai detik slow mode berada dalam allowlist.
func IsValidSlowModeSeconds(sec int) bool {
	switch sec {
	case 0, 10, 30, 60, 300:
		return true
	default:
		return false
	}
}

// DefaultMemberPermissions mengembalikan izin bawaan anggota grup baru.
func DefaultMemberPermissions() MemberPermissions {
	return MemberPermissions{
		SendMessages:    true,
		SendMedia:       true,
		SendLinks:       true,
		SlowModeSeconds: 0,
		InviteMembers:   false,
		PinMessages:     false,
		StartVoiceRoom:  true,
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
		MuteMembers:         true,
		DeleteMessages:      true,
		SellPaidMedia:       false,
		StartLive:           false,
		StartVoiceRoom:      true,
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
		MuteMembers:         true,
		DeleteMessages:      true,
		SellPaidMedia:       true,
		StartLive:           true,
		StartVoiceRoom:      true,
	}
}

func decodeMemberPerms(raw string) MemberPermissions {
	return decodeMemberPermsWithDefault(raw, DefaultMemberPermissions().StartVoiceRoom)
}

func decodeMemberPermsWithDefault(raw string, startVoiceDefault bool) MemberPermissions {
	p := DefaultMemberPermissions()
	p.StartVoiceRoom = startVoiceDefault
	if strings.TrimSpace(raw) == "" || raw == "{}" {
		return p
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

func decodeAdminPerms(raw string) AdminPermissions {
	return decodeAdminPermsWithDefault(raw, DefaultAdminPermissions().StartVoiceRoom)
}

func decodeAdminPermsWithDefault(raw string, startVoiceDefault bool) AdminPermissions {
	p := DefaultAdminPermissions()
	p.StartVoiceRoom = startVoiceDefault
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

func (s *GroupPermissionStore) voiceStartDefaults(ctx context.Context) (memberDefault, adminDefault bool) {
	memberDefault = DefaultMemberPermissions().StartVoiceRoom
	adminDefault = DefaultAdminPermissions().StartVoiceRoom
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT key, value FROM voice_room_settings
		WHERE key IN ('voice_default_member_start_voice_room', 'voice_default_admin_start_voice_room')`))
	if err != nil {
		return memberDefault, adminDefault
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if scanErr := rows.Scan(&k, &v); scanErr != nil {
			continue
		}
		b := strings.TrimSpace(v) == "true" || strings.TrimSpace(v) == "1"
		switch k {
		case "voice_default_member_start_voice_room":
			memberDefault = b
		case "voice_default_admin_start_voice_room":
			adminDefault = b
		}
	}
	return memberDefault, adminDefault
}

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
	memDef, admDef := s.voiceStartDefaults(ctx)
	out := &GroupPermissions{
		GroupID:         groupID,
		RequireApproval: effectiveReqApproval,
		Member:          decodeMemberPermsWithDefault(memRaw.String, memDef),
		DefaultAdmin:    decodeAdminPermsWithDefault(admRaw.String, admDef),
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

func (s *GroupPermissionStore) ensureGroupNotPendingDeletion(ctx context.Context, groupID string) error {
	var status string
	if err := s.db.QueryRowContext(ctx, s.q(`SELECT COALESCE(status, 'active') FROM conversations WHERE id = ?`), groupID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrGroupNotFound
		}
		return err
	}
	if status == "pending_deletion" {
		return ErrGroupPendingDeletion
	}
	return nil
}

// Update memperbarui kebijakan izin grup induk.
// - Mengubah default_admin_permissions hanya boleh oleh pembuat grup (role=creator).
// - Mengubah require_approval / member_permissions boleh oleh creator atau admin yang punya izin edit_info.
func (s *GroupPermissionStore) Update(ctx context.Context, groupID, actorID string, patch GroupPermissionsPatch) (*GroupPermissions, error) {
	if !strings.HasPrefix(groupID, "grp_") {
		return nil, ErrGroupNotFound
	}
	if err := s.ensureGroupNotPendingDeletion(ctx, groupID); err != nil {
		return nil, err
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
		if !IsValidSlowModeSeconds(patch.Member.SlowModeSeconds) {
			return nil, ErrInvalidSlowMode
		}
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
	if err := s.ensureGroupNotPendingDeletion(ctx, groupID); err != nil {
		return err
	}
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

// SetNowFunc mengganti sumber waktu store (khusus untuk unit test deterministik).
func (s *GroupPermissionStore) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

func parseMuteDuration(now time.Time, durationCode string) (time.Time, bool, error) {
	switch strings.ToLower(strings.TrimSpace(durationCode)) {
	case "15m":
		return now.Add(15 * time.Minute), false, nil
	case "1h":
		return now.Add(1 * time.Hour), false, nil
	case "24h":
		return now.Add(24 * time.Hour), false, nil
	case "7d":
		return now.Add(7 * 24 * time.Hour), false, nil
	case "permanent":
		return PermanentMuteTime, true, nil
	default:
		return time.Time{}, false, ErrInvalidMuteDuration
	}
}

func sanitizeMuteReason(reason string) string {
	// Bersihkan karakter kontrol Unicode bidi-override (Trojan Source) dan pangkas ke 200 rune.
	var b strings.Builder
	for _, r := range strings.TrimSpace(reason) {
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C {
			continue
		}
		if r < 0x20 && r != ' ' {
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.TrimSpace(b.String())
	runes := []rune(cleaned)
	if len(runes) > 200 {
		return string(runes[:200])
	}
	return cleaned
}

func (s *GroupPermissionStore) verifyMuteAuthority(ctx context.Context, groupID, actorID, targetUserID string) error {
	if !strings.HasPrefix(groupID, "grp_") {
		return ErrGroupNotFound
	}
	if err := s.ensureGroupNotPendingDeletion(ctx, groupID); err != nil {
		return err
	}
	if actorID == "" || targetUserID == "" {
		return ErrMuteTargetNotFound
	}
	if actorID == targetUserID {
		return ErrCannotMuteSelf
	}
	actorRole, actorPerms, err := s.EffectiveAdminPermissions(ctx, groupID, actorID)
	if err != nil {
		return err
	}
	if actorRole != "creator" && actorRole != "admin" {
		return ErrGroupPermForbidden
	}
	targetRole, _, err := s.memberRoleAndOverride(ctx, groupID, targetUserID)
	if err != nil {
		if errors.Is(err, ErrUnauthorizedGroup) {
			return ErrMuteTargetNotFound
		}
		return err
	}
	if actorRole == "admin" {
		if !actorPerms.MuteMembers {
			return ErrGroupPermForbidden
		}
		if targetRole != "member" {
			return ErrGroupPermForbidden
		}
	} else if targetRole == "creator" {
		return ErrGroupPermForbidden
	}
	return nil
}

// MuteMember membisukan anggota pada grup induk (dan otomatis berlaku ke seluruh subgrup di bawahnya).
func (s *GroupPermissionStore) MuteMember(ctx context.Context, groupID, actorID, targetUserID, durationCode, reason string) (*MemberMuteStatus, error) {
	if err := s.verifyMuteAuthority(ctx, groupID, actorID, targetUserID); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	until, isPerm, err := parseMuteDuration(now, durationCode)
	if err != nil {
		return nil, err
	}
	cleanReason := sanitizeMuteReason(reason)
	var reasonArg any
	if cleanReason != "" {
		reasonArg = cleanReason
	}
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE conversation_members
		SET muted_until = ?, muted_by = ?, mute_reason = ?
		WHERE conversation_id = ? AND user_id = ?`),
		until, actorID, reasonArg, groupID, targetUserID)
	if err != nil {
		return nil, err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return nil, ErrMuteTargetNotFound
	}
	uCopy := until
	return &MemberMuteStatus{
		UserID:      targetUserID,
		GroupID:     groupID,
		IsMuted:     true,
		IsPermanent: isPerm,
		MutedUntil:  &uCopy,
		MutedBy:     actorID,
		Reason:      cleanReason,
	}, nil
}

// UnmuteMember melepas pembisuan anggota pada grup induk.
func (s *GroupPermissionStore) UnmuteMember(ctx context.Context, groupID, actorID, targetUserID string) error {
	if err := s.verifyMuteAuthority(ctx, groupID, actorID, targetUserID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE conversation_members
		SET muted_until = NULL, muted_by = NULL, mute_reason = NULL
		WHERE conversation_id = ? AND user_id = ?`),
		groupID, targetUserID)
	if err != nil {
		return err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrMuteTargetNotFound
	}
	return nil
}

// GetMemberMuteStatus mengembalikan status pembisuan aktif seorang pengguna di grup induk.
func (s *GroupPermissionStore) GetMemberMuteStatus(ctx context.Context, groupID, userID string) (*MemberMuteStatus, error) {
	out := &MemberMuteStatus{
		UserID:  userID,
		GroupID: groupID,
		IsMuted: false,
	}
	if !strings.HasPrefix(groupID, "grp_") || userID == "" {
		return out, nil
	}
	var role string
	var mutedUntil sql.NullTime
	var mutedBy, reason sql.NullString
	err := s.db.QueryRowContext(ctx, s.q(`
		SELECT COALESCE(role, 'member'), muted_until, muted_by, mute_reason
		FROM conversation_members
		WHERE conversation_id = ? AND user_id = ?`),
		groupID, userID).Scan(&role, &mutedUntil, &mutedBy, &reason)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if role == "creator" || !mutedUntil.Valid {
		return out, nil
	}
	t := mutedUntil.Time.UTC()
	if !t.After(s.now().UTC()) {
		return out, nil
	}
	out.IsMuted = true
	out.IsPermanent = IsPermanentMute(&t)
	out.MutedUntil = &t
	out.MutedBy = mutedBy.String
	out.Reason = reason.String
	return out, nil
}

// ResolveParentGroupID menerjemahkan grp_ atau sub_ ke ID grup induk (grp_).
func (s *GroupPermissionStore) ResolveParentGroupID(ctx context.Context, roomID string) (string, error) {
	if strings.HasPrefix(roomID, "grp_") {
		return roomID, nil
	}
	if !strings.HasPrefix(roomID, "sub_") {
		return "", nil
	}
	var parentID string
	err := s.db.QueryRowContext(ctx, s.q(`SELECT COALESCE(parent_id, '') FROM conversations WHERE id = ?`), roomID).Scan(&parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGroupNotFound
	}
	if err != nil {
		return "", err
	}
	return parentID, nil
}

// CanModerateDeleteMessage memverifikasi hirarki RBAC hapus pesan orang lain di grp_ / sub_.
// Creator boleh menghapus pesan admin & member; Admin berizin delete_messages hanya boleh menghapus pesan member.
func (s *GroupPermissionStore) CanModerateDeleteMessage(ctx context.Context, roomID, actorID, senderID string) (bool, error) {
	if actorID == "" || (!strings.HasPrefix(roomID, "grp_") && !strings.HasPrefix(roomID, "sub_")) {
		return false, nil
	}
	parentGroupID, err := s.ResolveParentGroupID(ctx, roomID)
	if err != nil || parentGroupID == "" {
		return false, err
	}
	actorRole, actorPerms, err := s.EffectiveAdminPermissions(ctx, parentGroupID, actorID)
	if err != nil {
		if errors.Is(err, ErrUnauthorizedGroup) {
			return false, nil
		}
		return false, err
	}
	if actorRole != "creator" && actorRole != "admin" {
		return false, nil
	}
	senderRole := "member"
	if senderID != "" {
		if sr, _, serr := s.memberRoleAndOverride(ctx, parentGroupID, senderID); serr == nil && sr != "" {
			senderRole = sr
		}
	}
	if actorRole == "creator" {
		return senderRole != "creator", nil
	}
	return actorPerms.DeleteMessages && senderRole == "member", nil
}

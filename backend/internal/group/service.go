package group

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)


// ─── External Collaboration Interfaces ────────────────────────────────────────

// GroupBroadcaster mendefinisikan interface pengiriman event real-time grup/forum.
// *ws.Hub langsung memenuhi interface ini tanpa pembungkus.
type GroupBroadcaster interface {
	BroadcastRoomUsers(roomID string)
	BroadcastGroupSystemEvent(roomID, eventType, content string)
	InvalidateRoomMembersCache(roomID string)
	NotifyUsers(userIDs []string, msg ws.Message)
}

// GroupNotifier mendefinisikan interface pengiriman Web Push Notification ke anggota.
// *push.Service langsung memenuhi interface ini tanpa pembungkus.
type GroupNotifier interface {
	NotifyUsers(userIDs []string, title, body, tag, url string)
}

// MemoryJobCreator mendefinisikan interface pembuatan job ekstraksi memori AI saat forum expire.
// store.MemoryStore langsung memenuhi interface ini.
type MemoryJobCreator interface {
	CreateJob(ctx context.Context, forumID, groupID string) (*store.ForumMemoryJob, error)
}

// ─── GroupService ─────────────────────────────────────────────────────────────

// GroupService mengorkestrasi logika bisnis grup persisten.
type GroupService struct {
	repo        GroupRepository
	userRepo    UserLookupRepository
	broadcaster GroupBroadcaster
	notifier    GroupNotifier
	// releaser (opsional): melepas avatar grup lama yang diganti agar berkasnya dibersihkan PurgeWorker.
	releaser MediaReleaser
	// inviteRevoker (opsional): mencabut tautan undangan saat grup dijadikan publik.
	inviteRevoker InviteRevoker
	// paidChecker (opsional): menolak grup berbayar dijadikan publik.
	paidChecker PaidGroupChecker
	// avatarVerifier (opsional): memverifikasi keamanan avatar R2 pasca-upload.
	avatarVerifier GroupAvatarVerifier
	// permChecker (opsional): memeriksa hak efektif edit_info admin pada grup induk.
	permChecker EditInfoPermissionChecker
}

// GroupAvatarVerifier memverifikasi keamanan avatar grup pasca-upload R2.
type GroupAvatarVerifier interface {
	VerifyGroupAvatar(ctx context.Context, actorUserID, actorTenantID, avatarURL string) error
}

// EditInfoPermissionChecker memeriksa hak efektif edit_info admin pada grup induk.
type EditInfoPermissionChecker interface {
	EffectiveAdminPermissions(ctx context.Context, groupID, userID string) (role string, perms store.AdminPermissions, err error)
}

type groupInfoExRepo interface {
	UpdateGroupInfoEx(ctx context.Context, opts store.UpdateGroupInfoOptions) error
}

// SetAvatarVerifier memasang verifier keamanan avatar R2.
func (s *GroupService) SetAvatarVerifier(v GroupAvatarVerifier) { s.avatarVerifier = v }

// SetPermissionChecker memasang pemeriksa izin efektif admin (edit_info).
func (s *GroupService) SetPermissionChecker(p EditInfoPermissionChecker) { s.permChecker = p }

// InviteRevoker mencabut tautan undangan grup (best-effort). *InviteService memenuhinya.
type InviteRevoker interface {
	RevokeOnPublic(ctx context.Context, groupID, actorID string)
}

// PaidGroupChecker menjawab apakah grup sedang berbayar (V2 Tahap 2a). *store.StarStore memenuhinya.
type PaidGroupChecker interface {
	IsPaidGroup(ctx context.Context, groupID string) (bool, error)
}

// paidGroupPolicyChecker adalah ekstensi opsional untuk mendukung grup publik berbayar.
type paidGroupPolicyChecker interface {
	CanMakePaidGroupPublic(ctx context.Context) (bool, error)
	ActivePaidGroup(ctx context.Context, groupID string) (*store.PaidGroupInfo, error)
}

// SetPaidGroupChecker memasang pemeriksa grup berbayar: grup berbayar tidak boleh dijadikan publik (keputusan K3).
func (s *GroupService) SetPaidGroupChecker(c PaidGroupChecker) { s.paidChecker = c }

// SetInviteRevoker memasang pencabut tautan undangan. nil = tautan tidak dicabut otomatis (store tetap menolak token
// grup publik).
func (s *GroupService) SetInviteRevoker(r InviteRevoker) { s.inviteRevoker = r }

// MediaReleaser melepas berkas media yang tidak lagi dirujuk (best-effort, tidak mengembalikan galat).
type MediaReleaser interface {
	Release(ctx context.Context, urls ...string)
}

// SetMediaReleaser memasang pelepas media. nil = avatar lama dibiarkan (perilaku lama).
func (s *GroupService) SetMediaReleaser(r MediaReleaser) { s.releaser = r }

// NewGroupService membuat instance baru GroupService.
func NewGroupService(
	repo GroupRepository,
	userRepo UserLookupRepository,
	b GroupBroadcaster,
	n GroupNotifier,
) *GroupService {
	return &GroupService{
		repo:        repo,
		userRepo:    userRepo,
		broadcaster: b,
		notifier:    n,
	}
}

// SetBroadcaster menyetel broadcaster WebSocket.
func (s *GroupService) SetBroadcaster(b GroupBroadcaster) {
	s.broadcaster = b
}

// SetNotifier menyetel push notifier.
func (s *GroupService) SetNotifier(n GroupNotifier) {
	s.notifier = n
}

func (s *GroupService) resolveDisplayName(userID string) string {
	if s.userRepo == nil || userID == "" {
		return userID
	}
	profile, err := s.userRepo.GetUserByID(userID)
	if err != nil || profile == nil {
		return userID
	}
	if profile.DisplayName != "" {
		return profile.DisplayName
	}
	if profile.Username != "" {
		return "@" + profile.Username
	}
	return userID
}

// maxGroupDescriptionRunes membatasi deskripsi (sama dengan batas formulir web).
const maxGroupDescriptionRunes = 500

var groupUsernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]{3,32}$`)

// CreateGroup membuat grup baru dan mengambil daftar anggota lengkap.
func (s *GroupService) CreateGroup(ctx context.Context, input CreateGroupInput) (*GroupDetails, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, ErrEmptyTitle
	}
	if len(title) > 128 {
		return nil, ErrTitleTooLong
	}
	if utf8.RuneCountInString(input.Description) > maxGroupDescriptionRunes {
		return nil, ErrDescriptionTooLong
	}

	// Username hanya bermakna untuk grup publik; validasi format di server
	// agar tidak bergantung pada klien.
	input.GroupUsername = strings.TrimPrefix(strings.TrimSpace(input.GroupUsername), "@")
	if !input.IsPublic {
		input.GroupUsername = ""
	} else if input.GroupUsername != "" && !groupUsernamePattern.MatchString(input.GroupUsername) {
		return nil, ErrInvalidGroupUsername
	}

	input.AvatarURL = strings.TrimSpace(input.AvatarURL)
	if input.AvatarURL != "" {
		if !isSafeGroupAvatarURL(input.AvatarURL) {
			return nil, ErrInvalidGroupAvatar
		}
		if s.avatarVerifier != nil {
			callerTenant := ""
			if t, ok := tenantshared.FromContext(ctx); ok {
				callerTenant = t.TenantID()
			}
			if verr := s.avatarVerifier.VerifyGroupAvatar(ctx, input.CreatorID, callerTenant, input.AvatarURL); verr != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidGroupAvatar, verr)
			}
		}
	}

	group, err := s.repo.CreateGroupWithContext(
		ctx,
		title, input.Description, input.AvatarURL,
		input.CreatorID, input.GroupUsername, input.IsPublic, input.MemberIDs,
	)
	if err != nil {
		return nil, err
	}

	// Ambil daftar lengkap anggota untuk di-return
	if members, err := s.repo.GetGroupMembers(group.ID); err == nil {
		group.Members = members
	}

	return group, nil
}

func isSafeGroupAvatarURL(raw string) bool {
	if strings.ContainsAny(raw, "\r\n\x00\t") {
		return false
	}
	u := strings.TrimSpace(raw)
	if u == "" {
		return true
	}
	if strings.HasPrefix(u, "emoji:") {
		suffix := strings.TrimSpace(strings.TrimPrefix(u, "emoji:"))
		return suffix != "" && len(u) <= 64
	}
	if strings.HasPrefix(u, "/uploads/") {
		return len(u) <= 512 && !strings.Contains(u, "..") && !strings.ContainsAny(u, " ")
	}
	lower := strings.ToLower(u)
	if strings.HasPrefix(lower, "data:image/webp;base64,") ||
		strings.HasPrefix(lower, "data:image/png;base64,") ||
		strings.HasPrefix(lower, "data:image/jpeg;base64,") {
		return len(u) <= 200*1024
	}
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		if len(u) > 2048 || strings.ContainsAny(u, " ") {
			return false
		}
		parsed, err := url.Parse(u)
		if err != nil || parsed.Host == "" || parsed.User != nil {
			return false
		}
		return true
	}
	return false
}

// GetGroupDetails mengambil detail sebuah grup beserta anggotanya.
func (s *GroupService) GetGroupDetails(ctx context.Context, groupID, currentUserID string) (*GroupDetails, error) {
	group, err := s.repo.GetGroupDetails(groupID, currentUserID)
	if err != nil {
		return nil, err
	}

	// Jika grup privat dan user bukan anggota (my_role kosong), tolak akses
	if !group.IsPublic && group.MyRole == "" {
		return nil, ErrUnauthorizedGroup
	}

	members, err := s.repo.GetGroupMembers(groupID)
	if err != nil {
		return nil, err
	}
	group.Members = members

	return group, nil
}

// GetGroupMembers mengambil daftar anggota grup dengan proteksi akses grup privat.
func (s *GroupService) GetGroupMembers(ctx context.Context, groupID, currentUserID string) ([]GroupMemberItem, error) {
	group, err := s.repo.GetGroupDetails(groupID, currentUserID)
	if err != nil {
		return nil, err
	}

	if !group.IsPublic && group.MyRole == "" {
		return nil, ErrUnauthorizedGroup
	}

	return s.repo.GetGroupMembers(groupID)
}

// JoinPublicGroup menambahkan current user ke dalam grup publik.
// Menutup celah bypass masuk gratis untuk grup publik berbayar (402 payment_required).
func (s *GroupService) JoinPublicGroup(ctx context.Context, groupID, currentUserID string) error {
	if s.paidChecker != nil {
		if ext, ok := s.paidChecker.(paidGroupPolicyChecker); ok {
			paid, err := ext.ActivePaidGroup(ctx, groupID)
			if err != nil {
				return err
			}
			if paid != nil {
				return store.ErrPaymentRequired
			}
		} else if paid, err := s.paidChecker.IsPaidGroup(ctx, groupID); err != nil {
			return err
		} else if paid {
			return store.ErrPaymentRequired
		}
	}
	if err := s.repo.JoinPublicGroup(groupID, currentUserID); err != nil {
		return err
	}

	if s.broadcaster != nil {
		s.broadcaster.BroadcastRoomUsers(groupID)
		actorName := s.resolveDisplayName(currentUserID)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "group_member_joined", fmt.Sprintf("%s bergabung ke grup.", actorName))
	}

	return nil
}

// AddGroupMembers menambahkan sejumlah anggota baru oleh admin/creator.
func (s *GroupService) AddGroupMembers(ctx context.Context, input AddMembersInput) error {
	if len(input.UserIDs) == 0 {
		return ErrBadRequest
	}

	if err := s.repo.AddGroupMembers(input.ConversationID, input.ActorUserID, input.UserIDs); err != nil {
		return err
	}

	if s.broadcaster != nil {
		s.broadcaster.BroadcastRoomUsers(input.ConversationID)

		addedNames := make([]string, 0, len(input.UserIDs))
		for _, uid := range input.UserIDs {
			addedNames = append(addedNames, s.resolveDisplayName(uid))
		}
		actorName := s.resolveDisplayName(input.ActorUserID)
		eventText := fmt.Sprintf("%s menambahkan %s ke grup.", actorName, strings.Join(addedNames, ", "))
		s.broadcaster.BroadcastGroupSystemEvent(input.ConversationID, "group_member_joined", eventText)
	}

	return nil
}

// RemoveGroupMember mengeluarkan anggota dari grup atau keluar secara mandiri.
func (s *GroupService) RemoveGroupMember(ctx context.Context, input RemoveMemberInput) error {
	if err := s.repo.RemoveGroupMember(input.ConversationID, input.ActorUserID, input.TargetUserID); err != nil {
		return err
	}

	if s.broadcaster != nil {
		s.broadcaster.BroadcastRoomUsers(input.ConversationID)

		var eventText string
		if input.ActorUserID == input.TargetUserID {
			eventText = fmt.Sprintf("%s keluar dari grup.", s.resolveDisplayName(input.TargetUserID))
		} else {
			eventText = fmt.Sprintf("%s mengeluarkan %s dari grup.",
				s.resolveDisplayName(input.ActorUserID),
				s.resolveDisplayName(input.TargetUserID),
			)
		}
		s.broadcaster.BroadcastGroupSystemEvent(input.ConversationID, "group_member_removed", eventText)
	}

	return nil
}

// UpdateMemberRole mengubah peran anggota menjadi admin atau member.
func (s *GroupService) UpdateMemberRole(ctx context.Context, input UpdateMemberRoleInput) error {
	if input.ActorUserID == input.TargetUserID {
		return ErrCannotChangeOwnRole
	}
	if input.NewRole != RoleAdmin && input.NewRole != RoleMember {
		return ErrInvalidRole
	}

	if err := s.repo.UpdateMemberRole(input.ConversationID, input.ActorUserID, input.TargetUserID, input.NewRole); err != nil {
		return err
	}

	if s.broadcaster != nil {
		actorName := s.resolveDisplayName(input.ActorUserID)
		targetName := s.resolveDisplayName(input.TargetUserID)
		eventText := fmt.Sprintf("%s mengubah role %s menjadi %s.", actorName, targetName, input.NewRole)
		s.broadcaster.BroadcastGroupSystemEvent(input.ConversationID, "group_role_updated", eventText)
	}

	return nil
}

// UpdateGroupInfo memperbarui metadata informasi grup (nama, deskripsi, avatar, visibilitas).
func (s *GroupService) UpdateGroupInfo(ctx context.Context, input UpdateGroupInput) error {
	input.AvatarURL = strings.TrimSpace(input.AvatarURL)
	if input.AvatarURL != "" && input.RemoveAvatar {
		return ErrAvatarConflict
	}
	if strings.HasPrefix(input.ConversationID, "sub_") && (input.AvatarURL != "" || input.RemoveAvatar) {
		return ErrAvatarMainGroupOnly
	}
	if input.Title != "" && len(strings.TrimSpace(input.Title)) > 128 {
		return ErrTitleTooLong
	}
	if utf8.RuneCountInString(input.Description) > maxGroupDescriptionRunes {
		return ErrDescriptionTooLong
	}

	if s.permChecker != nil && strings.HasPrefix(input.ConversationID, "grp_") {
		role, perms, perr := s.permChecker.EffectiveAdminPermissions(ctx, input.ConversationID, input.ActorUserID)
		if perr != nil || (role != RoleCreator && !(role == RoleAdmin && perms.EditInfo)) {
			return store.ErrUnauthorizedGroup
		}
	}

	// Username kosong berarti menghapus username; selain itu wajib valid.
	if input.GroupUsername != nil {
		clean := strings.TrimPrefix(strings.TrimSpace(*input.GroupUsername), "@")
		if clean != "" && !groupUsernamePattern.MatchString(clean) {
			return ErrInvalidGroupUsername
		}
		input.GroupUsername = &clean
	}
	// Grup yang dijadikan privat melepas username-nya agar nama tidak tertahan.
	if input.IsPublic != nil && !*input.IsPublic {
		empty := ""
		input.GroupUsername = &empty
	}

	if s.paidChecker != nil && input.IsPublic != nil && *input.IsPublic {
		allowPublic := false
		if ext, ok := s.paidChecker.(paidGroupPolicyChecker); ok {
			if can, cerr := ext.CanMakePaidGroupPublic(ctx); cerr == nil {
				allowPublic = can
			}
		}
		if !allowPublic {
			paid, err := s.paidChecker.IsPaidGroup(ctx, input.ConversationID)
			if err != nil {
				return err
			}
			if paid {
				return store.ErrPaidGroupPublic
			}
		}
	}

	if input.AvatarURL != "" && !isSafeGroupAvatarURL(input.AvatarURL) {
		return ErrInvalidGroupAvatar
	}

	callerTenant := ""
	if t, ok := tenantshared.FromContext(ctx); ok {
		callerTenant = t.TenantID()
	}

	var prev *GroupDetails
	p, perr := s.repo.GetGroupSummary(input.ConversationID)
	if perr != nil {
		return perr
	}
	if p != nil {
		prev = p
		if prev.TenantID != "" && callerTenant != "" && prev.TenantID != callerTenant {
			return store.ErrUnauthorizedGroup
		}
	}

	oldAvatar := ""
	if prev != nil {
		oldAvatar = prev.AvatarURL
	}

	if s.avatarVerifier != nil && input.AvatarURL != "" && input.AvatarURL != oldAvatar {
		if verr := s.avatarVerifier.VerifyGroupAvatar(ctx, input.ActorUserID, callerTenant, input.AvatarURL); verr != nil {
			return fmt.Errorf("%w: %v", ErrInvalidGroupAvatar, verr)
		}
	}

	descSet := input.DescriptionSet || input.Description != ""
	if exRepo, ok := s.repo.(groupInfoExRepo); ok {
		if err := exRepo.UpdateGroupInfoEx(ctx, store.UpdateGroupInfoOptions{
			ConversationID: input.ConversationID,
			ActorUserID:    input.ActorUserID,
			Title:          input.Title,
			Description:    input.Description,
			DescriptionSet: descSet,
			AvatarURL:      input.AvatarURL,
			RemoveAvatar:   input.RemoveAvatar,
			IsPublic:       input.IsPublic,
			GroupUsername:  input.GroupUsername,
		}); err != nil {
			return err
		}
	} else {
		if err := s.repo.UpdateGroupInfo(
			input.ConversationID, input.ActorUserID,
			input.Title, input.Description, input.AvatarURL,
			input.IsPublic, input.GroupUsername,
		); err != nil {
			return err
		}
	}

	if s.releaser != nil && oldAvatar != "" && (input.RemoveAvatar || (input.AvatarURL != "" && oldAvatar != input.AvatarURL)) {
		s.releaser.Release(ctx, oldAvatar)
	}
	if s.inviteRevoker != nil && input.IsPublic != nil && *input.IsPublic {
		s.inviteRevoker.RevokeOnPublic(ctx, input.ConversationID, input.ActorUserID)
	}

	if s.broadcaster != nil {
		actorName := s.resolveDisplayName(input.ActorUserID)
		avatarOnlyChange := strings.TrimSpace(input.Title) == "" && !input.DescriptionSet && input.IsPublic == nil && input.GroupUsername == nil
		if !avatarOnlyChange && prev != nil && (input.AvatarURL != "" || input.RemoveAvatar) {
			titleSame := strings.TrimSpace(input.Title) == strings.TrimSpace(prev.Title)
			descSame := !input.DescriptionSet || input.Description == prev.Description
			pubSame := input.IsPublic == nil || *input.IsPublic == prev.IsPublic
			userSame := input.GroupUsername == nil || strings.EqualFold(*input.GroupUsername, prev.GroupUsername)
			avatarOnlyChange = titleSame && descSame && pubSame && userSame
		}

		eventText := fmt.Sprintf("%s memperbarui info grup.", actorName)
		if avatarOnlyChange && input.RemoveAvatar {
			eventText = fmt.Sprintf("%s menghapus foto grup.", actorName)
		} else if avatarOnlyChange && input.AvatarURL != "" {
			eventText = fmt.Sprintf("%s mengubah foto grup.", actorName)
		}
		s.broadcaster.BroadcastGroupSystemEvent(input.ConversationID, "group_info_updated", eventText)

		effectiveTitle := strings.TrimSpace(input.Title)
		if effectiveTitle == "" && prev != nil {
			effectiveTitle = prev.Title
		}
		effectiveAvatar := oldAvatar
		if input.RemoveAvatar {
			effectiveAvatar = ""
		} else if input.AvatarURL != "" {
			effectiveAvatar = input.AvatarURL
		}
		s.notifyGroupOwnershipEvent(input.ConversationID, ws.TypeGroupInfoUpdated, map[string]any{
			"group_id":   input.ConversationID,
			"title":      effectiveTitle,
			"avatar_url": effectiveAvatar,
		})
	}

	return nil
}

// SearchPublicGroups mencari grup publik berdasarkan nama atau username.
func (s *GroupService) SearchPublicGroups(ctx context.Context, query string, limit int) ([]GroupDetails, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.SearchPublicGroupsWithContext(ctx, query, limit)
}

// ─── ForumService ─────────────────────────────────────────────────────────────

// ForumService mengorkestrasi logika topik subgrup/forum bertempo waktu (ephemeral).
type ForumService struct {
	repo         GroupRepository
	userRepo     UserLookupRepository
	memoryStore  MemoryJobCreator
	broadcaster  GroupBroadcaster
	notifier     GroupNotifier
}

// NewForumService membuat instance baru ForumService.
func NewForumService(
	repo GroupRepository,
	userRepo UserLookupRepository,
	mc MemoryJobCreator,
	b GroupBroadcaster,
	n GroupNotifier,
) *ForumService {
	return &ForumService{
		repo:        repo,
		userRepo:    userRepo,
		memoryStore: mc,
		broadcaster: b,
		notifier:    n,
	}
}

// SetBroadcaster menyetel broadcaster WebSocket.
func (s *ForumService) SetBroadcaster(b GroupBroadcaster) {
	s.broadcaster = b
}

// SetNotifier menyetel push notifier.
func (s *ForumService) SetNotifier(n GroupNotifier) {
	s.notifier = n
}

// SetMemoryStore menyetel MemoryJobCreator.
func (s *ForumService) SetMemoryStore(mc MemoryJobCreator) {
	s.memoryStore = mc
}

func (s *ForumService) resolveDisplayName(userID string) string {
	if s.userRepo == nil || userID == "" {
		return userID
	}
	profile, err := s.userRepo.GetUserByID(userID)
	if err != nil || profile == nil {
		return userID
	}
	if profile.DisplayName != "" {
		return profile.DisplayName
	}
	if profile.Username != "" {
		return "@" + profile.Username
	}
	return userID
}

// CreateSubGroup membuat topik subgrup baru di bawah grup induk.
func (s *ForumService) CreateSubGroup(ctx context.Context, input CreateSubGroupInput) (*GroupDetails, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, ErrSubGroupTitleEmpty
	}
	if len(title) > 128 {
		return nil, ErrSubGroupTitleTooLong
	}
	// Daftar durasi yang diterima hanya ada di store.SubGroupDurationDays (sama dengan yang dipakai store saat menghitung expires_at).
	if _, ok := store.SubGroupDurationDays(input.Duration); !ok {
		return nil, ErrSubGroupDurationInvalid
	}

	// Verifikasi anggota grup induk
	isMember, err := s.repo.IsParentMember(input.ParentID, input.CreatorID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrParentMemberOnly
	}

	// Verifikasi hak akses admin atau pembuat grup induk
	role, err := s.repo.GetUserRoleInGroup(input.ParentID, input.CreatorID)
	if err != nil || (role != RoleCreator && role != RoleAdmin) {
		return nil, ErrForbidden
	}

	subGroup, err := s.repo.CreateSubGroupWithContext(
		ctx,
		input.ParentID, title, input.Description,
		input.CreatorID, input.Duration, input.IsPublic,
	)
	if err != nil {
		return nil, err
	}

	if s.broadcaster != nil {
		actorName := s.resolveDisplayName(input.CreatorID)
		eventText := fmt.Sprintf("%s membuat topik baru: %s", actorName, title)
		s.broadcaster.BroadcastGroupSystemEvent(input.ParentID, "subgroup_created", eventText)
	}

	return subGroup, nil
}

// GetActiveSubGroups mengambil daftar subgrup aktif di bawah grup induk.
func (s *ForumService) GetActiveSubGroups(ctx context.Context, parentID, currentUserID string) ([]SubGroupItem, error) {
	isMember, err := s.repo.IsParentMember(parentID, currentUserID)
	if err != nil {
		return nil, err
	}
	if !isMember {
		return nil, ErrParentMemberOnly
	}

	return s.repo.GetActiveSubGroups(parentID, currentUserID)
}

// GetUserForums mengambil forum tempat user menjadi anggota topik ("Forum saya"), aktif maupun berakhir.
// Isolasi tenant ditegakkan di repository lewat konteks request.
func (s *ForumService) GetUserForums(ctx context.Context, userID string) ([]UserForumItem, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, ErrForbidden
	}
	items, err := s.repo.GetUserForumsWithContext(ctx, userID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []UserForumItem{}
	}
	return items, nil
}

// JoinSubGroup menambahkan current user ke dalam subgrup (khusus subgrup publik).
func (s *ForumService) JoinSubGroup(ctx context.Context, subGroupID, currentUserID string) error {
	if err := s.repo.JoinSubGroup(subGroupID, currentUserID); err != nil {
		return err
	}

	if s.broadcaster != nil {
		s.broadcaster.BroadcastRoomUsers(subGroupID)
		actorName := s.resolveDisplayName(currentUserID)
		s.broadcaster.BroadcastGroupSystemEvent(subGroupID, "group_member_joined", fmt.Sprintf("%s bergabung ke topik forum.", actorName))
	}

	return nil
}

// RequestToJoinSubGroup mengajukan permohonan masuk ke subgrup privat.
func (s *ForumService) RequestToJoinSubGroup(ctx context.Context, subGroupID, currentUserID string) error {
	if err := s.repo.RequestToJoinSubGroup(subGroupID, currentUserID); err != nil {
		return err
	}

	// Kirim notifikasi realtime & push ke admin subgrup
	targetAdminIDs, err := s.repo.GetSubGroupAdmins(subGroupID)
	if err == nil && len(targetAdminIDs) > 0 {
		actorName := s.resolveDisplayName(currentUserID)
		subGroupTitle := "subgrup privat"
		if details, err := s.repo.GetGroupDetails(subGroupID, currentUserID); err == nil && details != nil && details.Title != "" {
			subGroupTitle = details.Title
		}

		content := fmt.Sprintf("%s meminta izin bergabung ke topik '%s'", actorName, subGroupTitle)
		now := time.Now().UTC()

		if s.broadcaster != nil {
			notifyMsg := ws.Message{
				ID:        uuid.New().String(),
				Type:      ws.TypeJoinRequest,
				Room:      subGroupID,
				From:      currentUserID,
				Nickname:  actorName,
				Content:   content,
				Timestamp: now,
			}
			s.broadcaster.NotifyUsers(targetAdminIDs, notifyMsg)
		}

		if s.notifier != nil {
			pushTitle := "Permohonan Izin Subgrup"
			pushTag := "join-request-" + subGroupID
			pushURL := "/chat?room=" + subGroupID
			s.notifier.NotifyUsers(targetAdminIDs, pushTitle, content, pushTag, pushURL)
		}
	}

	return nil
}

// GetPendingJoinRequests mengambil daftar request join yang tertunda (khusus admin).
func (s *ForumService) GetPendingJoinRequests(ctx context.Context, subGroupID, adminUserID string) ([]JoinRequestItem, error) {
	return s.repo.GetPendingJoinRequests(subGroupID, adminUserID)
}

// RespondJoinRequest menyetujui atau menolak request join ke subgrup privat.
func (s *ForumService) RespondJoinRequest(ctx context.Context, input RespondJoinRequestInput) (targetUserID string, approved bool, err error) {
	targetID, err := s.repo.RespondJoinRequest(input.SubGroupID, input.RequestID, input.AdminUserID, input.Approve)
	if err != nil {
		return "", false, err
	}

	if input.Approve && s.broadcaster != nil {
		s.broadcaster.BroadcastRoomUsers(input.SubGroupID)
		s.broadcaster.InvalidateRoomMembersCache(input.SubGroupID)
	}

	// Notifikasi kepada pemohon
	actionText := "disetujui"
	if !input.Approve {
		actionText = "ditolak"
	}

	subGroupTitle := "subgrup privat"
	if details, err := s.repo.GetGroupDetails(input.SubGroupID, input.AdminUserID); err == nil && details != nil && details.Title != "" {
		subGroupTitle = details.Title
	}

	content := fmt.Sprintf("Permohonan bergabung Anda ke topik '%s' telah %s.", subGroupTitle, actionText)
	now := time.Now().UTC()

	if s.broadcaster != nil {
		respMsg := ws.Message{
			ID:        uuid.New().String(),
			Type:      ws.TypeJoinRequest,
			Room:      input.SubGroupID,
			From:      "server",
			Nickname:  "Sistem",
			Content:   content,
			Timestamp: now,
		}
		s.broadcaster.NotifyUsers([]string{targetID}, respMsg)
	}

	if s.notifier != nil {
		pushTitle := "Status Permohonan Subgrup"
		pushTag := "join-response-" + input.SubGroupID
		pushURL := "/chat?room=" + input.SubGroupID
		s.notifier.NotifyUsers([]string{targetID}, pushTitle, content, pushTag, pushURL)
	}

	return targetID, input.Approve, nil
}

// Hasil pembuatan job AI Memory saat forum diakhiri manual.
const (
	MemoryOutcomeQueued        = "queued"         // job dibuat, ringkasan akan diproses
	MemoryOutcomeQuotaExceeded = "quota_exceeded" // kuota paket pembuat forum habis, job tidak dibuat
	MemoryOutcomeNotQueued     = "not_queued"     // AI Memory tidak aktif untuk grup ini atau job gagal dibuat
)

// InstantExpireSubGroup mengunci forum/subgrup seketika dan memicu pembuatan ForumMemoryJob.
func (s *ForumService) InstantExpireSubGroup(ctx context.Context, userID, groupID, subID string) error {
	_, err := s.InstantExpireSubGroupWithOutcome(ctx, userID, groupID, subID)
	return err
}

// InstantExpireSubGroupWithOutcome seperti InstantExpireSubGroup, tetapi juga melaporkan apakah job AI Memory benar-benar dibuat
// (MemoryOutcome*) agar pesan kepada anggota dan respons API tidak menjanjikan ringkasan yang tidak akan ada.
func (s *ForumService) InstantExpireSubGroupWithOutcome(ctx context.Context, userID, groupID, subID string) (string, error) {
	// Verifikasi anggota grup utama
	isMember, err := s.repo.IsParentMember(groupID, userID)
	if err != nil || !isMember {
		return "", ErrForbidden
	}

	// Verifikasi hak akses admin/creator di grup utama
	role, err := s.repo.GetUserRoleInGroup(groupID, userID)
	if err != nil || (role != RoleCreator && role != RoleAdmin) {
		return "", ErrForbidden
	}

	// Isolasi ketat: pastikan subID benar-benar subgrup milik groupID (tolak DM, grup induk, atau subgrup milik grup lain).
	if strings.HasPrefix(subID, "dm_") {
		return "", store.ErrGroupNotFound
	}
	subSummary, err := s.repo.GetGroupSummary(subID)
	if err != nil || subSummary == nil || subSummary.ParentID == "" || subSummary.ParentID != groupID {
		return "", store.ErrGroupNotFound
	}

	if err := s.repo.ExpireSubGroupNow(subID); err != nil {
		return "", err
	}

	// Pemicu seketika ForumMemoryJob
	// Pesan "memori AI sedang diproses" hanya benar bila job benar-benar dibuat (grup di luar MEMORY_ENABLED_GROUPS ditolak,
	// pembuat forum yang kuotanya habis juga ditolak).
	outcome := MemoryOutcomeNotQueued
	if s.memoryStore != nil {
		if _, err := s.memoryStore.CreateJob(ctx, subID, groupID); err == nil {
			outcome = MemoryOutcomeQueued
		} else if errors.Is(err, store.ErrMemoryQuotaExceeded) {
			outcome = MemoryOutcomeQuotaExceeded
		}
	}

	if s.broadcaster != nil {
		msg := "Topik forum telah berakhir."
		switch outcome {
		case MemoryOutcomeQueued:
			msg = "Topik forum telah berakhir dan memori AI sedang diproses."
		case MemoryOutcomeQuotaExceeded:
			msg = "Topik forum telah berakhir. Memori AI tidak dibuat karena kuota bulan ini sudah habis."
		}
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "subgroup_expired", msg)
	}

	return outcome, nil
}

// ExtendSubGroup memperpanjang masa aktif forum 1..3 hari (maks 30 hari total). Hanya pembuat forum berpaket Pro;
// forum yang sudah berakhir tidak dapat diaktifkan kembali. Aturan paket dan batas dijaga atomik di store.
func (s *ForumService) ExtendSubGroup(ctx context.Context, userID, groupID, subID string, days int) (*ExtendResult, error) {
	isMember, err := s.repo.IsParentMember(groupID, userID)
	if err != nil || !isMember {
		return nil, ErrForbidden
	}
	res, err := s.repo.ExtendSubGroup(ctx, groupID, subID, userID, days)
	if err != nil {
		return nil, err
	}
	if s.broadcaster != nil {
		actorName := s.resolveDisplayName(userID)
		msg := fmt.Sprintf("%s memperpanjang topik %s selama %d hari.", actorName, res.Title, res.AddedDays)
		s.broadcaster.BroadcastGroupSystemEvent(groupID, "subgroup_extended", msg)
	}
	return res, nil
}

// ExpireSubGroupsBatchDetailed mengeksekusi scanning batch dan mengunci subgrup yang telah kedaluwarsa.
func (s *ForumService) ExpireSubGroupsBatchDetailed(ctx context.Context) ([]ExpiredSubGroupItem, error) {
	return s.repo.ExpireSubGroupsBatchDetailed()
}

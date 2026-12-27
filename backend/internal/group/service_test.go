package group

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)


// ─── Mock Implementations ─────────────────────────────────────────────────────

type mockGroupRepo struct {
	createGroupFunc                  func(title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error)
	getGroupDetailsFunc              func(conversationID, currentUserID string) (*GroupDetails, error)
	getGroupMembersFunc              func(conversationID string) ([]GroupMemberItem, error)
	joinPublicGroupFunc              func(conversationID, userID string) error
	addGroupMembersFunc              func(conversationID, actorUserID string, userIDs []string) error
	removeGroupMemberFunc            func(conversationID, actorUserID, targetUserID string) error
	updateMemberRoleFunc             func(conversationID, actorUserID, targetUserID, newRole string) error
	updateGroupInfoFunc              func(conversationID, actorUserID, title, description, avatarURL string, isPublic *bool, groupUsername *string) error
	searchPublicGroupsFunc           func(query string, limit int) ([]GroupDetails, error)
	getUserRoleInGroupFunc           func(conversationID, userID string) (string, error)
	createSubGroupFunc               func(parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error)
	getActiveSubGroupsFunc           func(parentID, currentUserID string) ([]SubGroupItem, error)
	isParentMemberFunc               func(parentID, userID string) (bool, error)
	joinSubGroupFunc                 func(subGroupID, userID string) error
	requestToJoinSubGroupFunc        func(subGroupID, userID string) error
	getPendingJoinRequestsFunc       func(subGroupID, adminUserID string) ([]JoinRequestItem, error)
	respondJoinRequestFunc           func(subGroupID, requestID, adminUserID string, approve bool) (string, error)
	getSubGroupAdminsFunc            func(subGroupID string) ([]string, error)
	expireSubGroupsBatchDetailedFunc func() ([]ExpiredSubGroupItem, error)
	expireSubGroupNowFunc            func(subGroupID string) error
}

func (m *mockGroupRepo) CreateGroup(title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error) {
	if m.createGroupFunc != nil {
		return m.createGroupFunc(title, description, avatarURL, creatorID, groupUsername, isPublic, memberIDs)
	}
	return &GroupDetails{ID: "grp_1", Title: title, CreatedBy: creatorID, IsPublic: isPublic}, nil
}

func (m *mockGroupRepo) CreateGroupWithContext(ctx context.Context, title, description, avatarURL, creatorID, groupUsername string, isPublic bool, memberIDs []string) (*GroupDetails, error) {
	return m.CreateGroup(title, description, avatarURL, creatorID, groupUsername, isPublic, memberIDs)
}

func (m *mockGroupRepo) GetGroupSummary(conversationID string) (*GroupDetails, error) {
	return m.GetGroupDetails(conversationID, "")
}

func (m *mockGroupRepo) GetGroupDetails(conversationID, currentUserID string) (*GroupDetails, error) {
	if m.getGroupDetailsFunc != nil {
		return m.getGroupDetailsFunc(conversationID, currentUserID)
	}
	return &GroupDetails{ID: conversationID, Title: "Test Group", IsPublic: true}, nil
}

func (m *mockGroupRepo) GetGroupMembers(conversationID string) ([]GroupMemberItem, error) {
	if m.getGroupMembersFunc != nil {
		return m.getGroupMembersFunc(conversationID)
	}
	return []GroupMemberItem{{UserID: "usr_1", Role: RoleCreator}}, nil
}

func (m *mockGroupRepo) JoinPublicGroup(conversationID, userID string) error {
	if m.joinPublicGroupFunc != nil {
		return m.joinPublicGroupFunc(conversationID, userID)
	}
	return nil
}

func (m *mockGroupRepo) AddGroupMembers(conversationID, actorUserID string, userIDs []string) error {
	if m.addGroupMembersFunc != nil {
		return m.addGroupMembersFunc(conversationID, actorUserID, userIDs)
	}
	return nil
}

func (m *mockGroupRepo) RemoveGroupMember(conversationID, actorUserID, targetUserID string) error {
	if m.removeGroupMemberFunc != nil {
		return m.removeGroupMemberFunc(conversationID, actorUserID, targetUserID)
	}
	return nil
}

func (m *mockGroupRepo) UpdateMemberRole(conversationID, actorUserID, targetUserID, newRole string) error {
	if m.updateMemberRoleFunc != nil {
		return m.updateMemberRoleFunc(conversationID, actorUserID, targetUserID, newRole)
	}
	return nil
}

func (m *mockGroupRepo) UpdateGroupInfo(conversationID, actorUserID, title, description, avatarURL string, isPublic *bool, groupUsername *string) error {
	if m.updateGroupInfoFunc != nil {
		return m.updateGroupInfoFunc(conversationID, actorUserID, title, description, avatarURL, isPublic, groupUsername)
	}
	return nil
}

func (m *mockGroupRepo) SearchPublicGroups(query string, limit int) ([]GroupDetails, error) {
	if m.searchPublicGroupsFunc != nil {
		return m.searchPublicGroupsFunc(query, limit)
	}
	return nil, nil
}

func (m *mockGroupRepo) SearchPublicGroupsWithContext(ctx context.Context, query string, limit int) ([]GroupDetails, error) {
	return m.SearchPublicGroups(query, limit)
}

func (m *mockGroupRepo) GetUserRoleInGroup(conversationID, userID string) (string, error) {
	if m.getUserRoleInGroupFunc != nil {
		return m.getUserRoleInGroupFunc(conversationID, userID)
	}
	return RoleAdmin, nil
}

func (m *mockGroupRepo) CreateSubGroup(parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error) {
	if m.createSubGroupFunc != nil {
		return m.createSubGroupFunc(parentID, title, description, creatorID, duration, isPublic)
	}
	return &GroupDetails{ID: "sub_1", ParentID: parentID, Title: title, CreatedBy: creatorID}, nil
}

func (m *mockGroupRepo) CreateSubGroupWithContext(ctx context.Context, parentID, title, description, creatorID, duration string, isPublic bool) (*GroupDetails, error) {
	return m.CreateSubGroup(parentID, title, description, creatorID, duration, isPublic)
}

func (m *mockGroupRepo) GetActiveSubGroups(parentID, currentUserID string) ([]SubGroupItem, error) {
	if m.getActiveSubGroupsFunc != nil {
		return m.getActiveSubGroupsFunc(parentID, currentUserID)
	}
	return []SubGroupItem{{ID: "sub_1", ParentID: parentID, Title: "Topic 1"}}, nil
}

func (m *mockGroupRepo) IsParentMember(parentID, userID string) (bool, error) {
	if m.isParentMemberFunc != nil {
		return m.isParentMemberFunc(parentID, userID)
	}
	return true, nil
}

func (m *mockGroupRepo) JoinSubGroup(subGroupID, userID string) error {
	if m.joinSubGroupFunc != nil {
		return m.joinSubGroupFunc(subGroupID, userID)
	}
	return nil
}

func (m *mockGroupRepo) RequestToJoinSubGroup(subGroupID, userID string) error {
	if m.requestToJoinSubGroupFunc != nil {
		return m.requestToJoinSubGroupFunc(subGroupID, userID)
	}
	return nil
}

func (m *mockGroupRepo) GetPendingJoinRequests(subGroupID, adminUserID string) ([]JoinRequestItem, error) {
	if m.getPendingJoinRequestsFunc != nil {
		return m.getPendingJoinRequestsFunc(subGroupID, adminUserID)
	}
	return nil, nil
}

func (m *mockGroupRepo) RespondJoinRequest(subGroupID, requestID, adminUserID string, approve bool) (string, error) {
	if m.respondJoinRequestFunc != nil {
		return m.respondJoinRequestFunc(subGroupID, requestID, adminUserID, approve)
	}
	return "target_user_1", nil
}

func (m *mockGroupRepo) GetSubGroupAdmins(subGroupID string) ([]string, error) {
	if m.getSubGroupAdminsFunc != nil {
		return m.getSubGroupAdminsFunc(subGroupID)
	}
	return []string{"admin_1"}, nil
}

func (m *mockGroupRepo) ExpireSubGroupsBatchDetailed() ([]ExpiredSubGroupItem, error) {
	if m.expireSubGroupsBatchDetailedFunc != nil {
		return m.expireSubGroupsBatchDetailedFunc()
	}
	return []ExpiredSubGroupItem{{ID: "sub_1", ParentID: "grp_1"}}, nil
}

func (m *mockGroupRepo) GetUserForumsWithContext(ctx context.Context, userID string) ([]UserForumItem, error) {
	return nil, nil
}

func (m *mockGroupRepo) ExtendSubGroup(ctx context.Context, parentID, subID, userID string, days int) (*ExtendResult, error) {
	return &ExtendResult{ParentID: parentID, AddedDays: days}, nil
}

func (m *mockGroupRepo) ExpireSubGroupNow(subGroupID string) error {
	if m.expireSubGroupNowFunc != nil {
		return m.expireSubGroupNowFunc(subGroupID)
	}
	return nil
}

type mockUserRepo struct {
	users map[string]*User
}

func (m *mockUserRepo) GetUserByID(userID string) (*User, error) {
	if u, ok := m.users[userID]; ok {
		return u, nil
	}
	return &User{ID: userID, DisplayName: "User " + userID, Username: userID}, nil
}

type mockBroadcaster struct {
	roomUsersBroadcasted []string
	eventsBroadcasted    []string
	cacheInvalidated     []string
	notifiedUsers        []string
	notifiedMsgs         []ws.Message
}

func (b *mockBroadcaster) BroadcastRoomUsers(roomID string) {
	b.roomUsersBroadcasted = append(b.roomUsersBroadcasted, roomID)
}

func (b *mockBroadcaster) BroadcastGroupSystemEvent(roomID, eventType, content string) {
	b.eventsBroadcasted = append(b.eventsBroadcasted, eventType+":"+content)
}

func (b *mockBroadcaster) InvalidateRoomMembersCache(roomID string) {
	b.cacheInvalidated = append(b.cacheInvalidated, roomID)
}

func (b *mockBroadcaster) NotifyUsers(userIDs []string, msg ws.Message) {
	b.notifiedUsers = append(b.notifiedUsers, userIDs...)
	b.notifiedMsgs = append(b.notifiedMsgs, msg)
}

type mockNotifier struct {
	notifiedUsers []string
}

func (n *mockNotifier) NotifyUsers(userIDs []string, title, body, tag, url string) {
	n.notifiedUsers = append(n.notifiedUsers, userIDs...)
}

type mockMemoryJobCreator struct {
	createdJobs []string
}

func (m *mockMemoryJobCreator) CreateJob(ctx context.Context, forumID, groupID string) (*store.ForumMemoryJob, error) {
	m.createdJobs = append(m.createdJobs, forumID+":"+groupID)
	return &store.ForumMemoryJob{ID: "job_1", ForumID: forumID, GroupID: groupID}, nil
}

// ─── Tests for GroupService ───────────────────────────────────────────────────

func TestGroupService_CreateGroup(t *testing.T) {
	repo := &mockGroupRepo{}
	userRepo := &mockUserRepo{users: make(map[string]*User)}
	broadcaster := &mockBroadcaster{}
	svc := NewGroupService(repo, userRepo, broadcaster, nil)

	ctx := context.Background()

	// 1. Nama kosong ditolak
	_, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "   "})
	if !errors.Is(err, ErrEmptyTitle) {
		t.Fatalf("expected ErrEmptyTitle, got: %v", err)
	}

	// 2. Nama > 128 karakter ditolak
	_, err = svc.CreateGroup(ctx, CreateGroupInput{Title: strings.Repeat("A", 129)})
	if !errors.Is(err, ErrTitleTooLong) {
		t.Fatalf("expected ErrTitleTooLong, got: %v", err)
	}

	// 3. Sukses
	res, err := svc.CreateGroup(ctx, CreateGroupInput{
		Title:     "Komunitas Golang",
		CreatorID: "usr_creator",
		IsPublic:  true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Title != "Komunitas Golang" {
		t.Fatalf("expected Title 'Komunitas Golang', got: %s", res.Title)
	}
	if len(res.Members) != 1 {
		t.Fatalf("expected 1 member, got: %d", len(res.Members))
	}
}

func TestGroupService_GetGroupDetails_PrivacyAccess(t *testing.T) {
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(conversationID, currentUserID string) (*GroupDetails, error) {
			if currentUserID == "stranger" {
				return &GroupDetails{ID: conversationID, IsPublic: false, MyRole: ""}, nil
			}
			return &GroupDetails{ID: conversationID, IsPublic: false, MyRole: RoleMember}, nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{}, nil, nil)
	ctx := context.Background()

	// Bukan anggota mengakses grup privat -> ditolak
	_, err := svc.GetGroupDetails(ctx, "grp_priv", "stranger")
	if !errors.Is(err, ErrUnauthorizedGroup) {
		t.Fatalf("expected ErrUnauthorizedGroup for stranger, got: %v", err)
	}

	// Anggota mengakses grup privat -> sukses
	details, err := svc.GetGroupDetails(ctx, "grp_priv", "member_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if details.ID != "grp_priv" {
		t.Fatalf("expected ID 'grp_priv', got: %s", details.ID)
	}
}

func TestGroupService_AddAndRemoveMembers(t *testing.T) {
	broadcaster := &mockBroadcaster{}
	repo := &mockGroupRepo{}
	svc := NewGroupService(repo, &mockUserRepo{}, broadcaster, nil)
	ctx := context.Background()

	// 1. Add members kosong
	err := svc.AddGroupMembers(ctx, AddMembersInput{ConversationID: "grp_1", ActorUserID: "adm_1", UserIDs: nil})
	if !errors.Is(err, ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest, got: %v", err)
	}

	// 2. Add members sukses
	err = svc.AddGroupMembers(ctx, AddMembersInput{
		ConversationID: "grp_1",
		ActorUserID:    "adm_1",
		UserIDs:        []string{"usr_new"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(broadcaster.roomUsersBroadcasted) == 0 {
		t.Fatal("expected BroadcastRoomUsers to be called")
	}

	// 3. Remove member (keluar sendiri)
	err = svc.RemoveGroupMember(ctx, RemoveMemberInput{
		ConversationID: "grp_1",
		ActorUserID:    "usr_new",
		TargetUserID:   "usr_new",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 4. Remove member (kick)
	err = svc.RemoveGroupMember(ctx, RemoveMemberInput{
		ConversationID: "grp_1",
		ActorUserID:    "adm_1",
		TargetUserID:   "usr_new",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGroupService_UpdateMemberRole(t *testing.T) {
	broadcaster := &mockBroadcaster{}
	repo := &mockGroupRepo{}
	svc := NewGroupService(repo, &mockUserRepo{}, broadcaster, nil)
	ctx := context.Background()

	// 1. Ubah role diri sendiri ditolak
	err := svc.UpdateMemberRole(ctx, UpdateMemberRoleInput{
		ConversationID: "grp_1",
		ActorUserID:    "adm_1",
		TargetUserID:   "adm_1",
		NewRole:        RoleAdmin,
	})
	if !errors.Is(err, ErrCannotChangeOwnRole) {
		t.Fatalf("expected ErrCannotChangeOwnRole, got: %v", err)
	}

	// 2. Role tidak valid ditolak
	err = svc.UpdateMemberRole(ctx, UpdateMemberRoleInput{
		ConversationID: "grp_1",
		ActorUserID:    "adm_1",
		TargetUserID:   "usr_2",
		NewRole:        "superadmin",
	})
	if !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("expected ErrInvalidRole, got: %v", err)
	}

	// 3. Role valid (admin)
	err = svc.UpdateMemberRole(ctx, UpdateMemberRoleInput{
		ConversationID: "grp_1",
		ActorUserID:    "adm_1",
		TargetUserID:   "usr_2",
		NewRole:        RoleAdmin,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// ─── Tests for ForumService ───────────────────────────────────────────────────

func TestForumService_CreateSubGroup(t *testing.T) {
	broadcaster := &mockBroadcaster{}
	repo := &mockGroupRepo{
		isParentMemberFunc: func(parentID, userID string) (bool, error) {
			if userID == "stranger" {
				return false, nil
			}
			return true, nil
		},
	}
	svc := NewForumService(repo, &mockUserRepo{}, nil, broadcaster, nil)
	ctx := context.Background()

	// 1. Title kosong
	_, err := svc.CreateSubGroup(ctx, CreateSubGroupInput{Title: "", ParentID: "grp_1", CreatorID: "usr_1", Duration: "7_days"})
	if !errors.Is(err, ErrSubGroupTitleEmpty) {
		t.Fatalf("expected ErrSubGroupTitleEmpty, got: %v", err)
	}

	// 2. Durasi tidak valid. Durasi pendek (1h, 3d, ...) pernah lolos validasi service tetapi selalu ditolak store;
	// kini ditolak sejak awal dan pesan galatnya hanya menyebut pilihan yang benar-benar tersedia.
	for _, bad := range []string{"5h", "1h", "3h", "24h", "3d"} {
		_, err = svc.CreateSubGroup(ctx, CreateSubGroupInput{Title: "Topic", ParentID: "grp_1", CreatorID: "usr_1", Duration: bad})
		if !errors.Is(err, ErrSubGroupDurationInvalid) {
			t.Fatalf("durasi %q: expected ErrSubGroupDurationInvalid, got: %v", bad, err)
		}
	}
	if msg := ErrSubGroupDurationInvalid.Error(); !strings.Contains(msg, "7_days") || !strings.Contains(msg, "30_days") || strings.Contains(msg, "1h") {
		t.Fatalf("pesan galat durasi harus menyebut 7_days dan 30_days saja: %q", msg)
	}

	// 3. Bukan anggota grup induk
	_, err = svc.CreateSubGroup(ctx, CreateSubGroupInput{Title: "Topic", ParentID: "grp_1", CreatorID: "stranger", Duration: "7_days"})
	if !errors.Is(err, ErrParentMemberOnly) {
		t.Fatalf("expected ErrParentMemberOnly, got: %v", err)
	}

	// 4. Sukses
	sub, err := svc.CreateSubGroup(ctx, CreateSubGroupInput{
		Title:       "Diskusi Rilis",
		ParentID:    "grp_1",
		CreatorID:   "usr_1",
		Duration:    "7_days",
		Description: "Persiapan v1.0",
		IsPublic:    true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sub.Title != "Diskusi Rilis" {
		t.Fatalf("expected Title 'Diskusi Rilis', got: %s", sub.Title)
	}
}

func TestForumService_RequestAndRespondJoin(t *testing.T) {
	broadcaster := &mockBroadcaster{}
	notifier := &mockNotifier{}
	repo := &mockGroupRepo{}
	svc := NewForumService(repo, &mockUserRepo{}, nil, broadcaster, notifier)
	ctx := context.Background()

	// 1. Request join
	err := svc.RequestToJoinSubGroup(ctx, "sub_1", "usr_applicant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(broadcaster.notifiedUsers) == 0 {
		t.Fatal("expected broadcaster.NotifyUsers to be called for admins")
	}
	if len(notifier.notifiedUsers) == 0 {
		t.Fatal("expected notifier.NotifyUsers to be called for admins")
	}

	// 2. Respond join (Approve)
	targetID, approved, err := svc.RespondJoinRequest(ctx, RespondJoinRequestInput{
		SubGroupID:  "sub_1",
		RequestID:   "req_1",
		AdminUserID: "adm_1",
		Approve:     true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !approved {
		t.Fatal("expected approved to be true")
	}
	if targetID != "target_user_1" {
		t.Fatalf("expected targetID 'target_user_1', got: %s", targetID)
	}
	if len(broadcaster.cacheInvalidated) == 0 {
		t.Fatal("expected InvalidateRoomMembersCache on approval")
	}
}

func TestForumService_InstantExpireSubGroup(t *testing.T) {
	broadcaster := &mockBroadcaster{}
	memCreator := &mockMemoryJobCreator{}
	repo := &mockGroupRepo{
		isParentMemberFunc: func(parentID, userID string) (bool, error) {
			return true, nil
		},
		getUserRoleInGroupFunc: func(conversationID, userID string) (string, error) {
			if userID == "regular_member" {
				return RoleMember, nil
			}
			return RoleAdmin, nil
		},
		getGroupDetailsFunc: func(conversationID, _ string) (*GroupDetails, error) {
			switch conversationID {
			case "sub_1":
				return &GroupDetails{ID: "sub_1", ParentID: "grp_1", Title: "Forum 1"}, nil
			case "sub_other":
				return &GroupDetails{ID: "sub_other", ParentID: "grp_victim", Title: "Forum Orang Lain"}, nil
			case "grp_victim":
				return &GroupDetails{ID: "grp_victim", ParentID: "", Title: "Grup Privat Korban"}, nil
			default:
				return nil, store.ErrGroupNotFound
			}
		},
	}
	svc := NewForumService(repo, &mockUserRepo{}, memCreator, broadcaster, nil)
	ctx := context.Background()

	// 1. Regular member coba expire -> ditolak
	err := svc.InstantExpireSubGroup(ctx, "regular_member", "grp_1", "sub_1")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for regular member, got: %v", err)
	}

	// 1b. Admin coba eksfiltrasi DM, grup privat orang lain, atau subgrup milik grup lain -> HARUS ditolak & 0 memory job!
	for _, badTarget := range []string{"dm_default_u1_u2", "grp_victim", "sub_other"} {
		if err := svc.InstantExpireSubGroup(ctx, "admin_user", "grp_1", badTarget); !errors.Is(err, store.ErrGroupNotFound) {
			t.Fatalf("target ilegal %s: want ErrGroupNotFound, got %v", badTarget, err)
		}
	}
	if len(memCreator.createdJobs) != 0 {
		t.Fatalf("target ilegal tidak boleh membuat memory job, got: %d", len(memCreator.createdJobs))
	}

	// 2. Admin sukses expire subgrup sah milik grp_1
	err = svc.InstantExpireSubGroup(ctx, "admin_user", "grp_1", "sub_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(memCreator.createdJobs) != 1 {
		t.Fatalf("expected 1 memory job created, got: %d", len(memCreator.createdJobs))
	}
}

func TestGroupService_GroupUsernameValidation(t *testing.T) {
	var gotUpdate *string
	repo := &mockGroupRepo{
		updateGroupInfoFunc: func(_, _, _, _, _ string, _ *bool, u *string) error {
			gotUpdate = u
			return nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	ctx := context.Background()

	bad := []string{"ab", strings.Repeat("a", 33), "has space", "emoji😀", "a-b-c", "x;DROP"}
	for _, u := range bad {
		if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "usr_1", IsPublic: true, GroupUsername: u}); !errors.Is(err, ErrInvalidGroupUsername) {
			t.Errorf("create %q: expected ErrInvalidGroupUsername, got %v", u, err)
		}
		v := u
		if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", GroupUsername: &v}); !errors.Is(err, ErrInvalidGroupUsername) {
			t.Errorf("update %q: expected ErrInvalidGroupUsername, got %v", u, err)
		}
	}

	// Valid (dengan @), kosong (hapus username), dan privat mengabaikan username.
	if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "usr_1", IsPublic: true, GroupUsername: "@Valid_1"}); err != nil {
		t.Errorf("valid create ditolak: %v", err)
	}
	if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "usr_1", IsPublic: false, GroupUsername: "x;"}); err != nil {
		t.Errorf("grup privat harus mengabaikan username: %v", err)
	}
	ok := "@abc"
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", GroupUsername: &ok}); err != nil || gotUpdate == nil || *gotUpdate != "abc" {
		t.Errorf("update valid: err=%v got=%v", err, gotUpdate)
	}
	empty := ""
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", GroupUsername: &empty}); err != nil {
		t.Errorf("username kosong harus boleh: %v", err)
	}
}

func TestGroupService_UpdateToPrivateClearsUsername(t *testing.T) {
	var got *string
	repo := &mockGroupRepo{
		updateGroupInfoFunc: func(_, _, _, _, _ string, _ *bool, u *string) error {
			got = u
			return nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	priv := false
	name := "masih_ada"
	if err := svc.UpdateGroupInfo(context.Background(), UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", IsPublic: &priv, GroupUsername: &name}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil || *got != "" {
		t.Fatalf("expected username dikosongkan saat privat, got %v", got)
	}
}

func TestGroupService_DescriptionLimit(t *testing.T) {
	svc := NewGroupService(&mockGroupRepo{updateGroupInfoFunc: func(_, _, _, _, _ string, _ *bool, _ *string) error { return nil }},
		&mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	ctx := context.Background()

	ok := strings.Repeat("é", 500) // dihitung per karakter, bukan per byte
	tooLong := strings.Repeat("a", 501)

	if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "usr_1", Description: ok}); err != nil {
		t.Errorf("500 karakter harus diterima: %v", err)
	}
	if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "usr_1", Description: tooLong}); !errors.Is(err, ErrDescriptionTooLong) {
		t.Errorf("create 501 karakter: expected ErrDescriptionTooLong, got %v", err)
	}
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", Title: "G", Description: tooLong}); !errors.Is(err, ErrDescriptionTooLong) {
		t.Errorf("update 501 karakter: expected ErrDescriptionTooLong, got %v", err)
	}
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", Title: "G", Description: ok}); err != nil {
		t.Errorf("update 500 karakter harus diterima: %v", err)
	}
}

type recordingReleaser struct{ urls []string }

func (r *recordingReleaser) Release(_ context.Context, urls ...string) { r.urls = append(r.urls, urls...) }

func TestGroupService_UpdateGroupInfo_ReleasesReplacedAvatar(t *testing.T) {
	current := "https://m.id/old.jpg"
	var failUpdate error
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(id, _ string) (*GroupDetails, error) {
			return &GroupDetails{ID: id, AvatarURL: current}, nil
		},
		updateGroupInfoFunc: func(_, _, _, _, avatar string, _ *bool, _ *string) error {
			if failUpdate != nil {
				return failUpdate
			}
			if avatar != "" {
				current = avatar
			}
			return nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	rel := &recordingReleaser{}
	svc.SetMediaReleaser(rel)
	ctx := context.Background()
	upd := func(avatar string) error {
		return svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", AvatarURL: avatar})
	}

	// Tanpa avatar baru (mis. hanya ganti judul): tidak ada pelepasan.
	if err := upd(""); err != nil || len(rel.urls) != 0 {
		t.Fatalf("tanpa avatar baru: err=%v urls=%v", err, rel.urls)
	}
	// URL sama: tidak ada pelepasan.
	if err := upd("https://m.id/old.jpg"); err != nil || len(rel.urls) != 0 {
		t.Fatalf("URL sama: err=%v urls=%v", err, rel.urls)
	}
	// Gagal memperbarui (bukan admin): tidak ada pelepasan.
	failUpdate = errors.New("bukan admin")
	if err := upd("https://m.id/new.jpg"); err == nil || len(rel.urls) != 0 {
		t.Fatalf("update gagal: err=%v urls=%v", err, rel.urls)
	}
	failUpdate = nil
	// Diganti: yang lama dilepas.
	if err := upd("https://m.id/new.jpg"); err != nil {
		t.Fatal(err)
	}
	if len(rel.urls) != 1 || rel.urls[0] != "https://m.id/old.jpg" {
		t.Fatalf("want old dilepas, got %v", rel.urls)
	}
	// Avatar emoji (bukan URL berkas) diganti: tetap diteruskan ke releaser, yang menyaring sendiri lewat OwnsURL.
	current = "emoji:🔥"
	if err := upd("https://m.id/third.jpg"); err != nil {
		t.Fatal(err)
	}
	if len(rel.urls) != 2 || rel.urls[1] != "emoji:🔥" {
		t.Fatalf("want emoji diteruskan ke releaser, got %v", rel.urls)
	}
}

type fakeEditInfoPermChecker struct {
	role  string
	perms store.AdminPermissions
	err   error
}

func (f *fakeEditInfoPermChecker) EffectiveAdminPermissions(_ context.Context, _, _ string) (string, store.AdminPermissions, error) {
	return f.role, f.perms, f.err
}

type fakeAvatarVerifier struct {
	calls int
	err   error
}

func (f *fakeAvatarVerifier) VerifyGroupAvatar(_ context.Context, _, _, _ string) error {
	f.calls++
	return f.err
}

func TestGroupService_UpdateAvatar_ReleasesOldMediaOnReplaceAndRemove(t *testing.T) {
	current := "https://m.id/old.jpg"
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(id, _ string) (*GroupDetails, error) {
			return &GroupDetails{ID: id, Title: "Grup", AvatarURL: current}, nil
		},
		updateGroupInfoFunc: func(_, _, _, _, avatar string, _ *bool, _ *string) error {
			if avatar != "" {
				current = avatar
			}
			return nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	rel := &recordingReleaser{}
	svc.SetMediaReleaser(rel)
	ctx := context.Background()

	// Tidak berubah -> tidak release
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", AvatarURL: current}); err != nil {
		t.Fatal(err)
	}
	if len(rel.urls) != 0 {
		t.Fatalf("expected 0 releases when unchanged, got %v", rel.urls)
	}
	// Ganti -> release old
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", AvatarURL: "https://m.id/new.jpg"}); err != nil {
		t.Fatal(err)
	}
	if len(rel.urls) != 1 || rel.urls[0] != "https://m.id/old.jpg" {
		t.Fatalf("expected old.jpg released, got %v", rel.urls)
	}
	// Hapus -> release new
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "usr_1", RemoveAvatar: true}); err != nil {
		t.Fatal(err)
	}
	if len(rel.urls) != 2 || rel.urls[1] != "https://m.id/new.jpg" {
		t.Fatalf("expected new.jpg released on remove, got %v", rel.urls)
	}
}

func TestGroupService_UpdateAvatar_ConflictAndSubGroupRejected(t *testing.T) {
	svc := NewGroupService(&mockGroupRepo{}, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	ctx := context.Background()

	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{
		ConversationID: "grp_1", ActorUserID: "usr_1",
		AvatarURL: "https://m.id/a.jpg", RemoveAvatar: true,
	}); !errors.Is(err, ErrAvatarConflict) {
		t.Fatalf("expected ErrAvatarConflict, got %v", err)
	}
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{
		ConversationID: "sub_1", ActorUserID: "usr_1",
		AvatarURL: "https://m.id/a.jpg",
	}); !errors.Is(err, ErrAvatarMainGroupOnly) {
		t.Fatalf("expected ErrAvatarMainGroupOnly for set, got %v", err)
	}
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{
		ConversationID: "sub_1", ActorUserID: "usr_1",
		RemoveAvatar: true,
	}); !errors.Is(err, ErrAvatarMainGroupOnly) {
		t.Fatalf("expected ErrAvatarMainGroupOnly for remove, got %v", err)
	}
}

func TestGroupService_UpdateAvatar_EnforcesEditInfoPermission(t *testing.T) {
	repo := &mockGroupRepo{}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	ctx := context.Background()

	svc.SetPermissionChecker(&fakeEditInfoPermChecker{role: RoleCreator})
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", RemoveAvatar: true}); err != nil {
		t.Fatalf("creator should be allowed, got %v", err)
	}

	svc.SetPermissionChecker(&fakeEditInfoPermChecker{role: RoleAdmin, perms: store.AdminPermissions{EditInfo: true}})
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u2", RemoveAvatar: true}); err != nil {
		t.Fatalf("admin with edit_info should be allowed, got %v", err)
	}

	svc.SetPermissionChecker(&fakeEditInfoPermChecker{role: RoleAdmin, perms: store.AdminPermissions{EditInfo: false}})
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u3", RemoveAvatar: true}); !errors.Is(err, store.ErrUnauthorizedGroup) {
		t.Fatalf("admin without edit_info should get ErrUnauthorizedGroup, got %v", err)
	}
}

func TestGroupService_UpdateAvatar_VerifierCalledOnlyOnNewAvatar(t *testing.T) {
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(id, _ string) (*GroupDetails, error) {
			return &GroupDetails{ID: id, Title: "Grup", AvatarURL: "https://m.id/old.jpg"}, nil
		},
	}
	svc := NewGroupService(repo, &mockUserRepo{users: make(map[string]*User)}, &mockBroadcaster{}, nil)
	ver := &fakeAvatarVerifier{}
	svc.SetAvatarVerifier(ver)
	ctx := context.Background()

	if _, err := svc.CreateGroup(ctx, CreateGroupInput{Title: "G", CreatorID: "u1", AvatarURL: "https://m.id/create.jpg"}); err != nil {
		t.Fatal(err)
	}
	if ver.calls != 1 {
		t.Fatalf("expected verifier called once on CreateGroup, got %d", ver.calls)
	}

	// Same avatar -> skipped
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", AvatarURL: "https://m.id/old.jpg"}); err != nil {
		t.Fatal(err)
	}
	if ver.calls != 1 {
		t.Fatalf("expected verifier skipped for same avatar, got %d", ver.calls)
	}

	// Remove -> skipped
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", RemoveAvatar: true}); err != nil {
		t.Fatal(err)
	}
	if ver.calls != 1 {
		t.Fatalf("expected verifier skipped for remove_avatar, got %d", ver.calls)
	}

	// New avatar -> called
	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", AvatarURL: "https://m.id/new.jpg"}); err != nil {
		t.Fatal(err)
	}
	if ver.calls != 2 {
		t.Fatalf("expected verifier called for new avatar, got %d", ver.calls)
	}
}

func TestGroupService_UpdateAvatar_SystemMessageAndWSEvent(t *testing.T) {
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(id, _ string) (*GroupDetails, error) {
			return &GroupDetails{ID: id, Title: "Tim Inti", AvatarURL: "https://m.id/old.jpg"}, nil
		},
		getGroupMembersFunc: func(id string) ([]GroupMemberItem, error) {
			return []GroupMemberItem{{UserID: "u1"}, {UserID: "u2"}}, nil
		},
	}
	bc := &mockBroadcaster{}
	users := &mockUserRepo{users: map[string]*User{"u1": {ID: "u1", DisplayName: "Budi"}}}
	svc := NewGroupService(repo, users, bc, nil)
	ctx := context.Background()

	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", AvatarURL: "https://m.id/new.jpg"}); err != nil {
		t.Fatal(err)
	}
	if len(bc.eventsBroadcasted) != 1 || bc.eventsBroadcasted[0] != "group_info_updated:Budi mengubah foto grup." {
		t.Fatalf("unexpected system event on update: %v", bc.eventsBroadcasted)
	}
	if len(bc.notifiedMsgs) != 1 || bc.notifiedMsgs[0].Type != ws.TypeGroupInfoUpdated {
		t.Fatalf("unexpected WS event on update: %+v", bc.notifiedMsgs)
	}
	if meta, ok := bc.notifiedMsgs[0].Metadata.(map[string]any); !ok || meta["avatar_url"] != "https://m.id/new.jpg" {
		t.Fatalf("unexpected WS metadata on update: %+v", bc.notifiedMsgs[0].Metadata)
	}

	if err := svc.UpdateGroupInfo(ctx, UpdateGroupInput{ConversationID: "grp_1", ActorUserID: "u1", RemoveAvatar: true}); err != nil {
		t.Fatal(err)
	}
	if len(bc.eventsBroadcasted) != 2 || bc.eventsBroadcasted[1] != "group_info_updated:Budi menghapus foto grup." {
		t.Fatalf("unexpected system event on remove: %v", bc.eventsBroadcasted)
	}
	if len(bc.notifiedMsgs) != 2 || bc.notifiedMsgs[1].Type != ws.TypeGroupInfoUpdated {
		t.Fatalf("unexpected WS event on remove: %+v", bc.notifiedMsgs)
	}
	if meta, ok := bc.notifiedMsgs[1].Metadata.(map[string]any); !ok || meta["avatar_url"] != "" {
		t.Fatalf("unexpected WS metadata on remove: %+v", bc.notifiedMsgs[1].Metadata)
	}
}

func TestGroupService_UpdateGroupInfo_FailClosedOnSummaryError(t *testing.T) {
	updateCalled := false
	summaryErr := errors.New("db timeout")
	repo := &mockGroupRepo{
		getGroupDetailsFunc: func(_, _ string) (*GroupDetails, error) {
			return nil, summaryErr
		},
		updateGroupInfoFunc: func(_, _, _, _, _ string, _ *bool, _ *string) error {
			updateCalled = true
			return nil
		},
	}
	svc := NewGroupService(repo, nil, nil, nil)
	err := svc.UpdateGroupInfo(context.Background(), UpdateGroupInput{
		ConversationID: "grp_1",
		ActorUserID:    "u1",
		Title:          "Judul Baru",
	})
	if !errors.Is(err, summaryErr) {
		t.Fatalf("expected summary error fail-closed, got %v", err)
	}
	if updateCalled {
		t.Fatal("UpdateGroupInfo repo must not be called when GetGroupSummary fails")
	}
}

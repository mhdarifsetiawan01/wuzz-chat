package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/group"
	groupinfra "github.com/bms-del112/wuzz-chat/internal/group/infra"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

// GroupHandler adalah thin HTTP transport layer untuk grup persisten dan subgrup/forum ephemeral.
type GroupHandler struct {
	groupSvc      *group.GroupService
	forumSvc      *group.ForumService
	userStore     store.UserStore
	hub           *ws.Hub
	pushService   *push.Service
	memoryHandler *MemoryHandler
	// inviteSvc (opsional): tautan undangan dan pengajuan gabung grup utama.
	inviteSvc *group.InviteService
	// stars (opsional): grup berbayar (/paid) dan pembayaran akses (/purchase).
	stars *StarsHandler
	// permStore (opsional): kebijakan izin grup induk (group_permissions).
	permStore *store.GroupPermissionStore
}

// SetPermissionStore memasang penyimpanan kebijakan izin grup induk.
func (h *GroupHandler) SetPermissionStore(ps *store.GroupPermissionStore) { h.permStore = ps }

// NewGroupHandler membuat instance baru GroupHandler dengan adapter service internal (backward-compatible).
func NewGroupHandler(gs store.GroupStore, us store.UserStore) *GroupHandler {
	repo := groupinfra.NewSQLGroupRepository(gs, us)
	groupSvc := group.NewGroupService(repo, repo, nil, nil)
	forumSvc := group.NewForumService(repo, repo, nil, nil, nil)
	return &GroupHandler{
		groupSvc:  groupSvc,
		forumSvc:  forumSvc,
		userStore: us,
	}
}

// NewGroupHandlerWithServices membuat instance GroupHandler dengan Application Services yang diinjeksi dari luar.
func NewGroupHandlerWithServices(groupSvc *group.GroupService, forumSvc *group.ForumService, gs store.GroupStore, us store.UserStore) *GroupHandler {
	if groupSvc == nil || forumSvc == nil {
		repo := groupinfra.NewSQLGroupRepository(gs, us)
		if groupSvc == nil {
			groupSvc = group.NewGroupService(repo, repo, nil, nil)
		}
		if forumSvc == nil {
			forumSvc = group.NewForumService(repo, repo, nil, nil, nil)
		}
	}
	return &GroupHandler{
		groupSvc:  groupSvc,
		forumSvc:  forumSvc,
		userStore: us,
	}
}

func writeGroupJSONError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func writeGroupJSONErrorWithCode(w http.ResponseWriter, status int, errCode, message string, extra map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := map[string]any{
		"error": message,
		"code":  errCode,
	}
	for k, v := range extra {
		body[k] = v
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (h *GroupHandler) SetHub(hub *ws.Hub) {
	h.hub = hub
	if h.groupSvc != nil {
		h.groupSvc.SetBroadcaster(hub)
	}
	if h.forumSvc != nil {
		h.forumSvc.SetBroadcaster(hub)
	}
	if h.inviteSvc != nil {
		h.inviteSvc.SetBroadcaster(hub)
	}
}

func (h *GroupHandler) SetPushService(ps *push.Service) {
	h.pushService = ps
	if h.groupSvc != nil {
		h.groupSvc.SetNotifier(ps)
	}
	if h.forumSvc != nil {
		h.forumSvc.SetNotifier(ps)
	}
	if h.inviteSvc != nil {
		h.inviteSvc.SetNotifier(ps)
	}
}

func (h *GroupHandler) SetMemoryHandler(mh *MemoryHandler) {
	h.memoryHandler = mh
	if h.forumSvc != nil && mh != nil {
		h.forumSvc.SetMemoryStore(mh.memoryStore)
	}
}

// CreateGroup menangani POST /api/groups
func (h *GroupHandler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)

	var req struct {
		Title         string   `json:"title"`
		Description   string   `json:"description"`
		AvatarURL     string   `json:"avatar_url"`
		IsPublic      bool     `json:"is_public"`
		GroupUsername string   `json:"group_username"`
		MemberIDs     []string `json:"member_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeGroupJSONError(w, http.StatusRequestEntityTooLarge, "Ukuran permintaan terlalu besar")
			return
		}
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	grp, err := h.groupSvc.CreateGroup(r.Context(), group.CreateGroupInput{
		Title:         req.Title,
		Description:   req.Description,
		AvatarURL:     req.AvatarURL,
		CreatorID:     claims.UserID,
		GroupUsername: req.GroupUsername,
		IsPublic:      req.IsPublic,
		MemberIDs:     req.MemberIDs,
	})
	if err != nil {
		if errors.Is(err, group.ErrEmptyTitle) {
			http.Error(w, `{"error":"Nama grup wajib diisi"}`, http.StatusBadRequest)
			return
		}
		if errors.Is(err, group.ErrTitleTooLong) {
			http.Error(w, `{"error":"Nama grup maksimal 128 karakter"}`, http.StatusBadRequest)
			return
		}
		if errors.Is(err, group.ErrDescriptionTooLong) {
			writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
			return
		}
		if errors.Is(err, group.ErrInvalidGroupUsername) {
			writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
			return
		}
		if errors.Is(err, group.ErrInvalidGroupAvatar) {
			writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
			return
		}
		if errors.Is(err, store.ErrGroupUsernameTaken) {
			writeGroupJSONError(w, http.StatusConflict, "Username grup sudah digunakan oleh grup lain")
			return
		}
		log.Printf("[Group] gagal membuat grup: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal membuat grup")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"group":   grp,
	})
}

// SearchPublicGroups menangani GET /api/groups/search?q=...
func (h *GroupHandler) SearchPublicGroups(w http.ResponseWriter, r *http.Request) {
	_, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 50 {
			limit = parsed
		}
	}

	groups, err := h.groupSvc.SearchPublicGroups(r.Context(), query, limit)
	if err != nil {
		log.Printf("[Group] gagal mencari grup: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal mencari grup")
		return
	}
	if groups == nil {
		groups = []group.GroupDetails{}
	}
	if h.stars != nil {
		h.stars.EnrichPublicSearch(r.Context(), groups)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(groups)
}

// RouteGroupRequest mendispatch sub-path /api/groups/...
func (h *GroupHandler) RouteGroupRequest(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	// Path parsing: /api/groups/{id} atau /api/groups/{id}/{action}...
	path := strings.TrimPrefix(r.URL.Path, "/api/groups/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	groupID := parts[0]

	// 1. /api/groups/{id}
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			h.handleGetGroup(w, r, claims.UserID, groupID)
		case http.MethodPatch:
			h.handleUpdateGroup(w, r, claims.UserID, groupID)
		case http.MethodDelete:
			h.handleSoftDeleteGroup(w, r, claims.UserID, groupID)
		default:
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 1b. /api/groups/{id}/transfer-ownership
	if len(parts) == 2 && parts[1] == "transfer-ownership" {
		if r.Method == http.MethodPost {
			h.handleTransferOwnership(w, r, claims.UserID, groupID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 1c. /api/groups/{id}/restore
	if len(parts) == 2 && parts[1] == "restore" {
		if r.Method == http.MethodPost {
			h.handleRestoreGroup(w, r, claims.UserID, groupID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 2. /api/groups/{id}/subgroups
	if len(parts) == 2 && parts[1] == "subgroups" {
		switch r.Method {
		case http.MethodGet:
			h.handleGetSubGroups(w, r, claims.UserID, groupID)
		case http.MethodPost:
			h.handleCreateSubGroup(w, r, claims.UserID, groupID)
		default:
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 2b. /api/groups/{id}/subgroups/{subId}/expire (Instant Expiry Bypass untuk testing & admin force-close)
	if len(parts) == 4 && parts[1] == "subgroups" && parts[3] == "expire" {
		subID := parts[2]
		if r.Method == http.MethodPost {
			h.handleInstantExpireSubGroup(w, r, claims.UserID, groupID, subID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 2c. /api/groups/{id}/subgroups/{subId}/extend (perpanjang masa aktif forum; pembuat berpaket Pro)
	if len(parts) == 4 && parts[1] == "subgroups" && parts[3] == "extend" {
		if r.Method == http.MethodPost {
			h.handleExtendSubGroup(w, r, claims.UserID, groupID, parts[2])
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 3. /api/groups/{id}/join
	if len(parts) == 2 && parts[1] == "join" {
		if r.Method == http.MethodPost {
			h.handleJoinGroup(w, r, claims.UserID, groupID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 4. /api/groups/{id}/members
	if len(parts) == 2 && parts[1] == "members" {
		switch r.Method {
		case http.MethodGet:
			h.handleGetMembers(w, r, claims.UserID, groupID)
		case http.MethodPost:
			h.handleAddMembers(w, r, claims.UserID, groupID)
		default:
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 5. /api/groups/{id}/members/{userId}
	if len(parts) == 3 && parts[1] == "members" {
		targetUserID := parts[2]
		if r.Method == http.MethodDelete {
			h.handleRemoveMember(w, r, claims.UserID, groupID, targetUserID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 6. /api/groups/{id}/members/{userId}/role
	if len(parts) == 4 && parts[1] == "members" && parts[3] == "role" {
		targetUserID := parts[2]
		if r.Method == http.MethodPatch {
			h.handleUpdateRole(w, r, claims.UserID, groupID, targetUserID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 6b. /api/groups/{grp_id}/invite-link (tautan undangan grup privat)
	if len(parts) == 2 && parts[1] == "invite-link" {
		h.handleInviteLink(w, r, claims.UserID, groupID)
		return
	}

	// 6c. /api/groups/{grp_id}/paid (grup berbayar, V2 Tahap 2a+; PAID_GROUPS_ENABLED)
	if len(parts) == 2 && parts[1] == "paid" {
		if !h.stars.PaidGroupsEnabled() || !strings.HasPrefix(groupID, "grp_") {
			http.NotFound(w, r)
			return
		}
		h.stars.HandleGroupPaid(w, r, claims, groupID)
		return
	}

	// 6d. /api/groups/{grp_id}/purchase (pembayaran akses grup publik berbayar)
	if len(parts) == 2 && parts[1] == "purchase" {
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		if !h.stars.PaidGroupsEnabled() || !strings.HasPrefix(groupID, "grp_") {
			http.NotFound(w, r)
			return
		}
		h.stars.HandlePublicPurchase(w, r, claims, groupID)
		return
	}

	// 6e. /api/groups/{grp_id}/permissions (kebijakan izin grup induk: require_approval, member & admin permissions)
	if len(parts) == 2 && parts[1] == "permissions" {
		h.handleGroupPermissions(w, r, claims.UserID, groupID)
		return
	}

	// 6f. /api/groups/{grp_id}/members/{userId}/permissions (override izin khusus seorang admin; creator only)
	if len(parts) == 4 && parts[1] == "members" && parts[3] == "permissions" {
		h.handleAdminPermissionsOverride(w, r, claims.UserID, groupID, parts[2])
		return
	}

	// 6g. /api/groups/{grp_id}/members/{userId}/mute (bisukan / lepas bisukan anggota grup)
	if len(parts) == 4 && parts[1] == "members" && parts[3] == "mute" {
		h.handleGroupMemberMute(w, r, claims.UserID, groupID, parts[2])
		return
	}

	// 7. /api/groups/{id}/join-request
	if len(parts) == 2 && parts[1] == "join-request" {
		if strings.HasPrefix(groupID, "grp_") && h.inviteSvc != nil {
			h.handlePublicGroupJoinRequest(w, r, claims.UserID, groupID)
			return
		}
		if r.Method == http.MethodPost {
			h.handleRequestToJoinSubGroup(w, r, claims.UserID, groupID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 8. /api/groups/{id}/join-requests
	if len(parts) == 2 && parts[1] == "join-requests" {
		if r.Method == http.MethodGet && h.inviteSvc != nil && strings.HasPrefix(groupID, "grp_") {
			h.handleGroupJoinRequests(w, r, claims.UserID, groupID)
		} else if r.Method == http.MethodGet {
			h.handleGetJoinRequests(w, r, claims.UserID, groupID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 9. /api/groups/{id}/join-requests/{requestId}/action
	if len(parts) == 4 && parts[1] == "join-requests" && parts[3] == "action" {
		targetRequestID := parts[2]
		if r.Method == http.MethodPost && h.inviteSvc != nil && strings.HasPrefix(groupID, "grp_") {
			h.handleGroupJoinRequestAction(w, r, claims.UserID, groupID, targetRequestID)
		} else if r.Method == http.MethodPost {
			h.handleRespondJoinRequest(w, r, claims.UserID, groupID, targetRequestID)
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	// 10. /api/groups/{id}/memories (Member Knowledge List)
	if len(parts) == 2 && parts[1] == "memories" {
		if r.Method == http.MethodGet {
			if h.memoryHandler != nil {
				h.memoryHandler.HandleGetGroupMemories(w, r, claims.UserID, groupID)
			} else {
				http.Error(w, `{"error":"Memory service not available"}`, http.StatusServiceUnavailable)
			}
		} else {
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
		return
	}

	http.NotFound(w, r)
}

func (h *GroupHandler) handleGetGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	grp, err := h.groupSvc.GetGroupDetails(r.Context(), groupID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrGroupNotFound) {
			http.Error(w, `{"error":"Grup tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			http.Error(w, `{"error":"Akses ditolak: Anda bukan anggota grup ini"}`, http.StatusForbidden)
			return
		}
		http.Error(w, `{"error":"Gagal memuat grup"}`, http.StatusInternalServerError)
		return
	}

	if h.stars != nil {
		h.stars.EnrichGroupDetails(r.Context(), grp, currentUserID)
	}
	if grp.ParentID == "" && grp.IsPublic && grp.MyRole == "" && h.inviteSvc != nil {
		if st, retry, esc, perr := h.inviteSvc.PublicJoinStatus(r.Context(), groupID, currentUserID); perr == nil {
			grp.MyJoinStatus = st
			grp.RetryAfterSeconds = retry
			grp.MyEscrowStars = esc
		}
	} else if grp.MyRole != "" {
		grp.MyJoinStatus = store.InviteStatusMember
	}

	// memory_enabled: apakah AI Memory aktif untuk grup ini (mobile menyembunyikan tombol Memori bila false).
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		*store.GroupDetails
		MemoryEnabled bool `json:"memory_enabled"`
	}{GroupDetails: grp, MemoryEnabled: h.memoryHandler.IsEnabledForGroup(groupID)})
}

func (h *GroupHandler) handleJoinGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	// Jika grup ini adalah subgrup, gunakan JoinSubGroup
	if strings.HasPrefix(groupID, "sub_") {
		err := h.forumSvc.JoinSubGroup(r.Context(), groupID, currentUserID)
		if err != nil {
			if errors.Is(err, store.ErrGroupNotFound) {
				http.Error(w, `{"error":"Subgrup tidak ditemukan"}`, http.StatusNotFound)
				return
			}
			if errors.Is(err, store.ErrUnauthorizedGroup) {
				writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Anda harus menjadi anggota grup utama terlebih dahulu")
				return
			}
			if errors.Is(err, store.ErrAlreadyGroupMember) {
				writeGroupJSONError(w, http.StatusConflict, "Anda sudah menjadi anggota subgrup ini")
				return
			}
			writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": "Berhasil bergabung ke subgrup",
		})
		return
	}

	err := h.groupSvc.JoinPublicGroup(r.Context(), groupID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrGroupNotFound) {
			http.Error(w, `{"error":"Grup tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		if errors.Is(err, store.ErrNotPublicGroup) {
			http.Error(w, `{"error":"Grup ini adalah grup privat dan tidak dapat dimasuki langsung"}`, http.StatusForbidden)
			return
		}
		if errors.Is(err, store.ErrPaymentRequired) {
			writeInviteJSON(w, http.StatusPaymentRequired, map[string]string{
				"error": "Grup ini berbayar. Bayar dengan Star (atau perbarui aplikasi) untuk bergabung.",
				"code":  "payment_required",
			})
			return
		}
		if errors.Is(err, store.ErrApprovalRequired) {
			writeInviteJSON(w, http.StatusForbidden, map[string]string{
				"error": "Grup ini memerlukan persetujuan admin. Ajukan permohonan bergabung terlebih dahulu.",
				"code":  "approval_required",
			})
			return
		}
		if errors.Is(err, store.ErrAlreadyGroupMember) {
			http.Error(w, `{"error":"Anda sudah menjadi anggota grup ini"}`, http.StatusConflict)
			return
		}
		http.Error(w, `{"error":"Gagal bergabung ke grup"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Berhasil bergabung ke grup",
	})
}

func (h *GroupHandler) handleGetMembers(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	members, err := h.groupSvc.GetGroupMembers(r.Context(), groupID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			http.Error(w, `{"error":"Anda bukan anggota grup ini"}`, http.StatusForbidden)
			return
		}
		http.Error(w, `{"error":"Gagal mengambil daftar anggota"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(members)
}

func (h *GroupHandler) handleAddMembers(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	var req struct {
		MemberIDs []string `json:"member_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.MemberIDs) == 0 {
		http.Error(w, `{"error":"Daftar member_ids tidak valid"}`, http.StatusBadRequest)
		return
	}

	err := h.groupSvc.AddGroupMembers(r.Context(), group.AddMembersInput{
		ConversationID: groupID,
		ActorUserID:    currentUserID,
		UserIDs:        req.MemberIDs,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Hanya Admin atau Creator yang dapat menambahkan anggota")
			return
		}
		log.Printf("[Group] gagal menambahkan anggota: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal menambahkan anggota")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Anggota berhasil ditambahkan",
	})
}

func (h *GroupHandler) handleRemoveMember(w http.ResponseWriter, r *http.Request, currentUserID, groupID, targetUserID string) {
	err := h.groupSvc.RemoveGroupMember(r.Context(), group.RemoveMemberInput{
		ConversationID: groupID,
		ActorUserID:    currentUserID,
		TargetUserID:   targetUserID,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Hanya Admin atau Creator yang dapat mengeluarkan anggota")
			return
		}
		if errors.Is(err, store.ErrCannotKickCreator) {
			writeGroupJSONError(w, http.StatusForbidden, "Pembuat grup tidak dapat dikeluarkan")
			return
		}
		if errors.Is(err, store.ErrCreatorMustTransfer) {
			writeGroupJSONErrorWithCode(w, http.StatusConflict, "creator_must_transfer", err.Error(), nil)
			return
		}
		if errors.Is(err, store.ErrCreatorMustDelete) {
			writeGroupJSONErrorWithCode(w, http.StatusConflict, "creator_must_delete", err.Error(), nil)
			return
		}
		if errors.Is(err, store.ErrGroupPendingDeletion) {
			writeGroupJSONErrorWithCode(w, http.StatusConflict, "group_pending_deletion", err.Error(), nil)
			return
		}
		if errors.Is(err, store.ErrGroupNotFound) {
			writeGroupJSONError(w, http.StatusNotFound, "Grup tidak ditemukan")
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Gagal mengeluarkan anggota."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Anggota berhasil dikeluarkan",
	})
}

func (h *GroupHandler) handleUpdateRole(w http.ResponseWriter, r *http.Request, currentUserID, groupID, targetUserID string) {
	var req struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload role tidak valid"}`, http.StatusBadRequest)
		return
	}

	err := h.groupSvc.UpdateMemberRole(r.Context(), group.UpdateMemberRoleInput{
		ConversationID: groupID,
		ActorUserID:    currentUserID,
		TargetUserID:   targetUserID,
		NewRole:        req.Role,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Hanya Admin atau Creator yang dapat mengubah role")
			return
		}
		if errors.Is(err, store.ErrCannotDemoteCreator) {
			writeGroupJSONError(w, http.StatusForbidden, "Role pembuat grup tidak dapat diubah")
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Role berhasil diperbarui",
	})
}

func (h *GroupHandler) handleUpdateGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)

	var req struct {
		Title           string  `json:"title"`
		Description     *string `json:"description"`
		AvatarURL       string  `json:"avatar_url"`
		RemoveAvatar    bool    `json:"remove_avatar"`
		IsPublic        *bool   `json:"is_public"`
		GroupUsername   *string `json:"group_username"`
		RequireApproval *bool   `json:"require_approval"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeGroupJSONError(w, http.StatusRequestEntityTooLarge, "Ukuran permintaan terlalu besar")
			return
		}
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	descVal := ""
	descSet := req.Description != nil
	if req.Description != nil {
		descVal = *req.Description
	}

	err := h.groupSvc.UpdateGroupInfo(r.Context(), group.UpdateGroupInput{
		ConversationID: groupID,
		ActorUserID:    currentUserID,
		Title:          req.Title,
		Description:    descVal,
		DescriptionSet: descSet,
		AvatarURL:      req.AvatarURL,
		RemoveAvatar:   req.RemoveAvatar,
		IsPublic:       req.IsPublic,
		GroupUsername:  req.GroupUsername,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Hanya Pembuat atau Admin dengan izin edit info yang dapat memperbarui grup")
			return
		}
		if errors.Is(err, store.ErrGroupPendingDeletion) {
			writeInviteJSON(w, http.StatusConflict, map[string]string{"error": store.ErrGroupPendingDeletion.Error(), "code": "group_pending_deletion"})
			return
		}
		if errors.Is(err, store.ErrPaidGroupPublic) {
			writeInviteJSON(w, http.StatusConflict, map[string]string{"error": store.ErrPaidGroupPublic.Error(), "code": "paid_group_public"})
			return
		}
		if errors.Is(err, store.ErrGroupUsernameTaken) {
			writeGroupJSONError(w, http.StatusConflict, "Username grup sudah digunakan oleh grup lain")
			return
		}
		if errors.Is(err, group.ErrAvatarConflict) {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "avatar_conflict"})
			return
		}
		if errors.Is(err, group.ErrAvatarMainGroupOnly) {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "avatar_main_group_only"})
			return
		}
		if errors.Is(err, group.ErrInvalidGroupAvatar) {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "invalid_group_avatar"})
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
		return
	}
	if req.RequireApproval != nil && h.permStore != nil && strings.HasPrefix(groupID, "grp_") {
		if _, perr := h.permStore.Update(r.Context(), groupID, currentUserID, store.GroupPermissionsPatch{RequireApproval: req.RequireApproval}); perr != nil {
			if errors.Is(perr, store.ErrGroupPermForbidden) || errors.Is(perr, store.ErrGroupPermCreator) {
				writeGroupJSONError(w, http.StatusForbidden, perr.Error())
				return
			}
			writeGroupJSONError(w, http.StatusInternalServerError, "Gagal memperbarui izin persetujuan grup")
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Info grup berhasil diperbarui",
	})
}

// resolveDisplayName mengambil display_name user dari store; fallback ke userID jika gagal.
func (h *GroupHandler) resolveDisplayName(userID string) string {
	if h.userStore == nil || userID == "" {
		return userID
	}
	profile, err := h.userStore.GetUserByID(userID)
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

// GetMyForums menangani GET /api/forums/mine: forum tempat user menjadi anggota topik, aktif maupun berakhir.
// Konteks request (tenant) diteruskan ke service; tenant tidak pernah dibaca dari parameter klien.
func (h *GroupHandler) GetMyForums(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return
	}

	forums, err := h.forumSvc.GetUserForums(r.Context(), claims.UserID)
	if err != nil {
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal memuat forum")
		return
	}

	for i := range forums {
		forums[i].ApplyMemoryVisibility(h.memoryHandler.IsEnabledForGroup(forums[i].ParentID))
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"forums":  forums,
	})
}

// handleGetSubGroups memuat daftar subgrup aktif di bawah grup induk.
func (h *GroupHandler) handleGetSubGroups(w http.ResponseWriter, r *http.Request, currentUserID, parentID string) {
	subgroups, err := h.forumSvc.GetActiveSubGroups(r.Context(), parentID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) || errors.Is(err, group.ErrParentMemberOnly) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Anda harus menjadi anggota grup utama terlebih dahulu")
			return
		}
		log.Printf("[Group] gagal memuat subgrup: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal memuat subgrup")
		return
	}

	if subgroups == nil {
		subgroups = []store.SubGroupItem{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":   true,
		"subgroups": subgroups,
	})
}

// handleCreateSubGroup membuat subgrup topik baru di bawah grup induk.
func (h *GroupHandler) handleCreateSubGroup(w http.ResponseWriter, r *http.Request, currentUserID, parentID string) {
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Duration    string `json:"duration"` // "7_days" atau "30_days"
		IsPublic    *bool  `json:"is_public"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeGroupJSONError(w, http.StatusBadRequest, "Nama subgrup wajib diisi")
		return
	}
	if len([]rune(req.Title)) < 2 {
		writeGroupJSONError(w, http.StatusBadRequest, "Nama subgrup minimal 2 karakter")
		return
	}
	if len([]rune(req.Title)) > 128 {
		writeGroupJSONError(w, http.StatusBadRequest, "Nama subgrup maksimal 128 karakter")
		return
	}
	if len([]rune(req.Description)) > 500 {
		writeGroupJSONError(w, http.StatusBadRequest, "Deskripsi subgrup maksimal 500 karakter")
		return
	}

	// Default is_public ke true jika tidak disertakan
	isPublic := true
	if req.IsPublic != nil {
		isPublic = *req.IsPublic
	}

	subgroup, err := h.forumSvc.CreateSubGroup(r.Context(), group.CreateSubGroupInput{
		ParentID:    parentID,
		Title:       req.Title,
		Description: req.Description,
		CreatorID:   currentUserID,
		Duration:    req.Duration,
		IsPublic:    isPublic,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) || errors.Is(err, group.ErrForbidden) || errors.Is(err, group.ErrParentMemberOnly) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Hanya admin atau pembuat grup yang dapat membuat topik forum")
			return
		}
		var limitErr *store.ForumLimitError
		if errors.As(err, &limitErr) {
			// Kode galat terstruktur supaya klien menampilkan batas paket tanpa mengurai teks.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error":  fmt.Sprintf("Batas forum aktif paket %s tercapai (%d dari %d). Akhiri forum yang sedang berjalan atau hubungi admin Wuzz untuk akses Pro.", limitErr.Plan, limitErr.Active, limitErr.Limit),
				"code":   "forum_limit_reached",
				"plan":   limitErr.Plan,
				"limit":  limitErr.Limit,
				"active": limitErr.Active,
			})
			return
		}
		if errors.Is(err, store.ErrDurationNotInPlan) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error": "Durasi forum ini tidak tersedia di paket Anda. Pilih 7 hari atau hubungi admin Wuzz untuk akses Pro.",
				"code":  "duration_not_in_plan",
			})
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Gagal membuat subgrup."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"subgroup": subgroup,
	})
}

// handleRequestToJoinSubGroup memproses permohonan anggota untuk bergabung ke subgrup privat.
func (h *GroupHandler) handleRequestToJoinSubGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	if !strings.HasPrefix(groupID, "sub_") {
		writeGroupJSONError(w, http.StatusBadRequest, "Permohonan bergabung hanya berlaku untuk subgrup")
		return
	}

	err := h.forumSvc.RequestToJoinSubGroup(r.Context(), groupID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrGroupNotFound) {
			http.Error(w, `{"error":"Subgrup tidak ditemukan"}`, http.StatusNotFound)
			return
		}
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Anda harus menjadi anggota grup utama terlebih dahulu")
			return
		}
		if errors.Is(err, store.ErrAlreadyGroupMember) {
			writeGroupJSONError(w, http.StatusConflict, "Anda sudah menjadi anggota subgrup ini")
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan grup tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Permohonan bergabung berhasil diajukan, menunggu persetujuan admin",
	})
}

// handleGetJoinRequests mengambil daftar seluruh permohonan bergabung subgrup yang masih pending.
func (h *GroupHandler) handleGetJoinRequests(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	if !strings.HasPrefix(groupID, "sub_") {
		writeGroupJSONError(w, http.StatusBadRequest, "Fitur ini hanya untuk subgrup")
		return
	}

	requests, err := h.forumSvc.GetPendingJoinRequests(r.Context(), groupID, currentUserID)
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Hanya admin subgrup yang dapat melihat permohonan")
			return
		}
		log.Printf("[Group] gagal memuat permohonan: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal memuat permohonan")
		return
	}

	if requests == nil {
		requests = []store.JoinRequestItem{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"requests": requests,
	})
}

// handleRespondJoinRequest memproses persetujuan atau penolakan permohonan bergabung ke subgrup.
func (h *GroupHandler) handleRespondJoinRequest(w http.ResponseWriter, r *http.Request, currentUserID, groupID, requestID string) {
	if !strings.HasPrefix(groupID, "sub_") {
		writeGroupJSONError(w, http.StatusBadRequest, "Fitur ini hanya untuk subgrup")
		return
	}

	var req struct {
		Approve bool `json:"approve"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"Payload tidak valid"}`, http.StatusBadRequest)
		return
	}

	_, approved, err := h.forumSvc.RespondJoinRequest(r.Context(), group.RespondJoinRequestInput{
		SubGroupID:  groupID,
		RequestID:   requestID,
		AdminUserID: currentUserID,
		Approve:     req.Approve,
	})
	if err != nil {
		if errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Hanya admin subgrup yang dapat merespon permohonan")
			return
		}
		writeGroupJSONError(w, http.StatusBadRequest, safePublicError(err, "Gagal memproses permohonan."))
		return
	}

	actionText := "disetujui"
	if !approved {
		actionText = "ditolak"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Permohonan bergabung berhasil %s", actionText),
	})
}

// writeExtendError menulis galat terstruktur (field "code") agar klien memilih pesan tanpa mengurai teks.
func writeExtendError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"error": message, "code": code})
}

// handleExtendSubGroup memperpanjang masa aktif forum 1..3 hari (maks 30 hari total) untuk pembuat forum berpaket Pro.
func (h *GroupHandler) handleExtendSubGroup(w http.ResponseWriter, r *http.Request, userID, groupID, subID string) {
	var req struct {
		Days int `json:"days"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeExtendError(w, http.StatusBadRequest, "invalid_days", "Permintaan tidak valid: isi days dengan angka 1 sampai 3")
		return
	}

	res, err := h.forumSvc.ExtendSubGroup(r.Context(), userID, groupID, subID, req.Days)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrExtendDaysInvalid):
			writeExtendError(w, http.StatusBadRequest, "invalid_days", "Perpanjangan harus antara 1 sampai 3 hari")
		case errors.Is(err, store.ErrExtendProRequired):
			writeExtendError(w, http.StatusForbidden, "extend_pro_required", "Perpanjangan masa aktif forum hanya tersedia untuk paket Pro. Hubungi admin Wuzz untuk akses Pro.")
		case errors.Is(err, store.ErrExtendNotCreator):
			writeExtendError(w, http.StatusForbidden, "extend_not_creator", "Hanya pembuat forum yang dapat memperpanjang masa aktifnya")
		case errors.Is(err, group.ErrForbidden), errors.Is(err, store.ErrUnauthorizedGroup):
			writeExtendError(w, http.StatusForbidden, "forbidden", "Akses ditolak")
		case errors.Is(err, store.ErrGroupNotFound):
			writeExtendError(w, http.StatusNotFound, "not_found", "Forum tidak ditemukan")
		case errors.Is(err, store.ErrExtendForumExpired):
			writeExtendError(w, http.StatusConflict, "forum_expired", "Forum sudah berakhir dan tidak dapat diperpanjang")
		case errors.Is(err, store.ErrExtendLimitReached):
			writeExtendError(w, http.StatusConflict, "extend_limit_reached", "Total perpanjangan forum ini sudah mencapai batas 30 hari")
		default:
			writeExtendError(w, http.StatusInternalServerError, "internal", "Gagal memperpanjang forum")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Masa aktif forum diperpanjang %d hari.", res.AddedDays),
		"extend":  res,
	})
}

// handleInstantExpireSubGroup memproses penghentian paksa subgrup sebelum TTL berakhir.
func (h *GroupHandler) handleInstantExpireSubGroup(w http.ResponseWriter, r *http.Request, userID, groupID, subID string) {
	outcome, err := h.forumSvc.InstantExpireSubGroupWithOutcome(r.Context(), userID, groupID, subID)
	if err != nil {
		if errors.Is(err, group.ErrForbidden) || errors.Is(err, store.ErrUnauthorizedGroup) {
			writeGroupJSONError(w, http.StatusForbidden, "Akses ditolak: Hanya admin atau creator grup yang dapat melakukan instant expire")
			return
		}
		if errors.Is(err, store.ErrGroupNotFound) {
			writeGroupJSONError(w, http.StatusNotFound, "Subgrup tidak ditemukan pada grup ini")
			return
		}
		log.Printf("[Group] gagal melakukan instant expire: %v", err)
		writeGroupJSONError(w, http.StatusInternalServerError, "Gagal melakukan instant expire")
		return
	}

	// Pesan harus sesuai kenyataan: antrean memori hanya dibuat bila AI Memory aktif dan kuota pembuat forum masih ada.
	message := "Topik forum berhasil di-expire seketika."
	switch outcome {
	case group.MemoryOutcomeQueued:
		message = "Topik forum berhasil di-expire seketika dan antrean memori telah dibuat."
	case group.MemoryOutcomeQuotaExceeded:
		message = "Topik forum berhasil di-expire seketika. Memori AI tidak dibuat karena kuota bulan ini sudah habis."
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": message,
		"memory":  outcome,
	})
}

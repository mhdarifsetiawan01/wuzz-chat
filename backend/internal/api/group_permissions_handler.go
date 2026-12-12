package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

// handleGroupPermissions melayani GET|PATCH /api/groups/{grp_id}/permissions.
func (h *GroupHandler) handleGroupPermissions(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	if h.permStore == nil || !strings.HasPrefix(groupID, "grp_") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		// Hanya anggota grup (atau publik) yang boleh membaca kebijakan izin grup.
		if _, err := h.groupSvc.GetGroupDetails(r.Context(), groupID, currentUserID); err != nil {
			if errors.Is(err, store.ErrGroupNotFound) {
				http.Error(w, `{"error":"Grup tidak ditemukan"}`, http.StatusNotFound)
				return
			}
			if errors.Is(err, store.ErrUnauthorizedGroup) {
				http.Error(w, `{"error":"Akses ditolak"}`, http.StatusForbidden)
				return
			}
			http.Error(w, `{"error":"Gagal memuat izin grup"}`, http.StatusInternalServerError)
			return
		}
		perms, err := h.permStore.Get(r.Context(), groupID)
		if err != nil {
			writeInviteError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"permissions": perms})
	case http.MethodPatch:
		var patch store.GroupPermissionsPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&patch); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return
		}
		perms, err := h.permStore.Update(r.Context(), groupID, currentUserID, patch)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrGroupPermForbidden), errors.Is(err, store.ErrGroupPermCreator), errors.Is(err, store.ErrUnauthorizedGroup):
				writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": err.Error(), "code": "forbidden"})
			case errors.Is(err, store.ErrGroupNotFound):
				writeInviteJSON(w, http.StatusNotFound, map[string]string{"error": "Grup tidak ditemukan", "code": "group_not_found"})
			default:
				writeInviteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui izin grup"})
			}
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"permissions": perms})
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// handleAdminPermissionsOverride melayani PATCH /api/groups/{grp_id}/members/{userId}/permissions (khusus creator).
func (h *GroupHandler) handleAdminPermissionsOverride(w http.ResponseWriter, r *http.Request, currentUserID, groupID, targetUserID string) {
	if h.permStore == nil || !strings.HasPrefix(groupID, "grp_") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPatch {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Permissions *store.AdminPermissions `json:"permissions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
		return
	}
	if err := h.permStore.SetAdminOverride(r.Context(), groupID, currentUserID, targetUserID, req.Permissions); err != nil {
		switch {
		case errors.Is(err, store.ErrGroupPermCreator), errors.Is(err, store.ErrGroupPermForbidden), errors.Is(err, store.ErrUnauthorizedGroup):
			writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": err.Error(), "code": "forbidden"})
		default:
			writeInviteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui izin admin"})
		}
		return
	}
	writeInviteJSON(w, http.StatusOK, map[string]any{"success": true})
}

// handlePublicGroupJoinRequest melayani POST|DELETE /api/groups/{grp_id}/join-request untuk grup publik ber-approval
// (atau pembatalan pengajuan ber-escrow pada grup publik maupun privat).
func (h *GroupHandler) handlePublicGroupJoinRequest(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	switch r.Method {
	case http.MethodPost:
		res, err := h.inviteSvc.RequestPublicJoin(r.Context(), groupID, currentUserID)
		if err != nil {
			writeInviteError(w, err)
			return
		}
		status := http.StatusAccepted
		if res.Status == store.InviteStatusMember {
			status = http.StatusOK
		}
		writeInviteJSON(w, status, res)
	case http.MethodDelete:
		if err := h.inviteSvc.CancelPublicRequest(r.Context(), groupID, currentUserID); err != nil {
			writeInviteError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"cancelled": true})
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

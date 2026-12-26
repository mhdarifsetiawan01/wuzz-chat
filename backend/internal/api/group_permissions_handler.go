package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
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
		resp := map[string]any{"permissions": perms}
		if role, effAdmin, rerr := h.permStore.EffectiveAdminPermissions(r.Context(), groupID, currentUserID); rerr == nil {
			resp["my_role"] = role
			if role == "creator" || role == "admin" {
				resp["my_effective_admin_permissions"] = effAdmin
			}
		}
		if muteSt, merr := h.permStore.GetMemberMuteStatus(r.Context(), groupID, currentUserID); merr == nil && muteSt != nil {
			resp["my_mute"] = muteSt
		}
		writeInviteJSON(w, http.StatusOK, resp)
	case http.MethodPatch:
		var patch store.GroupPermissionsPatch
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&patch); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return
		}
		perms, err := h.permStore.Update(r.Context(), groupID, currentUserID, patch)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrInvalidSlowMode):
				writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "invalid_slow_mode"})
			case errors.Is(err, store.ErrGroupPermForbidden), errors.Is(err, store.ErrGroupPermCreator), errors.Is(err, store.ErrUnauthorizedGroup):
				writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": err.Error(), "code": "forbidden"})
			case errors.Is(err, store.ErrGroupPendingDeletion):
				writeInviteJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "group_pending_deletion"})
			case errors.Is(err, store.ErrGroupNotFound):
				writeInviteJSON(w, http.StatusNotFound, map[string]string{"error": "Grup tidak ditemukan", "code": "group_not_found"})
			default:
				writeInviteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal memperbarui izin grup"})
			}
			return
		}
		if h.hub != nil {
			h.hub.BroadcastRoom(groupID, ws.Message{
				Type:        ws.TypeGroupPermissionsUpdated,
				Room:        groupID,
				From:        currentUserID,
				Metadata:    map[string]any{"permissions": perms},
				Timestamp:   time.Now().UTC(),
				SkipPersist: true,
			}, "")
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

func formatMuteDurationID(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "15m":
		return "15 menit"
	case "1h":
		return "1 jam"
	case "24h":
		return "24 jam"
	case "7d":
		return "7 hari"
	case "permanent":
		return "permanen"
	default:
		return code
	}
}

// handleGroupMemberMute melayani POST|DELETE /api/groups/{grp_id}/members/{userId}/mute.
func (h *GroupHandler) handleGroupMemberMute(w http.ResponseWriter, r *http.Request, currentUserID, groupID, targetUserID string) {
	if h.permStore == nil || !strings.HasPrefix(groupID, "grp_") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Duration string `json:"duration"`
			Reason   string `json:"reason"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return
		}
		st, err := h.permStore.MuteMember(r.Context(), groupID, currentUserID, targetUserID, req.Duration, req.Reason)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrCannotMuteSelf):
				writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "cannot_mute_self"})
			case errors.Is(err, store.ErrInvalidMuteDuration):
				writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "invalid_mute_duration"})
			case errors.Is(err, store.ErrGroupPermForbidden), errors.Is(err, store.ErrUnauthorizedGroup):
				writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": err.Error(), "code": "forbidden"})
			case errors.Is(err, store.ErrMuteTargetNotFound), errors.Is(err, store.ErrGroupNotFound):
				writeInviteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error(), "code": "not_found"})
			default:
				writeInviteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal membisukan anggota"})
			}
			return
		}
		if h.hub != nil {
			actorName := h.resolveDisplayName(currentUserID)
			targetName := h.resolveDisplayName(targetUserID)
			sysText := fmt.Sprintf("%s membisukan %s (%s).", actorName, targetName, formatMuteDurationID(req.Duration))
			h.hub.BroadcastGroupSystemEvent(groupID, "group_member_muted", sysText)

			ev := ws.Message{
				Type:        ws.TypeGroupMemberMuted,
				Room:        groupID,
				From:        currentUserID,
				To:          targetUserID,
				Metadata:    st,
				Timestamp:   time.Now().UTC(),
				SkipPersist: true,
			}
			h.hub.BroadcastRoom(groupID, ev, "")
			h.hub.NotifyUser(targetUserID, ev)
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"mute": st})

	case http.MethodDelete:
		if err := h.permStore.UnmuteMember(r.Context(), groupID, currentUserID, targetUserID); err != nil {
			switch {
			case errors.Is(err, store.ErrCannotMuteSelf):
				writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "code": "cannot_mute_self"})
			case errors.Is(err, store.ErrGroupPermForbidden), errors.Is(err, store.ErrUnauthorizedGroup):
				writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": err.Error(), "code": "forbidden"})
			case errors.Is(err, store.ErrMuteTargetNotFound), errors.Is(err, store.ErrGroupNotFound):
				writeInviteJSON(w, http.StatusNotFound, map[string]string{"error": err.Error(), "code": "not_found"})
			default:
				writeInviteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Gagal melepas bisukan anggota"})
			}
			return
		}
		if h.hub != nil {
			actorName := h.resolveDisplayName(currentUserID)
			targetName := h.resolveDisplayName(targetUserID)
			sysText := fmt.Sprintf("%s melepas bisukan %s.", actorName, targetName)
			h.hub.BroadcastGroupSystemEvent(groupID, "group_member_unmuted", sysText)

			ev := ws.Message{
				Type:        ws.TypeGroupMemberUnmuted,
				Room:        groupID,
				From:        currentUserID,
				To:          targetUserID,
				Metadata:    map[string]any{"group_id": groupID, "user_id": targetUserID, "is_muted": false},
				Timestamp:   time.Now().UTC(),
				SkipPersist: true,
			}
			h.hub.BroadcastRoom(groupID, ev, "")
			h.hub.NotifyUser(targetUserID, ev)
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"success": true})

	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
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

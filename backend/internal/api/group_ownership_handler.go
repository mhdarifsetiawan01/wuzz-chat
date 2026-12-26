package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

const maxOwnershipBodyBytes = 4096

func (h *GroupHandler) handleTransferOwnership(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxOwnershipBodyBytes)
	var req struct {
		TargetUserID string `json:"target_user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGroupJSONErrorWithCode(w, http.StatusBadRequest, "invalid_payload", "Payload transfer kepemilikan tidak valid", nil)
		return
	}

	res, err := h.groupSvc.TransferOwnership(r.Context(), groupID, currentUserID, req.TargetUserID)
	if err != nil {
		writeGroupOwnershipError(w, "transfer kepemilikan", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":               true,
		"group_id":              res.GroupID,
		"new_creator_id":        res.NewCreatorID,
		"previous_creator_role": res.PreviousCreatorRole,
		"paid_disabled":         res.PaidDisabled,
		"escrows_refunded":      res.EscrowsRefunded,
	})
}

func (h *GroupHandler) handleSoftDeleteGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxOwnershipBodyBytes)
	var req struct {
		ConfirmTitle string `json:"confirm_title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGroupJSONErrorWithCode(w, http.StatusBadRequest, "invalid_payload", "Payload konfirmasi hapus grup tidak valid", nil)
		return
	}

	res, err := h.groupSvc.SoftDeleteGroup(r.Context(), groupID, currentUserID, req.ConfirmTitle)
	if err != nil {
		writeGroupOwnershipError(w, "hapus grup", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":          true,
		"group_id":         res.GroupID,
		"status":           res.Status,
		"deleted_at":       res.DeletedAt.UTC().Format(time.RFC3339),
		"purge_after":      res.PurgeAfter.UTC().Format(time.RFC3339),
		"paid_disabled":    res.PaidDisabled,
		"escrows_refunded": res.EscrowsRefunded,
	})
}

func (h *GroupHandler) handleRestoreGroup(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	if err := h.groupSvc.RestoreGroup(r.Context(), groupID, currentUserID); err != nil {
		writeGroupOwnershipError(w, "pulihkan grup", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success":  true,
		"group_id": groupID,
		"status":   "active",
	})
}

func writeGroupOwnershipError(w http.ResponseWriter, action string, err error) {
	switch {
	case errors.Is(err, store.ErrGroupNotFound):
		writeGroupJSONErrorWithCode(w, http.StatusNotFound, "group_not_found", "Grup tidak ditemukan", nil)
	case errors.Is(err, store.ErrUnauthorizedGroup):
		writeGroupJSONErrorWithCode(w, http.StatusForbidden, "creator_only", "Hanya pemilik grup yang dapat melakukan tindakan ini", nil)
	case errors.Is(err, store.ErrInvalidTransferTarget):
		writeGroupJSONErrorWithCode(w, http.StatusBadRequest, "invalid_target", err.Error(), nil)
	case errors.Is(err, store.ErrConfirmTitleMismatch):
		writeGroupJSONErrorWithCode(w, http.StatusBadRequest, "confirm_title_mismatch", err.Error(), nil)
	case errors.Is(err, store.ErrActiveLiveSession):
		writeGroupJSONErrorWithCode(w, http.StatusConflict, "active_live_session", err.Error(), nil)
	case errors.Is(err, store.ErrPendingCreatorEarnings):
		var extra map[string]any
		var pErr *store.PendingCreatorEarningsError
		if errors.As(err, &pErr) {
			extra = map[string]any{"pending_count": pErr.PendingCount}
			if pErr.EarliestClearAt != nil {
				extra["earliest_clear_at"] = pErr.EarliestClearAt.UTC().Format(time.RFC3339)
			}
		}
		writeGroupJSONErrorWithCode(w, http.StatusConflict, "pending_creator_earnings", err.Error(), extra)
	case errors.Is(err, store.ErrGroupPendingDeletion):
		writeGroupJSONErrorWithCode(w, http.StatusConflict, "group_pending_deletion", err.Error(), nil)
	case errors.Is(err, store.ErrGroupNotPendingDeletion):
		writeGroupJSONErrorWithCode(w, http.StatusConflict, "group_not_pending_deletion", err.Error(), nil)
	case errors.Is(err, store.ErrGroupRestoreExpired):
		writeGroupJSONErrorWithCode(w, http.StatusConflict, "restore_window_expired", err.Error(), nil)
	default:
		log.Printf("⚠️ [Group] gagal %s: %v", action, err)
		writeGroupJSONErrorWithCode(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan saat memproses permintaan grup", nil)
	}
}

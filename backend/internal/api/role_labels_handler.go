package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const maxRoleLabelBodyBytes = 8192

var allowedRoleBadgeVariants = []string{"amber", "blue", "purple", "emerald", "rose", "slate", "none"}

// RoleLabelsHandler mengelola konfigurasi server-driven label role grup khusus wuzz_admin:
//
//	GET    /api/admin/group-role-labels
//	POST   /api/admin/group-role-labels
//	PUT    /api/admin/group-role-labels/{roleKey}
//	DELETE /api/admin/group-role-labels/{roleKey}
type RoleLabelsHandler struct {
	store *store.GroupRoleLabelStore
	roles *authz.RolePolicy
}

func NewRoleLabelsHandler(s *store.GroupRoleLabelStore, roles *authz.RolePolicy) *RoleLabelsHandler {
	return &RoleLabelsHandler{store: s, roles: roles}
}

func (h *RoleLabelsHandler) requireAdmin(w http.ResponseWriter, r *http.Request) (*auth.UserClaims, bool) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeRoleLabelError(w, http.StatusUnauthorized, "unauthorized", "Sesi tidak valid atau telah berakhir")
		return nil, false
	}
	effRole := claims.SystemRole
	if h.roles != nil {
		effRole = h.roles.EffectiveSystemRole(r.Context(), claims.UserID, claims.SystemRole)
	}
	if !store.IsAdmin(effRole) {
		writeRoleLabelError(w, http.StatusForbidden, "admin_only", "Hanya admin utama (wuzz_admin) yang dapat mengelola label role grup")
		return nil, false
	}
	if claims.TenantID != "" && claims.TenantID != "default" {
		writeRoleLabelError(w, http.StatusForbidden, "default_tenant_only", "Konfigurasi label role global hanya tersedia pada tenant default")
		return nil, false
	}
	return claims, true
}

func writeRoleLabelError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error": msg,
		"code":  code,
	})
}

func writeRoleLabelJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Handle melayani /api/admin/group-role-labels dan /api/admin/group-role-labels/{roleKey}.
func (h *RoleLabelsHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.store == nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "unavailable", "Layanan label role belum siap")
		return
	}
	claims, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}

	sub := strings.TrimPrefix(r.URL.Path, "/api/admin/group-role-labels")
	sub = strings.Trim(sub, "/")

	switch {
	case sub == "" && r.Method == http.MethodGet:
		items, ver, err := h.store.List(r.Context())
		if err != nil {
			writeRoleLabelError(w, http.StatusInternalServerError, "store_error", "Gagal memuat daftar label role")
			return
		}
		writeRoleLabelJSON(w, http.StatusOK, map[string]any{
			"items":            items,
			"config_version":   ver,
			"max_roles":        store.MaxGroupRoleLabels,
			"allowed_variants": allowedRoleBadgeVariants,
		})

	case (sub == "" && r.Method == http.MethodPost) || (sub != "" && !strings.Contains(sub, "/") && r.Method == http.MethodPut):
		r.Body = http.MaxBytesReader(w, r.Body, maxRoleLabelBodyBytes)
		var req store.UpsertGroupRoleLabelInput
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeRoleLabelError(w, http.StatusBadRequest, "invalid_json", "Body JSON tidak valid atau terlalu besar")
			return
		}
		if sub != "" {
			req.RoleKey = sub
		}
		saved, err := h.store.Upsert(r.Context(), req, claims.UserID)
		if err != nil {
			mapRoleLabelStoreErr(w, err)
			return
		}
		_, ver, _ := h.store.List(r.Context())
		writeRoleLabelJSON(w, http.StatusOK, map[string]any{
			"item":           saved,
			"config_version": ver,
		})

	case sub != "" && !strings.Contains(sub, "/") && r.Method == http.MethodDelete:
		if err := h.store.Delete(r.Context(), sub); err != nil {
			mapRoleLabelStoreErr(w, err)
			return
		}
		_, ver, _ := h.store.List(r.Context())
		writeRoleLabelJSON(w, http.StatusOK, map[string]any{
			"deleted":        true,
			"role_key":       strings.ToLower(strings.TrimSpace(sub)),
			"config_version": ver,
		})

	default:
		writeRoleLabelError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Metode tidak diizinkan")
	}
}

func mapRoleLabelStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrInvalidRoleKey):
		writeRoleLabelError(w, http.StatusBadRequest, "invalid_role_key", err.Error())
	case errors.Is(err, store.ErrInvalidRoleLabel):
		writeRoleLabelError(w, http.StatusBadRequest, "invalid_role_label", err.Error())
	case errors.Is(err, store.ErrInvalidRoleLabelEN):
		writeRoleLabelError(w, http.StatusBadRequest, "invalid_role_label_en", err.Error())
	case errors.Is(err, store.ErrInvalidBadgeVariant):
		writeRoleLabelError(w, http.StatusBadRequest, "invalid_badge_variant", err.Error())
	case errors.Is(err, store.ErrInvalidRoleMetadata):
		writeRoleLabelError(w, http.StatusBadRequest, "invalid_role_metadata", err.Error())
	case errors.Is(err, store.ErrGroupRoleLimitReached):
		writeRoleLabelError(w, http.StatusConflict, "role_limit_reached", err.Error())
	case errors.Is(err, store.ErrCoreRoleProtected):
		writeRoleLabelError(w, http.StatusBadRequest, "core_role_protected", err.Error())
	case errors.Is(err, store.ErrGroupRoleNotFound):
		writeRoleLabelError(w, http.StatusNotFound, "not_found", err.Error())
	default:
		writeRoleLabelError(w, http.StatusInternalServerError, "store_error", "Gagal memproses label role grup")
	}
}

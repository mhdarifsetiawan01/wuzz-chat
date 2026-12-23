package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const maxUploadSettingsBodyBytes = 4096

// UploadGlobalUsageReader menyediakan statistik agregasi pemakaian upload seluruh user.
type UploadGlobalUsageReader interface {
	GetGlobalUsageSince(ctx context.Context, since time.Time) (totalFiles int, totalBytes int64, activeUsers int, err error)
}

// UploadSettingsHandler mengelola pengaturan dinamis kuota upload harian & blokir .apk khusus wuzz_admin:
//
//	GET /api/admin/upload-settings
//	PUT /api/admin/upload-settings
type UploadSettingsHandler struct {
	settings *store.UploadSettingsStore
	usage    UploadGlobalUsageReader
	roles    *authz.RolePolicy
}

// NewUploadSettingsHandler membuat instance baru UploadSettingsHandler.
func NewUploadSettingsHandler(settings *store.UploadSettingsStore, usage UploadGlobalUsageReader, roles *authz.RolePolicy) *UploadSettingsHandler {
	return &UploadSettingsHandler{settings: settings, usage: usage, roles: roles}
}

func (h *UploadSettingsHandler) requireAdmin(w http.ResponseWriter, r *http.Request) (*auth.UserClaims, bool) {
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
		writeRoleLabelError(w, http.StatusForbidden, "admin_only", "Hanya admin utama (wuzz_admin) yang dapat mengelola kuota & keamanan upload")
		return nil, false
	}
	if claims.TenantID != "" && claims.TenantID != "default" {
		writeRoleLabelError(w, http.StatusForbidden, "default_tenant_only", "Pengaturan upload global hanya tersedia pada tenant default")
		return nil, false
	}
	return claims, true
}

// Handle melayani GET dan PUT /api/admin/upload-settings.
func (h *UploadSettingsHandler) Handle(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.settings == nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "unavailable", "Layanan pengaturan upload belum siap")
		return
	}
	claims, ok := h.requireAdmin(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		s, err := h.settings.Get(r.Context())
		if err != nil {
			writeRoleLabelError(w, http.StatusInternalServerError, "store_error", "Gagal memuat pengaturan upload")
			return
		}
		var totalFiles, activeUsers int
		var totalBytes int64
		if h.usage != nil {
			if tf, tb, au, uerr := h.usage.GetGlobalUsageSince(r.Context(), time.Now().UTC().Add(-24*time.Hour)); uerr == nil {
				totalFiles, totalBytes, activeUsers = tf, tb, au
			}
		}
		writeRoleLabelJSON(w, http.StatusOK, map[string]any{
			"settings": s,
			"defaults": store.DefaultUploadSettings(),
			"usage_24h": map[string]any{
				"total_files":  totalFiles,
				"total_bytes":  totalBytes,
				"active_users": activeUsers,
			},
		})
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadSettingsBodyBytes)
		var input store.UploadSettings
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeRoleLabelError(w, http.StatusBadRequest, "invalid_body", "Payload JSON tidak valid")
			return
		}
		updated, err := h.settings.Update(r.Context(), input, claims.UserID)
		if err != nil {
			if errors.Is(err, store.ErrInvalidUploadSettings) {
				writeRoleLabelError(w, http.StatusBadRequest, "invalid_settings", err.Error())
				return
			}
			writeRoleLabelError(w, http.StatusInternalServerError, "store_error", "Gagal menyimpan pengaturan upload")
			return
		}
		writeRoleLabelJSON(w, http.StatusOK, map[string]any{
			"settings": updated,
		})
	default:
		writeRoleLabelError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method tidak diizinkan")
	}
}

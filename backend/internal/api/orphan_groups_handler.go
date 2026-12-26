package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/bms-del112/wuzz-chat/internal/authz"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

const OrphanGroupsPath = "/api/admin/orphan-groups"

type orphanGroupsAuditor interface {
	AuditOrphanGroups(ctx context.Context) (*store.OrphanGroupsReport, error)
}

// OrphanGroupsHandler menyajikan audit baca-saja grup induk (grp_) tanpa pemilik
// khusus Admin Utama (wuzz_admin) dengan gerbang requireAdminDiagnostics.
type OrphanGroupsHandler struct {
	roles   authz.RoleLookup
	auditor orphanGroupsAuditor
}

func NewOrphanGroupsHandler(roles authz.RoleLookup, auditor orphanGroupsAuditor) *OrphanGroupsHandler {
	return &OrphanGroupsHandler{roles: roles, auditor: auditor}
}

func (h *OrphanGroupsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !requireAdminDiagnostics(w, r, h.roles) {
		return
	}
	if h.auditor == nil {
		writeRoleLabelError(w, http.StatusServiceUnavailable, "audit_unavailable", "Layanan audit grup yatim sedang tidak tersedia")
		return
	}
	report, err := h.auditor.AuditOrphanGroups(r.Context())
	if err != nil {
		log.Printf("⚠️ [OrphanGroupsAudit] gagal menjalankan audit baca-saja: %v", err)
		writeRoleLabelError(w, http.StatusServiceUnavailable, "audit_failed", "Gagal memuat hasil audit grup yatim")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}

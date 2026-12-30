package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	groupinfra "github.com/bms-del112/wuzz-chat/internal/group/infra"
	"github.com/bms-del112/wuzz-chat/internal/memory"
	memoryinfra "github.com/bms-del112/wuzz-chat/internal/memory/infra"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

// memoryNotifierAdapter mengadaptasikan ws.Hub dan push.Service ke interface memory.MemoryNotifier.
type memoryNotifierAdapter struct {
	hub         *ws.Hub
	pushService *push.Service
	gate        *store.MemoryGate
}

func (n *memoryNotifierAdapter) BroadcastGroupSystemEvent(groupID, eventType, content string) {
	if n.hub != nil {
		n.hub.BroadcastGroupSystemEvent(groupID, eventType, content)
	}
}

func (n *memoryNotifierAdapter) NotifyMemoryEvent(userIDs []string, title, body, tag string, data map[string]interface{}) {
	if n.pushService != nil {
		n.pushService.NotifyMemoryEvent(userIDs, title, body, tag, data)
	}
}

// MemoryHandler adalah Thin HTTP Transport untuk routing endpoint Group Memory AI (/api/memory/...).
type MemoryHandler struct {
	svc         *memory.MemoryService
	notifier    *memoryNotifierAdapter
	memoryStore store.MemoryStore
	hub         *ws.Hub
	pushService *push.Service
	gate        *store.MemoryGate
}

// SetGate membatasi grup induk yang boleh memakai AI Memory (tinjau/setujui/tolak draf). Tanpa gerbang (nil), semua grup
// diizinkan (perilaku lama untuk pengujian). Membaca arsip yang sudah disetujui dan menghapus tidak dibatasi gerbang.
func (h *MemoryHandler) SetGate(g *store.MemoryGate) { h.gate = g }

// IsEnabledForGroup true bila AI Memory aktif untuk grup induk ini (dipakai juga untuk flag memory_enabled di detail grup).
func (h *MemoryHandler) IsEnabledForGroup(groupID string) bool {
	if h == nil {
		return false
	}
	if h.gate == nil {
		return true
	}
	return h.gate.Allows(groupID)
}

func writeMemoryNotEnabled(w http.ResponseWriter) {
	writeMemoryJSONError(w, http.StatusForbidden, "AI Memory belum diaktifkan untuk grup ini")
}

// NewMemoryHandler membuat instance baru MemoryHandler dengan inisialisasi default service (backward-compatible).
func NewMemoryHandler(ms store.MemoryStore, gs store.GroupStore, us store.UserStore) *MemoryHandler {
	repo := memoryinfra.NewSQLMemoryRepository(ms)
	groupRepo := groupinfra.NewSQLGroupRepository(gs, us)
	forumSource := groupinfra.NewForumContextSource(groupRepo, nil)

	registry := memory.NewRegistry()
	registry.Register(memory.ContextTypeForum, forumSource)

	notifier := &memoryNotifierAdapter{}
	svc := memory.NewMemoryService(repo, forumSource, registry, gs, notifier)

	return &MemoryHandler{
		svc:         svc,
		notifier:    notifier,
		memoryStore: ms,
	}
}

// NewMemoryHandlerWithService membuat instance MemoryHandler dengan MemoryService yang diinjeksi secara eksplisit.
func NewMemoryHandlerWithService(svc *memory.MemoryService, gs store.GroupStore, us store.UserStore) *MemoryHandler {
	return &MemoryHandler{
		svc: svc,
	}
}

// SetHub menyetel WebSocket Hub untuk siaran real-time event.
func (h *MemoryHandler) SetHub(hub *ws.Hub) {
	h.hub = hub
	if h.notifier != nil {
		h.notifier.hub = hub
	}
}

// SetPushService menyetel push service untuk pengiriman notifikasi Web Push.
func (h *MemoryHandler) SetPushService(ps *push.Service) {
	h.pushService = ps
	if h.notifier != nil {
		h.notifier.pushService = ps
	}
}

func writeMemoryJSONError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// -----------------------------------------------------------------------------
// Dispatcher / Routing: /api/memory/...
// -----------------------------------------------------------------------------

// RouteMemoryRequest mendispatch sub-path /api/memory/...
func (h *MemoryHandler) RouteMemoryRequest(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeMemoryJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/memory/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	// 1. /api/memory/drafts (GET list drafts)
	if len(parts) == 1 && parts[0] == "drafts" {
		if r.Method == http.MethodGet {
			h.handleListDrafts(w, r, claims.UserID)
		} else {
			writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		}
		return
	}

	// Gerbang AI Memory untuk seluruh operasi draf KECUALI penghapusan draf utuh (DELETE /api/memory/drafts/{id}):
	// hak hapus data tidak boleh ikut terkunci gerbang. Pengecualian ini sengaja sempit (metode DAN bentuk rute).
	// DELETE .../journey adalah penyuntingan draf (sejajar PATCH artefak), jadi tetap digerbang; sebelumnya ia ikut lolos
	// hanya karena memakai metode DELETE.
	isDraftErase := r.Method == http.MethodDelete && len(parts) == 2
	if len(parts) >= 2 && parts[0] == "drafts" && !isDraftErase {
		if draft, err := h.memoryStore.GetDraftByID(r.Context(), parts[1]); err == nil && draft != nil {
			if !h.IsEnabledForGroup(draft.GroupID) {
				writeMemoryNotEnabled(w)
				return
			}
		}
	}

	// 2. /api/memory/drafts/{draft_id}
	if len(parts) == 2 && parts[0] == "drafts" {
		draftID := parts[1]
		if r.Method == http.MethodDelete {
			h.handleDeleteDraft(w, r, claims.UserID, draftID)
			return
		}
		if r.Method == http.MethodGet {
			h.handleGetDraftDetail(w, r, claims.UserID, draftID)
		} else {
			writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		}
		return
	}

	// 3. /api/memory/drafts/{draft_id}/{action}
	if len(parts) == 3 && parts[0] == "drafts" {
		draftID := parts[1]
		action := parts[2]

		switch action {
		case "approve":
			if r.Method == http.MethodPost {
				h.handleApproveDraft(w, r, claims.UserID, draftID, false)
			} else {
				writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
			}
		case "approve-with-changes":
			if r.Method == http.MethodPost {
				h.handleApproveDraft(w, r, claims.UserID, draftID, true)
			} else {
				writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
			}
		case "reject":
			if r.Method == http.MethodPost {
				h.handleRejectDraft(w, r, claims.UserID, draftID)
			} else {
				writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
			}
		case "journey":
			if r.Method == http.MethodDelete {
				h.handleRemoveJourney(w, r, claims.UserID, draftID)
			} else {
				writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
			}
		default:
			http.NotFound(w, r)
		}
		return
	}

	// 4. /api/memory/drafts/{draft_id}/artifacts/{artifact_id}
	if len(parts) == 4 && parts[0] == "drafts" && parts[2] == "artifacts" {
		draftID := parts[1]
		artifactID := parts[3]
		if r.Method == http.MethodPatch {
			h.handleUpdateArtifact(w, r, claims.UserID, draftID, artifactID)
		} else {
			writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		}
		return
	}

	http.NotFound(w, r)
}

// RouteApprovedMemoryRequest mendispatch /api/memories/{memory_id}
func (h *MemoryHandler) RouteApprovedMemoryRequest(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		writeMemoryJSONError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/memories/")
	memoryID := strings.Trim(path, "/")
	if memoryID == "" {
		writeMemoryJSONError(w, http.StatusBadRequest, "memory_id wajib disertakan")
		return
	}

	if r.Method == http.MethodDelete {
		h.handleDeleteApprovedMemory(w, r, claims.UserID, memoryID)
	} else if r.Method == http.MethodGet {
		h.handleGetApprovedMemoryDetail(w, r, claims.UserID, memoryID)
	} else {
		writeMemoryJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

// -----------------------------------------------------------------------------
// Admin Review Handlers
// -----------------------------------------------------------------------------

// handleListDrafts menangani GET /api/memory/drafts?group_id={id}
func (h *MemoryHandler) handleListDrafts(w http.ResponseWriter, r *http.Request, currentUserID string) {
	groupID := strings.TrimSpace(r.URL.Query().Get("group_id"))
	if groupID == "" {
		writeMemoryJSONError(w, http.StatusBadRequest, "Parameter group_id wajib diisi")
		return
	}

	if !h.IsEnabledForGroup(groupID) {
		writeMemoryNotEnabled(w)
		return
	}

	status := strings.TrimSpace(r.URL.Query().Get("status"))
	items, err := h.svc.ListDrafts(r.Context(), groupID, status, currentUserID)
	if err != nil {
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat melihat antrean review memory")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengambil daftar draf memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// handleGetDraftDetail menangani GET /api/memory/drafts/{draft_id}
func (h *MemoryHandler) handleGetDraftDetail(w http.ResponseWriter, r *http.Request, currentUserID, draftID string) {
	detail, role, err := h.svc.GetDraftDetail(r.Context(), draftID, currentUserID)
	if err != nil {
		if errors.Is(err, memory.ErrDraftNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Memory draft tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat melihat detail draft")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengambil detail draf memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"draft":      detail,
		"group_role": role,
	})
}

// handleApproveDraft menangani POST /api/memory/drafts/{draft_id}/approve & /approve-with-changes
func (h *MemoryHandler) handleApproveDraft(w http.ResponseWriter, r *http.Request, currentUserID, draftID string, forceChangesFlag bool) {
	approvedMem, err := h.svc.ApproveDraft(r.Context(), draftID, currentUserID, forceChangesFlag)
	if err != nil {
		if errors.Is(err, memory.ErrDraftNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Memory draft tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrDraftAlreadyReviewed) {
			writeMemoryJSONError(w, http.StatusConflict, "Draft telah disetujui atau ditolak sebelumnya")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat menyetujui draft")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menyetujui draf memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"message":         "Draft memori berhasil divalidasi dan dipublikasikan",
		"approved_memory": approvedMem,
	})
}

// handleRejectDraft menangani POST /api/memory/drafts/{draft_id}/reject
func (h *MemoryHandler) handleRejectDraft(w http.ResponseWriter, r *http.Request, currentUserID, draftID string) {
	var reqBody struct {
		Reason string `json:"reason"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
	}

	err := h.svc.RejectDraft(r.Context(), draftID, currentUserID, strings.TrimSpace(reqBody.Reason))
	if err != nil {
		if errors.Is(err, memory.ErrDraftNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Memory draft tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrDraftAlreadyReviewed) {
			writeMemoryJSONError(w, http.StatusConflict, "Draft telah disetujui atau ditolak sebelumnya")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat menolak draft")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menolak draf memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Draft memori berhasil ditolak",
	})
}

// handleUpdateArtifact menangani PATCH /api/memory/drafts/{draft_id}/artifacts/{artifact_id}
func (h *MemoryHandler) handleUpdateArtifact(w http.ResponseWriter, r *http.Request, currentUserID, draftID, artifactID string) {
	var reqBody struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeMemoryJSONError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	art, err := h.svc.UpdateArtifactContent(r.Context(), draftID, artifactID, reqBody.Content, currentUserID)
	if err != nil {
		if errors.Is(err, memory.ErrDraftNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Draft memory tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrDraftAlreadyReviewed) {
			writeMemoryJSONError(w, http.StatusConflict, "Draft telah divalidasi dan tidak dapat diedit lagi")
			return
		}
		if errors.Is(err, memory.ErrArtifactNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Artefak tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat mengedit artefak")
			return
		}
		writeMemoryJSONError(w, http.StatusBadRequest, safePublicError(err, "Permintaan tidak dapat diproses. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"message":  "Artefak berhasil diperbarui",
		"artifact": art,
	})
}

// handleRemoveJourney menangani DELETE /api/memory/drafts/{draft_id}/journey
func (h *MemoryHandler) handleRemoveJourney(w http.ResponseWriter, r *http.Request, currentUserID, draftID string) {
	err := h.svc.RemoveJourneyLite(r.Context(), draftID, currentUserID)
	if err != nil {
		if errors.Is(err, memory.ErrDraftNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Draft memory tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrDraftAlreadyReviewed) {
			writeMemoryJSONError(w, http.StatusConflict, "Draft telah divalidasi dan tidak dapat diedit lagi")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya admin atau creator grup yang dapat menghapus journey lite")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal menghapus memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Journey lite berhasil dihapus dari draf publikasi",
	})
}

// HandleGetGroupMemories menangani GET /api/groups/{group_id}/memories
func (h *MemoryHandler) HandleGetGroupMemories(w http.ResponseWriter, r *http.Request, currentUserID, groupID string) {
	limit := 20
	offset := 0
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if l, err := strconv.Atoi(lStr); err == nil && l > 0 && l <= 50 {
			limit = l
		}
	}
	if oStr := r.URL.Query().Get("offset"); oStr != "" {
		if o, err := strconv.Atoi(oStr); err == nil && o >= 0 {
			offset = o
		}
	}

	items, err := h.svc.GetGroupMemories(r.Context(), groupID, currentUserID, limit, offset)
	if err != nil {
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya anggota grup yang dapat melihat arsip memori")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengambil daftar memori grup. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

// handleGetApprovedMemoryDetail menangani GET /api/memories/{memory_id}
func (h *MemoryHandler) handleGetApprovedMemoryDetail(w http.ResponseWriter, r *http.Request, currentUserID, memoryID string) {
	detail, err := h.svc.GetApprovedMemoryDetail(r.Context(), memoryID, currentUserID)
	if err != nil {
		if errors.Is(err, memory.ErrApprovedMemoryNotFound) {
			writeMemoryJSONError(w, http.StatusNotFound, "Memori grup tidak ditemukan")
			return
		}
		if errors.Is(err, memory.ErrUnauthorizedAccess) {
			writeMemoryJSONError(w, http.StatusForbidden, "Hanya anggota grup yang berhak membaca memori ini")
			return
		}
		writeMemoryJSONError(w, http.StatusInternalServerError, logAndFallback500(err, "Gagal mengambil detail memori. Silakan coba lagi."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(detail)
}

// handleDeleteDraft menangani DELETE /api/memory/drafts/{draft_id} (admin/creator grup).
func (h *MemoryHandler) handleDeleteDraft(w http.ResponseWriter, r *http.Request, currentUserID, draftID string) {
	if err := h.svc.DeleteDraft(r.Context(), draftID, currentUserID); err != nil {
		h.writeDeleteError(w, err, "Memory draft tidak ditemukan", "Hanya admin atau creator grup yang dapat menghapus draft")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

// handleDeleteApprovedMemory menangani DELETE /api/memories/{memory_id} (admin/creator grup).
func (h *MemoryHandler) handleDeleteApprovedMemory(w http.ResponseWriter, r *http.Request, currentUserID, memoryID string) {
	if err := h.svc.DeleteApprovedMemory(r.Context(), memoryID, currentUserID); err != nil {
		h.writeDeleteError(w, err, "Memori grup tidak ditemukan", "Hanya admin atau creator grup yang dapat menghapus memori")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func (h *MemoryHandler) writeDeleteError(w http.ResponseWriter, err error, notFoundMsg, forbiddenMsg string) {
	switch {
	case errors.Is(err, memory.ErrDraftNotFound), errors.Is(err, memory.ErrApprovedMemoryNotFound):
		writeMemoryJSONError(w, http.StatusNotFound, notFoundMsg)
	case errors.Is(err, memory.ErrUnauthorizedAccess):
		writeMemoryJSONError(w, http.StatusForbidden, forbiddenMsg)
	default:
		writeMemoryJSONError(w, http.StatusInternalServerError, "Gagal menghapus memori")
	}
}

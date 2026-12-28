package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/group"
	"github.com/bms-del112/wuzz-chat/internal/notify"
	"github.com/bms-del112/wuzz-chat/internal/playbilling"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// StarsHandler melayani Star & grup privat berbayar (V2 Tahap 2a, docs/plans/backlog/STARS_PAID_GROUPS.md).
//
//	GET  /api/me/stars                          saldo + riwayat (STARS_ENABLED)
//	GET  /api/me/stars/received                 Star diterima kreator per grup
//	GET  /api/me/stars/packages                 paket Star yang dijual (STARS_PLAY_BILLING, Tahap 2b)
//	POST /api/me/stars/purchases                verifikasi + kredit pembelian Google Play (STARS_PLAY_BILLING)
//	GET|POST /api/me/stars/creator-application  status / ajukan "Daftar menjadi Creator" (PAID_GROUPS_ENABLED)
//	GET|PUT /api/groups/{grp_id}/paid           pengaturan grup berbayar (PAID_GROUPS_ENABLED; lewat GroupHandler)
//	POST /api/invites/{token}/purchase          bayar akses grup berbayar (lewat GroupHandler)
//	/api/admin/stars/...                        alat staf (wuzz_admin)
//
// Sakelar mati = 404 seragam (fitur tidak terlihat). Istilah UI netral: tidak memakai "pendapatan"/"cairkan".
type StarsHandler struct {
	store      *store.StarStore
	stars      bool
	paid       bool
	testGrants bool
	// onJoined (opsional): menyiarkan anggota baru setelah pembayaran akses instan (pesan sistem + daftar anggota).
	onJoined func(groupID, userID string)
	// onEscrowRequested (opsional): memberi tahu admin grup saat pendaftar baru menitipkan Star di escrow.
	onEscrowRequested func(ctx context.Context, groupID, userID string, stars int)
	// play (opsional): pembelian Star lewat Google Play (Tahap 2b). nil = STARS_PLAY_BILLING mati = 404.
	play *playbilling.Service
	// notifier (opsional): memberi tahu staf (Telegram) saat ada pendaftar Creator baru.
	notifier ReportNotifier
}

// SetNotifier memasang pemberi tahu pendaftar Creator baru (nil = tanpa pemberitahuan).
func (h *StarsHandler) SetNotifier(n ReportNotifier) { h.notifier = n }

// SetPlayBilling memasang layanan pembelian Play (STARS_PLAY_BILLING).
func (h *StarsHandler) SetPlayBilling(svc *playbilling.Service) { h.play = svc }

// PlayBilling mengembalikan layanan pembelian Play yang terpasang (atau nil).
func (h *StarsHandler) PlayBilling() *playbilling.Service { return h.play }

func NewStarsHandler(s *store.StarStore, starsEnabled, paidEnabled, testGrants bool) *StarsHandler {
	return &StarsHandler{store: s, stars: starsEnabled, paid: starsEnabled && paidEnabled, testGrants: starsEnabled && testGrants}
}

// SetOnJoined memasang penyiar anggota baru.
func (h *StarsHandler) SetOnJoined(fn func(groupID, userID string)) { h.onJoined = fn }

// SetOnEscrowRequested memasang pemberi tahu admin untuk permohonan gabung ber-escrow.
func (h *StarsHandler) SetOnEscrowRequested(fn func(ctx context.Context, groupID, userID string, stars int)) {
	h.onEscrowRequested = fn
}

// EnrichPublicSearch mengisi is_paid dan price_stars pada hasil pencarian grup publik dalam 1 batch query (zero N+1).
func (h *StarsHandler) EnrichPublicSearch(ctx context.Context, groups []group.GroupDetails) {
	if !h.PaidGroupsEnabled() || len(groups) == 0 {
		return
	}
	ids := make([]string, len(groups))
	for i := range groups {
		ids[i] = groups[i].ID
	}
	prices, err := h.store.ActivePaidPrices(ctx, ids)
	if err != nil {
		return
	}
	for i := range groups {
		if price, ok := prices[groups[i].ID]; ok {
			groups[i].IsPaid = true
			groups[i].PriceStars = price
		}
	}
}

// EnrichGroupDetails mengisi is_paid, price_stars, dan saldo pemanggil pada pratinjau/detail grup induk.
func (h *StarsHandler) EnrichGroupDetails(ctx context.Context, g *store.GroupDetails, userID string) {
	if !h.PaidGroupsEnabled() || g == nil || g.ParentID != "" {
		return
	}
	paid, err := h.store.ActivePaidGroup(ctx, g.ID)
	if err != nil || paid == nil {
		return
	}
	g.IsPaid = true
	g.PriceStars = paid.PriceStars
	if g.MyRole == "" && userID != "" {
		if w, werr := h.store.Wallet(ctx, g.TenantID, userID); werr == nil && w != nil {
			b := w.Balance
			g.MyBalance = &b
		}
	}
}

// PaidGroupsEnabled dipakai GroupHandler untuk merutekan /paid dan /purchase.
func (h *StarsHandler) PaidGroupsEnabled() bool { return h != nil && h.paid }

func writeStarError(w http.ResponseWriter, err error) {
	type e = map[string]string
	switch {
	case errors.Is(err, store.ErrInsufficientStars):
		writeInviteJSON(w, http.StatusPaymentRequired, e{"error": "Saldo Star tidak cukup", "code": "insufficient_stars"})
	case errors.Is(err, store.ErrPriceChanged):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Harga grup berubah. Muat ulang lalu coba lagi.", "code": "price_changed"})
	case errors.Is(err, store.ErrIdempotencyKeyMissing):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Header Idempotency-Key wajib diisi", "code": "idempotency_key_required"})
	case errors.Is(err, store.ErrNotPaidCreator):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Akun Anda belum terdaftar sebagai mitra kreator", "code": "not_paid_creator"})
	case errors.Is(err, store.ErrCreatorBlocked):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Fitur grup berbayar diblokir pada akun ini", "code": "creator_blocked"})
	case errors.Is(err, store.ErrCreatorNotEligible):
		writeInviteJSON(w, http.StatusForbidden, e{"error": err.Error(), "code": "creator_not_eligible"})
	case errors.Is(err, store.ErrPublicPaidDisabled):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Grup publik berbayar belum aktif", "code": "public_paid_disabled"})
	case errors.Is(err, store.ErrEscrowNotFound):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Escrow Star tidak ditemukan", "code": "escrow_not_found"})
	case errors.Is(err, store.ErrEscrowAlreadyResolved):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Escrow Star sudah diselesaikan", "code": "escrow_already_resolved"})
	case errors.Is(err, store.ErrApprovalRequired):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Grup ini memerlukan persetujuan admin", "code": "approval_required"})
	case errors.Is(err, store.ErrNotGroupCreator):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Hanya pembuat grup yang dapat mengatur harga", "code": "not_group_creator"})
	case errors.Is(err, store.ErrPaidGroupNotPrivate):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Grup berbayar harus privat", "code": "not_private"})
	case errors.Is(err, store.ErrPaidPriceOutOfRange):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Harga di luar rentang yang diizinkan", "code": "price_out_of_range"})
	case errors.Is(err, store.ErrStarsTenant):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Fitur tidak tersedia", "code": "not_available"})
	case errors.Is(err, store.ErrStarLedgerNotFound):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Entri Star tidak ditemukan", "code": "ledger_not_found"})
	case errors.Is(err, store.ErrStarAlreadyRefunded):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Pembayaran ini sudah dikembalikan", "code": "already_refunded"})
	case errors.Is(err, store.ErrEarningAlreadyPaid):
		writeInviteJSON(w, http.StatusConflict, e{"error": err.Error(), "code": "earning_already_paid"})
	case errors.Is(err, store.ErrStarInvalidAmount):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Jumlah Star tidak valid (1-10.000)", "code": "invalid_amount"})
	case errors.Is(err, store.ErrStarReasonRequired):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Alasan wajib diisi", "code": "reason_required"})
	case errors.Is(err, store.ErrStarSettingsInvalid):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Pengaturan Star tidak valid", "code": "settings_invalid"})
	case errors.Is(err, store.ErrUserNotFound):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Pengguna tidak ditemukan", "code": "user_not_found"})
	case errors.Is(err, store.ErrStarsDebt):
		writeInviteJSON(w, http.StatusPaymentRequired, e{"error": "Ada pembelian Star yang dibatalkan. Tambah Star untuk melunasinya dulu.", "code": "stars_debt"})
	case errors.Is(err, store.ErrCreatorAppMessage):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Ceritakan rencana grup Anda (10-500 karakter)", "code": "message_invalid"})
	case errors.Is(err, store.ErrCreatorAppNote):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Catatan maksimal 500 karakter", "code": "note_too_long"})
	case errors.Is(err, store.ErrCreatorAppPending):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Permohonan Anda masih ditinjau", "code": "application_pending"})
	case errors.Is(err, store.ErrAlreadyCreator):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Akun Anda sudah terdaftar sebagai Creator", "code": "already_creator"})
	case errors.Is(err, store.ErrCreatorAppNotFound):
		writeInviteJSON(w, http.StatusNotFound, e{"error": "Permohonan tidak ditemukan", "code": "application_not_found"})
	case errors.Is(err, store.ErrCreatorAppNotPending):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Permohonan ini sudah diputuskan", "code": "application_decided"})
	case errors.Is(err, store.ErrPlayUnknownProduct):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Paket Star tidak dikenal", "code": "unknown_product"})
	case errors.Is(err, store.ErrPlayPurchaseOtherUser), errors.Is(err, playbilling.ErrAccountMismatch):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Pembelian ini bukan milik akun Anda", "code": "purchase_account_mismatch"})
	case errors.Is(err, playbilling.ErrInvalidToken):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Pembelian tidak dikenali Google Play", "code": "invalid_purchase_token"})
	case errors.Is(err, playbilling.ErrProductMismatch):
		writeInviteJSON(w, http.StatusBadRequest, e{"error": "Produk pembelian tidak cocok", "code": "product_mismatch"})
	case errors.Is(err, playbilling.ErrCancelled):
		writeInviteJSON(w, http.StatusConflict, e{"error": "Pembelian ini sudah dibatalkan", "code": "purchase_cancelled"})
	case errors.Is(err, playbilling.ErrTestPurchaseNotAllowed):
		writeInviteJSON(w, http.StatusForbidden, e{"error": "Pembelian uji Google Play tidak diizinkan untuk akun ini", "code": "test_purchase_disabled"})
	case isPlayAPIError(err):
		writeInviteJSON(w, http.StatusBadGateway, e{"error": "Google Play sedang tidak bisa dihubungi. Coba lagi sebentar lagi.", "code": "play_unavailable"})
	default:
		var cd *store.CreatorAppCooldownError
		if errors.As(err, &cd) {
			retry := int(time.Until(cd.RetryAt).Seconds())
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeInviteJSON(w, http.StatusTooManyRequests, map[string]any{
				"error": "Permohonan sebelumnya ditolak. Anda bisa mengajukan lagi nanti.", "code": "reapply_cooldown",
				"retry_at": cd.RetryAt, "retry_after_seconds": retry,
			})
			return
		}
		writeInviteError(w, err) // galat undangan/grup (invite_not_found, group_not_found, ...) atau 500
	}
}

func isPlayAPIError(err error) bool {
	var apiErr *playbilling.APIError
	return errors.As(err, &apiErr)
}

func (h *StarsHandler) claims(w http.ResponseWriter, r *http.Request) (*auth.UserClaims, bool) {
	c, ok := auth.GetUserFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"Unauthorized"}`, http.StatusUnauthorized)
		return nil, false
	}
	return c, true
}

// HandleMe melayani /api/me/stars dan /api/me/stars/received.
func (h *StarsHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	if h == nil || !h.stars {
		http.NotFound(w, r)
		return
	}
	c, ok := h.claims(w, r)
	if !ok {
		return
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == "/api/me/stars/purchases" {
		h.handlePlayPurchase(w, r, c)
		return
	}
	if path == "/api/me/stars/creator-application" {
		h.handleCreatorApplication(w, r, c)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	switch path {
	case "/api/me/stars/packages":
		if h.play == nil {
			http.NotFound(w, r)
			return
		}
		if err := store.RequireStarsTenant(c.TenantID); err != nil {
			writeStarError(w, err)
			return
		}
		pkgs, err := h.play.Packages(r.Context())
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"packages": pkgs, "account_id": playbilling.AccountHash(c.UserID)})
	case "/api/me/stars":
		wallet, err := h.store.Wallet(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, wallet)
	case "/api/me/stars/received":
		isCreator, err := h.store.IsCreator(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		el, err := h.store.CheckCreatorEligibility(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		groups, err := h.store.StarsReceived(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{
			"is_creator":            isCreator || el.Eligible,
			"open_creators_enabled": el.OpenCreatorsMode,
			"eligibility":           el,
			"groups":                groups,
		})
	default:
		http.NotFound(w, r)
	}
}

// handleCreatorApplication melayani GET|POST /api/me/stars/creator-application. Hanya bila grup berbayar menyala:
// tanpa grup berbayar, menjadi Creator tidak ada artinya (404 = tombol disembunyikan).
func (h *StarsHandler) handleCreatorApplication(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if !h.paid {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		st, err := h.store.CreatorApplicationStatus(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, st)
	case http.MethodPost:
		var req struct {
			Message string `json:"message"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return
		}
		st, err := h.store.SubmitCreatorApplication(r.Context(), c.TenantID, c.UserID, req.Message)
		if err != nil {
			writeStarError(w, err)
			return
		}
		if h.notifier != nil {
			h.notifier.Enqueue(notify.Event{Kind: notify.KindCreatorApplication})
		}
		writeInviteJSON(w, http.StatusCreated, st)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// handlePlayPurchase melayani POST /api/me/stars/purchases {product_id, purchase_token}: verifikasi ke Google Play lalu
// kreditkan Star (idempoten per token). 200 credited, 202 pending (pembayaran belum selesai, mis. tunai di gerai).
func (h *StarsHandler) handlePlayPurchase(w http.ResponseWriter, r *http.Request, c *auth.UserClaims) {
	if h.play == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if err := store.RequireStarsTenant(c.TenantID); err != nil {
		writeStarError(w, err)
		return
	}
	var req struct {
		ProductID     string `json:"product_id"`
		PurchaseToken string `json:"purchase_token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
		return
	}
	res, err := h.play.VerifyAndCredit(r.Context(), c.UserID, req.ProductID, req.PurchaseToken)
	if err != nil {
		writeStarError(w, err)
		return
	}
	status := http.StatusOK
	if res.State == playbilling.ResultPending {
		status = http.StatusAccepted
	}
	writeInviteJSON(w, status, res)
}

// HandleGroupPaid melayani GET|PUT /api/groups/{grp_id}/paid (dipanggil GroupHandler).
func (h *StarsHandler) HandleGroupPaid(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, groupID string) {
	switch r.Method {
	case http.MethodGet:
		if err := h.store.RequireGroupPaidViewer(r.Context(), c.TenantID, c.UserID, groupID); err != nil {
			writeStarError(w, err)
			return
		}
		info, err := h.store.PaidGroup(r.Context(), groupID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		isCreator, err := h.store.IsCreator(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		el, err := h.store.CheckCreatorEligibility(r.Context(), c.TenantID, c.UserID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		st, err := h.store.GetSettings(r.Context())
		if err != nil {
			writeStarError(w, err)
			return
		}
		escCount, _ := h.store.ActiveEscrowCountForGroup(r.Context(), groupID)
		writeInviteJSON(w, http.StatusOK, map[string]any{
			"paid":                info,
			"is_creator":          isCreator || el.Eligible,
			"eligibility":         el,
			"price_min":           st.GroupPriceMin,
			"price_max":           el.PriceMax,
			"global_price_max":    st.GroupPriceMax,
			"active_escrow_count": escCount,
		})
	case http.MethodPut:
		var req struct {
			PriceStars int  `json:"price_stars"`
			Enabled    bool `json:"enabled"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return
		}
		info, err := h.store.SetGroupPaid(r.Context(), c.TenantID, c.UserID, groupID, req.PriceStars, req.Enabled)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"paid": info})
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// HandlePurchase melayani POST /api/invites/{token}/purchase (dipanggil GroupHandler).
func (h *StarsHandler) HandlePurchase(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, token string) {
	var req struct {
		ExpectedPrice int `json:"expected_price"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
		return
	}
	res, err := h.store.PurchaseAccess(r.Context(), token, c.UserID, req.ExpectedPrice, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeStarError(w, err)
		return
	}
	h.notifyPurchaseResult(r.Context(), c.UserID, res)
	writeInviteJSON(w, http.StatusOK, res)
}

// HandlePublicPurchase melayani POST /api/groups/{grp_id}/purchase (dipanggil GroupHandler).
func (h *StarsHandler) HandlePublicPurchase(w http.ResponseWriter, r *http.Request, c *auth.UserClaims, groupID string) {
	var req struct {
		ExpectedPrice int `json:"expected_price"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
		return
	}
	res, err := h.store.PurchasePublicGroup(r.Context(), groupID, c.UserID, req.ExpectedPrice, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeStarError(w, err)
		return
	}
	h.notifyPurchaseResult(r.Context(), c.UserID, res)
	writeInviteJSON(w, http.StatusOK, res)
}

func (h *StarsHandler) notifyPurchaseResult(ctx context.Context, userID string, res *store.PurchaseResult) {
	if res == nil {
		return
	}
	if res.Status == store.InviteStatusMember && !res.AlreadyPaid && h.onJoined != nil {
		h.onJoined(res.GroupID, userID)
	}
	if res.Status == store.InviteStatusPending && res.CreatedRequest && h.onEscrowRequested != nil {
		h.onEscrowRequested(ctx, res.GroupID, userID, res.StarsPaid)
	}
}

// ── Admin ─────────────────────────────────────────────────────────────────────

// HandleAdmin melayani /api/admin/stars/... (hanya wuzz_admin; tenant default):
//
//	GET|PUT  /api/admin/stars/settings
//	GET      /api/admin/stars/creators            POST {user, active, note}
//	GET      /api/admin/stars/users/{ref}          saldo + riwayat + pembelian Play (ref = ID atau username)
//	GET      /api/admin/stars/debtors              akun dengan utang Star (Tahap 2b)
//	GET      /api/admin/stars/purchases?state=&include_test=1&limit=  pembelian Play semua pengguna + ringkasan
//	GET      /api/admin/stars/creator-applications?status=pending     permohonan "Daftar menjadi Creator"
//	POST     /api/admin/stars/creator-applications/{id}/decide {approve, note}  setujui (= jadikan mitra) / tolak
//	POST     /api/admin/stars/users/{ref}/test-grant {stars, reason}  header Idempotency-Key (STARS_TEST_GRANTS)
//	POST     /api/admin/stars/refund               {spend_id, reason}
func (h *StarsHandler) HandleAdmin(w http.ResponseWriter, r *http.Request) {
	if h == nil || !h.stars {
		http.NotFound(w, r)
		return
	}
	c, ok := h.claims(w, r)
	if !ok {
		return
	}
	if err := store.RequireStarsTenant(c.TenantID); err != nil {
		writeStarError(w, err)
		return
	}
	if !store.IsAdmin(c.SystemRole) {
		writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": "Khusus admin Wuzz", "code": "admin_only"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/stars"), "/"), "/")
	ctx := r.Context()
	decode := func(v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(v); err != nil {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload tidak valid"})
			return false
		}
		return true
	}
	switch {
	case len(parts) == 1 && parts[0] == "settings" && r.Method == http.MethodGet:
		st, err := h.store.GetSettings(ctx)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"settings": st, "flags": map[string]bool{
			"stars_enabled": h.stars, "paid_groups_enabled": h.paid, "test_grants": h.testGrants, "play_billing": h.play != nil}})
	case len(parts) == 1 && parts[0] == "settings" && r.Method == http.MethodPut:
		var st store.StarSettings
		if !decode(&st) {
			return
		}
		if err := h.store.UpdateSettings(ctx, c.UserID, st); err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"settings": st})
	case len(parts) == 1 && parts[0] == "creators" && r.Method == http.MethodGet:
		list, err := h.store.ListCreators(ctx, c.TenantID)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"creators": list})
	case len(parts) == 1 && parts[0] == "creators" && r.Method == http.MethodPost:
		var req struct {
			User   string `json:"user"`
			Active bool   `json:"active"`
			Note   string `json:"note"`
		}
		if !decode(&req) {
			return
		}
		uid, err := h.store.ResolveUserRef(ctx, req.User)
		if err == nil {
			err = h.store.SetCreator(ctx, c.TenantID, c.UserID, uid, req.Active, req.Note)
		}
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid, "active": req.Active})
	case len(parts) == 2 && parts[0] == "users" && r.Method == http.MethodGet:
		uid, err := h.store.ResolveUserRef(ctx, parts[1])
		if err != nil {
			writeStarError(w, err)
			return
		}
		wallet, err := h.store.Wallet(ctx, c.TenantID, uid)
		if err != nil {
			writeStarError(w, err)
			return
		}
		purchases, err := h.store.PlayPurchasesForUser(ctx, uid, 50)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid, "wallet": wallet, "play_purchases": purchases})
	case len(parts) == 1 && parts[0] == "purchases" && r.Method == http.MethodGet:
		qs := r.URL.Query()
		state := qs.Get("state")
		if state != "" && state != store.PlayStateCredited && state != store.PlayStateVoided {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "state harus credited atau voided", "code": "invalid_state"})
			return
		}
		limit, _ := strconv.Atoi(qs.Get("limit"))
		list, err := h.store.ListPlayPurchases(ctx, state, qs.Get("include_test") == "1", limit)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"purchases": list, "summary": store.SummarizePlayPurchases(list)})
	case len(parts) == 1 && parts[0] == "creator-applications" && r.Method == http.MethodGet:
		status := r.URL.Query().Get("status")
		if status != "" && status != store.CreatorAppPending && status != store.CreatorAppApproved && status != store.CreatorAppRejected {
			writeInviteJSON(w, http.StatusBadRequest, map[string]string{"error": "status tidak dikenal", "code": "invalid_status"})
			return
		}
		list, err := h.store.ListCreatorApplications(ctx, c.TenantID, status, 100)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"applications": list})
	case len(parts) == 3 && parts[0] == "creator-applications" && parts[2] == "decide" && r.Method == http.MethodPost:
		var req struct {
			Approve bool   `json:"approve"`
			Note    string `json:"note"`
		}
		if !decode(&req) {
			return
		}
		app, err := h.store.DecideCreatorApplication(ctx, c.TenantID, c.UserID, parts[1], req.Approve, req.Note)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"application": app})
	case len(parts) == 1 && parts[0] == "debtors" && r.Method == http.MethodGet:
		list, err := h.store.ListDebtors(ctx, 100)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"debtors": list})
	case len(parts) == 3 && parts[0] == "users" && parts[2] == "test-grant" && r.Method == http.MethodPost:
		if !h.testGrants {
			writeInviteJSON(w, http.StatusForbidden, map[string]string{"error": "Kredit uji dimatikan (STARS_TEST_GRANTS)", "code": "test_grants_disabled"})
			return
		}
		var req struct {
			Stars  int    `json:"stars"`
			Reason string `json:"reason"`
		}
		if !decode(&req) {
			return
		}
		uid, err := h.store.ResolveUserRef(ctx, parts[1])
		if err != nil {
			writeStarError(w, err)
			return
		}
		bal, err := h.store.TestGrant(ctx, c.TenantID, c.UserID, uid, req.Stars, req.Reason, r.Header.Get("Idempotency-Key"))
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid, "balance": bal})
	case len(parts) == 2 && parts[0] == "creators" && parts[1] == "block" && r.Method == http.MethodPost:
		var req struct {
			User    string `json:"user"`
			Blocked bool   `json:"blocked"`
			Reason  string `json:"reason"`
		}
		if !decode(&req) {
			return
		}
		uid, err := h.store.ResolveUserRef(ctx, req.User)
		var refunded int
		if err == nil {
			refunded, err = h.store.SetCreatorBlocked(ctx, c.TenantID, c.UserID, uid, req.Blocked, req.Reason)
		}
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid, "blocked": req.Blocked, "refunded_escrows": refunded})
	case len(parts) == 2 && parts[0] == "creators" && parts[1] == "kyc" && r.Method == http.MethodPost:
		var req struct {
			User     string `json:"user"`
			Verified bool   `json:"verified"`
			Note     string `json:"note"`
		}
		if !decode(&req) {
			return
		}
		uid, err := h.store.ResolveUserRef(ctx, req.User)
		if err == nil {
			err = h.store.SetCreatorKYC(ctx, c.TenantID, c.UserID, uid, req.Verified, req.Note)
		}
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid, "kyc_verified": req.Verified})
	case len(parts) == 2 && parts[0] == "creators" && parts[1] == "overrides" && r.Method == http.MethodPost:
		var req struct {
			User              string `json:"user"`
			CustomPriceMax    *int   `json:"custom_price_max"`
			CustomPlatformPct *int   `json:"custom_platform_pct"`
			Note              string `json:"note"`
		}
		if !decode(&req) {
			return
		}
		uid, err := h.store.ResolveUserRef(ctx, req.User)
		if err == nil {
			err = h.store.SetCreatorOverrides(ctx, c.TenantID, c.UserID, uid, req.CustomPriceMax, req.CustomPlatformPct, req.Note)
		}
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"user_id": uid})
	case len(parts) == 1 && parts[0] == "disputes" && r.Method == http.MethodGet:
		list, err := h.store.ListDisputedEarnings(ctx, c.TenantID, 100)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"disputes": list})
	case len(parts) == 3 && parts[0] == "disputes" && parts[2] == "resolve" && r.Method == http.MethodPost:
		var req struct {
			Action string `json:"action"`
			Reason string `json:"reason"`
		}
		if !decode(&req) {
			return
		}
		if err := h.store.ResolveDisputedEarning(ctx, c.TenantID, c.UserID, parts[1], req.Action, req.Reason); err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"resolved": true})
	case len(parts) == 1 && parts[0] == "refund" && r.Method == http.MethodPost:
		var req struct {
			SpendID string `json:"spend_id"`
			Reason  string `json:"reason"`
		}
		if !decode(&req) {
			return
		}
		bal, err := h.store.RefundSpend(ctx, c.TenantID, c.UserID, req.SpendID, req.Reason)
		if err != nil {
			writeStarError(w, err)
			return
		}
		writeInviteJSON(w, http.StatusOK, map[string]any{"balance": bal})
	default:
		writeInviteJSON(w, http.StatusNotFound, map[string]string{"error": "Rute tidak dikenal"})
	}
}

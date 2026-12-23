package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/auth"
)

func TestWave3_HEICMajorBrandAndPublicKeyGate(t *testing.T) {
	validHEIC := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'h', 'e', 'i', 'c', 0, 0, 0, 0}
	if !validateFeedImage(".heic", validHEIC) {
		t.Fatalf("brand HEIC valid harus lolos")
	}
	fakeMP4AsHEIC := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 0, 0}
	if validateFeedImage(".heic", fakeMP4AsHEIC) {
		t.Fatalf("brand ftyp isom tidak boleh lolos sebagai .heic")
	}

	// GetUserPublicKey tanpa JWT menolak lookup username (401) dan ID non-UUID (400).
	h := &ChatHandler{}
	reqUser := httptest.NewRequest(http.MethodGet, "/api/users/public-key?username=alice", nil)
	recUser := httptest.NewRecorder()
	h.GetUserPublicKey(recUser, reqUser)
	if recUser.Code != http.StatusUnauthorized {
		t.Fatalf("public-key ?username= tanpa JWT harus 401, got %d", recUser.Code)
	}

	reqBadID := httptest.NewRequest(http.MethodGet, "/api/users/public-key?id=not-a-uuid", nil)
	recBadID := httptest.NewRecorder()
	h.GetUserPublicKey(recBadID, reqBadID)
	if recBadID.Code != http.StatusBadRequest {
		t.Fatalf("public-key ?id= non-UUID tanpa JWT harus 400, got %d", recBadID.Code)
	}

	// Guard tenant default pada admin global handler.
	rl := &RoleLabelsHandler{}
	nonDefaultClaims := &auth.UserClaims{UserID: "u1", TenantID: "tenant_b", SystemRole: "wuzz_admin"}
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/admin/group-role-labels", nil)
	reqAdmin = reqAdmin.WithContext(auth.SetUserContext(reqAdmin.Context(), nonDefaultClaims))
	recAdmin := httptest.NewRecorder()
	if _, ok := rl.requireAdmin(recAdmin, reqAdmin); ok || recAdmin.Code != http.StatusForbidden {
		t.Fatalf("admin tenant non-default harus 403, ok=%v code=%d", ok, recAdmin.Code)
	}
}

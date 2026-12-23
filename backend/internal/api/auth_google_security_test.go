package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestGoogleSecurity_StepUpBlockedForPasswordAccount(t *testing.T) {
	e := setupGoogleHTTP(t, true)
	if _, err := e.users.Register("bob", "Bob", "password123"); err != nil {
		t.Fatal(err)
	}
	loginResp := e.loginPassword(t, "bob")
	token := loginResp["token"].(string)

	// 1. Opsi 4A default: link without password allowed for legacy APK compatibility
	e.verifier.give("tok-bob-g", "sub-bob-g", 0)
	if w := post(t, e.h.ManageGoogle, http.MethodPost, `{"id_token":"tok-bob-g"}`, token); w.Code != http.StatusOK {
		t.Fatalf("Opsi 4A link tanpa password harus 200, dapat %d %s", w.Code, w.Body.String())
	}

	// 2. Password account MUST NOT use google_id_token for DeleteAccount or ResetPublicKey (HIGH-04)
	if w := post(t, e.h.DeleteAccount, http.MethodDelete, `{"google_id_token":"tok-bob-g"}`, token); w.Code != http.StatusUnauthorized {
		t.Fatalf("DeleteAccount via google_id_token pada akun ber-password harus 401, dapat %d %s", w.Code, w.Body.String())
	}
	validKeyJSON, _ := json.Marshal(generateTestP256JWK(t))
	resetBody := `{"public_key":` + string(validKeyJSON) + `,"device_id":"dev-bob","google_id_token":"tok-bob-g"}`
	if w := post(t, e.h.ResetPublicKey, http.MethodPost, resetBody, token); w.Code != http.StatusUnauthorized {
		t.Fatalf("ResetPublicKey via google_id_token pada akun ber-password harus 401, dapat %d %s", w.Code, w.Body.String())
	}
}

func TestGoogleSecurity_LinkPasswordOption4AAnd4B(t *testing.T) {
	e := setupGoogleHTTP(t, true)
	if _, err := e.users.Register("cara", "Cara", "password123"); err != nil {
		t.Fatal(err)
	}
	token := e.loginPassword(t, "cara")["token"].(string)
	e.verifier.give("tok-cara-g", "sub-cara-g", 0)

	// Wrong optional password is always rejected even in 4A
	if w := post(t, e.h.ManageGoogle, http.MethodPost, `{"id_token":"tok-cara-g","password":"wrong"}`, token); w.Code != http.StatusUnauthorized {
		t.Fatalf("password salah saat link harus 401, dapat %d %s", w.Code, w.Body.String())
	}

	// Enable Opsi 4B flag -> missing password rejected
	e.h.SetRequirePasswordForGoogleLink(true)
	if w := post(t, e.h.ManageGoogle, http.MethodPost, `{"id_token":"tok-cara-g"}`, token); w.Code != http.StatusUnauthorized {
		t.Fatalf("Opsi 4B tanpa password harus 401, dapat %d %s", w.Code, w.Body.String())
	}

	// With correct password -> succeeds in 4B
	if w := post(t, e.h.ManageGoogle, http.MethodPost, `{"id_token":"tok-cara-g","password":"password123"}`, token); w.Code != http.StatusOK {
		t.Fatalf("Opsi 4B dengan password benar harus 200, dapat %d %s", w.Code, w.Body.String())
	}
}

package tenant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/tenant"
	tenantinfra "github.com/bms-del112/wuzz-chat/internal/tenant/infra"
)

func TestValidateAPIKey_RejectsMissingAndInactiveWithoutPanic(t *testing.T) {
	_, db := setupTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	repo := tenantinfra.NewSQLTenantRepository(db, "sqlite")
	svc := tenant.NewTenantService(repo)

	// 1. App ID tidak ditemukan -> ErrAPIKeyNotFound (melewati dummy bcrypt compare)
	if _, err := svc.ValidateAPIKey(ctx, "app_does_not_exist", "sec_wrong"); !errors.Is(err, tenant.ErrAPIKeyNotFound) {
		t.Fatalf("missing app_id: got %v, want ErrAPIKeyNotFound", err)
	}

	// 2. Buat tenant & API key aktif, lalu nonaktifkan API key -> ErrAPIKeyInactive
	tn, err := svc.CreateTenant(ctx, "Sec Tenant", "sec-tenant")
	if err != nil {
		t.Fatalf("CreateTenant: %v", err)
	}
	key, rawSecret, err := svc.CreateAPIKey(ctx, tn.ID, "primary")
	if err != nil {
		t.Fatalf("CreateAPIKey: %v", err)
	}
	if got, err := svc.ValidateAPIKey(ctx, key.AppID, rawSecret); err != nil || got.ID != tn.ID {
		t.Fatalf("valid key harus lolos: tenant=%v err=%v", got, err)
	}
	if _, err := svc.ValidateAPIKey(ctx, key.AppID, "sec_invalid"); err == nil {
		t.Fatalf("secret salah harus ditolak")
	}

	if _, err := db.ExecContext(ctx, "UPDATE tenant_api_keys SET is_active = ? WHERE id = ?", false, key.ID); err != nil {
		t.Fatalf("deactivate api key: %v", err)
	}
	if _, err := svc.ValidateAPIKey(ctx, key.AppID, rawSecret); !errors.Is(err, tenant.ErrAPIKeyInactive) {
		t.Fatalf("inactive api key: got %v, want ErrAPIKeyInactive", err)
	}

	// 3. Tenant non-aktif meski API key aktif -> ErrTenantInactive
	if _, err := db.ExecContext(ctx, "UPDATE tenant_api_keys SET is_active = ? WHERE id = ?", true, key.ID); err != nil {
		t.Fatalf("reactivate api key: %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE tenants SET is_active = ? WHERE id = ?", false, tn.ID); err != nil {
		t.Fatalf("deactivate tenant: %v", err)
	}
	if _, err := svc.ValidateAPIKey(ctx, key.AppID, rawSecret); !errors.Is(err, tenant.ErrTenantInactive) {
		t.Fatalf("inactive tenant: got %v, want ErrTenantInactive", err)
	}
}

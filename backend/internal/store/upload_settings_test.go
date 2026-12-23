package store

import (
	"context"
	"testing"
	"time"
)

func TestUploadSettingsStore_DefaultsCacheValidationAndUsage(t *testing.T) {
	ms, err := NewSQLMessageStore("sqlite", "file:upload_settings_store_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	ctx := context.Background()
	s := NewUploadSettingsStore(ms.DB(), ms.DriverName())

	// 1. Default auto-seed
	got, err := s.Get(ctx)
	if err != nil {
		t.Fatalf("Get default: %v", err)
	}
	if !got.DailyQuotaEnabled || got.DailyMaxFiles != 100 || got.DailyMaxMB != 250 || !got.ExemptAdmin || !got.BlockAPKUploads {
		t.Fatalf("unexpected default settings: %+v", got)
	}

	// 2. Validasi input di luar batas
	bad := *got
	bad.DailyMaxFiles = -1
	if _, err := s.Update(ctx, bad, "admin1"); err == nil {
		t.Fatalf("expected error for negative daily_max_files")
	}
	bad.DailyMaxFiles = 10
	bad.DailyMaxMB = MaxDailyUploadMBLimit + 1
	if _, err := s.Update(ctx, bad, "admin1"); err == nil {
		t.Fatalf("expected error for daily_max_mb above limit")
	}

	// 3. Update + invalidasi cache instan (termasuk mode tanpa batas = 0 / false)
	next := UploadSettings{
		DailyQuotaEnabled: false,
		DailyMaxFiles:     0,
		DailyMaxMB:        0,
		ExemptAdmin:       false,
		BlockAPKUploads:   false,
	}
	updated, err := s.Update(ctx, next, "admin1")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.DailyQuotaEnabled || updated.BlockAPKUploads || updated.UpdatedBy != "admin1" {
		t.Fatalf("unexpected updated settings: %+v", updated)
	}
	reloaded, err := s.Get(ctx)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if reloaded.DailyQuotaEnabled || reloaded.DailyMaxFiles != 0 || reloaded.BlockAPKUploads {
		t.Fatalf("cache was not invalidated: %+v", reloaded)
	}

	// 4. UploadTicketStore RecordSized + GetUserUsageSince + GetGlobalUsageSince
	tickets := NewUploadTicketStore(ms.DB(), ms.DriverName())
	tickets.RecordSized(ctx, "https://media.test/1.jpg", "default", "u1", "feed", 1024)
	tickets.RecordSized(ctx, "https://media.test/2.jpg", "default", "u1", "chat", 2048)
	tickets.RecordSized(ctx, "https://media.test/3.jpg", "default", "u2", "chat", 4096)
	// Tiket lama (> 24 jam) tidak boleh ikut dihitung
	oldTime := time.Now().UTC().Add(-30 * time.Hour)
	_, err = ms.DB().Exec(`INSERT INTO upload_tickets (public_url, tenant_id, user_id, purpose, file_size, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"https://media.test/old.jpg", "default", "u1", "chat", 99999, oldTime)
	if err != nil {
		t.Fatalf("insert old ticket: %v", err)
	}

	since := time.Now().UTC().Add(-24 * time.Hour)
	count, bytes, err := tickets.GetUserUsageSince(ctx, "u1", since)
	if err != nil {
		t.Fatalf("GetUserUsageSince: %v", err)
	}
	if count != 2 || bytes != 3072 {
		t.Fatalf("u1 usage = (%d, %d), want (2, 3072)", count, bytes)
	}

	tf, tb, au, err := tickets.GetGlobalUsageSince(ctx, since)
	if err != nil {
		t.Fatalf("GetGlobalUsageSince: %v", err)
	}
	if tf != 3 || tb != 7168 || au != 2 {
		t.Fatalf("global usage = (%d, %d, %d), want (3, 7168, 2)", tf, tb, au)
	}
}

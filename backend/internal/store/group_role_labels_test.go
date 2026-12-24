package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestGroupRoleLabelStore_MigrateLegacyEnglishLabel(t *testing.T) {
	t.Run("SQLite", func(t *testing.T) {
		testGroupRoleLabelEnglishMigration(t, "sqlite", filepath.Join(t.TempDir(), "legacy.db"))
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		dsn, ok := pgtest.NewDSN(t)
		if !ok {
			t.Skip("PG_TEST_ADMIN_DSN is not set")
		}
		testGroupRoleLabelEnglishMigration(t, "postgres", dsn)
	})
}

func testGroupRoleLabelEnglishMigration(t *testing.T, driver, dsn string) {
	t.Helper()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE group_role_labels (
		role_key VARCHAR(32) PRIMARY KEY,
		display_label VARCHAR(32) NOT NULL,
		badge_variant VARCHAR(16) NOT NULL,
		show_in_chat BOOLEAN NOT NULL,
		sort_order INTEGER NOT NULL,
		metadata TEXT NOT NULL,
		updated_by VARCHAR(64) NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
	INSERT INTO group_role_labels VALUES ('creator', 'Pemilik', 'amber', TRUE, 10, '{}', 'admin', CURRENT_TIMESTAMP);`)
	if err != nil {
		t.Fatal(err)
	}
	ms, err := NewSQLMessageStore(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	s := NewGroupRoleLabelStore(ms.DB(), ms.DriverName())
	ctx := context.Background()
	items, before, err := s.List(ctx)
	if err != nil || len(items) != 3 || items[0].DisplayLabel != "Pemilik" || items[0].DisplayLabelEN != "" {
		t.Fatalf("old labels must survive the migration: %+v (%v)", items, err)
	}
	if err := ms.autoMigrate(); err != nil {
		t.Fatalf("migration must be rerunnable: %v", err)
	}

	labelEN := "  Ow\u202Ener  "
	input := UpsertGroupRoleLabelInput{RoleKey: "creator", DisplayLabel: "Pemilik", DisplayLabelEN: &labelEN, BadgeVariant: "amber", ShowInChat: true, SortOrder: 10}
	if item, err := s.Upsert(ctx, input, "admin"); err != nil || item.DisplayLabelEN != "Owner" {
		t.Fatalf("expected sanitized English label: %+v (%v)", item, err)
	}
	pub, after := s.GetPublicConfig(ctx)
	if pub[0].DisplayLabelEN != "Owner" || before == after {
		t.Fatalf("public config should include the new label and an updated hash: %+v", pub[0])
	}
	input.DisplayLabelEN = nil
	if item, err := s.Upsert(ctx, input, "legacy admin"); err != nil || item.DisplayLabelEN != "Owner" {
		t.Fatalf("an omitted English label must be retained: %+v (%v)", item, err)
	}
	labelEN = strings.Repeat("é", MaxGroupRoleLabelLength+1)
	input.DisplayLabelEN = &labelEN
	if _, err := s.Upsert(ctx, input, "admin"); !errors.Is(err, ErrInvalidRoleLabelEN) {
		t.Fatalf("expected rune limit validation, got %v", err)
	}
	labelEN = "   "
	if item, err := s.Upsert(ctx, input, "admin"); err != nil || item.DisplayLabelEN != "" {
		t.Fatalf("a blank English label should clear the translation: %+v (%v)", item, err)
	}
	pub, after = s.GetPublicConfig(ctx)
	if pub[0].DisplayLabelEN != "" || pub[0].DisplayLabel != "Pemilik" || before != after {
		t.Fatalf("expected the original fallback and config hash after clearing: %+v", pub[0])
	}
}

func TestGroupRoleLabelStore_CRUDValidationAndCache(t *testing.T) {
	ms, err := NewSQLMessageStore("sqlite", "file:role_labels_test?mode=memory&cache=shared")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer ms.Close()

	s := NewGroupRoleLabelStore(ms.DB(), ms.DriverName())
	ctx := context.Background()

	// 1. Default seed: creator = "Creator", admin = "Admin", member = "Anggota" (show_in_chat=false)
	items, ver1, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 3 || ver1 == "" {
		t.Fatalf("expected 3 default roles and non-empty version, got %d (%q)", len(items), ver1)
	}
	if items[0].RoleKey != "creator" || items[0].DisplayLabel != "Creator" || items[0].BadgeVariant != "amber" || !items[0].ShowInChat || !items[0].IsCore {
		t.Fatalf("unexpected creator default: %+v", items[0])
	}
	if items[1].RoleKey != "admin" || items[1].DisplayLabel != "Admin" || items[1].BadgeVariant != "blue" {
		t.Fatalf("unexpected admin default: %+v", items[1])
	}
	if items[2].RoleKey != "member" || items[2].ShowInChat {
		t.Fatalf("unexpected member default: %+v", items[2])
	}

	// 2. Edit creator -> "Pemilik" + instant cache invalidation + version change
	updated, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{
		RoleKey:      "creator",
		DisplayLabel: "  Pemilik\u202E  Grup ",
		BadgeVariant: "emerald",
		ShowInChat:   true,
		SortOrder:    5,
		Metadata:     json.RawMessage(`{"icon":"crown"}`),
	}, "admin_1")
	if err != nil {
		t.Fatalf("Upsert creator: %v", err)
	}
	if updated.DisplayLabel != "Pemilik Grup" || updated.BadgeVariant != "emerald" || !updated.IsCore {
		t.Fatalf("sanitization/update mismatch: %+v", updated)
	}

	// EnsureDefaults must NEVER overwrite admin's edit
	if err := s.EnsureDefaults(ctx); err != nil {
		t.Fatalf("EnsureDefaults idempotent: %v", err)
	}
	items2, ver2, err := s.List(ctx)
	if err != nil {
		t.Fatalf("List after edit: %v", err)
	}
	if ver2 == ver1 || items2[0].DisplayLabel != "Pemilik Grup" {
		t.Fatalf("expected updated label & new version, got %+v (ver %q vs %q)", items2[0], ver2, ver1)
	}

	// 3. Tambah custom role baru ("moderator") & hapus kembali
	mod, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{
		RoleKey:      "moderator",
		DisplayLabel: "Moderator",
		BadgeVariant: "purple",
		ShowInChat:   true,
		SortOrder:    30,
	}, "admin_1")
	if err != nil || mod.IsCore {
		t.Fatalf("Upsert custom role failed: mod=%+v err=%v", mod, err)
	}
	if err := s.Delete(ctx, "moderator"); err != nil {
		t.Fatalf("Delete custom role: %v", err)
	}

	// 4. Role inti tidak boleh dihapus
	if err := s.Delete(ctx, "creator"); !errors.Is(err, ErrCoreRoleProtected) {
		t.Fatalf("expected ErrCoreRoleProtected, got %v", err)
	}

	// 5. Validasi ketat input buruk
	if _, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{RoleKey: "Bad Key!", DisplayLabel: "X", BadgeVariant: "blue"}, "a"); !errors.Is(err, ErrInvalidRoleKey) {
		t.Fatalf("expected ErrInvalidRoleKey, got %v", err)
	}
	if _, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{RoleKey: "vip", DisplayLabel: "VIP", BadgeVariant: "#ff0000"}, "a"); !errors.Is(err, ErrInvalidBadgeVariant) {
		t.Fatalf("expected ErrInvalidBadgeVariant for raw hex, got %v", err)
	}
	if _, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{RoleKey: "vip", DisplayLabel: "VIP", BadgeVariant: "purple", Metadata: json.RawMessage(`["not-object"]`)}, "a"); !errors.Is(err, ErrInvalidRoleMetadata) {
		t.Fatalf("expected ErrInvalidRoleMetadata, got %v", err)
	}

	// 6. Batas MaxGroupRoleLabels (30)
	for i := 0; i < MaxGroupRoleLabels-3; i++ {
		if _, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{
			RoleKey:      fmt.Sprintf("role_%02d", i),
			DisplayLabel: fmt.Sprintf("Role %02d", i),
			BadgeVariant: "slate",
			ShowInChat:   true,
		}, "admin_1"); err != nil {
			t.Fatalf("seed role_%02d: %v", i, err)
		}
	}
	if _, err := s.Upsert(ctx, UpsertGroupRoleLabelInput{
		RoleKey:      "role_overflow",
		DisplayLabel: "Overflow",
		BadgeVariant: "slate",
		ShowInChat:   true,
	}, "admin_1"); !errors.Is(err, ErrGroupRoleLimitReached) {
		t.Fatalf("expected ErrGroupRoleLimitReached, got %v", err)
	}
}

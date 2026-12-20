package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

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

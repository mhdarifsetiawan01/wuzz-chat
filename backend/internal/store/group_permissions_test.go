package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestGroupPermissions_DefaultsUpdateAndAdminOverride(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "gperm")

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	mk := func(u string) string {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr.ID
	}
	creatorID := mk("gp_creator")
	adminID := mk("gp_admin")
	memberID := mk("gp_member")

	pubGrp, err := gs.CreateGroup("Grup Publik", "", "", creatorID, "pub1", true, []string{adminID, memberID})
	if err != nil {
		t.Fatalf("create public group: %v", err)
	}
	if err := gs.UpdateMemberRole(pubGrp.ID, creatorID, adminID, "admin"); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
	privGrp, err := gs.CreateGroup("Grup Privat", "", "", creatorID, "", false, []string{memberID})
	if err != nil {
		t.Fatalf("create private group: %v", err)
	}

	// Default tanpa baris: publik=false, privat=true
	pPub, err := ps.Get(ctx, pubGrp.ID)
	if err != nil || pPub.RequireApproval {
		t.Fatalf("publik harus default require_approval=false, got=%+v err=%v", pPub, err)
	}
	if !pPub.Member.SendMessages || !pPub.Member.SendMedia || pPub.Member.InviteMembers {
		t.Fatalf("default member permissions salah: %+v", pPub.Member)
	}
	if pPub.DefaultAdmin.SellPaidMedia {
		t.Fatalf("default admin tidak boleh sell_paid_media=true")
	}

	pPriv, err := ps.Get(ctx, privGrp.ID)
	if err != nil || !pPriv.RequireApproval {
		t.Fatalf("privat harus default require_approval=true, got=%+v err=%v", pPriv, err)
	}

	// Member tidak boleh ubah permission
	tr := true
	if _, err := ps.Update(ctx, pubGrp.ID, memberID, store.GroupPermissionsPatch{RequireApproval: &tr}); !errors.Is(err, store.ErrGroupPermForbidden) {
		t.Fatalf("member harus ditolak, got: %v", err)
	}

	// Admin tidak boleh ubah default_admin_permissions
	admPatch := store.DefaultAdminPermissions()
	admPatch.SellPaidMedia = true
	if _, err := ps.Update(ctx, pubGrp.ID, adminID, store.GroupPermissionsPatch{DefaultAdmin: &admPatch}); !errors.Is(err, store.ErrGroupPermCreator) {
		t.Fatalf("admin mengubah default_admin harus ditolak, got: %v", err)
	}

	// Admin boleh ubah require_approval (punya edit_info default=true)
	upd, err := ps.Update(ctx, pubGrp.ID, adminID, store.GroupPermissionsPatch{RequireApproval: &tr})
	if err != nil || !upd.RequireApproval {
		t.Fatalf("admin gagal ubah require_approval: %+v err=%v", upd, err)
	}

	// Creator override admin: cabut edit_info
	noEdit := store.DefaultAdminPermissions()
	noEdit.EditInfo = false
	if err := ps.SetAdminOverride(ctx, pubGrp.ID, creatorID, adminID, &noEdit); err != nil {
		t.Fatalf("set override: %v", err)
	}
	fl := false
	if _, err := ps.Update(ctx, pubGrp.ID, adminID, store.GroupPermissionsPatch{RequireApproval: &fl}); !errors.Is(err, store.ErrGroupPermForbidden) {
		t.Fatalf("admin tanpa edit_info harus ditolak, got: %v", err)
	}

	// Creator selalu bypass hak penuh
	role, effCreator, err := ps.EffectiveAdminPermissions(ctx, pubGrp.ID, creatorID)
	if err != nil || role != "creator" || !effCreator.SellPaidMedia || !effCreator.EditInfo {
		t.Fatalf("creator harus selalu hak penuh, got role=%s eff=%+v err=%v", role, effCreator, err)
	}
}

func TestGroupPermissions_LegacyPaidPrivateGroupConsistency(t *testing.T) {
	f, _ := setupStars(t, "legacy_paid_consistency")
	ctx := t.Context()
	perms := store.NewGroupPermissionStore(f.ms.DB(), f.ms.DriverName())

	// f.groupID adalah grup privat berbayar aktif TANPA baris di group_permissions (seperti grup lama di produksi).
	if _, err := f.stars.SetGroupPaid(ctx, "default", f.creator, f.groupID, 50, true); err != nil {
		t.Fatalf("set group paid: %v", err)
	}
	link, err := f.inv.CreateOrReset(ctx, f.groupID, f.creator, true)
	if err != nil || link.Mode != store.InviteModePaid {
		t.Fatalf("tautan awal grup berbayar lama harus mode=paid, got=%+v err=%v", link, err)
	}

	// 1. GroupPermissionStore.Get dan SQLGroupStore.GetGroupDetails wajib konsisten: require_approval=false!
	p, err := perms.Get(ctx, f.groupID)
	if err != nil || p.RequireApproval {
		t.Fatalf("GroupPermissionStore.Get grup berbayar lama harus require_approval=false, got=%+v err=%v", p, err)
	}
	det, err := f.gs.GetGroupDetails(f.groupID, f.creator)
	if err != nil || det.RequireApproval {
		t.Fatalf("GetGroupDetails grup berbayar lama harus require_approval=false, got=%+v err=%v", det, err)
	}

	// 2. Saat creator menyalakan require_approval=true secara eksplisit, ketiga sumber + GetActive langsung berubah ke escrow/paid_approval!
	tr := true
	if _, err := perms.Update(ctx, f.groupID, f.creator, store.GroupPermissionsPatch{RequireApproval: &tr}); err != nil {
		t.Fatalf("update require_approval=true: %v", err)
	}
	det2, err := f.gs.GetGroupDetails(f.groupID, f.creator)
	if err != nil || !det2.RequireApproval {
		t.Fatalf("GetGroupDetails setelah require_approval=true harus true, got=%+v err=%v", det2, err)
	}
	activeLink, err := f.inv.GetActive(ctx, f.groupID, f.creator)
	if err != nil || activeLink == nil || activeLink.Mode != store.InviteModePaidApproval {
		t.Fatalf("InviteLinkStore.GetActive setelah require_approval=true harus mode=paid_approval tanpa reset link, got=%+v err=%v", activeLink, err)
	}
}

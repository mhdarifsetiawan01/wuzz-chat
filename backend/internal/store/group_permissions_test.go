package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestGroupPermissions_SlowModeValidationAndMuteRBAC(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "gperm_mute")
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ps.SetNowFunc(func() time.Time { return now })

	mk := func(u string) string {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr.ID
	}
	creatorID := mk("gm_creator")
	adminID := mk("gm_admin")
	admin2ID := mk("gm_admin2")
	memberID := mk("gm_member")

	grp, err := gs.CreateGroup("Grup Moderasi", "", "", creatorID, "modgrp1", true, []string{adminID, admin2ID, memberID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	_ = gs.UpdateMemberRole(grp.ID, creatorID, adminID, "admin")
	_ = gs.UpdateMemberRole(grp.ID, creatorID, admin2ID, "admin")

	// 1. Default field baru: send_links=true, slow_mode_seconds=0, mute_members=true, delete_messages=true
	p0, err := ps.Get(ctx, grp.ID)
	if err != nil || !p0.Member.SendLinks || p0.Member.SlowModeSeconds != 0 || !p0.DefaultAdmin.MuteMembers || !p0.DefaultAdmin.DeleteMessages {
		t.Fatalf("default field baru salah: %+v err=%v", p0, err)
	}

	// 2. Validasi slow_mode_seconds: tolak nilai luar allowlist
	badMember := p0.Member
	badMember.SlowModeSeconds = 15
	if _, err := ps.Update(ctx, grp.ID, creatorID, store.GroupPermissionsPatch{Member: &badMember}); !errors.Is(err, store.ErrInvalidSlowMode) {
		t.Fatalf("slow_mode=15 harus ditolak ErrInvalidSlowMode, got=%v", err)
	}
	goodMember := p0.Member
	goodMember.SlowModeSeconds = 30
	goodMember.SendLinks = false
	upd, err := ps.Update(ctx, grp.ID, creatorID, store.GroupPermissionsPatch{Member: &goodMember})
	if err != nil || upd.Member.SlowModeSeconds != 30 || upd.Member.SendLinks {
		t.Fatalf("update slow_mode=30 & send_links=false gagal: %+v err=%v", upd, err)
	}

	// 3. Mute diri sendiri ditolak
	if _, err := ps.MuteMember(ctx, grp.ID, creatorID, creatorID, "15m", ""); !errors.Is(err, store.ErrCannotMuteSelf) {
		t.Fatalf("mute diri sendiri harus ditolak, got=%v", err)
	}

	// 4. Admin tidak boleh mute creator atau sesama admin
	if _, err := ps.MuteMember(ctx, grp.ID, adminID, creatorID, "15m", ""); !errors.Is(err, store.ErrGroupPermForbidden) {
		t.Fatalf("admin mute creator harus ditolak, got=%v", err)
	}
	if _, err := ps.MuteMember(ctx, grp.ID, adminID, admin2ID, "15m", ""); !errors.Is(err, store.ErrGroupPermForbidden) {
		t.Fatalf("admin mute admin lain harus ditolak, got=%v", err)
	}

	// 5. Durasi tidak valid ditolak
	if _, err := ps.MuteMember(ctx, grp.ID, adminID, memberID, "99h", ""); !errors.Is(err, store.ErrInvalidMuteDuration) {
		t.Fatalf("durasi 99h harus ditolak, got=%v", err)
	}

	// 6. Admin boleh mute member 15m + sanitasi bidi reason
	st, err := ps.MuteMember(ctx, grp.ID, adminID, memberID, "15m", "Spam \u202elink")
	if err != nil || !st.IsMuted || st.IsPermanent || st.Reason != "Spam link" {
		t.Fatalf("admin mute member gagal: %+v err=%v", st, err)
	}

	// 7. Cek GetMemberMuteStatus sebelum & sesudah kedaluwarsa
	got, err := ps.GetMemberMuteStatus(ctx, grp.ID, memberID)
	if err != nil || !got.IsMuted || got.IsPermanent {
		t.Fatalf("status mute aktif salah: %+v err=%v", got, err)
	}
	now = now.Add(16 * time.Minute)
	gotExp, err := ps.GetMemberMuteStatus(ctx, grp.ID, memberID)
	if err != nil || gotExp.IsMuted {
		t.Fatalf("status mute setelah 16m harus expired, got=%+v err=%v", gotExp, err)
	}

	// 8. Creator boleh mute admin permanen + GetGroupMembers & GetGroupDetails menampilkan status mute
	stPerm, err := ps.MuteMember(ctx, grp.ID, creatorID, admin2ID, "permanent", "Langgar aturan")
	if err != nil || !stPerm.IsMuted || !stPerm.IsPermanent {
		t.Fatalf("creator mute admin permanen gagal: %+v err=%v", stPerm, err)
	}
	det, err := gs.GetGroupDetails(grp.ID, admin2ID)
	if err != nil || !det.MyIsMuted || !det.MyIsMutedPerm || det.MemberPermissions == nil || det.MemberPermissions.SlowModeSeconds != 30 {
		t.Fatalf("GetGroupDetails enrichment salah: %+v err=%v", det, err)
	}
	members, err := gs.GetGroupMembers(grp.ID)
	if err != nil {
		t.Fatalf("GetGroupMembers: %v", err)
	}
	foundMuted := false
	for _, m := range members {
		if m.UserID == admin2ID && m.IsMuted && m.IsMutedPermanent && m.MuteReason == "Langgar aturan" {
			foundMuted = true
		}
	}
	if !foundMuted {
		t.Fatalf("GetGroupMembers tidak menyertakan status mute admin2: %+v", members)
	}

	// 9. Override admin mute_members=false -> ditolak mute & unmute
	noMute := store.DefaultAdminPermissions()
	noMute.MuteMembers = false
	if err := ps.SetAdminOverride(ctx, grp.ID, creatorID, adminID, &noMute); err != nil {
		t.Fatalf("set override: %v", err)
	}
	if _, err := ps.MuteMember(ctx, grp.ID, adminID, memberID, "1h", ""); !errors.Is(err, store.ErrGroupPermForbidden) {
		t.Fatalf("admin tanpa mute_members harus ditolak, got=%v", err)
	}

	// 10. Creator unmute admin2
	if err := ps.UnmuteMember(ctx, grp.ID, creatorID, admin2ID); err != nil {
		t.Fatalf("unmute admin2 gagal: %v", err)
	}
	gotUnmuted, err := ps.GetMemberMuteStatus(ctx, grp.ID, admin2ID)
	if err != nil || gotUnmuted.IsMuted {
		t.Fatalf("setelah unmute harus tidak muted, got=%+v err=%v", gotUnmuted, err)
	}
}

func TestGroupPermissions_StartVoiceRoomDefaultOnAndToggle(t *testing.T) {
	ctx := context.Background()
	ms := openMessageStore(t, "gperm_voice")
	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	creator, _ := us.Register("gv_creator", "Creator", "password123")
	grp, err := gs.CreateGroup("Grup Voice Perm", "", "", creator.ID, "gv1", true, nil)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}

	p0, err := ps.Get(ctx, grp.ID)
	if err != nil || !p0.Member.StartVoiceRoom || !p0.DefaultAdmin.StartVoiceRoom {
		t.Fatalf("member_permissions & default_admin_permissions.start_voice_room harus default true, got=%+v err=%v", p0, err)
	}

	memPatch := p0.Member
	memPatch.StartVoiceRoom = false
	p1, err := ps.Update(ctx, grp.ID, creator.ID, store.GroupPermissionsPatch{Member: &memPatch})
	if err != nil || p1.Member.StartVoiceRoom {
		t.Fatalf("gagal menonaktifkan member_permissions.start_voice_room: %+v err=%v", p1, err)
	}

	// Sakelar dinamis dari voice_room_settings harus memengaruhi grup baru yang belum punya override.
	vs := store.NewVoiceStore(ms.DB(), ms.DriverName(), nil)
	cfg := store.DefaultVoiceSettings()
	cfg.DefaultMemberStartVoiceRoom = false
	cfg.DefaultAdminStartVoiceRoom = false
	if err := vs.UpdateSettings(ctx, cfg); err != nil {
		t.Fatalf("update voice settings: %v", err)
	}

	grp2, err := gs.CreateGroup("Grup Voice Dynamic Off", "", "", creator.ID, "gv2", true, nil)
	if err != nil {
		t.Fatalf("create group 2: %v", err)
	}
	p2, err := ps.Get(ctx, grp2.ID)
	if err != nil || p2.Member.StartVoiceRoom || p2.DefaultAdmin.StartVoiceRoom {
		t.Fatalf("grup baru harus mengikuti sakelar dinamis OFF dari voice_room_settings, got=%+v err=%v", p2, err)
	}
}

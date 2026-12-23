package ws

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestContainsLink(t *testing.T) {
	positives := []string{
		"cek https://example.com/promo",
		"kunjungi http://spam.id sekarang",
		"buka www.toko.co.id",
		"gabung t.me/spamgroup",
		"kunjungi promo.xyz segera",
	}
	for _, s := range positives {
		if !ContainsLink(s) {
			t.Fatalf("ContainsLink(%q) harus true", s)
		}
	}
	negatives := []string{
		"Halo semua apa kabar?",
		"Versi 1.48.0 sudah siap",
		"e2ee:v1:https://ciphertext.example.com",
		"",
	}
	for _, s := range negatives {
		if ContainsLink(s) {
			t.Fatalf("ContainsLink(%q) harus false", s)
		}
	}
}

func TestGroupModeration_EnforcementScopeAndSlowMode(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "ws_mod.db")
	ms, err := store.NewSQLMessageStore("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	ps := store.NewGroupPermissionStore(ms.DB(), ms.DriverName())

	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	ps.SetNowFunc(func() time.Time { return now })

	checker := NewStoreGroupModerationChecker(ps)
	checker.SetNowFunc(func() time.Time { return now })

	mk := func(u string) string {
		usr, err := us.Register(u, u, "password123")
		if err != nil {
			t.Fatalf("register %s: %v", u, err)
		}
		return usr.ID
	}
	creatorID := mk("wsm_creator")
	adminID := mk("wsm_admin")
	memberID := mk("wsm_member")

	grp, err := gs.CreateGroup("Grup WS", "", "", creatorID, "wsmgrp1", true, []string{adminID, memberID})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	_ = gs.UpdateMemberRole(grp.ID, creatorID, adminID, "admin")
	sub, err := gs.CreateSubGroup(grp.ID, "Topik 1", "", creatorID, "7d", true)
	if err != nil {
		t.Fatalf("create subgroup: %v", err)
	}

	// 1. Mode hanya admin (send_messages=false): member ditolak di grp_, tetapi BOLEH di sub_, dan admin bebas di grp_
	mp := store.DefaultMemberPermissions()
	mp.SendMessages = false
	if _, err := ps.Update(ctx, grp.ID, creatorID, store.GroupPermissionsPatch{Member: &mp}); err != nil {
		t.Fatalf("update send_messages=false: %v", err)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "halo", ""); ok || code != "send_messages_disabled" {
		t.Fatalf("member di grp_ harus ditolak send_messages_disabled, got ok=%v code=%s", ok, code)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, adminID, "halo admin", ""); !ok {
		t.Fatalf("admin di grp_ harus tetap boleh kirim pesan, got code=%s", code)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, sub.ID, memberID, "diskusi forum", ""); !ok {
		t.Fatalf("member di sub_ harus tetap boleh kirim pesan saat grp_ mode pengumuman, got code=%s", code)
	}

	// 2. Aktifkan send_messages=true, matikan send_media & send_links, slow_mode=30s
	mp.SendMessages = true
	mp.SendMedia = false
	mp.SendLinks = false
	mp.SlowModeSeconds = 30
	if _, err := ps.Update(ctx, grp.ID, creatorID, store.GroupPermissionsPatch{Member: &mp}); err != nil {
		t.Fatalf("update member perms: %v", err)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "", "https://media.wuzzhub.id/a.jpg"); ok || code != "send_media_disabled" {
		t.Fatalf("media harus ditolak send_media_disabled, got ok=%v code=%s", ok, code)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "cek https://spam.com", ""); ok || code != "send_links_disabled" {
		t.Fatalf("link harus ditolak send_links_disabled, got ok=%v code=%s", ok, code)
	}
	if ok, _ := checker.CheckGroupEditPermission(ctx, grp.ID, memberID, "edit https://spam.com"); ok {
		t.Fatalf("edit dengan link saat send_links=false harus ditolak")
	}

	// Pesan pertama lolos slow mode; pesan kedua 10 detik kemudian ditolak; 31 detik kemudian lolos
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "pesan 1", ""); !ok {
		t.Fatalf("pesan pertama harus lolos slow mode, got code=%s", code)
	}
	now = now.Add(10 * time.Second)
	if ok, code, _, retry := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "pesan 2", ""); ok || code != "slow_mode_active" || retry < 19 {
		t.Fatalf("pesan kedua 10s harus ditolak slow_mode_active, got ok=%v code=%s retry=%d", ok, code, retry)
	}
	now = now.Add(21 * time.Second)
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "pesan 3", ""); !ok {
		t.Fatalf("pesan ketiga setelah 31s harus lolos slow mode, got code=%s", code)
	}

	// 3. Mute member: ditolak di grp_ DAN di sub_
	if _, err := ps.MuteMember(ctx, grp.ID, adminID, memberID, "15m", "Spam"); err != nil {
		t.Fatalf("mute member: %v", err)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, grp.ID, memberID, "halo", ""); ok || code != "member_muted" {
		t.Fatalf("muted member di grp_ harus ditolak member_muted, got ok=%v code=%s", ok, code)
	}
	if ok, code, _, _ := checker.CheckGroupSendPermission(ctx, sub.ID, memberID, "kabur ke forum", ""); ok || code != "member_muted" {
		t.Fatalf("muted member di sub_ harus ditolak member_muted, got ok=%v code=%s", ok, code)
	}
	if ok, _ := checker.CheckGroupEditPermission(ctx, sub.ID, memberID, "edit saat mute"); ok {
		t.Fatalf("muted member di sub_ harus ditolak edit")
	}
}

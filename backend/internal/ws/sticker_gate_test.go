package ws

import (
	"context"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/entitlement"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestWSStickerGate_ProEnforcementAndCanonicalURL(t *testing.T) {
	sqlMS, err := store.NewSQLMessageStore("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("NewSQLMessageStore: %v", err)
	}
	defer func() { _ = sqlMS.Close() }()

	ss := store.NewSQLStickerStore(sqlMS.DB(), sqlMS.DriverName())
	es := store.NewSQLEntitlementStore(sqlMS.DB(), sqlMS.DriverName())
	ctx := context.Background()
	now := time.Now().UTC()

	for _, u := range []struct{ id, name string }{
		{"usr_free", "FreeUser"},
		{"usr_pro", "ProUser"},
	} {
		if _, err := sqlMS.DB().Exec(`INSERT INTO users (id, tenant_id, username, display_name, password_hash, created_at) VALUES (?, 'default', ?, ?, 'h', ?)`, u.id, u.name, u.name, now); err != nil {
			t.Fatalf("insert user %s: %v", u.id, err)
		}
	}
	if _, err := es.SetEntitlement(ctx, store.SetEntitlementInput{
		TenantID: "default",
		ActorID:  "admin_1",
		UserID:   "usr_pro",
		Plan:     entitlement.PlanPro,
		Source:   "admin_grant",
	}); err != nil {
		t.Fatalf("SetEntitlement: %v", err)
	}

	freePack, err := ss.CreatePack(ctx, store.CreateStickerPackInput{
		Slug:       "free-pack",
		Name:       "Free Pack",
		AccessTier: store.TierFree,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack free: %v", err)
	}
	freeStk, err := ss.AddStickerItem(ctx, store.AddStickerItemInput{
		PackID:   freePack.ID,
		ImageURL: "https://media.wuzzhub.id/stickers/free/canonical.webp",
		MimeType: "image/webp",
		Width:    512,
		Height:   512,
		FileSize: 4200,
	})
	if err != nil {
		t.Fatalf("AddStickerItem free: %v", err)
	}

	proPack, err := ss.CreatePack(ctx, store.CreateStickerPackInput{
		Slug:       "pro-pack",
		Name:       "Pro Pack",
		AccessTier: store.TierPro,
		IsActive:   true,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack pro: %v", err)
	}
	proStk, err := ss.AddStickerItem(ctx, store.AddStickerItemInput{
		PackID:   proPack.ID,
		ImageURL: "https://media.wuzzhub.id/stickers/pro/canonical.webp",
		MimeType: "image/webp",
		Width:    512,
		Height:   512,
		FileSize: 8400,
	})
	if err != nil {
		t.Fatalf("AddStickerItem pro: %v", err)
	}

	draftPack, err := ss.CreatePack(ctx, store.CreateStickerPackInput{
		Slug:       "draft-pack",
		Name:       "Draft Pack",
		AccessTier: store.TierFree,
		IsActive:   false,
		CreatedBy:  "admin_1",
	})
	if err != nil {
		t.Fatalf("CreatePack draft: %v", err)
	}
	draftStk, err := ss.AddStickerItem(ctx, store.AddStickerItemInput{
		PackID:   draftPack.ID,
		ImageURL: "https://media.wuzzhub.id/stickers/draft/canonical.webp",
		MimeType: "image/webp",
		Width:    512,
		Height:   512,
		FileSize: 1200,
	})
	if err != nil {
		t.Fatalf("AddStickerItem draft: %v", err)
	}

	memMS := store.NewMemoryMessageStore()
	h := NewHub(store.NewMemoryClientStore(), memMS)
	h.SetRoomAuth(&stubRoomAuth{members: map[string][]string{"dm_1": {"usr_free", "usr_pro"}}})
	h.SetStickerGate(NewStoreStickerGate(ss, es))

	freeClient := newTypingTestClient(h, "usr_free", "default", "FreeUser")
	proClient := newTypingTestClient(h, "usr_pro", "default", "ProUser")
	h.Register(freeClient)
	h.Register(proClient)
	freeClient.onJoin(Message{Type: TypeJoin, Room: "dm_1"})
	proClient.onJoin(Message{Type: TypeJoin, Room: "dm_1"})
	drainClient := func(c *Client) []Message {
		var out []Message
		for len(c.send) > 0 {
			out = append(out, <-c.send)
		}
		return out
	}
	drainClient(freeClient)
	drainClient(proClient)

	// 1. Free user sends Free sticker with spoofed URL/content -> canonical URL & "[Stiker]" enforced.
	freeClient.onMessage(Message{
		Type:      TypeMessage,
		Room:      "dm_1",
		RequestID: "req_free_ok",
		MediaType: "sticker",
		FileName:  freeStk.ID,
		MediaURL:  "https://evil.example/spoof.webp",
		Content:   "spoofed text",
	})
	freeClient.onMessage(Message{
		Type:        TypeMessage,
		Room:        "dm_1",
		RequestID:   "req_pro_denied",
		MediaType:   "sticker",
		FileName:    proStk.ID,
		MediaURL:    proStk.ImageURL,
		IsForwarded: true,
	})
	freeClient.onMessage(Message{
		Type:      TypeMessage,
		Room:      "dm_1",
		RequestID: "req_draft_denied",
		MediaType: "sticker",
		FileName:  draftStk.ID,
		MediaURL:  draftStk.ImageURL,
	})

	msgs := drainClient(freeClient)
	var gotProCode, gotProAck, gotDraftAck bool
	for _, m := range msgs {
		if m.Type == TypeSystem && m.Code == "STICKER_PRO_REQUIRED" {
			gotProCode = true
		}
		if m.Type == TypeAck && m.RequestID == "req_pro_denied" && m.Status == "error" && m.Content == "STICKER_PRO_REQUIRED" {
			gotProAck = true
		}
		if m.Type == TypeAck && m.RequestID == "req_draft_denied" && m.Status == "error" {
			gotDraftAck = true
		}
	}
	if !gotProCode || !gotProAck {
		t.Fatalf("expected STICKER_PRO_REQUIRED error & ack for free user sending PRO sticker, got: %+v", msgs)
	}
	if !gotDraftAck {
		t.Fatalf("expected draft sticker to be rejected")
	}

	// 2. PRO user sends PRO sticker -> succeeds and persisted with canonical values.
	proClient.onMessage(Message{
		Type:      TypeMessage,
		Room:      "dm_1",
		RequestID: "req_pro_ok",
		MediaType: "sticker",
		FileName:  proStk.ID,
		MediaURL:  proStk.ImageURL,
		Content:   "[Stiker]",
	})
	proMsgs := drainClient(proClient)
	var gotProOK bool
	for _, m := range proMsgs {
		if m.Type == TypeAck && m.RequestID == "req_pro_ok" && m.Status == "ok" {
			gotProOK = true
		}
	}
	if !gotProOK {
		t.Fatalf("expected ok ack for PRO user sending PRO sticker")
	}

	history, _ := memMS.GetRoomHistory("dm_1", 50)
	if len(history) != 2 {
		t.Fatalf("expected 2 persisted messages (free sticker + pro sticker), got %d", len(history))
	}
	if history[0].MediaURL != freeStk.ImageURL || history[0].Content != "[Stiker]" || history[0].MediaType != "sticker" {
		t.Fatalf("unexpected free sticker persisted record: %+v", history[0])
	}
	if history[1].MediaURL != proStk.ImageURL || history[1].FileName != proStk.ID || history[1].MediaType != "sticker" {
		t.Fatalf("unexpected pro sticker persisted record: %+v", history[1])
	}
}

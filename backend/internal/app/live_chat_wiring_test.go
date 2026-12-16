package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
	"github.com/bms-del112/wuzz-chat/internal/ws"
)

// TestLiveChat_FullAppWiringEndToEnd memastikan New(cfg) benar-benar memasang LiveChatValidator ke app.Hub
// setelah app.Hub diinisialisasi, sehingga komentar live dari penonton diterima oleh streamer & penonton
// (termasuk sanitasi input, blokir non-anggota, dan blokir penonton yang di-mute).
func TestLiveChat_FullAppWiringEndToEnd(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "live_chat_wiring.db")
	if pg, ok := pgtest.NewDSN(t); ok {
		dsn = pg
		prepareProductionShape(t, pg)
	}
	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("DB_DRIVER", "")

	cfg := &config.Config{
		Port:               "8080",
		CORSAllowedOrigins: "*",
		JWTSecret:          "test_live_chat_secret",
		UploadDir:          t.TempDir(),
		MediaRetentionDays: 7,
		AuthRateLimitIP:    1000,
		AuthRateLimitUser:  1000,
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("gagal membuat aplikasi: %v", err)
	}
	t.Cleanup(func() { a.Close() })

	srv := httptest.NewServer(a.setupRouter())
	defer srv.Close()

	httpCall := func(method, path, token, body string) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("new req: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("http %s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	register := func(username, displayName string) (userID, token, deviceID string) {
		t.Helper()
		deviceID = "dev_" + username
		code, m := httpCall(http.MethodPost, "/api/auth/register", "",
			`{"username":"`+username+`","display_name":"`+displayName+`","password":"Uji12345!aa","device_id":"`+deviceID+`","platform":"android"}`)
		if code != http.StatusCreated && code != http.StatusOK {
			t.Fatalf("register %s gagal: %d %+v", username, code, m)
		}
		uMap, _ := m["user"].(map[string]any)
		userID, _ = uMap["id"].(string)
		token, _ = m["token"].(string)
		if userID == "" || token == "" {
			t.Fatalf("register %s kosong: %+v", username, m)
		}
		return userID, token, deviceID
	}

	hostID, hostToken, hostDev := register("livehost", "Streamer Host")
	viewerID, viewerToken, viewerDev := register("liveviewer", "Penonton Satu")
	_, outsiderToken, outsiderDev := register("liveoutsider", "Orang Luar")

	// Buat grup berisi host + viewer (outsider bukan anggota)
	code, grpRes := httpCall(http.MethodPost, "/api/groups", hostToken,
		`{"title":"Grup Uji Live Chat","member_ids":["`+viewerID+`"]}`)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("buat grup gagal: %d %+v", code, grpRes)
	}
	groupID, _ := grpRes["id"].(string)
	if groupID == "" {
		if g, ok := grpRes["group"].(map[string]any); ok {
			groupID, _ = g["id"].(string)
		}
	}
	if groupID == "" {
		t.Fatalf("groupID kosong: %+v", grpRes)
	}

	// Buat sesi Live aktif langsung via LiveStore pada DB yang sama (tanpa ketergantungan jaringan LiveKit Cloud)
	sqlStore, ok := a.MessageStore.(*store.SQLMessageStore)
	if !ok {
		t.Fatalf("MessageStore bukan *store.SQLMessageStore")
	}
	liveStore := store.NewLiveStore(sqlStore.DB(), sqlStore.DriverName())
	sess, err := liveStore.CreateSession(context.Background(), store.LiveSession{
		TenantID:      store.LiveTenantDefault,
		GroupID:       groupID,
		CreatorID:     hostID,
		HostUserID:    hostID,
		Title:         "Uji Komentar Live",
		Status:        store.LiveStatusLive,
		MediaRoomName: "wuzz_test_room",
	})
	if err != nil {
		t.Fatalf("CreateSession gagal: %v", err)
	}

	dialWS := func(token, deviceID string) (*websocket.Conn, <-chan ws.Message) {
		t.Helper()
		wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?token=" + token + "&device_id=" + deviceID + "&platform=android"
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("dial WS gagal: %v", err)
		}
		ch := make(chan ws.Message, 64)
		go func() {
			defer close(ch)
			for {
				var m ws.Message
				if err := conn.ReadJSON(&m); err != nil {
					return
				}
				ch <- m
			}
		}()
		t.Cleanup(func() { _ = conn.Close() })
		return conn, ch
	}

	hostWS, hostCh := dialWS(hostToken, hostDev)
	viewerWS, viewerCh := dialWS(viewerToken, viewerDev)
	outsiderWS, outsiderCh := dialWS(outsiderToken, outsiderDev)

	// Host & Viewer join room grup (persis seperti LiveRoomScreen.tsx)
	joinPayload := ws.Message{Type: ws.TypeJoin, Room: groupID}
	if err := hostWS.WriteJSON(joinPayload); err != nil {
		t.Fatalf("host join WS: %v", err)
	}
	if err := viewerWS.WriteJSON(joinPayload); err != nil {
		t.Fatalf("viewer join WS: %v", err)
	}

	readUntilType := func(ch <-chan ws.Message, want ws.MessageType, timeout time.Duration) (ws.Message, bool) {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		for {
			select {
			case m, ok := <-ch:
				if !ok {
					return ws.Message{}, false
				}
				if m.Type == want {
					return m, true
				}
			case <-timer.C:
				return ws.Message{}, false
			}
		}
	}

	// Tunggu konfirmasi join selesai (room_users)
	if _, ok := readUntilType(hostCh, ws.TypeRoomUsers, 2*time.Second); !ok {
		t.Fatalf("host tidak menerima room_users")
	}
	if _, ok := readUntilType(viewerCh, ws.TypeRoomUsers, 2*time.Second); !ok {
		t.Fatalf("viewer tidak menerima room_users")
	}

	// 1. Viewer mengirim komentar berisi newline & bidi override -> harus disanitasi & diterima BOTH Host dan Viewer
	if err := viewerWS.WriteJSON(ws.Message{
		Type:    ws.TypeLiveChatMessage,
		Room:    "live_room:" + sess.ID,
		Content: "Halo\n\n\u202eStreamer!\t\x00   Mantap",
	}); err != nil {
		t.Fatalf("viewer send live_chat_message: %v", err)
	}

	for name, ch := range map[string]<-chan ws.Message{"host": hostCh, "viewer": viewerCh} {
		msg, ok := readUntilType(ch, ws.TypeLiveChatMessage, 2*time.Second)
		if !ok {
			t.Fatalf("%s tidak menerima event live_chat_message (indikasi wiring validator gagal)", name)
		}
		if msg.Room != groupID {
			t.Fatalf("%s menerima room=%q, want %q", name, msg.Room, groupID)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(msg.Content), &payload); err != nil {
			t.Fatalf("%s unmarshal payload: %v", name, err)
		}
		if payload["live_id"] != sess.ID || payload["sender_id"] != viewerID || payload["sender_name"] != "Penonton Satu" {
			t.Fatalf("%s payload metadata salah: %+v", name, payload)
		}
		if payload["content"] != "Halo Streamer! Mantap" {
			t.Fatalf("%s konten tidak tersanitasi dengan benar: got %q", name, payload["content"])
		}
	}

	// Pastikan outsider tidak menerima komentar live
	if unexpected, ok := readUntilType(outsiderCh, ws.TypeLiveChatMessage, 200*time.Millisecond); ok {
		t.Fatalf("outsider tidak boleh menerima live_chat_message: %+v", unexpected)
	}

	// 2. Outsider mencoba kirim komentar -> harus ditolak dengan error & tidak disiarkan ke host
	if err := outsiderWS.WriteJSON(ws.Message{
		Type:    ws.TypeLiveChatMessage,
		Room:    "live_room:" + sess.ID,
		Content: "Spam dari luar grup",
	}); err != nil {
		t.Fatalf("outsider send: %v", err)
	}
	errMsg, ok := readUntilType(outsiderCh, ws.TypeSystem, 2*time.Second)
	if !ok || !strings.HasPrefix(errMsg.Content, "ERROR:") {
		t.Fatalf("outsider harus menerima ERROR sistem, got ok=%v msg=%+v", ok, errMsg)
	}
	if unexpected, ok := readUntilType(hostCh, ws.TypeLiveChatMessage, 200*time.Millisecond); ok {
		t.Fatalf("host tidak boleh menerima komentar dari outsider: %+v", unexpected)
	}

	// 3. Host membisukan viewer -> komentar berikutnya ditolak dan tidak sampai ke host
	if err := liveStore.SetSessionBan(context.Background(), sess.ID, viewerID, store.LiveBanMuteChat, hostID); err != nil {
		t.Fatalf("mute viewer: %v", err)
	}
	if err := viewerWS.WriteJSON(ws.Message{
		Type:    ws.TypeLiveChatMessage,
		Room:    "live_room:" + sess.ID,
		Content: "Komentar setelah di-mute",
	}); err != nil {
		t.Fatalf("muted viewer send: %v", err)
	}
	muteErr, ok := readUntilType(viewerCh, ws.TypeSystem, 2*time.Second)
	if !ok || !strings.Contains(muteErr.Content, store.ErrLiveChatMuted.Error()) {
		t.Fatalf("viewer muted harus menerima ErrLiveChatMuted, got ok=%v msg=%+v", ok, muteErr)
	}
	if unexpected, ok := readUntilType(hostCh, ws.TypeLiveChatMessage, 200*time.Millisecond); ok {
		t.Fatalf("host tidak boleh menerima komentar dari viewer yang di-mute: %+v", unexpected)
	}
}

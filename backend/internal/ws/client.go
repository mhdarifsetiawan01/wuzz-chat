package ws

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/feed"
	"github.com/bms-del112/wuzz-chat/internal/maintenance"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	sendBufferSize = 256
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 65536
)

// Client merepresentasikan satu koneksi WebSocket yang aktif.
type Client struct {
	ID          string
	TenantID    string // Identitas tenant / namespace isolasi (Milestone 4)
	Username    string
	DisplayName string
	Nickname    string
	AvatarURL   string
	IsVerified  bool
	profileMu   sync.RWMutex
	DeviceID    string
	SessionKey  string
	RoomID      string
	PeerID      string
	JoinedAt    time.Time
	hub         *Hub
	conn        *websocket.Conn
	send        chan Message

	sendMu sync.Mutex
	closed bool

	// Coalescing guard agar maksimal 1 goroutine typing berjalan per koneksi dari ReadPump (zero-value safe).
	typingInFlight atomic.Bool

	// Rate Limiter per koneksi client terpisah untuk pesan, typing, signaling, join, receipt, reaction & global (Anti-flood)
	rateMu             sync.Mutex
	msgTimestamps      []time.Time
	typingTimestamps   []time.Time
	signalTimestamps   []time.Time
	joinTimestamps     []time.Time
	receiptTimestamps  []time.Time
	reactionTimestamps []time.Time
	frameTimestamps    []time.Time
}

func allowWindow(timestamps *[]time.Time, limit int, window time.Duration) bool {
	now := time.Now()
	valid := (*timestamps)[:0]
	for _, ts := range *timestamps {
		if now.Sub(ts) <= window {
			valid = append(valid, ts)
		}
	}
	if len(valid) >= limit {
		*timestamps = valid
		return false
	}
	*timestamps = append(valid, now)
	return true
}

// NewClient membuat instance Client baru.
func NewClient(id, nickname string, conn *websocket.Conn, hub *Hub) *Client {
	return &Client{
		ID:       id,
		TenantID: "default",
		Nickname: nickname,
		JoinedAt: time.Now().UTC(),
		hub:      hub,
		conn:     conn,
		send:     make(chan Message, sendBufferSize),
	}
}

// SetProfile memperbarui snapshot profil pengirim pada koneksi WebSocket aktif secara thread-safe.
func (c *Client) SetProfile(displayName, avatarURL string, isVerified bool) {
	c.profileMu.Lock()
	defer c.profileMu.Unlock()
	if displayName != "" {
		c.DisplayName = displayName
		c.Nickname = displayName
	}
	c.AvatarURL = avatarURL
	c.IsVerified = isVerified
}

// GetProfile membaca snapshot profil pengirim pada koneksi WebSocket aktif secara thread-safe.
func (c *Client) GetProfile() (nickname, avatarURL string, isVerified bool) {
	c.profileMu.RLock()
	defer c.profileMu.RUnlock()
	return c.Nickname, c.AvatarURL, c.IsVerified
}

// getTenantID mengembalikan TenantID klien atau fallback ke "default".
func (c *Client) getTenantID() string {
	if c.TenantID != "" {
		return c.TenantID
	}
	return "default"
}

// SafeSend mengirimkan pesan ke channel send dengan jaminan anti-panic saat channel ditutup.
func (c *Client) SafeSend(msg Message) bool {
	if c == nil {
		return false
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if c.closed {
		return false
	}
	select {
	case c.send <- msg:
		return true
	default:
		return false
	}
}

// CloseSend menutup channel send secara aman (idempotent) di bawah mutex.
func (c *Client) CloseSend() {
	if c == nil {
		return
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

// IsClosed mengembalikan status apakah client telah ditutup.
func (c *Client) IsClosed() bool {
	if c == nil {
		return true
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	return c.closed
}

// getSenderKey mengembalikan sessionKey unik per perangkat klien, atau fallback ke ID.
func (c *Client) getSenderKey() string {
	if c.SessionKey != "" {
		return c.SessionKey
	}
	return c.ID
}

// ReadPump membaca pesan dari WebSocket connection dan memprosesnya.
func (c *Client) ReadPump() {
	defer func() {
		c.hub.Unregister(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, rawBytes, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("[Client %s] read error: %v", c.ID, err)
			}
			return
		}
		if !c.maintenanceAllowed() {
			return
		}

		// Rate limit global inbound frame per koneksi (MED-13): cegah flood JSON/frame DB-heavy.
		c.rateMu.Lock()
		allowedFrame := allowWindow(&c.frameTimestamps, 120, 5*time.Second)
		c.rateMu.Unlock()
		if !allowedFrame {
			log.Printf("[Client %s] global WS frame rate limit exceeded, closing connection", c.ID)
			c.sendError("Terlalu banyak aktivitas dalam waktu singkat. Koneksi diputus sementara.")
			return
		}

		var msg Message
		if err := json.Unmarshal(rawBytes, &msg); err != nil {
			log.Printf("[Client %s] invalid JSON: %v", c.ID, err)
			c.sendError("Format pesan tidak valid, harus JSON.")
			continue
		}

		msg.From = c.ID
		msg.TenantID = c.getTenantID()
		msg.Timestamp = time.Now().UTC()

		c.handleMessageWithMode(msg, true)
	}
}

// WritePump menulis pesan dari channel send ke WebSocket connection.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	var maintenanceTick <-chan time.Time
	if c.hub.maintenanceGate != nil {
		check := time.NewTicker(2 * time.Second)
		defer check.Stop()
		maintenanceTick = check.C
	}
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			if !c.maintenanceAllowed() {
				return
			}
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteJSON(msg); err != nil {
				log.Printf("[Client %s] write error: %v", c.ID, err)
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("[Client %s] ping gagal, koneksi dianggap mati", c.ID)
				return
			}
		case <-maintenanceTick:
			if !c.maintenanceAllowed() {
				return
			}
		}
	}
}

func (c *Client) maintenanceAllowed() bool {
	if c.hub.maintenanceGate == nil || c.hub.maintenanceGate(c.ID) {
		return true
	}
	_ = c.conn.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(maintenance.CloseCode, maintenance.ResponseCode), time.Now().Add(time.Second))
	return false
}

// handleMessage mendispatch event berdasarkan field Type secara sinkron (digunakan juga oleh unit test).
func (c *Client) handleMessage(msg Message) {
	c.handleMessageWithMode(msg, false)
}

// dispatchTypingAsync menjalankan onTyping di luar ReadPump agar tidak memblokir TypeMessage berikutnya.
// Burst typing saat pengecekan sebelumnya masih berjalan akan di-drop (coalesced) sehingga konkurensi bounded 1/koneksi.
func (c *Client) dispatchTypingAsync(msg Message) {
	if !c.typingInFlight.CompareAndSwap(false, true) {
		return
	}
	// Snapshot RoomID pada goroutine ReadPump sebelum spawn goroutine agar tidak race dengan onJoin berikutnya.
	if msg.Room == "" {
		msg.Room = c.RoomID
	}
	go func() {
		defer func() {
			c.typingInFlight.Store(false)
			if r := recover(); r != nil {
				log.Printf("[Client %s] recovered panic in async onTyping: %v", c.ID, r)
			}
		}()
		c.onTyping(msg)
	}()
}

// handleMessageWithMode mendispatch event berdasarkan field Type; asyncTyping=true dipakai ReadPump
// agar indikator typing ephemeral tidak menimbulkan head-of-line blocking terhadap pengiriman pesan.
func (c *Client) handleMessageWithMode(msg Message, asyncTyping bool) {
	// Akun yang dibekukan (belum menautkan Google setelah tenggat) tidak boleh memakai koneksi yang sudah terbuka sebelum
	// tenggat. TypeLeave dibiarkan karena hanya menutup koneksi.
	if gate := c.hub.suspensionGate; gate != nil && msg.Type != TypeLeave && gate(c.ID) {
		c.rejectSuspended()
		return
	}
	if gate := c.hub.accessGate; gate != nil && msg.Type != TypeLeave && !gate(c.ID, c.getTenantID()) {
		c.rejectFrozen()
		return
	}
	switch msg.Type {
	case TypeJoin:
		c.onJoin(msg)
	case TypeMessage:
		c.onMessage(msg)
	case TypeTyping:
		if asyncTyping {
			c.dispatchTypingAsync(msg)
		} else {
			c.onTyping(msg)
		}
	case TypeReceipt:
		c.onReceipt(msg)
	case TypeReaction:
		c.onReaction(msg)
	case TypeCallOffer, TypeCallAnswer, TypeIceCandidate, TypeCallReject, TypeCallEnd, TypeCallBusy:
		c.onCallSignaling(msg)
	case TypeLiveChatMessage:
		c.onLiveChatMessage(msg)
	case TypeLeave:
		if targetRoom := strings.TrimSpace(msg.Room); targetRoom != "" {
			c.hub.LeaveRoom(c, targetRoom)
			return
		}
		c.conn.Close()
	default:
		log.Printf("[Client %s] unknown message type: %s", c.ID, msg.Type)
		c.sendError("Tipe pesan tidak dikenali: " + string(msg.Type))
	}
}

// CloseCodeLinkRequired adalah kode penutupan WebSocket untuk akun yang dibekukan. Klien baru berhenti menyambung ulang
// dan menampilkan layar penautan Google; klien lama menganggapnya penutupan biasa (dan ditolak 403 saat menyambung ulang).
const CloseCodeLinkRequired = 4003

// CloseCodeSuspended adalah kode penutupan WebSocket untuk akun yang ditangguhkan moderator.
const CloseCodeSuspended = 4004

// rejectSuspended memutus koneksi akun yang ditangguhkan dengan kode khusus.
func (c *Client) rejectSuspended() {
	closeMsg := websocket.FormatCloseMessage(CloseCodeSuspended, "ACCOUNT_SUSPENDED")
	_ = c.conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(time.Second))
	_ = c.conn.Close()
}

// rejectFrozen memutus koneksi akun beku dengan kode khusus.
func (c *Client) rejectFrozen() {
	closeMsg := websocket.FormatCloseMessage(CloseCodeLinkRequired, "GOOGLE_LINK_REQUIRED")
	_ = c.conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(time.Second))
	_ = c.conn.Close()
}

// onJoin memproses event join ke room percakapan.
func (c *Client) onJoin(msg Message) {
	c.rateMu.Lock()
	allowed := allowWindow(&c.joinTimestamps, 10, 5*time.Second)
	c.rateMu.Unlock()
	if !allowed {
		c.sendError("Terlalu banyak permintaan join room, coba lagi sebentar.")
		return
	}
	// Kunci anti-spoofing: Jangan izinkan client menimpa Nickname yang sudah sah dari JWT
	if c.Nickname == "" && msg.Nickname != "" {
		c.Nickname = strings.TrimSpace(msg.Nickname)
	}

	// Tentukan target room: utamakan msg.Room, fallback ke msg.To (backward compatibility), atau generate ID baru
	targetRoom := msg.Room
	if targetRoom == "" && msg.To != "" {
		targetRoom = msg.To
	}
	if targetRoom == "" {
		targetRoom = "room-" + safePrefix(c.ID, 8)
	}

	// Validasi Hak Akses Room (BOLA Prevention)
	if !c.isAuthorizedForRoom(targetRoom) {
		if msg.Type == TypeCallOffer {
			c.rejectCallOffer(msg.ID, targetRoom, "NOT_FOUND")
		} else {
			c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
		}
		return
	}

	// Gabungkan client ke room di Hub (otomatis mem-broadcast TypeRoomUsers untuk presence)
	c.hub.JoinRoom(c, targetRoom)

	// 1. Tandai seluruh pesan tertunda untuk user ini sebagai 'delivered' (centang 2 abu-abu)
	// Selalu gunakan c.ID (UUID) — tidak pernah fallback ke Nickname
	userIdent := c.ID
	deliveredRooms, _ := c.hub.MarkUserMessagesAsDelivered(userIdent)
	for _, rID := range deliveredRooms {
		if rID != targetRoom && c.isAuthorizedForRoom(rID) {
			c.hub.BroadcastRoom(rID, Message{
				Type:      TypeReceipt,
				Room:      rID,
				Status:    StatusDelivered,
				TenantID:  c.getTenantID(),
				Timestamp: time.Now().UTC(),
			}, c.ID)
		}
	}

	// 2. Jika user membuka room percakapan tertentu, kirim riwayat LEBIH DULU baru tandai 'read' & siarkan centang biru
	if targetRoom != "" {
		// Muat dan kirim riwayat pesan percakapan dari database (mendukung delta sync jika msg.Since ada)
		c.hub.sendRoomHistory(c, targetRoom, msg.Since)

		_ = c.hub.MarkRoomMessagesAsRead(targetRoom, userIdent)

		c.hub.BroadcastRoom(targetRoom, Message{
			Type:      TypeReceipt,
			Room:      targetRoom,
			Status:    StatusRead,
			TenantID:  c.getTenantID(),
			Timestamp: time.Now().UTC(),
		}, c.ID)

		// Pemulihan cold-start panggilan: jika ada offer aktif (<60 dtk) yang SDP-nya terpotong di FCM (>3500B), kirim ulang lewat WS.
		if pendingOffer := c.hub.GetPendingStrippedOffer(targetRoom, c.ID, c.getTenantID()); pendingOffer != nil {
			c.SafeSend(*pendingOffer)
		}
	}

	log.Printf("[Client %s] join: nickname=%s room=%s", c.ID, c.Nickname, targetRoom)
}

// onMessage memproses pengiriman pesan chat ke room.
func (c *Client) onMessage(msg Message) {
	targetRoom := msg.Room
	if targetRoom == "" {
		targetRoom = c.RoomID
	}

	if targetRoom == "" {
		c.sendError("Tidak ada tujuan percakapan. Lakukan join ke room dulu.")
		c.sendAck(msg.RequestID, "error", "Tidak ada tujuan percakapan")
		return
	}

	isDM := strings.HasPrefix(targetRoom, "dm_")

	// Validasi Hak Akses Room Pengirim (BOLA Prevention).
	// Untuk DM saat dmContactPolicy aktif, SaveMessageWithResult (saveContactMessages) sudah memverifikasi
	// keberadaan room, tenant, keanggotaan, non-tombstone, dan status block secara atomik dalam transaksi terkunci
	// sebelum persistensi/fanout/ACK, sehingga 1 round-trip pre-check ganda ini dapat dilewati.
	if !(isDM && c.hub.dmContactPolicyEnabled()) {
		if !c.isAuthorizedForRoom(targetRoom) {
			c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
			c.sendAck(msg.RequestID, "error", "Akses ditolak")
			return
		}
	}

	// Fail-Closed Write Gate: Cegah pengiriman pesan ke subgrup/grup yang telah kedaluwarsa atau pending_deletion.
	// Percakapan DM tidak memiliki masa kedaluwarsa sehingga tidak perlu 1 round-trip query ke DB.
	if !isDM && c.hub.roomAuth != nil && c.hub.roomAuth.IsConversationExpired(targetRoom) {
		c.sendError("Subgrup ini telah kedaluwarsa dan terkunci. Pesan tidak dapat dikirim.")
		c.sendAck(msg.RequestID, "error", "Subgrup telah kedaluwarsa")
		return
	}

	// Fail-Closed Group Moderation Gate: cek status bisu (grp_/sub_) & izin member grup induk (grp_)
	if c.hub.groupMod != nil && (strings.HasPrefix(targetRoom, "grp_") || strings.HasPrefix(targetRoom, "sub_")) {
		effectiveModMedia := msg.MediaURL
		if effectiveModMedia == "" && strings.EqualFold(strings.TrimSpace(msg.MediaType), "sticker") {
			effectiveModMedia = "sticker:" + sanitizeWSFileName(msg.FileName)
		}
		modCtx, modCancel := context.WithTimeout(context.Background(), 3*time.Second)
		allowed, _, errMsg, _ := c.hub.groupMod.CheckGroupSendPermission(modCtx, targetRoom, c.ID, msg.Content, effectiveModMedia)
		modCancel()
		if !allowed {
			if errMsg == "" {
				errMsg = "Anda tidak memiliki izin mengirim pesan di grup ini."
			}
			c.sendError(errMsg)
			c.sendAck(msg.RequestID, "error", errMsg)
			return
		}
	}

	// Rate Limiting Pengiriman Pesan: Maksimal 10 pesan per 2 detik per koneksi (Anti-Flood)
	if !c.allowRateLimit(10, 2*time.Second) {
		c.sendError("Anda mengirim pesan terlalu cepat. Harap tunggu sebentar.")
		c.sendAck(msg.RequestID, "error", "Rate limit exceeded")
		return
	}

	// Validasi lampiran media jika dikirim klien (LOW-04).
	if msg.MediaURL != "" {
		if len(msg.MediaURL) > 2048 || !isSafeWSMediaURL(msg.MediaURL) {
			c.sendError("URL media tidak valid")
			c.sendAck(msg.RequestID, "error", "URL media tidak valid")
			return
		}
		if !isAllowedWSMediaType(msg.MediaType) {
			c.sendError("Tipe media tidak valid")
			c.sendAck(msg.RequestID, "error", "Tipe media tidak valid")
			return
		}
		msg.FileName = sanitizeWSFileName(msg.FileName)
		if msg.FileSize < 0 || msg.FileSize > 200<<20 {
			c.sendError("Ukuran berkas tidak valid")
			c.sendAck(msg.RequestID, "error", "Ukuran berkas tidak valid")
			return
		}
	}

	// Validasi & kanonisasi pesan stiker (PRO gate fail-closed + anti-spoof URL).
	if strings.EqualFold(strings.TrimSpace(msg.MediaType), "sticker") {
		msg.FileName = sanitizeWSFileName(msg.FileName)
		c.hub.mu.RLock()
		sg := c.hub.stickerGate
		c.hub.mu.RUnlock()
		if sg == nil {
			c.sendError("Stiker tidak tersedia")
			c.sendAck(msg.RequestID, "error", "Stiker tidak tersedia")
			return
		}
		gateCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		resolved, err := sg.ResolveForSend(gateCtx, c.TenantID, c.ID, msg.FileName)
		cancel()
		if err != nil {
			if errors.Is(err, ErrStickerProRequired) {
				c.sendErrorWithCode("STICKER_PRO_REQUIRED", "Stiker ini khusus pelanggan Paket PRO")
				c.sendAck(msg.RequestID, "error", "STICKER_PRO_REQUIRED")
				return
			}
			c.sendError("Stiker tidak tersedia")
			c.sendAck(msg.RequestID, "error", "Stiker tidak tersedia")
			return
		}
		msg.MediaType = "sticker"
		msg.MediaURL = resolved.ImageURL
		msg.FileName = resolved.ID
		msg.FileSize = resolved.FileSize
		msg.Content = "[Stiker]"
	}

	// Validasi Konten Pesan: Harus memiliki teks ATAU berkas media terlampir
	content := feed.ShareReference(strings.TrimSpace(msg.Content))
	if msg.ReplyTo != nil {
		msg.ReplyTo.Content = feed.ShareReference(msg.ReplyTo.Content)
	}
	if content == "" && msg.MediaURL == "" {
		c.sendError("Isi pesan atau lampiran media tidak boleh kosong")
		c.sendAck(msg.RequestID, "error", "Konten kosong")
		return
	}
	if len([]rune(content)) > 5000 {
		c.sendError("Pesan terlalu panjang (maksimal 5.000 karakter)")
		c.sendAck(msg.RequestID, "error", "Pesan terlalu panjang")
		return
	}
	msg.Content = content

	// Sanitasi Reply Target preview jika ada (JANGAN potong ciphertext e2ee: karena akan merusak auth tag AES-GCM!)
	if msg.ReplyTo != nil && !strings.HasPrefix(msg.ReplyTo.Content, "e2ee:") && len([]rune(msg.ReplyTo.Content)) > 500 {
		msg.ReplyTo.Content = string([]rune(msg.ReplyTo.Content)[:500]) + "..."
	}

	if msg.ID == "" {
		msg.ID = uuid.New().String()
	}

	// Duplicate ACKs are decided by persistence, scoped to room and sender.
	// Ambil daftar anggota percakapan SEBELUM mengunci h.mu.RLock() (mencegah stall global Hub saat SQL cache-miss).
	members := c.hub.getRoomMembers(targetRoom)

	// Cek apakah lawan bicara benar-benar sedang online di Hub (bandingkan peerC.ID != c.ID, bukan SessionKey!)
	isPeerOnline := false
	c.hub.mu.RLock()
	if room, ok := c.hub.rooms[targetRoom]; ok {
		for _, peerC := range room {
			if peerC != nil && peerC.ID != c.ID && peerC.getTenantID() == c.getTenantID() {
				isPeerOnline = true
				break
			}
		}
	}
	if !isPeerOnline {
		for _, name := range members {
			if name != "" && !strings.EqualFold(name, c.Nickname) && name != c.ID {
				if peerClient, found := c.hub.findClientLocked(name); found && peerClient.ID != c.ID && peerClient.getTenantID() == c.getTenantID() {
					isPeerOnline = true
					break
				}
			}
		}
	}
	c.hub.mu.RUnlock()

	initialStatus := StatusSent
	if isPeerOnline {
		initialStatus = StatusDelivered
	}
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now().UTC()
	}
	nick, avatarURL, isVerified := c.GetProfile()
	if nick == "" {
		nick = c.Nickname
	}
	msg.Status = initialStatus
	msg.Room = targetRoom
	msg.From = c.ID
	msg.Nickname = nick
	msg.AvatarURL = avatarURL
	msg.IsVerified = isVerified
	msg.SenderUsername = c.Username
	if !strings.HasPrefix(targetRoom, "dm_") {
		msg.SenderRole = c.hub.getSenderRole(targetRoom, c.ID)
	}
	msg.TenantID = c.getTenantID()

	// Persistensi ke DB LEBIH DULU sebelum broadcast/ACK agar gagal DB tidak menghasilkan ACK palsu maupun pesan hilang!
	var replyToID, replyToNickname, replyToContent string
	if msg.ReplyTo != nil {
		replyToID = msg.ReplyTo.ID
		replyToNickname = msg.ReplyTo.Nickname
		replyToContent = msg.ReplyTo.Content
	}
	// Validasi mention & cooldown @all SEBELUM persistensi DB agar pesan terblokir cooldown tidak tersimpan.
	if len(msg.Mentions) > 0 {
		sanitized, cooldownErr := c.hub.sanitizeAndCheckMentions(targetRoom, c.ID, msg.Mentions)
		if cooldownErr {
			c.SafeSend(Message{
				Type:      TypeSystem,
				From:      "server",
				Code:      CodeMentionAllCooldown,
				Room:      targetRoom,
				RequestID: msg.RequestID,
				Content:   "Tunggu sebentar sebelum menyebut @all lagi.",
				TenantID:  c.getTenantID(),
				Timestamp: time.Now().UTC(),
			})
			if msg.RequestID != "" {
				c.sendAck(msg.RequestID, "error", "Tunggu sebentar sebelum menyebut @all lagi.")
			}
			return
		}
		msg.Mentions = sanitized
	}

	mentionsJSON := "[]"
	if len(msg.Mentions) > 0 {
		if data, err := json.Marshal(msg.Mentions); err == nil {
			mentionsJSON = string(data)
		}
	}
	inserted, saveErr := c.hub.SaveMessageWithResult(store.StoredMessage{
		TenantID:        c.getTenantID(),
		ID:              msg.ID,
		RoomID:          targetRoom,
		FromID:          msg.From,
		Nickname:        msg.Nickname,
		ToID:            msg.To,
		Content:         msg.Content,
		Status:          string(msg.Status),
		ReplyToID:       replyToID,
		ReplyToNickname: replyToNickname,
		ReplyToContent:  replyToContent,
		Reactions:       "[]",
		MediaURL:        msg.MediaURL,
		MediaType:       msg.MediaType,
		FileName:        msg.FileName,
		FileSize:        msg.FileSize,
		Mentions:        mentionsJSON,
		IsForwarded:     msg.IsForwarded,
		Timestamp:       msg.Timestamp,
	})
	if saveErr != nil {
		c.sendContactSaveError(msg.RequestID, saveErr)
		return
	}

	c.hub.RecordDedup(msg.ID, 2*time.Minute)

	if !inserted {
		// Duplikat lintas-TTL (pesan sudah ada di DB): kembalikan ACK ok tanpa re-broadcast / re-push.
		if msg.RequestID != "" {
			c.sendAck(msg.RequestID, "ok", "")
		}
		c.SafeSend(Message{
			ID:        msg.ID,
			RequestID: msg.RequestID,
			Type:      TypeReceipt,
			Room:      targetRoom,
			Status:    StatusSent,
			TenantID:  c.getTenantID(),
			Timestamp: time.Now().UTC(),
		})
		return
	}

	if len(msg.Mentions) > 0 {
		c.hub.recordMessageMentions(targetRoom, msg.ID, msg.From, msg.Mentions, msg.Timestamp)
	}

	// Kirim balik konfirmasi receipt awal (sent atau delivered) dan transport ACK SEGERA setelah commit DB
	// agar pengirim tidak perlu menunggu proses fanout / cluster broker publish di BroadcastRoom.
	c.SafeSend(Message{
		ID:        msg.ID,
		RequestID: msg.RequestID,
		Type:      TypeReceipt,
		Room:      targetRoom,
		Status:    initialStatus,
		TenantID:  c.getTenantID(),
		Timestamp: time.Now().UTC(),
	})

	if msg.RequestID != "" {
		c.sendAck(msg.RequestID, "ok", "")
	}

	// Broadcast ke semua anggota lain di room (SkipPersist=true karena sudah disimpan di atas; push tetap berjalan)
	msg.SkipPersist = true
	c.hub.BroadcastRoom(targetRoom, msg, c.getSenderKey())
}

// onReceipt memproses update status tanda terima pesan (delivered / read).
func (c *Client) onReceipt(msg Message) {
	c.rateMu.Lock()
	allowed := allowWindow(&c.receiptTimestamps, 25, 5*time.Second)
	c.rateMu.Unlock()
	if !allowed {
		return
	}
	// Validasi allowlist status receipt (hanya delivered atau read)
	if msg.Status != StatusDelivered && msg.Status != StatusRead {
		return
	}
	targetRoom := msg.Room
	if targetRoom == "" {
		targetRoom = c.RoomID
	}
	if targetRoom == "" {
		return
	}

	// Validasi Hak Akses Room (BOLA Prevention)
	if !c.isAuthorizedForRoom(targetRoom) {
		c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
		return
	}

	if msg.ID != "" {
		// Update status single message secara monotonik dan tolak self-receipt (from_id != c.ID)
		updated, err := c.hub.UpdateMessageStatusForUser(msg.ID, targetRoom, c.ID, string(msg.Status))
		if err != nil {
			log.Printf("[Client %s] gagal update status message %s ke %s: %v", c.ID, msg.ID, msg.Status, err)
			return
		}
		if !updated {
			return
		}
	} else if msg.Status == StatusRead {
		// Bulk update status read untuk seluruh pesan di room ini
		// Selalu gunakan c.ID (UUID) — tidak pernah fallback ke Nickname
		userIdent := c.ID
		_ = c.hub.MarkRoomMessagesAsRead(targetRoom, userIdent)
	}

	msg.Room = targetRoom
	msg.Type = TypeReceipt
	msg.TenantID = c.getTenantID()
	// Broadcast receipt ke anggota percakapan (terutama sender asli)
	c.hub.BroadcastRoom(targetRoom, msg, c.getSenderKey())
}

// onTyping mem-forward indikator typing ke anggota room.
func (c *Client) onTyping(msg Message) {
	// Rate Limiting Typing terpisah dari pesan: Maksimal 3 event typing per 2 detik per koneksi (Anti-Flood)
	if !c.allowTypingRateLimit(3, 2*time.Second) {
		return
	}

	targetRoom := msg.Room
	if targetRoom == "" {
		targetRoom = c.RoomID
	}
	if targetRoom == "" {
		return
	}

	// Validasi Hak Akses Room (BOLA Prevention).
	// Untuk DM saat dmContactPolicy aktif, CanSendContactTyping sudah memverifikasi keanggotaan, tenant,
	// tombstone, block, dan reply_permission dalam 1 query read-only sehingga cek ganda dilewati.
	if !(strings.HasPrefix(targetRoom, "dm_") && c.hub.dmContactPolicyEnabled()) {
		if !c.isAuthorizedForRoom(targetRoom) {
			return
		}
	}

	if !c.hub.canSendContactTyping(c.getTenantID(), targetRoom, c.ID) {
		return
	}
	nick, _, _ := c.GetProfile()
	msg.Room = targetRoom
	msg.From = c.ID
	msg.Nickname = nick
	msg.TenantID = c.getTenantID()
	c.hub.BroadcastRoom(targetRoom, msg, c.getSenderKey())
}

// onReaction memproses penambahan atau penghapusan reaksi emoji pada suatu pesan.
func (c *Client) onReaction(msg Message) {
	c.rateMu.Lock()
	allowed := allowWindow(&c.reactionTimestamps, 15, 5*time.Second)
	c.rateMu.Unlock()
	if !allowed {
		c.sendError("Terlalu banyak reaksi dalam waktu singkat.")
		return
	}
	if msg.Reaction == nil || msg.Reaction.MessageID == "" || msg.Reaction.Emoji == "" {
		return
	}

	emoji := strings.TrimSpace(msg.Reaction.Emoji)
	if emoji == "" || len([]rune(emoji)) > 16 {
		c.sendError("Reaksi emoji tidak valid")
		return
	}
	msg.Reaction.Emoji = emoji
	targetRoom := msg.Room
	if targetRoom == "" {
		targetRoom = c.RoomID
	}
	if targetRoom == "" {
		return
	}

	// Validasi Hak Akses Room (BOLA Prevention)
	if !c.isAuthorizedForRoom(targetRoom) {
		c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
		return
	}

	// Toggle reaksi di database / memory store (wajib terikat ke targetRoom yang sudah diotorisasi)
	// Gunakan c.ID (UUID) agar reaksi tetap valid meskipun user mengganti display_name
	reactionsJSON, err := c.hub.ToggleReaction(msg.Reaction.MessageID, targetRoom, msg.Reaction.Emoji, c.ID)
	if err != nil {
		log.Printf("[Client %s] gagal toggle reaction: %v", c.ID, err)
		return
	}

	var reactions []ReactionItem
	_ = json.Unmarshal([]byte(reactionsJSON), &reactions)

	// Broadcast update reaksi ke seluruh anggota room (termasuk pengirim reaksi)
	msg.Room = targetRoom
	msg.Type = TypeReaction
	msg.Nickname = c.Nickname
	msg.From = c.ID
	msg.Reactions = reactions
	msg.ID = msg.Reaction.MessageID
	msg.TenantID = c.getTenantID()
	c.hub.BroadcastRoom(targetRoom, msg, "")
}

// onCallSignaling memproses pesan sinyal WebRTC (offer, answer, candidate, reject, end, busy)
// dan langsung mem-forward ke anggota room selain pengirim tanpa menyimpan ke database.
func (c *Client) onCallSignaling(msg Message) {
	// Rate limiting khusus signaling WebRTC (maks 30 sinyal per 5 detik untuk akomodasi burst trickle ICE tanpa DoS).
	if !c.allowSignalRateLimit(30, 5*time.Second) {
		return
	}

	targetRoom := msg.Room
	if targetRoom == "" {
		targetRoom = c.RoomID
	}
	if targetRoom == "" {
		return
	}

	// Proteksi 1-on-1 (allowlist prefix dm_): panggilan suara WebRTC P2P hanya diizinkan pada obrolan 1-on-1 (INFO-02).
	if !strings.HasPrefix(targetRoom, "dm_") {
		if msg.Type == TypeCallOffer {
			c.sendError("Panggilan suara hanya didukung pada obrolan 1-on-1")
		}
		return
	}
	if len(msg.Content) > 65536 {
		if msg.Type == TypeCallOffer {
			c.sendError("Payload sinyal panggilan terlalu besar")
		}
		return
	}

	// Validasi Hak Akses Room (BOLA Prevention)
	if !c.isAuthorizedForRoom(targetRoom) {
		c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
		return
	}

	// Offer policy is checked by BroadcastRoom immediately before call state,
	// local/cluster fanout and push, including non-socket call producers.

	msg.Room = targetRoom
	msg.From = c.ID
	msg.Nickname = c.Nickname
	msg.TenantID = c.getTenantID()
	msg.Timestamp = time.Now().UTC()

	// Broadcast pesan sinyal WebRTC ke seluruh peer di room selain pengirim (termasuk perangkat lain pengirim)
	c.hub.BroadcastRoom(targetRoom, msg, c.getSenderKey())
}

func isSafeWSMediaURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if u == "" || strings.HasPrefix(u, "//") {
		return false
	}
	for _, r := range u {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(u, "/uploads/")
}

func isAllowedWSMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "", "image", "video", "audio", "file", "document", "voice", "sticker":
		return true
	default:
		return false
	}
}

func sanitizeWSFileName(name string) string {
	if name == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	if runes := []rune(clean); len(runes) > 255 {
		clean = string(runes[:255])
	}
	return clean
}

// isAuthorizedForRoom memeriksa apakah user saat ini merupakan anggota sah dari percakapan roomID.
func (c *Client) isAuthorizedForRoom(roomID string) bool {
	if c.hub.roomAuth == nil || roomID == "" {
		return true
	}
	allowed, err := c.hub.roomAuth.IsUserInConversation(roomID, c.ID)
	if err != nil {
		log.Printf("[Security] Gagal validasi keanggotaan room %s untuk user %s: %v (Fail-Closed: ditolak)", roomID, c.ID, err)
		return false
	}
	if !allowed {
		log.Printf("[Security] Akses ditolak: User %s (%s) bukan anggota room %s", c.ID, c.Nickname, roomID)
		return false
	}
	return true
}

// sendError mengirimkan pesan error sistem ke client ini sendiri.
func (c *Client) sendError(errMsg string) {
	c.SafeSend(Message{
		Type:      TypeSystem,
		From:      "server",
		Content:   "ERROR: " + errMsg,
		Timestamp: time.Now().UTC(),
	})
}

func (c *Client) sendErrorWithCode(code, errMsg string) {
	c.SafeSend(Message{
		Type:      TypeSystem,
		Code:      code,
		From:      "server",
		Content:   "ERROR: " + errMsg,
		Timestamp: time.Now().UTC(),
	})
}

// sendAck mengirimkan konfirmasi transport level (TypeAck) kembali ke client ini.
func (c *Client) sendAck(requestID string, status string, errMsg string) {
	if requestID == "" {
		return
	}
	ackMsg := Message{
		RequestID: requestID,
		Type:      TypeAck,
		Room:      c.RoomID,
		Status:    MessageStatus(status),
		Timestamp: time.Now().UTC(),
	}
	if errMsg != "" {
		ackMsg.Content = errMsg
	}
	c.SafeSend(ackMsg)
}

// allowRateLimit memeriksa apakah pengiriman pesan client memenuhi kuota sliding window rate limit.
func (c *Client) allowRateLimit(limit int, window time.Duration) bool {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()

	now := time.Now()
	var recent []time.Time
	for _, t := range c.msgTimestamps {
		if now.Sub(t) <= window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= limit {
		c.msgTimestamps = recent
		return false
	}

	recent = append(recent, now)
	c.msgTimestamps = recent
	return true
}

// allowTypingRateLimit memakai slice terpisah agar indikator mengetik tidak menghabiskan kuota kirim pesan.
func (c *Client) allowTypingRateLimit(limit int, window time.Duration) bool {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()

	now := time.Now()
	var recent []time.Time
	for _, t := range c.typingTimestamps {
		if now.Sub(t) <= window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= limit {
		c.typingTimestamps = recent
		return false
	}

	recent = append(recent, now)
	c.typingTimestamps = recent
	return true
}

// allowSignalRateLimit membatasi burst sinyal WebRTC per koneksi terpisah dari pesan/typing.
func (c *Client) allowSignalRateLimit(limit int, window time.Duration) bool {
	c.rateMu.Lock()
	defer c.rateMu.Unlock()

	now := time.Now()
	var recent []time.Time
	for _, t := range c.signalTimestamps {
		if now.Sub(t) <= window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= limit {
		c.signalTimestamps = recent
		return false
	}

	recent = append(recent, now)
	c.signalTimestamps = recent
	return true
}

// safePrefix mengembalikan substring awal secara aman tanpa memicu panic jika panjang s < maxLen.
func safePrefix(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

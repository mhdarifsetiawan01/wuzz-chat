package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	// ClusterEventsChannel adalah nama channel Redis global untuk sinkronisasi antar instance backend.
	ClusterEventsChannel = "wuzz:cluster:events"
)

// ClusterEvent adalah amplop event yang dikirimkan melalui Redis Pub/Sub ke instance lain.
type ClusterEvent struct {
	NodeID         string  `json:"node_id"`
	TenantID       string  `json:"tenant_id,omitempty"` // Identitas tenant untuk isolasi multi-instance (Milestone 4)
	RoomID         string  `json:"room_id"`
	SenderID       string  `json:"sender_id"`
	TargetUserID   string  `json:"target_user_id,omitempty"`
	Message        Message `json:"message"`
	EventType      string  `json:"event_type,omitempty"`
	ExceptDeviceID string  `json:"except_device_id,omitempty"`
	KickReason     string  `json:"kick_reason,omitempty"`
}

// DefaultMaxActiveDevicesPerUser menentukan batas maksimal perangkat aktif bersamaan per user (default 2: misal HP + Laptop).
const DefaultMaxActiveDevicesPerUser = 2

// RoomAuthorizationChecker mendefinisikan verifikasi keanggotaan dan resolusi anggota percakapan.
// Interface ini memutus ketergantungan langsung WebSocket Hub ke implementasi store.UserStore.
type RoomAuthorizationChecker interface {
	GetConversationMemberUsernames(conversationID string) ([]string, error)
	IsUserInConversation(conversationID, userID string) (bool, error)
	IsConversationExpired(conversationID string) bool
}

// PrivacyCallChecker memvalidasi kelayakan panggilan WebRTC ke pengguna akun privat.
type PrivacyCallChecker interface {
	IsCallAllowed(ctx context.Context, tenantID, callerID, roomID string) (bool, string)
}

// RealtimeMessageManager mendefinisikan operasi persistensi dan query pesan untuk WebSocket Hub.
// Interface ini memutus ketergantungan langsung WebSocket Hub ke implementasi store.MessageStore (Milestone 2 Decoupling).
type RealtimeMessageManager interface {
	Save(msg store.StoredMessage) error
	UpdateMessageStatus(msgID, roomID, status string) error
	MarkRoomMessagesAsRead(roomID, excludeUserID string) error
	MarkUserMessagesAsDelivered(userID string) ([]string, error)
	ToggleReaction(msgID, roomID, emoji, userID string) (string, error)
	GetRoomHistoryForUser(roomID, userID string, limit int) ([]store.StoredMessage, error)
	GetRoomHistorySince(roomID, userID string, since time.Time, limit int) ([]store.StoredMessage, error)
}

// ActiveCallState mencatat status panggilan WebRTC aktif di room untuk mencegah race condition multi-device (DEC-M34)
// serta menyimpan OfferSDP sementara (TTL 60 dtk) untuk pemulihan cold-start bila SDP > 3500 byte terpotong di FCM.
type ActiveCallState struct {
	CallID         string
	RoomID         string
	CallerID       string
	CallerNickname string
	TenantID       string
	OfferSDP       string
	SDPStripped    bool
	Status         string // "ringing", "answered", "ended"
	AnsweredBy     string // sessionKey / sender client ID yang pertama kali menjawab
	CreatedAt      time.Time
}

type cachedRoomMembers struct {
	members   []string
	expiresAt time.Time
}

type cachedSenderRole struct {
	role      string
	expiresAt time.Time
}

type clusterPublishJob struct {
	broker  broker.MessageBroker
	payload []byte
	label   string
}

const (
	roomMembersCacheTTL     = 5 * time.Minute
	roomMembersCacheMax     = 5000
	senderRoleCacheTTL      = 1 * time.Minute
	senderRoleCacheMax      = 5000
	clusterPublishQueueSize = 1024
	clusterPublishWorkers   = 4
	defaultMentionAllTTL    = 30 * time.Second
	mentionAllCooldownMax   = 2000
	CodeMentionAllCooldown  = "MENTION_ALL_COOLDOWN"
)

// Hub adalah pusat kendali: menyimpan semua client aktif dan room,
// serta bertanggung jawab merutingkan pesan dan broadcast ke room.
type Hub struct {
	nodeID           string
	clients          map[string]*Client            // sessionKey -> *Client
	userClients      map[string]map[string]*Client // userID -> (deviceID -> *Client)
	rooms            map[string]map[string]*Client // roomID -> (sessionKey -> *Client)
	roomMembersCache map[string]cachedRoomMembers  // roomID -> cached memberIdentifiers (bounded + TTL)
	roomMembersMu    sync.RWMutex                  // Mutex terisolasi untuk membership cache
	senderRoleCache  map[string]cachedSenderRole   // "roomID|userID" -> cached group/sub-group role (bounded + TTL)
	senderRoleMu     sync.RWMutex                  // Mutex terisolasi untuk sender role cache
	dedupHistory     map[string]int64              // msgID -> unixTimestamp (idempotency deduplication cache)
	dedupMu          sync.RWMutex                  // Mutex terisolasi untuk deduplication cache
	activeCalls           map[string]*ActiveCallState // roomID -> *ActiveCallState (race condition guard DEC-M34)
	activeCallsMu         sync.RWMutex                // Mutex terisolasi untuk call state tracking
	mentionAllCooldown    map[string]time.Time        // "roomID|senderID" -> last @all timestamp (bounded)
	mentionAllMu          sync.Mutex
	mentionAllCooldownTTL time.Duration
	maxActiveDevices      int // batas perangkat aktif bersamaan per user
	mu               sync.RWMutex
	clientStore      store.ClientStore
	messageStore     RealtimeMessageManager
	roomAuth         RoomAuthorizationChecker
	privacyChecker   PrivacyCallChecker
	groupMod         GroupModerationChecker
	stickerGate      StickerGate
	pushService        *push.Service
	broker             broker.MessageBroker
	asyncBrokerPublish bool
	publishCh          chan clusterPublishJob
	publishOnce        sync.Once

	// accessGate dipanggil untuk setiap pesan masuk dari klien; false berarti akun dibekukan dan koneksinya diputus.
	// Diatur sekali saat wiring, sebelum Hub melayani koneksi.
	accessGate func(userID, tenantID string) bool

	// suspensionGate sama seperti accessGate tetapi untuk akun yang ditangguhkan moderator (nil = tidak ada penangguhan).
	suspensionGate  func(userID string) bool
	maintenanceGate func(userID string) bool

	// liveChatValidator memvalidasi pesan live_chat_message ephemeral (membership, mute/kick, tiket, rate-limit).
	liveChatValidator LiveChatValidator
	// liveEventAccessFilter menyaring penerima event live sensitif (chat/gift/stage) agar non-tiket/kick tidak bocor (MED-09).
	liveEventAccessFilter func(ctx context.Context, liveID, userID string) bool
}

// SetLiveChatValidator memasang validator untuk pesan live chat ephemeral (TypeLiveChatMessage).
func (h *Hub) SetLiveChatValidator(fn LiveChatValidator) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.liveChatValidator = fn
}

func (h *Hub) getLiveChatValidator() LiveChatValidator {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.liveChatValidator
}

// SetLiveEventAccessFilter memasang filter penerima sisi server untuk event live chat/gift/stage.
func (h *Hub) SetLiveEventAccessFilter(fn func(ctx context.Context, liveID, userID string) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.liveEventAccessFilter = fn
}

func (h *Hub) getLiveEventAccessFilter() func(ctx context.Context, liveID, userID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.liveEventAccessFilter
}

// SetSuspensionGate memasang pemeriksa penangguhan: true berarti akun ditangguhkan moderator dan koneksinya diputus.
func (h *Hub) SetSuspensionGate(isSuspended func(userID string) bool) {
	h.suspensionGate = isSuspended
}

// SetAccessGate memasang pemeriksa akses (nil = semua boleh). Dipakai untuk memutus koneksi akun yang dibekukan.
func (h *Hub) SetAccessGate(gate func(userID, tenantID string) bool) {
	h.accessGate = gate
}

func (h *Hub) SetMaintenanceGate(gate func(userID string) bool) {
	h.maintenanceGate = gate
}

// SetAsyncBrokerPublish mengaktifkan worker pool asinkron terbatas untuk broker.Publish
// agar latensi Redis eksternal (mis. Upstash TLS) tidak menahan ReadPump/BroadcastRoom.
// Default NewHub tetap sinkron agar unit test dengan spy broker tetap deterministik.
func (h *Hub) SetAsyncBrokerPublish(enabled bool) {
	h.mu.Lock()
	h.asyncBrokerPublish = enabled
	if enabled {
		h.publishOnce.Do(func() {
			h.publishCh = make(chan clusterPublishJob, clusterPublishQueueSize)
			for i := 0; i < clusterPublishWorkers; i++ {
				go h.clusterPublishWorker()
			}
		})
	}
	h.mu.Unlock()
}

func (h *Hub) clusterPublishWorker() {
	for job := range h.publishCh {
		func(j clusterPublishJob) {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("[Hub %s] recovered panic in async broker publish (%s): %v", h.nodeID[:8], j.label, r)
				}
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := j.broker.Publish(ctx, ClusterEventsChannel, j.payload); err != nil {
				log.Printf("[Hub %s] gagal publish async %s ke broker cluster: %v", h.nodeID[:8], j.label, err)
			}
		}(job)
	}
}

func (h *Hub) publishClusterEvent(b broker.MessageBroker, payload []byte, label string) {
	h.mu.RLock()
	async := h.asyncBrokerPublish
	ch := h.publishCh
	h.mu.RUnlock()

	if async && ch != nil {
		select {
		case ch <- clusterPublishJob{broker: b, payload: payload, label: label}:
		default:
			log.Printf("[Hub %s] antrean publish cluster penuh, melewati %s", h.nodeID[:8], label)
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if pubErr := b.Publish(ctx, ClusterEventsChannel, payload); pubErr != nil {
		log.Printf("[Hub %s] gagal publish %s ke broker cluster: %v", h.nodeID[:8], label, pubErr)
	}
}

// NewHub membuat Hub baru dengan dependency yang disuntikkan.
func NewHub(cs store.ClientStore, ms RealtimeMessageManager) *Hub {
	return &Hub{
		nodeID:           uuid.New().String(),
		clients:          make(map[string]*Client),
		userClients:      make(map[string]map[string]*Client),
		rooms:            make(map[string]map[string]*Client),
		roomMembersCache: make(map[string]cachedRoomMembers),
		senderRoleCache:  make(map[string]cachedSenderRole),
		dedupHistory:          make(map[string]int64),
		activeCalls:           make(map[string]*ActiveCallState),
		mentionAllCooldown:    make(map[string]time.Time),
		mentionAllCooldownTTL: defaultMentionAllTTL,
		maxActiveDevices:      DefaultMaxActiveDevicesPerUser,
		clientStore:      cs,
		messageStore:     ms,
	}
}

// SetMessageManager menyuntikkan RealtimeMessageManager (misal adapter repository domain messaging).
func (h *Hub) SetMessageManager(mm RealtimeMessageManager) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messageStore = mm
}

// SetMessageStore menyuntikkan store.MessageStore (backward-compatible).
func (h *Hub) SetMessageStore(ms store.MessageStore) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.messageStore = ms
}

// SaveMessage menyimpan pesan ke message manager.
func (h *Hub) SaveMessage(msg store.StoredMessage) error {
	_, err := h.SaveMessageWithResult(msg)
	return err
}

// SaveMessageWithResult menyimpan pesan dan mengembalikan inserted=true jika baris baru tersimpan (bukan duplikat).
func (h *Hub) SaveMessageWithResult(msg store.StoredMessage) (bool, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return true, nil
	}
	if saver, ok := ms.(interface {
		SaveWithResult(store.StoredMessage) (bool, error)
	}); ok {
		return saver.SaveWithResult(msg)
	}
	if err := ms.Save(msg); err != nil {
		return false, err
	}
	return true, nil
}

// UpdateMessageStatus memperbarui status tanda terima pesan.
func (h *Hub) UpdateMessageStatus(msgID, roomID, status string) error {
	_, err := h.UpdateMessageStatusForUser(msgID, roomID, "", status)
	return err
}

// UpdateMessageStatusForUser memperbarui status tanda terima secara monotonik (dan opsional menolak self-receipt).
// Mengembalikan updated=true hanya jika status pesan benar-benar berubah.
func (h *Hub) UpdateMessageStatusForUser(msgID, roomID, actorID, status string) (bool, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return true, nil
	}
	if updater, ok := ms.(interface {
		UpdateMessageStatusForUser(msgID, roomID, actorID, status string) (bool, error)
	}); ok {
		return updater.UpdateMessageStatusForUser(msgID, roomID, actorID, status)
	}
	if err := ms.UpdateMessageStatus(msgID, roomID, status); err != nil {
		return false, err
	}
	return true, nil
}

// MarkRoomMessagesAsRead menandai pesan di room sebagai read.
func (h *Hub) MarkRoomMessagesAsRead(roomID, excludeUserID string) error {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return nil
	}
	return ms.MarkRoomMessagesAsRead(roomID, excludeUserID)
}

// MarkUserMessagesAsDelivered menandai pesan user sebagai delivered.
func (h *Hub) MarkUserMessagesAsDelivered(userID string) ([]string, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return nil, nil
	}
	return ms.MarkUserMessagesAsDelivered(userID)
}

// ToggleReaction menambah atau menghapus emoji reaksi pada pesan yang terikat ke roomID tertentu.
func (h *Hub) ToggleReaction(msgID, roomID, emoji, userID string) (string, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return "", nil
	}
	return ms.ToggleReaction(msgID, roomID, emoji, userID)
}

// GetRoomHistoryForUser mengambil riwayat pesan untuk user.
func (h *Hub) GetRoomHistoryForUser(roomID, userID string, limit int) ([]store.StoredMessage, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return nil, nil
	}
	return ms.GetRoomHistoryForUser(roomID, userID, limit)
}

// GetRoomHistorySince mengambil riwayat pesan sejak timestamp tertentu.
func (h *Hub) GetRoomHistorySince(roomID, userID string, since time.Time, limit int) ([]store.StoredMessage, error) {
	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	if ms == nil {
		return nil, nil
	}
	return ms.GetRoomHistorySince(roomID, userID, since, limit)
}

// SetMaxActiveDevices mengatur batas maksimal perangkat aktif bersamaan per user.
func (h *Hub) SetMaxActiveDevices(limit int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if limit <= 0 {
		limit = DefaultMaxActiveDevicesPerUser
	}
	h.maxActiveDevices = limit
}

// SetPushService menyuntikkan push.Service untuk pengiriman notifikasi pesan saat user offline.
func (h *Hub) SetPushService(ps *push.Service) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pushService = ps
	if ps != nil {
		ps.SetDeliveryCallback(func(msgID, roomID, recipientUserID string) {
			if msgID == "" || roomID == "" {
				return
			}
			// Update status pesan menjadi 'delivered' di DB hanya jika belum 'delivered'/'read' (anti-regresi)
			updated, err := h.UpdateMessageStatusForUser(msgID, roomID, recipientUserID, string(StatusDelivered))
			if err == nil && updated {
				// Tentukan tenant dari klien aktif di room (fallback default)
				tenantID := "default"
				h.mu.RLock()
				if room, ok := h.rooms[roomID]; ok {
					for _, rc := range room {
						tenantID = rc.getTenantID()
						break
					}
				}
				h.mu.RUnlock()
				// Broadcast status delivered ke room agar pengirim menerima centang 2 abu-abu
				h.BroadcastRoom(roomID, Message{
					ID:        msgID,
					Type:      TypeReceipt,
					Room:      roomID,
					Status:    StatusDelivered,
					TenantID:  tenantID,
					Timestamp: time.Now().UTC(),
				}, recipientUserID)
			}
		})
	}
}

// SetRoomAuth menyuntikkan RoomAuthorizationChecker untuk resolusi anggota percakapan.
func (h *Hub) SetRoomAuth(ra RoomAuthorizationChecker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.roomAuth = ra
}

// SetUserStore menyuntikkan UserStore opsional (backward-compatibility wrapper ke SetRoomAuth).
func (h *Hub) SetUserStore(us store.UserStore) {
	h.SetRoomAuth(us)
}

// SetPrivacyCallChecker menyuntikkan PrivacyCallChecker untuk memvalidasi panggilan WebRTC ke profil privat.
func (h *Hub) SetPrivacyCallChecker(pcc PrivacyCallChecker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.privacyChecker = pcc
}

// SetGroupModerationChecker memasang validator moderasi grup (mute & izin member) untuk pesan WS.
func (h *Hub) SetGroupModerationChecker(c GroupModerationChecker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.groupMod = c
}

// SetStickerGate memasang validator & PRO gate untuk pesan stiker WS.
func (h *Hub) SetStickerGate(g StickerGate) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stickerGate = g
}

// SetBroker menyuntikkan MessageBroker (Redis / In-Memory) dan mendaftarkan listener cluster.
func (h *Hub) SetBroker(b broker.MessageBroker) {
	h.mu.Lock()
	h.broker = b
	h.mu.Unlock()

	if b == nil {
		return
	}

	// Dengarkan event dari instance server lain via Redis Pub/Sub
	ctx := context.Background()
	err := b.Subscribe(ctx, ClusterEventsChannel, func(channel string, payload []byte) {
		var event ClusterEvent
		if err := json.Unmarshal(payload, &event); err != nil {
			log.Printf("[Hub %s] gagal unmarshal cluster event: %v", h.nodeID[:8], err)
			return
		}

		// Abaikan event yang berasal dari node ini sendiri (Anti-Echo Loop)
		if event.NodeID == h.nodeID {
			return
		}

		if event.TenantID == "" {
			event.TenantID = "default"
		}
		if event.Message.TenantID == "" {
			event.Message.TenantID = event.TenantID
		}

		switch event.EventType {
		case "session_kick":
			log.Printf("[Hub %s] menerima cluster session_kick dari node %s tenant=%s target=%s except=%s",
				h.nodeID[:8], event.NodeID[:8], event.TenantID, event.TargetUserID, event.ExceptDeviceID)
			h.kickClientByUserIDLocal(event.TargetUserID, event.ExceptDeviceID, event.KickReason, event.TenantID)

		case "device_kick":
			log.Printf("[Hub %s] menerima cluster device_kick dari node %s tenant=%s target=%s device=%s",
				h.nodeID[:8], event.NodeID[:8], event.TenantID, event.TargetUserID, event.SenderID)
			h.kickClientByDeviceIDLocal(event.TargetUserID, event.SenderID, event.KickReason, event.TenantID)

		default:
			log.Printf("[Hub %s] menerima cluster event dari node %s tenant=%s room=%s msgID=%s",
				h.nodeID[:8], event.NodeID[:8], event.TenantID, event.RoomID, event.Message.ID)

			// Teruskan pesan ke client lokal yang terhubung di node ini
			if event.TargetUserID != "" {
				h.NotifyUser(event.TargetUserID, event.Message)
			} else {
				h.broadcastLocal(event.RoomID, event.Message, event.SenderID)
			}
		}
	})

	if err != nil {
		log.Printf("[Hub %s] gagal subscribe ke cluster channel %s: %v", h.nodeID[:8], ClusterEventsChannel, err)
	} else {
		log.Printf("[Hub %s] berhasil terhubung ke Cluster Pub/Sub channel '%s'", h.nodeID[:8], ClusterEventsChannel)
	}
}

// NodeID mengembalikan ID unik instance Hub ini.
func (h *Hub) NodeID() string {
	return h.nodeID
}

// Register menambahkan client baru ke registry dengan dukungan multi-device (Level 2).
func (h *Hub) Register(c *Client) {
	if c.SessionKey == "" {
		if c.DeviceID != "" {
			c.SessionKey = fmt.Sprintf("%s:%s", c.ID, c.DeviceID)
		} else {
			c.SessionKey = c.ID
		}
	}
	devKey := c.DeviceID
	if devKey == "" {
		devKey = c.SessionKey
	}

	h.mu.Lock()
	devs, ok := h.userClients[c.ID]
	wasOffline := !ok || len(devs) == 0
	if !ok {
		devs = make(map[string]*Client)
		h.userClients[c.ID] = devs
	}

	var kickClient *Client
	var isSameDevice bool

	// Kasus 1: Reconnect dari perangkat yang sama (hanya jika device_id valid dan cocok)
	if c.DeviceID != "" && devs[c.DeviceID] != nil && devs[c.DeviceID] != c {
		kickClient = devs[c.DeviceID]
		isSameDevice = true
		delete(h.clients, kickClient.SessionKey)
	} else if len(devs) >= h.maxActiveDevices {
		// Kasus 2: Kuota perangkat bersamaan tercapai, lakukan FIFO Eviction (tendang device tertua)
		var oldestClient *Client
		for _, devClient := range devs {
			if oldestClient == nil || devClient.JoinedAt.Before(oldestClient.JoinedAt) {
				oldestClient = devClient
			}
		}
		if oldestClient != nil {
			kickClient = oldestClient
			isSameDevice = false
			oldDevKey := oldestClient.DeviceID
			if oldDevKey == "" {
				oldDevKey = oldestClient.SessionKey
			}
			delete(devs, oldDevKey)
			delete(h.clients, oldestClient.SessionKey)
		}
	}

	var evictedRooms []string
	if kickClient != nil {
		for rID, room := range h.rooms {
			if room[kickClient.SessionKey] == kickClient || room[kickClient.ID] == kickClient {
				delete(room, kickClient.SessionKey)
				delete(room, kickClient.ID)
				evictedRooms = append(evictedRooms, rID)
				if len(room) == 0 {
					delete(h.rooms, rID)
				}
			}
		}
	}

	devs[devKey] = c
	h.clients[c.SessionKey] = c
	h.mu.Unlock()

	for _, rID := range evictedRooms {
		h.BroadcastRoomUsers(rID)
	}
	if wasOffline {
		h.broadcastPresence(c.ID, c.getTenantID(), true)
	}

	if kickClient != nil {
		log.Printf("[Hub %s] pergantian/eviction sesi client %s (isSameDevice=%v | kickDevice=%s newDevice=%s)", h.nodeID[:8], c.ID, isSameDevice, kickClient.DeviceID, c.DeviceID)
		go func(old *Client, sameDev bool) {
			if !sameDev {
				kickMsg := Message{
					ID:        uuid.New().String(),
					Type:      TypeSystem,
					Content:   "SESSION_REPLACED: Akun Anda dibuka dari perangkat lain.",
					Timestamp: time.Now().UTC(),
				}
				old.SafeSend(kickMsg)
				// Berikan grace period flush 500ms agar pesan system sampai ke jaringan klien lambat/medium
				time.Sleep(500 * time.Millisecond)
				if old.conn != nil {
					// Kirim WebSocket Close Control Frame resmi (Code 4001) sebelum soket ditutup
					closeMsg := websocket.FormatCloseMessage(4001, "SESSION_REPLACED: Akun Anda dibuka dari perangkat lain.")
					_ = old.conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(1000*time.Millisecond))
					time.Sleep(100 * time.Millisecond)
					_ = old.conn.Close()
				}
				old.CloseSend()
			} else {
				// Reconnect dari perangkat yang sama (misal refresh browser / reconnect normal)
				time.Sleep(50 * time.Millisecond)
				if old.conn != nil {
					_ = old.conn.Close()
				}
				old.CloseSend()
			}
		}(kickClient, isSameDevice)
	}

	if err := h.clientStore.Set(store.ClientRecord{
		ID:       c.ID,
		Nickname: c.Nickname,
		JoinedAt: c.JoinedAt,
	}); err != nil {
		log.Printf("[Hub] gagal persist client %s: %v", c.ID, err)
	}

	log.Printf("[Hub %s] client terdaftar: id=%s device=%s session=%s nickname=%s | total_koneksi=%d", h.nodeID[:8], c.ID, c.DeviceID, c.SessionKey, c.Nickname, h.count())
}

// JoinRoom mendaftarkan client ke dalam room tertentu.
func (h *Hub) JoinRoom(c *Client, roomID string) {
	cKey := c.SessionKey
	if cKey == "" {
		cKey = c.ID
	}

	var oldRooms []string
	h.mu.Lock()
	// Jika client sebelumnya ada di room lain, bersihkan dulu dari seluruh room lain
	for rID, room := range h.rooms {
		if rID != roomID && (room[cKey] == c || room[c.ID] == c) {
			delete(room, cKey)
			delete(room, c.ID)
			oldRooms = append(oldRooms, rID)
			if len(room) == 0 {
				delete(h.rooms, rID)
			}
		}
	}

	c.RoomID = roomID
	if _, ok := h.rooms[roomID]; !ok {
		h.rooms[roomID] = make(map[string]*Client)
	}
	h.rooms[roomID][cKey] = c

	log.Printf("[Hub %s] client %s (%s - device: %s) bergabung ke room '%s' | member room=%d", h.nodeID[:8], c.ID, c.Nickname, c.DeviceID, roomID, len(h.rooms[roomID]))
	h.mu.Unlock()

	// Broadcast update user list untuk room-room lama
	for _, oldR := range oldRooms {
		h.BroadcastRoomUsers(oldR)
	}

	// Broadcast update user list ke seluruh anggota di room baru
	h.BroadcastRoomUsers(roomID)
}

// LeaveRoom mengeluarkan client dari satu room tertentu tanpa memutus koneksi WebSocket global.
// Dipakai saat klien keluar dari layar chat (Back) atau masuk background agar server tidak lagi menganggap
// perangkat sedang melihat layar room tersebut (sehingga push FCM & @mention personal langsung terkirim).
func (h *Hub) LeaveRoom(c *Client, roomID string) {
	roomID = strings.TrimSpace(roomID)
	if c == nil || roomID == "" {
		return
	}
	cKey := c.SessionKey
	if cKey == "" {
		cKey = c.ID
	}

	removed := false
	remaining := 0
	h.mu.Lock()
	if room, ok := h.rooms[roomID]; ok {
		if room[cKey] == c {
			delete(room, cKey)
			removed = true
		}
		if room[c.ID] == c {
			delete(room, c.ID)
			removed = true
		}
		remaining = len(room)
		if remaining == 0 {
			delete(h.rooms, roomID)
		}
	}
	if c.RoomID == roomID {
		c.RoomID = ""
	}
	h.mu.Unlock()

	if removed {
		log.Printf("[Hub %s] client %s (%s - device: %s) keluar dari room '%s' | sisa member room=%d", h.nodeID[:8], c.ID, c.Nickname, c.DeviceID, roomID, remaining)
		if remaining > 0 {
			h.BroadcastRoomUsers(roomID)
		}
	}
}

// Unregister menghapus client dari registry dan room-nya.
func (h *Hub) Unregister(c *Client) {
	cKey := c.SessionKey
	if cKey == "" {
		cKey = c.ID
	}
	devKey := c.DeviceID
	if devKey == "" {
		devKey = cKey
	}

	h.mu.Lock()
	existing, exists := h.clients[cKey]
	isSameInstance := exists && existing == c
	if isSameInstance {
		delete(h.clients, cKey)
	}
	c.CloseSend()

	var remainingDevsCount int
	if devs, ok := h.userClients[c.ID]; ok {
		if devs[devKey] == c {
			delete(devs, devKey)
		}
		remainingDevsCount = len(devs)
		if remainingDevsCount == 0 {
			delete(h.userClients, c.ID)
		}
	}

	// Hapus client dari SEMUA room yang pernah diikutinya (hanya jika pointer identik dengan c)
	var affectedRooms []string
	for rID, room := range h.rooms {
		removed := false
		if room[cKey] == c {
			delete(room, cKey)
			removed = true
		}
		if room[c.ID] == c {
			delete(room, c.ID)
			removed = true
		}
		if removed {
			affectedRooms = append(affectedRooms, rID)
			if len(room) == 0 {
				delete(h.rooms, rID)
			}
		}
	}
	h.mu.Unlock()

	if !isSameInstance {
		// Koneksi usang yang sudah tergantikan saat reconnect perangkat sama: perbarui room jika sempat tercatat,
		// namun JANGAN hapus presence / koneksi baru yang masih aktif!
		for _, rID := range affectedRooms {
			h.BroadcastRoomUsers(rID)
		}
		return
	}

	// Hanya hapus dari presence store, siarkan offline, dan batalkan panggilan ringing milik caller jika seluruh perangkat offline
	if remainingDevsCount == 0 {
		if err := h.clientStore.Delete(c.ID); err != nil {
			log.Printf("[Hub %s] gagal hapus client %s dari store: %v", h.nodeID[:8], c.ID, err)
		}
		h.broadcastPresence(c.ID, c.getTenantID(), false)

		// Bersihkan activeCalls yang masih ringing bila pemanggil terputus agar HP penerima tidak terus berdering.
		var orphanedCalls []*ActiveCallState
		h.activeCallsMu.Lock()
		for rID, call := range h.activeCalls {
			if call != nil && call.Status == "ringing" && call.CallerID == c.ID {
				orphanedCalls = append(orphanedCalls, call)
				delete(h.activeCalls, rID)
			}
		}
		h.activeCallsMu.Unlock()

		for _, call := range orphanedCalls {
			endMsg := Message{
				ID:        call.CallID,
				Type:      TypeCallEnd,
				Room:      call.RoomID,
				From:      c.ID,
				Nickname:  c.Nickname,
				TenantID:  c.getTenantID(),
				Content:   "Pemanggil terputus",
				Timestamp: time.Now().UTC(),
			}
			h.broadcastLocal(call.RoomID, endMsg, c.ID)
			h.mu.RLock()
			ps := h.pushService
			h.mu.RUnlock()
			if ps != nil {
				ps.NotifyCallCancelled(call.CallID, call.RoomID, c.ID, nil)
			}
		}
	}

	log.Printf("[Hub %s] client keluar: id=%s device=%s | sisa_koneksi=%d", h.nodeID[:8], c.ID, c.DeviceID, h.count())

	// Perbarui daftar user aktif di seluruh room yang terdampak
	for _, rID := range affectedRooms {
		h.BroadcastRoomUsers(rID)
	}
}

// BroadcastRoomUsers mengumpulkan seluruh klien aktif di sebuah room dan mem-broadcast pesan TypeRoomUsers yang terisolasi per tenant.
func (h *Hub) BroadcastRoomUsers(roomID string) {
	if roomID == "" {
		return
	}

	h.mu.RLock()
	room, exists := h.rooms[roomID]
	if !exists || len(room) == 0 {
		h.mu.RUnlock()
		return
	}

	// Kelompokkan client aktif berdasarkan TenantID
	tenantClients := make(map[string][]*Client)
	for _, client := range room {
		tID := client.getTenantID()
		tenantClients[tID] = append(tenantClients[tID], client)
	}
	h.mu.RUnlock()

	// Kirim user list spesifik hanya untuk anggota masing-masing tenant
	for tID, clients := range tenantClients {
		var users []RoomUser
		seenUsers := make(map[string]bool)
		for _, client := range clients {
			if !seenUsers[client.ID] {
				seenUsers[client.ID] = true
				users = append(users, RoomUser{
					ID:          client.ID,
					Username:    client.Username,
					DisplayName: client.DisplayName,
					Nickname:    client.Nickname,
				})
			}
		}

		msg := Message{
			Type:      TypeRoomUsers,
			Room:      roomID,
			Users:     users,
			TenantID:  tID,
			Timestamp: time.Now().UTC(),
		}

		for _, target := range clients {
			if !target.SafeSend(msg) {
				log.Printf("[Hub %s] buffer penuh atau koneksi tertutup saat broadcast room_users ke client %s", h.nodeID[:8], target.ID)
			}
		}
	}
}

// BroadcastGroupSystemEvent mengirimkan pesan notifikasi sistem (TypeSystem) ke seluruh anggota room grup.
// Digunakan untuk event seperti "member bergabung", "member dikeluarkan", "role diubah", "info grup diperbarui".
// Content berisi teks notifikasi yang akan ditampilkan di timeline chat sebagai system bubble.
func (h *Hub) BroadcastGroupSystemEvent(roomID, eventType, content string) {
	h.BroadcastGroupSystemEventWithTenant(roomID, eventType, content, "default")
}

// BroadcastGroupSystemEventWithTenant mengirimkan notifikasi sistem grup dengan scope tenant eksplisit (Milestone 4).
func (h *Hub) BroadcastGroupSystemEventWithTenant(roomID, eventType, content, tenantID string) {
	if roomID == "" || content == "" {
		return
	}
	tID := tenantID
	if tID == "" {
		tID = "default"
	}

	// Invalidasikan cache anggota room karena keanggotaan atau status grup berubah
	h.InvalidateRoomMembersCache(roomID)

	msg := Message{
		ID:        uuid.New().String(),
		Type:      TypeSystem,
		From:      "server",
		Room:      roomID,
		Content:   content,
		TenantID:  tID,
		Timestamp: time.Now().UTC(),
	}
	_ = h.SaveMessage(store.StoredMessage{
		ID:        msg.ID,
		RoomID:    roomID,
		FromID:    "server",
		Nickname:  "Sistem",
		Content:   content,
		Status:    string(StatusDelivered),
		Reactions: "[]",
		Timestamp: msg.Timestamp,
	})
	// Gunakan broadcastLocal; juga publish ke cluster agar semua node meneruskan ke anggota offline
	h.broadcastLocal(roomID, msg, "server")
	h.mu.RLock()
	b := h.broker
	h.mu.RUnlock()
	if b != nil {
		event := ClusterEvent{
			NodeID:   h.nodeID,
			TenantID: tID,
			RoomID:   roomID,
			SenderID: "server",
			Message:  msg,
		}
		if payload, err := json.Marshal(event); err == nil {
			h.publishClusterEvent(b, payload, "group_system_event")
		}
	}
	log.Printf("[Hub %s] group_system_event room=%s type=%s tenant=%s", h.nodeID[:8], roomID, eventType, tID)
}

// getRoomMembers mengambil daftar anggota room dari cache in-memory, atau memuat dari userStore jika cache miss.
func (h *Hub) getRoomMembers(roomID string) []string {
	if roomID == "" {
		return nil
	}
	now := time.Now()
	h.roomMembersMu.RLock()
	cached, ok := h.roomMembersCache[roomID]
	h.roomMembersMu.RUnlock()
	if ok && now.Before(cached.expiresAt) {
		return cached.members
	}

	if h.roomAuth == nil {
		return nil
	}

	members, err := h.roomAuth.GetConversationMemberUsernames(roomID)
	if err != nil || len(members) == 0 {
		return nil
	}

	h.roomMembersMu.Lock()
	if len(h.roomMembersCache) >= roomMembersCacheMax {
		for k, v := range h.roomMembersCache {
			if now.After(v.expiresAt) {
				delete(h.roomMembersCache, k)
			}
		}
		if len(h.roomMembersCache) >= roomMembersCacheMax {
			h.roomMembersCache = make(map[string]cachedRoomMembers)
		}
	}
	h.roomMembersCache[roomID] = cachedRoomMembers{
		members:   members,
		expiresAt: now.Add(roomMembersCacheTTL),
	}
	h.roomMembersMu.Unlock()

	return members
}

// InvalidateRoomMembersCache menghapus cache keanggotaan percakapan (dipanggil saat ada member join/leave/role update).
func (h *Hub) InvalidateRoomMembersCache(roomID string) {
	if roomID == "" {
		return
	}
	h.roomMembersMu.Lock()
	delete(h.roomMembersCache, roomID)
	h.roomMembersMu.Unlock()

	prefix := roomID + "|"
	h.senderRoleMu.Lock()
	for k := range h.senderRoleCache {
		if strings.HasPrefix(k, prefix) {
			delete(h.senderRoleCache, k)
		}
	}
	h.senderRoleMu.Unlock()
}

// UpdateClientProfile memperbarui snapshot profil (displayName, avatarURL, isVerified) seluruh koneksi WS aktif user.
func (h *Hub) UpdateClientProfile(userID, displayName, avatarURL string, isVerified bool) {
	if userID == "" {
		return
	}
	h.mu.RLock()
	devs := h.userClients[userID]
	targets := make([]*Client, 0, len(devs))
	for _, c := range devs {
		if c != nil {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.SetProfile(displayName, avatarURL, isVerified)
	}
}

// getSenderRole mengambil role efektif pengirim di grup/sub-grup dengan cache TTL 1 menit (terbatas).
func (h *Hub) getSenderRole(roomID, userID string) string {
	if roomID == "" || userID == "" || strings.HasPrefix(roomID, "dm_") {
		return ""
	}
	cacheKey := roomID + "|" + userID
	now := time.Now()
	h.senderRoleMu.RLock()
	if cached, ok := h.senderRoleCache[cacheKey]; ok && now.Before(cached.expiresAt) {
		h.senderRoleMu.RUnlock()
		return cached.role
	}
	h.senderRoleMu.RUnlock()

	h.mu.RLock()
	ms := h.messageStore
	h.mu.RUnlock()
	resolver, ok := ms.(interface {
		GetSenderEffectiveRole(roomID, userID string) (string, error)
	})
	if !ok || resolver == nil {
		return ""
	}
	role, err := resolver.GetSenderEffectiveRole(roomID, userID)
	if err != nil {
		return ""
	}
	h.senderRoleMu.Lock()
	if h.senderRoleCache == nil {
		h.senderRoleCache = make(map[string]cachedSenderRole)
	}
	if len(h.senderRoleCache) >= senderRoleCacheMax {
		for k, v := range h.senderRoleCache {
			if !now.Before(v.expiresAt) {
				delete(h.senderRoleCache, k)
			}
		}
		if len(h.senderRoleCache) >= senderRoleCacheMax {
			h.senderRoleCache = make(map[string]cachedSenderRole)
		}
	}
	h.senderRoleCache[cacheKey] = cachedSenderRole{
		role:      role,
		expiresAt: now.Add(senderRoleCacheTTL),
	}
	h.senderRoleMu.Unlock()
	return role
}

// findClientsLocked mencari semua client berdasarkan ID (UUID) atau sessionKey (wajib dipanggil saat h.mu terkunci).
func (h *Hub) findClientsLocked(identifier string) []*Client {
	var res []*Client
	// 1. Cek apakah identifier adalah userID di userClients
	if devs, ok := h.userClients[identifier]; ok {
		for _, c := range devs {
			res = append(res, c)
		}
		if len(res) > 0 {
			return res
		}
	}

	// 2. Cek apakah identifier adalah sessionKey spesifik di clients
	if c, ok := h.clients[identifier]; ok {
		return []*Client{c}
	}

	return nil
}

// findClientLocked mencari satu client (kompatibilitas mundur saat h.mu terkunci).
func (h *Hub) findClientLocked(identifier string) (*Client, bool) {
	clients := h.findClientsLocked(identifier)
	if len(clients) > 0 {
		return clients[0], true
	}
	return nil, false
}

// broadcastLocal mengirimkan pesan hanya ke klien yang terhubung secara fisik di instance Hub ini.
// senderKey dapat berupa SessionKey pengirim (spesifik perangkat) atau ID pengirim.
func (h *Hub) broadcastLocal(roomID string, msg Message, senderKey string) {
	h.broadcastLocalFiltered(roomID, msg, senderKey, nil)
}

func (h *Hub) broadcastLocalFiltered(roomID string, msg Message, senderKey string, allow func(userID string) bool) {
	msgTenant := msg.TenantID
	if msgTenant == "" {
		msgTenant = "default"
	}

	// Ambil daftar anggota percakapan SEBELUM mengambil h.mu.RLock() agar SQL cache-miss tidak pernah menahan global lock Hub!
	var memberIDs []string
	if roomID != "" {
		memberIDs = h.getRoomMembers(roomID)
	}

	h.mu.RLock()
	targetMap := make(map[*Client]bool)

	// 1. Klien lokal yang sedang aktif membuka room ini
	if room, roomExists := h.rooms[roomID]; roomExists {
		for key, client := range room {
			if key == senderKey || client.SessionKey == senderKey {
				continue
			}
			if senderKey == client.ID && len(h.userClients[client.ID]) <= 1 {
				continue
			}
			if client.getTenantID() != msgTenant {
				continue
			}
			// Sinyal WebRTC P2P (Offer, ICE Candidate) tidak boleh dikirimkan ke perangkat lain milik pengirim sendiri
			// Catatan: TypeCallAnswer HARUS dikirim ke perangkat sekunder callee agar dapat menutup modal dering panggilan masuk.
			if (msg.Type == TypeCallOffer || msg.Type == TypeIceCandidate) &&
				(client.ID == msg.From || client.Username == msg.From || client.Nickname == msg.From) {
				continue
			}
			targetMap[client] = true
		}
	}

	// 2. Klien lokal lain yang merupakan anggota percakapan ini (misal di halaman daftar chat / sidebar)
	if len(memberIDs) > 0 {
		for _, mID := range memberIDs {
			clients := h.findClientsLocked(mID)
			for _, client := range clients {
				if client.SessionKey == senderKey || (senderKey == client.ID && len(clients) <= 1) {
					continue
				}
				if client.getTenantID() != msgTenant {
					continue
				}
				// Sinyal WebRTC P2P (Offer, ICE Candidate) tidak boleh dikirimkan ke perangkat lain milik pengirim sendiri
				// Catatan: TypeCallAnswer HARUS dikirim ke perangkat sekunder callee agar dapat menutup modal dering panggilan masuk.
				if (msg.Type == TypeCallOffer || msg.Type == TypeIceCandidate) &&
					(client.ID == msg.From || client.Username == msg.From || client.Nickname == msg.From) {
					continue
				}
				targetMap[client] = true
			}
		}
	}
	h.mu.RUnlock()

	// Kirim pesan ke semua penerima lokal (terfilter bila allow disediakan)
	for target := range targetMap {
		if allow != nil && !allow(target.ID) {
			continue
		}
		if !target.SafeSend(msg) {
			log.Printf("[Hub %s] buffer penuh atau koneksi tertutup untuk client %s di room %s, pesan di-drop", h.nodeID[:8], target.ID, roomID)
		}
	}
}

// BroadcastRoomFiltered mengirimkan event ephemeral ke anggota room lokal yang lolos filter penerima
// (tetap memakai Room=groupID agar 100% kompatibel dengan APK lama).
func (h *Hub) BroadcastRoomFiltered(roomID string, msg Message, senderID string, allow func(userID string) bool) {
	if msg.TenantID == "" {
		msg.TenantID = "default"
	}
	h.broadcastLocalFiltered(roomID, msg, senderID, allow)
}

// BroadcastRoom mengirimkan pesan ke seluruh anggota room lokal dan mem-publish ke Redis cluster broker.
// Jika tipe pesan adalah TypeMessage, pesan akan disimpan secara persisten ke Database oleh node pengirim asal.
func (h *Hub) BroadcastRoom(roomID string, msg Message, senderID string) {
	if msg.TenantID == "" {
		if senderID != "" && senderID != "server" {
			h.mu.RLock()
			if c, ok := h.findClientLocked(senderID); ok && c != nil && c.TenantID != "" {
				msg.TenantID = c.TenantID
			}
			h.mu.RUnlock()
		}
		if msg.TenantID == "" {
			msg.TenantID = "default"
		}
	}
	if msg.Type == TypeCallOffer && !h.authorizeCallOffer(roomID, msg, senderID) {
		return
	}
	// Validasi mention fail-closed: verifikasi user ID yang di-mention adalah anggota room yang sah (DEC-013)
	// serta dukung token @all khusus grup (grp_*) dengan cooldown 30 detik.
	// Jika msg.SkipPersist == true (dari client.go), validasi & cooldown sudah dijalankan sebelum SaveMessageWithResult.
	if !msg.SkipPersist && len(msg.Mentions) > 0 {
		sanitized, cooldownErr := h.sanitizeAndCheckMentions(roomID, msg.From, msg.Mentions)
		if cooldownErr {
			h.NotifyUser(msg.From, Message{
				Type:      TypeSystem,
				From:      "server",
				Code:      CodeMentionAllCooldown,
				Room:      roomID,
				RequestID: msg.RequestID,
				Content:   "Tunggu sebentar sebelum menyebut @all lagi.",
				Timestamp: time.Now().UTC(),
			})
			return
		}
		msg.Mentions = sanitized
	}

	// 0. Proteksi Race Condition WebRTC Call State (DEC-M34): Mencegah dua device menjawab bersamaan
	var cancelPushCallerID string
	if msg.Type == TypeCallOffer {
		h.activeCallsMu.Lock()
		if len(h.activeCalls) > 500 {
			now := time.Now()
			for rID, cState := range h.activeCalls {
				if now.Sub(cState.CreatedAt) > 2*time.Hour {
					delete(h.activeCalls, rID)
				}
			}
		}
		h.activeCalls[roomID] = &ActiveCallState{
			CallID:         msg.ID,
			RoomID:         roomID,
			CallerID:       msg.From,
			CallerNickname: msg.Nickname,
			TenantID:       msg.TenantID,
			OfferSDP:       msg.SDP,
			SDPStripped:    len(msg.SDP) > 3500,
			Status:         "ringing",
			CreatedAt:      time.Now(),
		}
		h.activeCallsMu.Unlock()
	} else if msg.Type == TypeCallAnswer {
		h.activeCallsMu.Lock()
		call, exists := h.activeCalls[roomID]
		if !exists {
			// Panggilan sudah dibatalkan/berakhir sebelum jawaban tiba -> jangan hidupkan ulang sebagai "answered".
			h.activeCallsMu.Unlock()
			h.mu.RLock()
			if c, ok := h.findClientLocked(senderID); ok && c != nil {
				c.SafeSend(Message{
					ID:        msg.ID,
					Type:      TypeCallEnd,
					Room:      roomID,
					TenantID:  msg.TenantID,
					Content:   "Panggilan sudah berakhir",
					Timestamp: time.Now().UTC(),
				})
			}
			h.mu.RUnlock()
			return
		}
		if call.Status == "answered" && call.AnsweredBy != "" && call.AnsweredBy != senderID {
			h.activeCallsMu.Unlock()
			log.Printf("⚠️ [Hub %s] Race condition prevented: room %s call sudah dijawab oleh %s, menolak duplicate answer dari %s",
				h.nodeID[:8], roomID, safePrefix(call.AnsweredBy, 8), safePrefix(senderID, 8))
			// Kirim sinyal call_busy langsung ke perangkat kedua yang terlambat
			h.mu.RLock()
			if c, ok := h.findClientLocked(senderID); ok && c != nil {
				busyMsg := Message{
					Type:      TypeCallBusy,
					Room:      roomID,
					Content:   "Panggilan sudah dijawab di perangkat lain",
					Timestamp: time.Now().UTC(),
				}
				c.SafeSend(busyMsg)
			}
			h.mu.RUnlock()
			return
		}

		call.Status = "answered"
		if senderID != "" {
			call.AnsweredBy = senderID
		}
		cancelPushCallerID = call.CallerID
		h.activeCallsMu.Unlock()
	} else if msg.Type == TypeCallReject {
		h.activeCallsMu.Lock()
		call, exists := h.activeCalls[roomID]
		if exists && call.Status == "answered" {
			h.activeCallsMu.Unlock()
			log.Printf("⚠️ [Hub %s] Mengabaikan call_reject di room %s karena panggilan sudah aktif/dijawab oleh %s (pengirim reject: %s)",
				h.nodeID[:8], roomID, safePrefix(call.AnsweredBy, 8), safePrefix(senderID, 8))
			return
		}
		if exists {
			cancelPushCallerID = call.CallerID
		}
		delete(h.activeCalls, roomID)
		h.activeCallsMu.Unlock()
	} else if msg.Type == TypeCallEnd || msg.Type == TypeCallBusy {
		h.activeCallsMu.Lock()
		if call, exists := h.activeCalls[roomID]; exists {
			cancelPushCallerID = call.CallerID
		}
		delete(h.activeCalls, roomID)
		h.activeCallsMu.Unlock()
	}

	// Persist ordinary messages before any local/cluster fanout or push.
	// 2. Simpan ke database jika tipe pesan chat biasa (kecuali sudah disimpan sebelumnya seperti onMessage / ForwardMessage)
	if msg.Type == TypeMessage {
		if !msg.SkipPersist {
			if msg.ID == "" {
				msg.ID = uuid.New().String()
			}
			if msg.Status == "" {
				msg.Status = StatusSent
			}

			var replyToID, replyToNickname, replyToContent string
			if msg.ReplyTo != nil {
				replyToID = msg.ReplyTo.ID
				replyToNickname = msg.ReplyTo.Nickname
				replyToContent = msg.ReplyTo.Content
			}

			mentionsJSON := "[]"
			if len(msg.Mentions) > 0 {
				if data, err := json.Marshal(msg.Mentions); err == nil {
					mentionsJSON = string(data)
				}
			}

			inserted, err := h.SaveMessageWithResult(store.StoredMessage{
				TenantID:        msg.TenantID,
				ID:              msg.ID,
				RoomID:          roomID,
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
			if err != nil {
				log.Printf("[Hub %s] gagal menyimpan pesan ke database: %v", h.nodeID, err)
				return
			}
			if !inserted {
				return
			}
			if len(msg.Mentions) > 0 {
				h.recordMessageMentions(roomID, msg.ID, msg.From, msg.Mentions, msg.Timestamp)
			}
		}
		h.broadcastLocal(roomID, msg, senderID)

		// Kirim Push Notification ke seluruh anggota percakapan yang sedang offline/tidak di room
		h.mu.RLock()
		ps := h.pushService
		var onlineIDs []string
		if room, ok := h.rooms[roomID]; ok {
			for _, c := range room {
				onlineIDs = append(onlineIDs, c.ID, c.Nickname, c.Username)
			}
		}
		h.mu.RUnlock()

		if ps != nil {
			ps.NotifyOfflineRecipients(msg.ID, roomID, msg.From, msg.Nickname, msg.Content, msg.MediaType, onlineIDs, msg.Mentions)
		}
	} else if msg.Type == TypeCallOffer {
		h.broadcastLocal(roomID, msg, senderID)
		h.mu.RLock()
		ps := h.pushService
		var onlineIDs []string
		if room, ok := h.rooms[roomID]; ok {
			for _, c := range room {
				onlineIDs = append(onlineIDs, c.ID, c.Nickname, c.Username)
			}
		}
		h.mu.RUnlock()

		if ps != nil {
			ps.NotifyIncomingCall(msg.ID, roomID, msg.From, msg.Nickname, "", msg.SDP, onlineIDs)
		}
	} else if msg.Type == TypeCallEnd || msg.Type == TypeCallReject || msg.Type == TypeCallAnswer {
		h.broadcastLocal(roomID, msg, senderID)
		h.mu.RLock()
		ps := h.pushService
		var onlineIDs []string
		if room, ok := h.rooms[roomID]; ok {
			for _, c := range room {
				onlineIDs = append(onlineIDs, c.ID, c.Nickname, c.Username)
			}
		}
		h.mu.RUnlock()

		if ps != nil {
			notifySkipCaller := cancelPushCallerID
			if notifySkipCaller == "" {
				notifySkipCaller = msg.From
			}
			ps.NotifyCallCancelled(msg.ID, roomID, notifySkipCaller, onlineIDs)
		}
	} else {
		h.broadcastLocal(roomID, msg, senderID)
	}

	// 3. Publish event ke Redis Message Broker untuk disinkronkan ke instance Go lainnya
	h.mu.RLock()
	b := h.broker
	h.mu.RUnlock()

	if b != nil {
		event := ClusterEvent{
			NodeID:   h.nodeID,
			TenantID: msg.TenantID,
			RoomID:   roomID,
			SenderID: senderID,
			Message:  msg,
		}

		if payload, err := json.Marshal(event); err == nil {
			h.publishClusterEvent(b, payload, "room_event")
		}
	}
}

// sendRoomHistory mengambil riwayat pesan dari database dan mengirimkannya langsung ke socket client peminta.
// Hal ini mencegah kesalahan routing paket history pada skenario multi-device (misal: laptop + HP).
// Jika sinceStr diberikan dan valid (RFC3339), hanya mengambil pesan delta yang lebih baru dari checkpoint.
func (h *Hub) sendRoomHistory(c *Client, roomID string, sinceStr ...string) {
	if c == nil {
		return
	}

	var sinceTime time.Time
	if len(sinceStr) > 0 && strings.TrimSpace(sinceStr[0]) != "" {
		raw := strings.TrimSpace(sinceStr[0])
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			sinceTime = t
		} else if t, err := time.Parse(time.RFC3339, raw); err == nil {
			sinceTime = t
		}
	}

	var history []store.StoredMessage
	var err error

	if !sinceTime.IsZero() {
		history, err = h.GetRoomHistorySince(roomID, c.ID, sinceTime, 100)
	} else {
		history, err = h.GetRoomHistoryForUser(roomID, c.ID, 50)
	}
	if err != nil {
		log.Printf("[Hub %s] gagal mengambil history untuk room %s: %v", h.nodeID[:8], roomID, err)
		historyMsg := Message{
			Type:      TypeHistory,
			From:      "server",
			To:        c.ID,
			Room:      roomID,
			Timestamp: time.Now().UTC(),
			Messages:  []Message{},
		}
		if !c.SafeSend(historyMsg) {
			log.Printf("[Hub %s] buffer penuh saat mengirim error history ke client %s (session %s)", h.nodeID[:8], c.ID, c.SessionKey)
		}
		return
	}

	msgs := make([]Message, 0, len(history))
	for _, m := range history {
		status := StatusSent
		if m.Status != "" {
			status = MessageStatus(m.Status)
		}

		var replyTo *ReplyTarget
		if m.ReplyToID != "" {
			replyTo = &ReplyTarget{
				ID:       m.ReplyToID,
				Nickname: m.ReplyToNickname,
				Content:  m.ReplyToContent,
			}
		}

		var reactions []ReactionItem
		if m.Reactions != "" && m.Reactions != "[]" {
			_ = json.Unmarshal([]byte(m.Reactions), &reactions)
		}

		var mentions []string
		if m.Mentions != "" && m.Mentions != "[]" {
			_ = json.Unmarshal([]byte(m.Mentions), &mentions)
		}

		msgType := TypeMessage
		if m.FromID == "server" {
			msgType = TypeSystem
		}

		msgs = append(msgs, Message{
			ID:             m.ID,
			Type:           msgType,
			From:           m.FromID,
			To:             m.ToID,
			Room:           m.RoomID,
			Nickname:       m.Nickname,
			AvatarURL:      m.AvatarURL,
			IsVerified:     m.IsVerified,
			SenderUsername: m.SenderUsername,
			SenderRole:     m.SenderRole,
			Content:        m.Content,
			Status:         status,
			ReplyTo:        replyTo,
			Reactions:      reactions,
			MediaURL:       m.MediaURL,
			MediaType:      m.MediaType,
			FileName:       m.FileName,
			FileSize:       m.FileSize,
			MediaStatus:    m.MediaStatus,
			IsDeleted:      m.IsDeleted,
			IsEdited:       m.IsEdited,
			EditedAt:       m.EditedAt,
			IsForwarded:    m.IsForwarded,
			Mentions:       mentions,
			Timestamp:      m.Timestamp,
		})
	}

	historyMsg := Message{
		Type:      TypeHistory,
		From:      "server",
		To:        c.ID,
		Room:      roomID,
		Timestamp: time.Now().UTC(),
		Messages:  msgs,
	}

	if !c.SafeSend(historyMsg) {
		log.Printf("[Hub %s] buffer penuh saat mengirim history ke client %s (session %s)", h.nodeID[:8], c.ID, c.SessionKey)
	}
}

// GetClient mengambil client berdasarkan sessionKey atau userID.
func (h *Hub) GetClient(id string) (*Client, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if c, ok := h.clients[id]; ok {
		return c, true
	}
	if devs, ok := h.userClients[id]; ok {
		for _, c := range devs {
			return c, true
		}
	}
	return nil, false
}

// notifyClient mengirim pesan ke satu client spesifik.
func (h *Hub) notifyClient(clientID string, msg Message) {
	h.mu.RLock()
	c, ok := h.clients[clientID]
	if !ok {
		if devs, devOk := h.userClients[clientID]; devOk {
			for _, devC := range devs {
				c = devC
				ok = true
				break
			}
		}
	}
	h.mu.RUnlock()
	if !ok || c == nil {
		return
	}
	c.SafeSend(msg)
}

// NotifyUser mengirimkan pesan WebSocket langsung ke satu user (seluruh perangkat aktifnya).
func (h *Hub) NotifyUser(userID string, msg Message) {
	msgTenant := msg.TenantID
	if msgTenant == "" {
		msgTenant = "default"
	}

	h.mu.RLock()
	targets := h.findClientsLocked(userID)
	h.mu.RUnlock()
	for _, c := range targets {
		if c.getTenantID() != msgTenant {
			continue
		}
		if !c.SafeSend(msg) {
			log.Printf("[Hub %s] buffer penuh untuk user %s (%s), pesan di-drop", h.nodeID[:8], userID, c.DeviceID)
		}
	}
}

// NotifyUsers mengirimkan pesan WebSocket langsung ke sejumlah target user IDs (seluruh perangkat aktif).
// Juga mem-publish event ke cluster Redis jika broker aktif.
func (h *Hub) NotifyUsers(userIDs []string, msg Message) {
	if len(userIDs) == 0 {
		return
	}

	msgTenant := msg.TenantID
	if msgTenant == "" {
		msgTenant = "default"
	}
	msg.TenantID = msgTenant

	h.mu.RLock()
	var targets []*Client
	for _, uid := range userIDs {
		for _, c := range h.findClientsLocked(uid) {
			if c.getTenantID() == msgTenant {
				targets = append(targets, c)
			}
		}
	}
	b := h.broker
	h.mu.RUnlock()

	for _, c := range targets {
		if !c.SafeSend(msg) {
			log.Printf("[Hub %s] buffer penuh untuk client %s (%s), notifikasi di-drop", h.nodeID[:8], c.ID, c.DeviceID)
		}
	}

	if b != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		for _, uid := range userIDs {
			event := ClusterEvent{
				NodeID:       h.nodeID,
				TenantID:     msgTenant,
				RoomID:       msg.Room,
				TargetUserID: uid,
				Message:      msg,
			}
			if payload, err := json.Marshal(event); err == nil {
				_ = b.Publish(ctx, ClusterEventsChannel, payload)
			}
		}
	}
}

func (h *Hub) count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// IsDuplicateAndRecord memeriksa apakah msgID sudah pernah diproses dalam rentang waktu ttl.
// Jika pesan sudah pernah tercatat (duplikat), mengembalikan true.
// Jika belum ada, mencatat msgID dengan timestamp sekarang dan mengembalikan false.
// IsUserOnline memeriksa status online user secara O(1) dari RAM Hub (0 query database).
func (h *Hub) IsUserOnline(userID, tenantID string) bool {
	if userID == "" {
		return false
	}
	if tenantID == "" {
		tenantID = "default"
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	devs, ok := h.userClients[userID]
	if !ok || len(devs) == 0 {
		return false
	}
	for _, c := range devs {
		if c != nil && c.getTenantID() == tenantID {
			return true
		}
	}
	return false
}

// broadcastPresence menyiarkan status online/offline ringan ke room DM aktif yang melibatkan userID pada tenant yang sama (0 query DB).
func (h *Hub) broadcastPresence(userID, tenantID string, online bool) {
	if userID == "" {
		return
	}
	if tenantID == "" {
		tenantID = "default"
	}
	status := MessageStatus("offline")
	if online {
		status = MessageStatus("online")
	}

	h.mu.RLock()
	var targets []*Client
	var targetRooms []string
	for rID, room := range h.rooms {
		if !strings.HasPrefix(rID, "dm_") || !strings.Contains(rID, userID) {
			continue
		}
		for _, peer := range room {
			if peer != nil && peer.ID != userID && peer.getTenantID() == tenantID {
				targets = append(targets, peer)
				targetRooms = append(targetRooms, rID)
			}
		}
	}
	h.mu.RUnlock()

	now := time.Now().UTC()
	for i, peer := range targets {
		peer.SafeSend(Message{
			Type:      TypePresence,
			From:      userID,
			Room:      targetRooms[i],
			Status:    status,
			TenantID:  tenantID,
			Timestamp: now,
		})
	}
}

// GetPendingStrippedOffer mengembalikan SDP offer aktif (< 60 dtk) untuk pemulihan cold-start bila SDP > 3500 byte terpotong di FCM.
func (h *Hub) GetPendingStrippedOffer(roomID, receiverID, tenantID string) *Message {
	if roomID == "" || receiverID == "" {
		return nil
	}
	if tenantID == "" {
		tenantID = "default"
	}
	h.activeCallsMu.RLock()
	call, exists := h.activeCalls[roomID]
	if !exists || call == nil || call.Status != "ringing" || !call.SDPStripped || call.OfferSDP == "" {
		h.activeCallsMu.RUnlock()
		return nil
	}
	if time.Since(call.CreatedAt) > 60*time.Second || call.CallerID == receiverID {
		h.activeCallsMu.RUnlock()
		return nil
	}
	callTenant := call.TenantID
	if callTenant == "" {
		callTenant = "default"
	}
	if callTenant != tenantID {
		h.activeCallsMu.RUnlock()
		return nil
	}
	msg := Message{
		ID:        call.CallID,
		Type:      TypeCallOffer,
		Room:      roomID,
		From:      call.CallerID,
		Nickname:  call.CallerNickname,
		SDP:       call.OfferSDP,
		TenantID:  callTenant,
		Timestamp: call.CreatedAt.UTC(),
	}
	h.activeCallsMu.RUnlock()
	return &msg
}

// IsDuplicate memeriksa apakah msgID sudah ada di cache dedup (read-only, tanpa mencatat).
func (h *Hub) IsDuplicate(msgID string, ttl time.Duration) bool {
	if msgID == "" {
		return false
	}
	cutoff := time.Now().UnixNano() - ttl.Nanoseconds()
	h.dedupMu.RLock()
	ts, exists := h.dedupHistory[msgID]
	h.dedupMu.RUnlock()
	return exists && ts >= cutoff
}

// RecordDedup mencatat msgID ke cache dedup setelah persistensi DB berhasil.
func (h *Hub) RecordDedup(msgID string, ttl time.Duration) {
	if msgID == "" {
		return
	}
	now := time.Now().UnixNano()
	cutoff := now - ttl.Nanoseconds()
	h.dedupMu.Lock()
	h.dedupHistory[msgID] = now
	if len(h.dedupHistory) > 2000 {
		for id, ts := range h.dedupHistory {
			if ts < cutoff {
				delete(h.dedupHistory, id)
			}
		}
	}
	h.dedupMu.Unlock()
}

func (h *Hub) IsDuplicateAndRecord(msgID string, ttl time.Duration) bool {
	if msgID == "" {
		return false
	}
	now := time.Now().UnixNano()
	cutoff := now - ttl.Nanoseconds()

	h.dedupMu.Lock()
	defer h.dedupMu.Unlock()

	if ts, exists := h.dedupHistory[msgID]; exists {
		if ts >= cutoff {
			return true // Duplikat dalam rentang TTL
		}
	}

	// Simpan timestamp pemrosesan pesan (dalam nanodetik)
	h.dedupHistory[msgID] = now

	// Optimistic periodic cleanup: jika map melebihi 2000 entri, bersihkan entri yang sudah expired
	if len(h.dedupHistory) > 2000 {
		for id, ts := range h.dedupHistory {
			if ts < cutoff {
				delete(h.dedupHistory, id)
			}
		}
	}

	return false
}

// KickClientByUserID mengirimkan sinyal SESSION_REPLACED / kick dan menutup koneksi WebSocket
// untuk seluruh koneksi milik userID tertentu. Jika exceptDeviceID diisi, hanya menendang perangkat selain device tersebut.
// Selain menendang klien lokal, method ini mem-publish event ke Redis Pub/Sub agar instance lain ikut menendang perangkat target.
func (h *Hub) KickClientByUserID(userID, exceptDeviceID, reason string) {
	h.KickClientByUserIDWithTenant(userID, exceptDeviceID, reason, "default")
}

// KickClientByUserIDWithTenant mengirimkan sinyal kick dengan scope tenant eksplisit (Milestone 4).
func (h *Hub) KickClientByUserIDWithTenant(userID, exceptDeviceID, reason, tenantID string) {
	tID := tenantID
	if tID == "" {
		tID = "default"
	}

	if reason == "" {
		reason = "SESSION_REPLACED: Akun Anda dibuka dari perangkat lain."
	}

	// 1. Eksekusi kick pada klien lokal yang terhubung ke instance ini
	h.kickClientByUserIDLocal(userID, exceptDeviceID, reason, tID)

	// 2. Publish ke Redis Pub/Sub agar node instance lain ikut menendang
	h.mu.RLock()
	b := h.broker
	h.mu.RUnlock()

	if b != nil {
		kickEvent := ClusterEvent{
			NodeID:         h.nodeID,
			TenantID:       tID,
			EventType:      "session_kick",
			TargetUserID:   userID,
			ExceptDeviceID: exceptDeviceID,
			KickReason:     reason,
		}
		if payload, err := json.Marshal(kickEvent); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if pubErr := b.Publish(ctx, ClusterEventsChannel, payload); pubErr != nil {
				log.Printf("[Hub %s] gagal publish session_kick ke broker cluster: %v", h.nodeID[:8], pubErr)
			}
		}
	}
}

func (h *Hub) kickClientByUserIDLocal(userID, exceptDeviceID, reason string, tenantID ...string) {
	tID := ""
	if len(tenantID) > 0 {
		tID = tenantID[0]
	}

	h.mu.RLock()
	var targets []*Client
	if devs, ok := h.userClients[userID]; ok {
		for devID, c := range devs {
			if exceptDeviceID != "" && devID == exceptDeviceID {
				continue
			}
			if tID != "" && c.getTenantID() != tID {
				continue
			}
			targets = append(targets, c)
		}
	} else if c, ok := h.clients[userID]; ok {
		if (exceptDeviceID == "" || c.DeviceID != exceptDeviceID) && (tID == "" || c.getTenantID() == tID) {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	if len(targets) == 0 {
		return
	}

	if reason == "" {
		reason = "SESSION_REPLACED: Akun Anda dibuka dari perangkat lain."
	}

	for _, client := range targets {
		log.Printf("[Hub %s] kick client %s (deviceID=%s | exceptDevice=%s | reason=%s | tenant=%s)", h.nodeID[:8], userID, client.DeviceID, exceptDeviceID, reason, client.getTenantID())
		go func(c *Client) {
			kickMsg := Message{
				ID:        uuid.New().String(),
				Type:      TypeSystem,
				Content:   reason,
				TenantID:  c.getTenantID(),
				Timestamp: time.Now().UTC(),
			}
			c.SafeSend(kickMsg)
			time.Sleep(500 * time.Millisecond)
			if c.conn != nil {
				closeMsg := websocket.FormatCloseMessage(kickCloseCode(reason), reason)
				_ = c.conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(1000*time.Millisecond))
				time.Sleep(100 * time.Millisecond)
				_ = c.conn.Close()
			}
		}(client)
	}
}

// KickClientByDeviceID menendang koneksi WebSocket dari device tertentu milik user tertentu.
// Dipanggil saat admin/user melakukan remote logout dari satu perangkat spesifik.
// Selain menendang klien lokal, method ini mem-publish event ke Redis Pub/Sub agar instance lain ikut menendang perangkat target.
func (h *Hub) KickClientByDeviceID(userID, deviceID, reason string) {
	h.KickClientByDeviceIDWithTenant(userID, deviceID, reason, "default")
}

// KickClientByDeviceIDWithTenant menendang koneksi WebSocket device tertentu dengan scope tenant eksplisit (Milestone 4).
func (h *Hub) KickClientByDeviceIDWithTenant(userID, deviceID, reason, tenantID string) {
	tID := tenantID
	if tID == "" {
		tID = "default"
	}

	if reason == "" {
		reason = "DEVICE_KICKED: Perangkat ini telah dikeluarkan dari jarak jauh."
	}

	// 1. Eksekusi kick pada klien lokal jika terhubung ke instance ini
	h.kickClientByDeviceIDLocal(userID, deviceID, reason, tID)

	// 2. Publish ke Redis Pub/Sub agar node instance lain ikut menendang
	h.mu.RLock()
	b := h.broker
	h.mu.RUnlock()

	if b != nil {
		kickEvent := ClusterEvent{
			NodeID:       h.nodeID,
			TenantID:     tID,
			EventType:    "device_kick",
			TargetUserID: userID,
			SenderID:     deviceID, // reuse SenderID untuk menampung deviceID target
			KickReason:   reason,
		}
		if payload, err := json.Marshal(kickEvent); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if pubErr := b.Publish(ctx, ClusterEventsChannel, payload); pubErr != nil {
				log.Printf("[Hub %s] gagal publish device_kick ke broker cluster: %v", h.nodeID[:8], pubErr)
			}
		}
	}
}

func (h *Hub) kickClientByDeviceIDLocal(userID, deviceID, reason string, tenantID ...string) {
	tID := ""
	if len(tenantID) > 0 {
		tID = tenantID[0]
	}

	h.mu.RLock()
	var client *Client
	if devs, ok := h.userClients[userID]; ok {
		if c, found := devs[deviceID]; found {
			if tID == "" || c.getTenantID() == tID {
				client = c
			}
		}
	}
	if client == nil {
		if c, ok := h.clients[userID]; ok && c.DeviceID == deviceID {
			if tID == "" || c.getTenantID() == tID {
				client = c
			}
		}
	}
	h.mu.RUnlock()

	if client == nil {
		return
	}

	if reason == "" {
		reason = "DEVICE_KICKED: Perangkat ini telah dikeluarkan dari jarak jauh."
	}

	log.Printf("[Hub %s] kick device %s milik user %s (reason=%s | tenant=%s)", h.nodeID[:8], deviceID, userID, reason, client.getTenantID())
	go func(c *Client) {
		kickMsg := Message{
			ID:        uuid.New().String(),
			Type:      TypeSystem,
			Content:   reason,
			TenantID:  c.getTenantID(),
			Timestamp: time.Now().UTC(),
		}
		c.SafeSend(kickMsg)
		time.Sleep(500 * time.Millisecond)
		if c.conn != nil {
			closeMsg := websocket.FormatCloseMessage(kickCloseCode(reason), reason)
			_ = c.conn.WriteControl(websocket.CloseMessage, closeMsg, time.Now().Add(1000*time.Millisecond))
			time.Sleep(100 * time.Millisecond)
			_ = c.conn.Close()
		}
	}(client)
}

// kickCloseCode memilih kode penutupan untuk tendangan paksa. Penangguhan akun memakai CloseCodeSuspended (4004), BUKAN
// 4001: klien menganggap 4001 sebagai "sesi digantikan" dan menghapus kunci E2EE serta data lokal, padahal akun yang
// ditangguhkan bisa dipulihkan dan pemiliknya tidak boleh kehilangan pesan lamanya.
func kickCloseCode(reason string) int {
	if strings.HasPrefix(reason, "ACCOUNT_SUSPENDED") {
		return CloseCodeSuspended
	}
	return 4001
}

// A public author can have non-following readers. Invalidate local sessions
// without disclosing the author, new setting or audience. Other nodes and
// dropped frames are covered by the foreground batched visibility check.
func (h *Hub) InvalidateFeed(tenant string) {
	msg := Message{Type: MessageType("feed_policy_changed"), TenantID: tenant}
	h.mu.RLock()
	var targets []*Client
	for _, devices := range h.userClients {
		for _, c := range devices {
			if c != nil && c.getTenantID() == tenant {
				targets = append(targets, c)
			}
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.SafeSend(msg)
	}
}

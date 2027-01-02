package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/bms-del112/wuzz-chat/internal/feed"
	"github.com/bms-del112/wuzz-chat/internal/shared/netutil"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

// ErrSubscriptionExpired menandakan endpoint push sudah kedaluwarsa atau tidak valid di push service.
var ErrSubscriptionExpired = errors.New("push subscription expired or invalid")

// PushProvider adalah antarmuka untuk provider pengiriman push notification (Web Push, FCM, APNs).
type PushProvider interface {
	Name() string
	Send(ctx context.Context, sub store.PushSubscription, payload []byte) error
}

// Service mengelola pengiriman push notification via standard Web Push (VAPID) dan gateway FCM/Mobile.
type Service struct {
	vapidPublicKey   string
	vapidPrivateKey  string
	vapidSubject     string
	userStore        store.UserStore
	deliveryCallback func(msgID, roomID, recipientUserID string)
	webpushProvider  PushProvider
	fcmProvider      PushProvider
	lastCallPushTime map[string]time.Time
	mu               sync.RWMutex

	// recipientFilter menyaring penerima push (nil = semua boleh). Dipakai untuk tidak mengirim isi pesan ke akun yang dibekukan.
	recipientFilter func(userIDs []string) []string
	// groupTitleResolver mengambil nama grup/ruang untuk judul notifikasi sistem (mis. kartu voice room).
	groupTitleResolver func(groupID string) string
}

// SetGroupTitleResolver memasang fungsi pemetaan roomID -> judul grup agar notifikasi kartu ruang suara
// menampilkan nama grup, bukan "Sistem".
func (s *Service) SetGroupTitleResolver(resolver func(groupID string) string) {
	s.mu.Lock()
	s.groupTitleResolver = resolver
	s.mu.Unlock()
}

func (s *Service) resolveGroupTitle(roomID string) string {
	s.mu.RLock()
	resolver := s.groupTitleResolver
	s.mu.RUnlock()
	if resolver == nil || strings.TrimSpace(roomID) == "" {
		return ""
	}
	return strings.TrimSpace(resolver(roomID))
}

func formatVoiceRoomCardPush(content string) (mode string, body string) {
	trimmed := strings.TrimSpace(content)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "podcast:") {
		topic := strings.TrimSpace(trimmed[len("podcast:"):])
		if topic != "" {
			return "podcast", "🎧 Podcast dimulai: " + topic
		}
		return "podcast", "🎧 Podcast sedang berlangsung"
	}
	if strings.HasPrefix(lower, "meeting:") {
		topic := strings.TrimSpace(trimmed[len("meeting:"):])
		if topic != "" {
			return "meeting", "🎙️ Meeting dimulai: " + topic
		}
		return "meeting", "🎙️ Meeting sedang berlangsung"
	}
	if trimmed != "" {
		return "meeting", "🎙️ Obrolan suara: " + trimmed
	}
	return "meeting", "🎙️ Obrolan suara sedang berlangsung"
}

// SetRecipientFilter memasang penyaring penerima push; fungsi mengembalikan hanya user ID yang boleh menerima notifikasi.
func (s *Service) SetRecipientFilter(filter func(userIDs []string) []string) {
	s.mu.Lock()
	s.recipientFilter = filter
	s.mu.Unlock()
}

// allowedRecipients menerapkan recipientFilter (jika ada) pada daftar penerima.
func (s *Service) allowedRecipients(userIDs []string) []string {
	s.mu.RLock()
	filter := s.recipientFilter
	s.mu.RUnlock()
	if filter == nil {
		return userIDs
	}
	return filter(userIDs)
}

// SetDeliveryCallback menetapkan fungsi callback saat push notification berhasil diterima push service (Delivery ACK).
func (s *Service) SetDeliveryCallback(cb func(msgID, roomID, recipientUserID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deliveryCallback = cb
}

// NotificationPayload merepresentasikan struktur payload data JSON yang dikirimkan ke Service Worker.
type NotificationPayload struct {
	Title     string                 `json:"title"`
	Body      string                 `json:"body"`
	Icon      string                 `json:"icon,omitempty"`
	Badge     string                 `json:"badge,omitempty"`
	Tag       string                 `json:"tag,omitempty"`
	Data      map[string]interface{} `json:"data,omitempty"`
	Timestamp int64                  `json:"timestamp"`
}

// NewService membuat dan menginisialisasi Push Service.
func NewService(userStore store.UserStore) *Service {
	pubKey := strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY"))
	privKey := strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY"))
	subject := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if subject == "" {
		subject = "mailto:admin@wuzzhub.id"
	}

	// Jika kunci belum diset di environment (misal saat unit test / dev lokal tanpa .env),
	// generate VAPID keys otomatis untuk sesi lokal saat ini.
	if pubKey == "" || privKey == "" {
		generatedPrivKey, generatedPubKey, err := webpush.GenerateVAPIDKeys()
		if err != nil {
			log.Printf("⚠️ [Push] Gagal generate VAPID keys: %v", err)
		} else {
			pubKey = generatedPubKey
			privKey = generatedPrivKey
			log.Printf("⚠️ [Push] VAPID Keys belum diset di environment. Menggunakan temporary keys (Public: %s...)", safePrefix(pubKey, 16))
		}
	} else {
		log.Printf("🔑 [Push] VAPID Keys berhasil dimuat dari environment (Public: %s...)", safePrefix(pubKey, 16))
	}

	fcmProjectID := strings.TrimSpace(os.Getenv("FCM_PROJECT_ID"))
	fcmCredentials := strings.TrimSpace(os.Getenv("FCM_CREDENTIALS"))

	return &Service{
		vapidPublicKey:   pubKey,
		vapidPrivateKey:  privKey,
		vapidSubject:     subject,
		userStore:        userStore,
		webpushProvider:  NewVAPIDWebPushProvider(pubKey, privKey, subject),
		fcmProvider:      NewFCMv1PushProvider(fcmProjectID, fcmCredentials),
		lastCallPushTime: make(map[string]time.Time),
	}
}

// SetUserStore memperbarui referensi UserStore.
func (s *Service) SetUserStore(us store.UserStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userStore = us
}

// VAPIDPublicKey mengembalikan Public Key VAPID untuk dikonsumsi oleh frontend browser.
func (s *Service) VAPIDPublicKey() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.vapidPublicKey
}

// SetProvider menyuntikkan kustom PushProvider (misal untuk testing atau FCM v1).
func (s *Service) SetProvider(provider PushProvider) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if provider != nil {
		if provider.Name() == "fcm_v1" {
			s.fcmProvider = provider
		} else {
			s.webpushProvider = provider
		}
	}
}

// SendWebPush mengirimkan push notification ke satu subscription endpoint (kompatibel multi-platform).
func (s *Service) SendWebPush(ctx context.Context, sub store.PushSubscription, payload []byte) error {
	s.mu.RLock()
	provider := s.getProviderForSubscription(sub)
	us := s.userStore
	s.mu.RUnlock()

	if provider == nil {
		return nil
	}

	err := provider.Send(ctx, sub, payload)
	if errors.Is(err, ErrSubscriptionExpired) {
		if us != nil && sub.Endpoint != "" {
			_ = us.DeletePushSubscription(sub.Endpoint)
			log.Printf("🧹 [Push] Subscription kedaluwarsa/invalid otomatis dihapus: %s", safePrefix(sub.Endpoint, 32))
		}
	}
	return err
}

func (s *Service) getProviderForSubscription(sub store.PushSubscription) PushProvider {
	platform := strings.ToLower(strings.TrimSpace(sub.Platform))
	endpoint := strings.ToLower(strings.TrimSpace(sub.Endpoint))

	// Jika subscription berasal dari Android/iOS native token (bukan URL webpush HTTP)
	if (platform == "android" || platform == "ios") && (!strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://")) {
		if s.fcmProvider != nil {
			return s.fcmProvider
		}
	}
	if strings.HasPrefix(endpoint, "fcm:") {
		if s.fcmProvider != nil {
			return s.fcmProvider
		}
	}

	return s.webpushProvider
}

var (
	allowedWebPushHosts = map[string]bool{
		"fcm.googleapis.com":                true,
		"android.googleapis.com":            true,
		"updates.push.services.mozilla.com": true,
		"web.push.apple.com":                true,
	}
	allowedWebPushSuffixes = []string{
		".push.services.mozilla.com",
		".notify.windows.com",
		".push.apple.com",
	}
)

// ValidateWebPushEndpoint memastikan URL endpoint Web Push memakai HTTPS, tanpa userinfo,
// bukan literal IP, dan berada di allowlist resmi layanan Web Push (cegah Blind SSRF).
func ValidateWebPushEndpoint(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return errors.New("endpoint push tidak valid atau terlalu panjang")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("endpoint web push wajib menggunakan HTTPS yang valid")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" || net.ParseIP(host) != nil {
		return errors.New("host endpoint web push tidak diizinkan")
	}
	if allowedWebPushHosts[host] {
		return nil
	}
	for _, suffix := range allowedWebPushSuffixes {
		if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return nil
		}
	}
	return errors.New("host endpoint web push tidak berada dalam daftar layanan resmi")
}

// VAPIDWebPushProvider mengimplementasikan PushProvider untuk standard Web Push (VAPID RFC 8291/8292).
type VAPIDWebPushProvider struct {
	vapidPublicKey  string
	vapidPrivateKey string
	vapidSubject    string
	httpClient      *http.Client
}

// NewVAPIDWebPushProvider membuat provider Web Push baru dengan HTTPClient anti-SSRF & timeout ketat.
func NewVAPIDWebPushProvider(pubKey, privKey, subject string) *VAPIDWebPushProvider {
	return &VAPIDWebPushProvider{
		vapidPublicKey:  pubKey,
		vapidPrivateKey: privKey,
		vapidSubject:    subject,
		httpClient:      netutil.NewSafeHTTPClient(10*time.Second, false),
	}
}

func (p *VAPIDWebPushProvider) Name() string {
	return "vapid_webpush"
}

func (p *VAPIDWebPushProvider) Send(ctx context.Context, sub store.PushSubscription, payload []byte) error {
	if sub.Endpoint == "" || p.vapidPublicKey == "" || p.vapidPrivateKey == "" {
		return nil
	}
	if err := ValidateWebPushEndpoint(sub.Endpoint); err != nil {
		log.Printf("⚠️ [Push:VAPID] Endpoint ditolak (%s): %v", safePrefix(sub.Endpoint, 24), err)
		return ErrSubscriptionExpired
	}

	sSubscription := &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys: webpush.Keys{
			P256dh: sub.P256dhKey,
			Auth:   sub.AuthKey,
		},
	}

	client := p.httpClient
	if client == nil {
		client = netutil.NewSafeHTTPClient(10*time.Second, false)
	}
	sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	resp, err := webpush.SendNotificationWithContext(sendCtx, payload, sSubscription, &webpush.Options{
		Subscriber:      p.vapidSubject,
		VAPIDPublicKey:  p.vapidPublicKey,
		VAPIDPrivateKey: p.vapidPrivateKey,
		TTL:             86400, // 24 jam
		Urgency:         webpush.UrgencyHigh,
		HTTPClient:      client,
	})

	if err != nil {
		log.Printf("⚠️ [Push:VAPID] Error kirim notification ke %s: %v", safePrefix(sub.Endpoint, 24), err)
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode >= 400 {
		log.Printf("⚠️ [Push:VAPID] WebPush response code %d for endpoint %s", resp.StatusCode, safePrefix(sub.Endpoint, 32))
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
			return ErrSubscriptionExpired
		}
		return fmt.Errorf("webpush HTTP error %d", resp.StatusCode)
	}

	log.Printf("🚀 [Push:VAPID] WebPush sukses terkirim (HTTP %d) ke endpoint: %s", resp.StatusCode, safePrefix(sub.Endpoint, 32))
	return nil
}


// NotifyOfflineRecipients menyaring anggota yang sedang offline dan mengirimkan push notification.
func (s *Service) NotifyOfflineRecipients(
	msgID string,
	roomID string,
	senderID string,
	senderNickname string,
	content string,
	mediaType string,
	onlineUserIDs []string,
	mentions ...[]string,
) {
	s.mu.RLock()
	us := s.userStore
	s.mu.RUnlock()

	if us == nil || roomID == "" {
		return
	}

	// Jalankan dalam goroutine terisolasi agar tidak menghalangi WebSocket event loop
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ [Push] Recovered from panic in NotifyOfflineRecipients: %v", r)
			}
		}()

		// Buat lookup set untuk pengirim dan penerima yang sedang aktif membuka room (onlineUserIDs)
		skipMap := map[string]bool{
			strings.ToLower(senderID):       true,
			strings.ToLower(senderNickname): true,
		}
		for _, oid := range onlineUserIDs {
			if oid = strings.ToLower(strings.TrimSpace(oid)); oid != "" {
				skipMap[oid] = true
			}
		}

		// 1. Dapatkan daftar unik user_id anggota percakapan dalam 1 query ringan (tanpa N+1 lookup!).
		var targetUserIDs []string
		seenTargets := make(map[string]bool)
		addTarget := func(uid string) {
			uid = strings.TrimSpace(uid)
			low := strings.ToLower(uid)
			if uid == "" || skipMap[low] || seenTargets[low] {
				return
			}
			seenTargets[low] = true
			targetUserIDs = append(targetUserIDs, uid)
		}

		usedIDStore := false
		if idStore, ok := us.(interface {
			GetConversationMemberIDs(conversationID string) ([]string, error)
		}); ok {
			if ids, err := idStore.GetConversationMemberIDs(roomID); err == nil && len(ids) > 0 {
				usedIDStore = true
				for _, uid := range ids {
					addTarget(uid)
				}
			}
		}

		// Fallback hanya jika GetConversationMemberIDs tidak tersedia atau tidak menemukan anggota di tabel relasional
		if !usedIDStore {
			memberUsernames, err := us.GetConversationMemberUsernames(roomID)
			if err != nil {
				log.Printf("⚠️ [Push] Error GetConversationMemberUsernames for room %s: %v", roomID, err)
			}
			if len(memberUsernames) == 0 && strings.HasPrefix(roomID, "dm_") {
				rawParts := strings.TrimPrefix(roomID, "dm_")
				for _, p := range strings.Split(rawParts, "_") {
					if p != "" {
						memberUsernames = append(memberUsernames, p)
					}
				}
			}
			for _, memberName := range memberUsernames {
				if memberName == "" || skipMap[strings.ToLower(memberName)] {
					continue
				}
				if user, err := us.GetUserByUsernameOrDisplayName(memberName); err == nil && user != nil {
					addTarget(user.ID)
				} else {
					addTarget(memberName)
				}
			}
		}

		if len(targetUserIDs) == 0 {
			return
		}

		// 3. Ambil push subscriptions untuk target user ID
		subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(targetUserIDs))
		if err != nil || len(subs) == 0 {
			return
		}

		// 4. Susun pesan notifikasi yang ramah dan aman (selalu masker DM dan konten E2EE)
		isVoiceCard := mediaType == "voice_room_card"
		voiceMode := ""
		content = feed.PushText(content)
		bodyText := content
		if strings.HasPrefix(content, "e2ee:v1:") || strings.HasPrefix(roomID, "dm_") {
			bodyText = "🔒 Pesan Baru (Terenkripsi)"
		} else if isVoiceCard {
			voiceMode, bodyText = formatVoiceRoomCardPush(content)
		} else if mediaType != "" {
			switch mediaType {
			case "image":
				bodyText = "📷 Mengirim foto"
			case "audio":
				bodyText = "🎤 Mengirim pesan suara"
			case "document":
				bodyText = "📄 Mengirim dokumen"
			case "video":
				bodyText = "🎥 Mengirim video"
			case "sticker":
				bodyText = "🎭 Mengirim stiker"
			default:
				bodyText = "📎 Mengirim lampiran"
			}
		} else if len(bodyText) > 120 {
			bodyText = safePrefix(bodyText, 117) + "..."
		}

		title := senderNickname
		if isVoiceCard {
			if grpTitle := s.resolveGroupTitle(roomID); grpTitle != "" {
				title = grpTitle
			} else if strings.EqualFold(strings.TrimSpace(title), "sistem") || strings.EqualFold(strings.TrimSpace(title), "system") {
				title = ""
			}
		}
		if title == "" {
			title = "Wuzz Chat"
		}

		// Ambil public key pengirim untuk mempermudah dekripsi client-side di Service Worker
		var senderPubKey string
		if !isVoiceCard {
			if senderUser, err := us.GetUserByID(senderID); err == nil && senderUser != nil {
				senderPubKey = senderUser.PublicKey
			} else if senderUser, err := us.GetUserByUsernameOrDisplayName(senderNickname); err == nil && senderUser != nil {
				senderPubKey = senderUser.PublicKey
			}
		}

		// Map mention user ID untuk pengecekan cepat (DEC-013: Immutable UUID check)
		// Pisahkan direct mention personal vs @all (khusus grup grp_*) agar mute bergaya WhatsApp akurat.
		directMentionMap := make(map[string]bool)
		hasMentionAll := false
		if len(mentions) > 0 && len(mentions[0]) > 0 {
			for _, mID := range mentions[0] {
				clean := strings.ToLower(strings.TrimSpace(mID))
				if clean == "" {
					continue
				}
				if clean == store.MentionAllToken {
					if strings.HasPrefix(roomID, "grp_") {
						hasMentionAll = true
					}
					continue
				}
				directMentionMap[clean] = true
			}
		}

		// Ambil daftar penerima yang membisukan notifikasi untuk percakapan ini (1 query batch).
		notifyMutedMap := make(map[string]bool)
		if muteReader, ok := us.(interface {
			GetNotifyMutedUserIDs(ctx context.Context, roomID string, userIDs []string) (map[string]bool, error)
		}); ok {
			if mMap, err := muteReader.GetNotifyMutedUserIDs(context.Background(), roomID, targetUserIDs); err == nil && mMap != nil {
				notifyMutedMap = mMap
			}
		}

		pushTag := "chat-" + roomID
		pushData := map[string]interface{}{
			"message_id":        msgID,
			"room_id":           roomID,
			"sender_id":         senderID,
			"sender_nickname":   senderNickname,
			"sender_public_key": senderPubKey,
			"encrypted_content": content,
			"media_type":        mediaType,
			"url":               "/chat?room=" + roomID,
		}
		if isVoiceCard {
			// Kompatibel untuk APK baru maupun APK lama: sender_nickname diisi nama grup,
			// encrypted_content diisi body ramah, dan media_type dikosongkan agar APK lama
			// tidak jatuh ke fallback "📎 Mengirim lampiran".
			pushTag = "voice-" + roomID
			pushData["sender_nickname"] = title
			pushData["encrypted_content"] = bodyText
			pushData["media_type"] = ""
			pushData["event_type"] = "voice_room_started"
			pushData["voice_mode"] = voiceMode
		}

		payloadObj := NotificationPayload{
			Title:     title,
			Body:      bodyText,
			Icon:      "/favicon.ico",
			Badge:     "/favicon.ico",
			Tag:       pushTag,
			Data:      pushData,
			Timestamp: time.Now().UnixMilli(),
		}

		// Payload khusus untuk user yang di-mention personal (@username)
		mentionPayloadObj := payloadObj
		mentionPayloadObj.Title = fmt.Sprintf("🔔 %s menyebut Anda", senderNickname)
		mentionPayloadObj.Tag = "chat-mention-" + roomID
		mentionData := make(map[string]interface{})
		for k, v := range payloadObj.Data {
			mentionData[k] = v
		}
		mentionData["is_mention"] = true
		mentionData["mention_kind"] = store.MentionKindDirect
		mentionPayloadObj.Data = mentionData

		// Payload khusus untuk @all (grup tidak di-mute)
		mentionAllPayloadObj := payloadObj
		mentionAllPayloadObj.Title = fmt.Sprintf("🔔 %s menyebut semua orang", senderNickname)
		mentionAllPayloadObj.Tag = "chat-mention-" + roomID
		mentionAllData := make(map[string]interface{})
		for k, v := range payloadObj.Data {
			mentionAllData[k] = v
		}
		mentionAllData["is_mention"] = true
		mentionAllData["mention_kind"] = store.MentionKindAll
		mentionAllPayloadObj.Data = mentionAllData

		regularBytes, err := json.Marshal(payloadObj)
		if err != nil {
			return
		}
		mentionBytes, err := json.Marshal(mentionPayloadObj)
		if err != nil {
			mentionBytes = regularBytes
		}
		mentionAllBytes, err := json.Marshal(mentionAllPayloadObj)
		if err != nil {
			mentionAllBytes = mentionBytes
		}

		// 5. Kirimkan push notification ke setiap subscription
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		for _, sub := range subs {
			uidLow := strings.ToLower(strings.TrimSpace(sub.UserID))
			isPersonalMention := directMentionMap[uidLow]
			isMuted := notifyMutedMap[uidLow]
			// Gaya WhatsApp: saat percakapan di-mute, pesan reguler & @all ditahan; @mention personal tetap tembus.
			if isMuted && !isPersonalMention {
				continue
			}

			wg.Add(1)
			go func(subscription store.PushSubscription, personal bool) {
				defer wg.Done()
				bytesToSend := regularBytes
				// DEC-013: Cocokkan UUID subscription dengan UUID mention personal terlebih dahulu, lalu @all.
				if personal {
					bytesToSend = mentionBytes
				} else if hasMentionAll {
					bytesToSend = mentionAllBytes
				}
				if err := s.SendWebPush(ctx, subscription, bytesToSend); err != nil {
					log.Printf("⚠️ [Push] Gagal mengirim push ke endpoint %s: %v", safePrefix(subscription.Endpoint, 24), err)
				} else {
					s.mu.RLock()
					cb := s.deliveryCallback
					s.mu.RUnlock()
					if cb != nil && msgID != "" {
						cb(msgID, roomID, subscription.UserID)
					}
				}
			}(sub, isPersonalMention)
		}
		wg.Wait()
	}()
}

type pushSubscriberKeysetLister interface {
	ListPushSubscriberUserIDsAfter(ctx context.Context, tenantID, afterUserID string, limit int) ([]string, error)
}

type pushSubscriberLister interface {
	ListPushSubscriberUserIDs(tenantID string, limit, offset int) ([]string, error)
}

func stripAnnouncementMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "*", "")
	s = strings.ReplaceAll(s, "### ", "")
	s = strings.ReplaceAll(s, "## ", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

// BroadcastOfficialAnnouncement mengirimkan push notification pengumuman resmi ke seluruh subscriber
// secara bertahap (keyset cursor batch 200 user, maks 16 worker paralel) melalui filter allowedRecipients.
func (s *Service) BroadcastOfficialAnnouncement(tenantID, postID, title, body string) {
	s.mu.RLock()
	us := s.userStore
	s.mu.RUnlock()
	if us == nil {
		return
	}
	keysetLister, hasKeyset := us.(pushSubscriberKeysetLister)
	offsetLister, hasOffset := us.(pushSubscriberLister)
	if !hasKeyset && !hasOffset {
		return
	}
	if tenantID == "" {
		tenantID = "default"
	}

	cleanTitle := strings.TrimSpace(title)
	cleanSnippet := stripAnnouncementMarkdown(body)
	notifTitle := "WuzzChat Official"
	var notifBody string
	if cleanTitle != "" && cleanSnippet != "" {
		notifBody = truncateRunes("📢 "+cleanTitle+" — "+cleanSnippet, 160)
	} else if cleanTitle != "" {
		notifBody = truncateRunes("📢 "+cleanTitle, 160)
	} else if cleanSnippet != "" {
		notifBody = truncateRunes("📢 "+cleanSnippet, 160)
	} else {
		notifBody = "📢 Ada pengumuman resmi baru dari WuzzChat Official."
	}

	payloadObj := NotificationPayload{
		Title: notifTitle,
		Body:  notifBody,
		Icon:  "/favicon.ico",
		Badge: "/favicon.ico",
		Tag:   "official-feed-" + postID,
		Data: map[string]interface{}{
			"type":            "feed_official",
			"post_id":         postID,
			"sender_nickname": "WuzzChat Official",
			"url":             "/chat",
		},
		Timestamp: time.Now().UnixMilli(),
	}
	payloadBytes, err := json.Marshal(payloadObj)
	if err != nil {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("⚠️ [Push] panic recovered in BroadcastOfficialAnnouncement: %v", r)
			}
		}()
		const batchSize = 200
		const maxUsers = 50000
		sem := make(chan struct{}, 16)
		afterUserID := ""

		for processed := 0; processed < maxUsers; processed += batchSize {
			var batch []string
			var err error
			if hasKeyset {
				qCtx, qCancel := context.WithTimeout(context.Background(), 10*time.Second)
				batch, err = keysetLister.ListPushSubscriberUserIDsAfter(qCtx, tenantID, afterUserID, batchSize)
				qCancel()
			} else {
				batch, err = offsetLister.ListPushSubscriberUserIDs(tenantID, batchSize, processed)
			}
			if err != nil || len(batch) == 0 {
				break
			}
			afterUserID = batch[len(batch)-1]

			subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(batch))
			if err != nil {
				log.Printf("⚠️ [Push] gagal ambil subscription batch processed=%d: %v", processed, err)
				if len(batch) < batchSize {
					break
				}
				continue
			}

			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			var wg sync.WaitGroup
			for _, sub := range subs {
				wg.Add(1)
				sem <- struct{}{}
				go func(subscription store.PushSubscription) {
					defer wg.Done()
					defer func() { <-sem }()
					if err := s.SendWebPush(ctx, subscription, payloadBytes); err != nil {
						log.Printf("⚠️ [Push] gagal broadcast official ke %s: %v", safePrefix(subscription.Endpoint, 24), err)
					}
				}(sub)
			}
			wg.Wait()
			cancel()

			if len(batch) < batchSize {
				break
			}
		}
	}()
}

// NotifyUsers mengirimkan push notification langsung ke daftar user IDs penerima (misal admin subgrup atau pemohon).
func (s *Service) NotifyUsers(userIDs []string, title, body, tag, url string) {
	if len(userIDs) == 0 {
		return
	}

	s.mu.RLock()
	us := s.userStore
	s.mu.RUnlock()

	if us == nil {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ [Push] Recovered from panic in NotifyUsers: %v", r)
			}
		}()

		subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(userIDs))
		if err != nil || len(subs) == 0 {
			return
		}

		payloadObj := NotificationPayload{
			Title: title,
			Body:  body,
			Icon:  "/favicon.ico",
			Badge: "/favicon.ico",
			Tag:   tag,
			Data: map[string]interface{}{
				"url": url,
			},
			Timestamp: time.Now().UnixMilli(),
		}

		payloadBytes, err := json.Marshal(payloadObj)
		if err != nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		for _, sub := range subs {
			wg.Add(1)
			go func(subscription store.PushSubscription) {
				defer wg.Done()
				if err := s.SendWebPush(ctx, subscription, payloadBytes); err != nil {
					log.Printf("⚠️ [Push] Gagal mengirim push NotifyUsers ke endpoint %s: %v", safePrefix(subscription.Endpoint, 24), err)
				}
			}(sub)
		}
		wg.Wait()
	}()
}

// NotifyMemoryEvent mengirimkan Web Push Notification terstruktur untuk event Group Memory AI (Section 11 Spec).
func (s *Service) NotifyMemoryEvent(userIDs []string, title, body, tag string, data map[string]interface{}) {
	if len(userIDs) == 0 {
		return
	}

	s.mu.RLock()
	us := s.userStore
	s.mu.RUnlock()

	if us == nil {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ [Push] Recovered from panic in NotifyMemoryEvent: %v", r)
			}
		}()

		subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(userIDs))
		if err != nil || len(subs) == 0 {
			return
		}

		if data == nil {
			data = make(map[string]interface{})
		}
		if _, ok := data["url"]; !ok {
			if deepLink, ok := data["deep_link"].(string); ok {
				data["url"] = deepLink
			} else {
				data["url"] = "/chat"
			}
		}

		payloadObj := NotificationPayload{
			Title:     title,
			Body:      body,
			Icon:      "/favicon.ico",
			Badge:     "/favicon.ico",
			Tag:       tag,
			Data:      data,
			Timestamp: time.Now().UnixMilli(),
		}

		payloadBytes, err := json.Marshal(payloadObj)
		if err != nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		for _, sub := range subs {
			wg.Add(1)
			go func(subscription store.PushSubscription) {
				defer wg.Done()
				if err := s.SendWebPush(ctx, subscription, payloadBytes); err != nil {
					log.Printf("⚠️ [Push] Gagal mengirim push NotifyMemoryEvent ke endpoint %s: %v", safePrefix(subscription.Endpoint, 24), err)
				}
			}(sub)
		}
		wg.Wait()
	}()
}

// NotifyIncomingCall mengirimkan push notification prioritas tinggi untuk panggilan suara WebRTC (1-on-1).
// Memiliki proteksi debounce 5 detik dan payload size guard < 3500 bytes.
func (s *Service) NotifyIncomingCall(
	callID string,
	roomID string,
	callerID string,
	callerNickname string,
	callerAvatar string,
	sdpOffer string,
	onlineUserIDs []string,
) {
	if roomID == "" {
		return
	}

	// Proteksi Obrolan 1-on-1: Jangan kirim push pemicu panggilan untuk grup massal
	if strings.HasPrefix(roomID, "grp_") || strings.HasPrefix(roomID, "sub_") {
		return
	}

	s.mu.Lock()
	now := time.Now()
	if s.lastCallPushTime == nil {
		s.lastCallPushTime = make(map[string]time.Time)
	}
	// Anti-Spam: Debounce 5 detik per roomID + bersihkan entri usang (> 1 menit) agar map tidak tumbuh tanpa batas
	if len(s.lastCallPushTime) > 500 {
		for rID, ts := range s.lastCallPushTime {
			if now.Sub(ts) > time.Minute {
				delete(s.lastCallPushTime, rID)
			}
		}
	}
	if lastTime, exists := s.lastCallPushTime[roomID]; exists && now.Sub(lastTime) < 5*time.Second {
		s.mu.Unlock()
		log.Printf("ℹ️ [Push] NotifyIncomingCall untuk room %s dilewati (cooldown aktif)", roomID)
		return
	}
	s.lastCallPushTime[roomID] = now
	us := s.userStore
	s.mu.Unlock()

	if us == nil {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ [Push] Recovered from panic in NotifyIncomingCall: %v", r)
			}
		}()

		// Lookup map untuk pengirim dan user yang sedang online
		skipMap := map[string]bool{
			strings.ToLower(callerID):       true,
			strings.ToLower(callerNickname): true,
		}
		for _, oID := range onlineUserIDs {
			if oID != "" {
				skipMap[strings.ToLower(oID)] = true
			}
		}

		var targetUserIDs []string
		seenTargets := make(map[string]bool)
		addTarget := func(uid string) {
			uid = strings.TrimSpace(uid)
			low := strings.ToLower(uid)
			if uid == "" || skipMap[low] || seenTargets[low] {
				return
			}
			seenTargets[low] = true
			targetUserIDs = append(targetUserIDs, uid)
		}

		// Utamakan 1 query GetConversationMemberIDs agar tidak terjadi N+1 lookup
		usedIDStore := false
		if idStore, ok := us.(interface {
			GetConversationMemberIDs(conversationID string) ([]string, error)
		}); ok {
			if ids, err := idStore.GetConversationMemberIDs(roomID); err == nil && len(ids) > 0 {
				usedIDStore = true
				for _, uid := range ids {
					addTarget(uid)
				}
			}
		}

		if !usedIDStore {
			memberUsernames, err := us.GetConversationMemberUsernames(roomID)
			if err != nil {
				log.Printf("⚠️ [Push] Error GetConversationMemberUsernames for call in room %s: %v", roomID, err)
			}
			if len(memberUsernames) == 0 && strings.HasPrefix(roomID, "dm_") {
				rawParts := strings.TrimPrefix(roomID, "dm_")
				for _, p := range strings.Split(rawParts, "_") {
					if p != "" {
						memberUsernames = append(memberUsernames, p)
					}
				}
			}
			if len(memberUsernames) > 0 {
				if callerUser, err := us.GetUserByID(callerID); err == nil && callerUser != nil {
					skipMap[strings.ToLower(callerUser.ID)] = true
					skipMap[strings.ToLower(callerUser.Username)] = true
					skipMap[strings.ToLower(callerUser.DisplayName)] = true
				}
			}
			for _, memberName := range memberUsernames {
				if memberName == "" || skipMap[strings.ToLower(memberName)] {
					continue
				}
				if user, err := us.GetUserByUsernameOrDisplayName(memberName); err == nil && user != nil {
					if !skipMap[strings.ToLower(user.ID)] && !skipMap[strings.ToLower(user.Username)] {
						addTarget(user.ID)
					}
				} else {
					addTarget(memberName)
				}
			}
		}

		if len(targetUserIDs) == 0 {
			return
		}

		subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(targetUserIDs))
		if err != nil || len(subs) == 0 {
			return
		}

		if callID == "" {
			callID = fmt.Sprintf("call_%d_%s", time.Now().UnixMilli(), safePrefix(callerID, 6))
		}

		title := "📞 Panggilan Suara Masuk"
		callerName := callerNickname
		if callerName == "" {
			callerName = "Pengguna WuzzChat"
		}
		body := fmt.Sprintf("%s memanggil Anda...", callerName)

		// Guard FCM payload size: jika SDP > 3500 bytes, kirim wake-up signal tanpa raw SDP besar
		sdpToSend := sdpOffer
		if len(sdpToSend) > 3500 {
			log.Printf("⚠️ [Push] SDP Offer terlalu besar (%d bytes), dikirim via WebSocket saat aplikasi terbuka", len(sdpToSend))
			sdpToSend = ""
		}

		payloadObj := NotificationPayload{
			Title: title,
			Body:  body,
			Icon:  "/favicon.ico",
			Badge: "/favicon.ico",
			Tag:   "call-" + roomID,
			Data: map[string]interface{}{
				"type":            "call_incoming",
				"call_id":         callID,
				"room_id":          roomID,
				"caller_id":       callerID,
				"caller_nickname": callerName,
				"caller_avatar":   callerAvatar,
				"sdp":             sdpToSend,
				"media_type":      "audio",
			},
			Timestamp: time.Now().UnixMilli(),
		}

		payloadBytes, err := json.Marshal(payloadObj)
		if err != nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		for _, sub := range subs {
			wg.Add(1)
			go func(subscription store.PushSubscription) {
				defer wg.Done()
				if err := s.SendWebPush(ctx, subscription, payloadBytes); err != nil {
					log.Printf("⚠️ [Push] Gagal mengirim push panggilan ke endpoint %s: %v", safePrefix(subscription.Endpoint, 24), err)
				}
			}(sub)
		}
		wg.Wait()
	}()
}

// NotifyCallCancelled mengirimkan push notification silent untuk membatalkan/dismiss dering panggilan masuk.
func (s *Service) NotifyCallCancelled(
	callID string,
	roomID string,
	callerID string,
	onlineUserIDs []string,
) {
	if roomID == "" {
		return
	}

	if strings.HasPrefix(roomID, "grp_") || strings.HasPrefix(roomID, "sub_") {
		return
	}

	s.mu.RLock()
	us := s.userStore
	s.mu.RUnlock()

	if us == nil {
		return
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ [Push] Recovered from panic in NotifyCallCancelled: %v", r)
			}
		}()

		// Jangan kirim push call_cancelled ke perangkat pemanggil (callerID) sendiri.
		skipCaller := strings.ToLower(strings.TrimSpace(callerID))
		var targetUserIDs []string
		seenTargets := make(map[string]bool)
		addTarget := func(uid string) {
			uid = strings.TrimSpace(uid)
			low := strings.ToLower(uid)
			if uid == "" || low == skipCaller || seenTargets[low] {
				return
			}
			seenTargets[low] = true
			targetUserIDs = append(targetUserIDs, uid)
		}

		usedIDStore := false
		if idStore, ok := us.(interface {
			GetConversationMemberIDs(conversationID string) ([]string, error)
		}); ok {
			if ids, err := idStore.GetConversationMemberIDs(roomID); err == nil && len(ids) > 0 {
				usedIDStore = true
				for _, uid := range ids {
					addTarget(uid)
				}
			}
		}

		if !usedIDStore {
			memberUsernames, err := us.GetConversationMemberUsernames(roomID)
			if err != nil {
				log.Printf("⚠️ [Push] Error GetConversationMemberUsernames for call cancel in room %s: %v", roomID, err)
			}
			if len(memberUsernames) == 0 && strings.HasPrefix(roomID, "dm_") {
				rawParts := strings.TrimPrefix(roomID, "dm_")
				for _, p := range strings.Split(rawParts, "_") {
					if p != "" {
						memberUsernames = append(memberUsernames, p)
					}
				}
			}
			for _, memberName := range memberUsernames {
				if memberName == "" {
					continue
				}
				if user, err := us.GetUserByUsernameOrDisplayName(memberName); err == nil && user != nil {
					addTarget(user.ID)
				} else {
					addTarget(memberName)
				}
			}
		}

		if len(targetUserIDs) == 0 {
			return
		}

		subs, err := us.GetPushSubscriptionsForRecipients(s.allowedRecipients(targetUserIDs))
		if err != nil || len(subs) == 0 {
			return
		}

		payloadObj := NotificationPayload{
			Title: "Panggilan Berakhir",
			Body:  "Panggilan telah dibatalkan",
			Icon:  "/favicon.ico",
			Badge: "/favicon.ico",
			Tag:   "call-" + roomID,
			Data: map[string]interface{}{
				"type":      "call_cancelled",
				"call_id":   callID,
				"room_id":    roomID,
				"caller_id": callerID,
			},
			Timestamp: time.Now().UnixMilli(),
		}

		payloadBytes, err := json.Marshal(payloadObj)
		if err != nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		var wg sync.WaitGroup
		for _, sub := range subs {
			wg.Add(1)
			go func(subscription store.PushSubscription) {
				defer wg.Done()
				if err := s.SendWebPush(ctx, subscription, payloadBytes); err != nil {
					log.Printf("⚠️ [Push] Gagal mengirim push pembatalan panggilan ke endpoint %s: %v", safePrefix(subscription.Endpoint, 24), err)
				}
			}(sub)
		}
		wg.Wait()
	}()
}

func safePrefix(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen])
}

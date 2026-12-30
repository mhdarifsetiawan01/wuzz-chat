package ws

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/voice"
)

type messageFileNameUpdater interface {
	UpdateMessageFileName(ctx context.Context, msgID, fileName string) error
}

type voiceCardPayload struct {
	V  int    `json:"v"`
	ID string `json:"rid"`
	M  string `json:"m"`
	H  string `json:"h"`
	P  int    `json:"p"`
	ST string `json:"st"`
	D  int    `json:"d,omitempty"`
	PK int    `json:"pk,omitempty"`
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= maxRunes {
			break
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// BuildVoiceCardFileName merakit JSON ringkas <= 220 byte untuk disimpan di messages.file_name (VARCHAR(255)).
func BuildVoiceCardFileName(room *store.VoiceRoom, hostHandle string, ended bool) string {
	if room == nil {
		return "{}"
	}
	h := truncateRunes(strings.TrimSpace(hostHandle), 32)
	p := 0
	if room.IsPaid && room.TicketPriceStars > 0 {
		p = room.TicketPriceStars
	}
	st := "active"
	dur := 0
	pk := 0
	if ended {
		st = "ended"
		if room.EndedAt != nil {
			dur = int(room.EndedAt.Sub(room.StartedAt).Minutes())
			if dur < 1 {
				dur = 1
			}
		} else {
			dur = room.BaseDurationMinutes + room.ExtendedMinutes
		}
		pk = room.PeakParticipants
		if pk < 1 {
			pk = 1
		}
	}
	card := voiceCardPayload{
		V:  1,
		ID: room.ID,
		M:  room.Mode,
		H:  h,
		P:  p,
		ST: st,
		D:  dur,
		PK: pk,
	}
	raw, _ := json.Marshal(card)
	for len(raw) > 220 && len(card.H) > 0 {
		card.H = truncateRunes(card.H, utf8.RuneCountInString(card.H)-4)
		raw, _ = json.Marshal(card)
	}
	return string(raw)
}

// BroadcastVoiceEvent menyiarkan event voice_room_* ke anggota grup yang terhubung di Hub.
func BroadcastVoiceEvent(hub *Hub, ev voice.ServiceEvent) {
	if hub == nil || strings.TrimSpace(ev.GroupID) == "" {
		return
	}
	data := map[string]any{
		"room":     ev.Room,
		"group_id": ev.GroupID,
		"reason":   ev.Reason,
	}
	if ev.TargetUserID != "" {
		data["target_user_id"] = ev.TargetUserID
	}
	for k, v := range ev.Payload {
		data[k] = v
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	tenantID := store.VoiceTenantDefault
	if ev.Room != nil && strings.TrimSpace(ev.Room.TenantID) != "" {
		tenantID = ev.Room.TenantID
	}
	msg := Message{
		ID:        "vrmsg_" + uuid.NewString(),
		Type:      MessageType(ev.Type),
		Room:      ev.GroupID,
		TenantID:  tenantID,
		Content:   string(payload),
		Timestamp: time.Now().UTC(),
	}
	if ev.Type == voice.EventVoiceMediaWake {
		// Token LiveKit personal WAJIB dikirim unicast dan tidak boleh pernah jatuh ke BroadcastRoom.
		if ev.TargetUserID != "" {
			hub.NotifyUser(ev.TargetUserID, msg)
		}
		return
	}
	if ev.Type == voice.EventVoiceIdleWarning {
		if len(ev.TargetUserIDs) > 0 {
			hub.NotifyUsers(ev.TargetUserIDs, msg)
		}
		return
	}
	if ev.Type == voice.EventVoiceMediaSleep {
		if len(ev.TargetUserIDs) > 0 {
			hub.NotifyUsers(ev.TargetUserIDs, msg)
		}
		hub.BroadcastRoom(ev.GroupID, msg, "")
		return
	}
	if ev.Type == voice.EventVoiceKicked && ev.TargetUserID != "" {
		// Unicast langsung ke semua koneksi aktif target agar alert kick sementara/permanen
		// tetap diterima meski peserta sedang me-minimize ruang suara dan membuka chat lain.
		hub.NotifyUser(ev.TargetUserID, msg)
		return
	}
	hub.BroadcastRoom(ev.GroupID, msg, "")
}

// PersistAndBroadcastVoiceCard menyimpan kartu undangan Obrolan Suara ke tabel messages dan menyiarkannya ke grup.
func PersistAndBroadcastVoiceCard(hub *Hub, msgStore store.MessageStore, room *store.VoiceRoom, hostHandle string) string {
	if hub == nil || msgStore == nil || room == nil {
		return ""
	}
	modeLabel := "Meeting"
	if room.Mode == store.VoiceModePodcast {
		modeLabel = "Podcast"
	}
	content := modeLabel + ": " + room.Title
	fileName := BuildVoiceCardFileName(room, hostHandle, false)
	now := time.Now().UTC()
	msgID := "vcm_" + uuid.NewString()

	tenantID := room.TenantID
	if tenantID == "" {
		tenantID = store.VoiceTenantDefault
	}
	if err := msgStore.Save(store.StoredMessage{
		ID:        msgID,
		TenantID:  tenantID,
		RoomID:    room.GroupID,
		FromID:    "server",
		Nickname:  "Sistem",
		ToID:      room.GroupID,
		Content:   content,
		MediaType: "voice_room_card",
		FileName:  fileName,
		Status:    string(StatusDelivered),
		Reactions: "[]",
		Timestamp: now,
	}); err != nil {
		return ""
	}

	hub.BroadcastRoom(room.GroupID, Message{
		ID:          msgID,
		Type:        TypeMessage,
		From:        "server",
		Nickname:    "Sistem",
		Room:        room.GroupID,
		TenantID:    tenantID,
		Content:     content,
		MediaType:   "voice_room_card",
		FileName:    fileName,
		Status:      StatusDelivered,
		Timestamp:   now,
		SkipPersist: true,
	}, "")
	return msgID
}

// ArchiveVoiceCard memperbarui JSON kartu undangan saat sesi berakhir menjadi status arsip ("ended").
func ArchiveVoiceCard(msgStore store.MessageStore, room *store.VoiceRoom, hostHandle string) {
	if msgStore == nil || room == nil || room.CardMessageID == "" {
		return
	}
	updater, ok := msgStore.(messageFileNameUpdater)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = updater.UpdateMessageFileName(ctx, room.CardMessageID, BuildVoiceCardFileName(room, hostHandle, true))
}

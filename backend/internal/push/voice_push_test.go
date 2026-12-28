package push

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

func TestNotifyOfflineRecipients_VoiceRoomCard_MeetingAndPodcast(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "voice_push.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	host, _ := us.Register("host_voice", "Host Voice", "password123")
	member, _ := us.Register("member_voice", "Member Voice", "password123")

	grp, err := gs.CreateGroup("Ruang Kreator Demo", "", "", host.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	_ = us.SavePushSubscription(&store.PushSubscription{
		UserID: member.ID, Platform: "android", Endpoint: "fcm-token-member-voice",
	})

	capProv := &capturePushProvider{}
	svc := NewService(us)
	svc.fcmProvider = capProv
	svc.SetGroupTitleResolver(func(groupID string) string {
		if g, err := gs.GetGroupSummary(groupID); err == nil && g != nil {
			return g.Title
		}
		return ""
	})

	// 1. Meeting dimulai -> Title nama grup, body ramah, media_type kosong utk kompatibilitas APK lama
	svc.NotifyOfflineRecipients("vcm_1", grp.ID, "server", "Sistem", "Meeting: Tes miting", "voice_room_card", []string{host.ID})
	time.Sleep(200 * time.Millisecond)

	// 2. Podcast dimulai
	svc.NotifyOfflineRecipients("vcm_2", grp.ID, "server", "Sistem", "Podcast: to talk", "voice_room_card", []string{host.ID})
	time.Sleep(200 * time.Millisecond)

	capProv.mu.Lock()
	defer capProv.mu.Unlock()
	if len(capProv.payloads) != 2 {
		t.Fatalf("expected 2 voice room pushes, got %d", len(capProv.payloads))
	}

	meetingP := capProv.payloads[0]
	if meetingP.Title != "Ruang Kreator Demo" {
		t.Fatalf("expected meeting title 'Ruang Kreator Demo', got %q", meetingP.Title)
	}
	if meetingP.Body != "🎙️ Meeting dimulai: Tes miting" {
		t.Fatalf("expected meeting body, got %q", meetingP.Body)
	}
	fcmMeeting := buildFCMData(meetingP)
	if fcmMeeting["sender_nickname"] != "Ruang Kreator Demo" {
		t.Fatalf("expected fcm sender_nickname='Ruang Kreator Demo', got %q", fcmMeeting["sender_nickname"])
	}
	if fcmMeeting["encrypted_content"] != "🎙️ Meeting dimulai: Tes miting" {
		t.Fatalf("expected fcm encrypted_content formatted, got %q", fcmMeeting["encrypted_content"])
	}
	if fcmMeeting["media_type"] != "" {
		t.Fatalf("expected fcm media_type empty for legacy APK compatibility, got %q", fcmMeeting["media_type"])
	}
	if fcmMeeting["event_type"] != "voice_room_started" || fcmMeeting["voice_mode"] != "meeting" {
		t.Fatalf("unexpected fcm voice metadata: event_type=%q voice_mode=%q", fcmMeeting["event_type"], fcmMeeting["voice_mode"])
	}

	podcastP := capProv.payloads[1]
	if podcastP.Title != "Ruang Kreator Demo" {
		t.Fatalf("expected podcast title 'Ruang Kreator Demo', got %q", podcastP.Title)
	}
	if podcastP.Body != "🎧 Podcast dimulai: to talk" {
		t.Fatalf("expected podcast body, got %q", podcastP.Body)
	}
	fcmPodcast := buildFCMData(podcastP)
	if fcmPodcast["voice_mode"] != "podcast" {
		t.Fatalf("expected fcm voice_mode='podcast', got %q", fcmPodcast["voice_mode"])
	}
}

func TestNotifyOfflineRecipients_VoiceRoomCard_FallbackWithoutResolver(t *testing.T) {
	tmpDB := filepath.Join(t.TempDir(), "voice_push_fallback.db")
	ms, err := store.NewSQLMessageStore("sqlite", tmpDB)
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()

	us := store.NewSQLUserStore(ms.DB(), ms.DriverName())
	gs := store.NewSQLGroupStore(ms.DB(), ms.DriverName())
	host, _ := us.Register("host_voice2", "Host Voice 2", "password123")
	member, _ := us.Register("member_voice2", "Member Voice 2", "password123")
	grp, err := gs.CreateGroup("Grup Fallback", "", "", host.ID, "", false, []string{member.ID})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	_ = us.SavePushSubscription(&store.PushSubscription{
		UserID: member.ID, Platform: "android", Endpoint: "fcm-token-member-fallback",
	})

	capProv := &capturePushProvider{}
	svc := NewService(us)
	svc.fcmProvider = capProv

	svc.NotifyOfflineRecipients("vcm_3", grp.ID, "server", "Sistem", "Meeting: ", "voice_room_card", []string{host.ID})
	time.Sleep(200 * time.Millisecond)

	capProv.mu.Lock()
	defer capProv.mu.Unlock()
	if len(capProv.payloads) != 1 {
		t.Fatalf("expected 1 push, got %d", len(capProv.payloads))
	}
	if capProv.payloads[0].Title != "Wuzz Chat" {
		t.Fatalf("expected fallback title 'Wuzz Chat' (not 'Sistem'), got %q", capProv.payloads[0].Title)
	}
	if capProv.payloads[0].Body != "🎙️ Meeting sedang berlangsung" {
		t.Fatalf("expected fallback body, got %q", capProv.payloads[0].Body)
	}
}

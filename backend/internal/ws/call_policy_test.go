package ws

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/push"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

func TestCallContactSocketAndNotificationBoundary(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			dsn := filepath.Join(t.TempDir(), "calls.db") + "?_pragma=busy_timeout(5000)"
			if driver == "postgres" {
				var ok bool
				dsn, ok = pgtest.NewDSN(t)
				if !ok {
					t.Skip("PG_TEST_ADMIN_DSN is not set")
				}
			}
			ms, err := store.NewSQLMessageStore(driver, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer ms.Close()
			if driver == "postgres" {
				pgtest.ProductionShape(t, ms.DB())
			}
			exec := func(q string) {
				t.Helper()
				if _, err := ms.DB().Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			for _, id := range []string{"a", "b"} {
				// Fixed fixture IDs, no external input interpolated into SQL.
				exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,created_at) VALUES('` + id + `','default','` + id + `','` + id + `','hash','friends','everyone',CURRENT_TIMESTAMP)`)
			}
			us := store.NewSQLUserStore(ms.DB(), driver)
			repo := connectioninfra.NewSQLConnectionRepository(ms.DB(), driver)
			s := connection.NewCallService(repo)
			room, err := s.Prepare(context.Background(), "a", "b")
			if err != nil {
				t.Fatal(err)
			}
			checker := connection.NewPrivacyCallChecker(us, connection.NewConnectionService(repo, us, config.ConfigConnection{}))
			checker.ConfigureContactPolicy(s, true)
			h := NewHub(store.NewMemoryClientStore(), ms)
			h.maxActiveDevices = 3 // Two target devices plus the foreign-tenant isolation probe.
			h.SetRoomAuth(us)
			h.SetPrivacyCallChecker(checker)
			a := newTypingTestClient(h, "a", "default", "A")
			b := newTypingTestClient(h, "b", "default", "B")
			b2 := newTypingTestClient(h, "b", "default", "B2")
			b2.SessionKey = "b:dev-2"
			foreign := newTypingTestClient(h, "b", "other", "Foreign")
			foreign.SessionKey = "b:foreign"
			for _, c := range []*Client{a, b, b2, foreign} {
				h.Register(c)
				h.JoinRoom(c, room)
			}
			drain := func() {
				for _, c := range []*Client{a, b, b2, foreign} {
					for len(c.send) > 0 {
						<-c.send
					}
				}
			}
			drain()
			ps := &contactPushSpyStore{UserStore: us}
			h.SetPushService(push.NewService(ps))
			bs := &contactBrokerSpy{InMemoryBroker: broker.NewInMemoryBroker()}
			h.SetBroker(bs)
			deny := func(id, code string, raw bool) {
				t.Helper()
				beforeBroker, beforePush := bs.calls.Load(), ps.calls.Load()
				m := Message{Type: TypeCallOffer, ID: id, Room: room, From: "a", TenantID: "default", SDP: strings.Repeat("v=0\r\n", 800)}
				if raw {
					h.BroadcastRoom(room, m, a.SessionKey)
				} else {
					a.onCallSignaling(m)
				}
				select {
				case got := <-a.send:
					if got.Type != TypeCallReject || got.ID != id || got.Room != room || got.Code != code {
						t.Fatal("rejection", got)
					}
				default:
					t.Fatal("missing caller rejection")
				}
				// Denial cannot enqueue any push work, including cancellation pushes.
				time.Sleep(25 * time.Millisecond)
				if len(b.send) != 0 || len(b2.send) != 0 || len(foreign.send) != 0 || bs.calls.Load() != beforeBroker || ps.calls.Load() != beforePush {
					t.Fatal("denied offer contacted recipient or cluster")
				}
			}
			// Change policy after successful prepare: neither connected target device rings.
			exec(`UPDATE users SET call_privacy='nobody' WHERE id='b'`)
			deny("after-prepare", "CONTACT_RESTRICTED", false)
			deny("raw-producer", "CONTACT_RESTRICTED", true)
			if len(h.activeCalls) != 0 || h.GetPendingStrippedOffer(room, "b", "default") != nil {
				t.Fatal("denial saved session/SDP")
			}
			// An allowed offer retains its exact session/SDP, broadcasts to both devices,
			// dispatches push once and never opens DM permissions.
			exec(`UPDATE users SET call_privacy='everyone' WHERE id='b'`)
			sdp := strings.Repeat("v=0\r\n", 800)
			a.onCallSignaling(Message{Type: TypeCallOffer, ID: "active", Room: room, SDP: sdp})
			for _, c := range []*Client{b, b2} {
				select {
				case m := <-c.send:
					if m.Type != TypeCallOffer || m.ID != "active" || m.SDP != sdp {
						t.Fatal(m)
					}
				default:
					t.Fatal("allowed offer absent")
				}
			}
			if len(foreign.send) != 0 {
				t.Fatal("cross-tenant fanout")
			}
			deadline := time.Now().Add(time.Second)
			for ps.calls.Load() == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if ps.calls.Load() != 1 {
				t.Fatal("push dispatcher", ps.calls.Load())
			}
			if recovered := h.GetPendingStrippedOffer(room, "b", "default"); recovered == nil || recovered.ID != "active" || recovered.SDP != sdp {
				t.Fatal("cold start SDP", recovered)
			}
			exec(`UPDATE users SET call_privacy='nobody' WHERE id IN ('a','b')`)
			deny("next-offer", "CONTACT_RESTRICTED", false)
			if h.activeCalls[room].CallID != "active" {
				t.Fatal("denied offer replaced session")
			}
			b.onCallSignaling(Message{Type: TypeCallAnswer, ID: "active", Room: room, SDP: "answer"})
			if h.activeCalls[room].Status != "answered" {
				t.Fatal("policy change interrupted admitted call")
			}
			drain()
			a.onCallSignaling(Message{Type: TypeIceCandidate, ID: "active", Room: room, Candidate: "candidate"})
			if len(b.send) != 1 || (<-b.send).Type != TypeIceCandidate {
				t.Fatal("connected ICE blocked")
			}
			drain()
			// Let the answer cancellation dispatcher finish before testing denial.
			deadline = time.Now().Add(time.Second)
			for ps.calls.Load() < 2 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if ps.calls.Load() != 2 {
				t.Fatal("answer dispatcher", ps.calls.Load())
			}
			deny("callback", "CONTACT_RESTRICTED", false)
			if h.activeCalls[room].Status != "answered" {
				t.Fatal("callback denial ended active session")
			}
			exec(`ALTER TABLE user_follows RENAME TO user_follows_unavailable`)
			deny("policy-unavailable", "CONTACT_POLICY_UNAVAILABLE", false)
			var opened int
			if err := ms.DB().QueryRow(`SELECT COUNT(*) FROM conversation_members WHERE reply_permission!='unopened'`).Scan(&opened); err != nil || opened != 0 {
				t.Fatal("call changed DM permission", opened, err)
			}
		})
	}
}

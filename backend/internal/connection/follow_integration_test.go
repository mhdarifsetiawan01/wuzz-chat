package connection_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/api"
	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/connection"
	connectioninfra "github.com/bms-del112/wuzz-chat/internal/connection/infra"
	"github.com/bms-del112/wuzz-chat/internal/shared/config"
	"github.com/bms-del112/wuzz-chat/internal/shared/ratelimit"
	tenantshared "github.com/bms-del112/wuzz-chat/internal/shared/tenant"
	"github.com/bms-del112/wuzz-chat/internal/store"
	"github.com/bms-del112/wuzz-chat/internal/testutil/pgtest"
)

type followEnv struct {
	t   *testing.T
	ms  *store.SQLMessageStore
	svc *connection.FollowService
	cfg config.ConfigConnection
	ctx context.Context
}

func newFollowEnv(t *testing.T, driver string) *followEnv {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "follow.db") + "?_pragma=busy_timeout(5000)"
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
	t.Cleanup(func() { ms.Close() })
	if driver == "postgres" {
		pgtest.ProductionShape(t, ms.DB())
	}
	e := &followEnv{t: t, ms: ms, ctx: context.Background(), cfg: config.ConfigConnection{RateLimitPerMinute: 100, DailyLimit: 500, MaxPendingRequests: 100, DeclineCooldownHours: 168, PageDefaultLimit: 2, PageMaxLimit: 3}}
	e.svc = e.service()
	for _, id := range []string{"a", "b", "c", "d", "x"} {
		tenant := "default"
		if id == "x" {
			tenant = "other"
		}
		e.exec(`INSERT INTO users(id,tenant_id,username,display_name,password_hash,dm_privacy,call_privacy,is_private_account,created_at) VALUES(?,?,?,?,?,'everyone','friends',FALSE,?)`, id, tenant, id, id, "hash", time.Now().UTC())
	}
	return e
}
func (e *followEnv) service() *connection.FollowService {
	return connection.NewFollowService(connectioninfra.NewSQLConnectionRepository(e.ms.DB(), e.ms.DriverName()), e.cfg)
}
func (e *followEnv) query(q string) string {
	if e.ms.DriverName() != "postgres" {
		return q
	}
	i := 0
	for strings.Contains(q, "?") {
		i++
		q = strings.Replace(q, "?", "$"+strconv.Itoa(i), 1)
	}
	return q
}
func (e *followEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.ms.DB().Exec(e.query(q), args...); err != nil {
		e.t.Fatal(err)
	}
}
func (e *followEnv) count(q string, want int) {
	e.t.Helper()
	var n int
	if err := e.ms.DB().QueryRow(q).Scan(&n); err != nil || n != want {
		e.t.Fatalf("count %s = %d want %d (%v)", q, n, want, err)
	}
}
func (e *followEnv) mutate(a, b, op string) *connection.Relationship {
	e.t.Helper()
	r, err := e.svc.Mutate(e.ctx, a, b, op)
	if err != nil {
		e.t.Fatalf("%s %s -> %s: %v", op, a, b, err)
	}
	return r
}
func (e *followEnv) private(id string, value bool) {
	e.t.Helper()
	if _, err := e.svc.Privacy(e.ctx, id, &connection.PrivacyPatch{IsPrivate: &value}); err != nil {
		e.t.Fatal(err)
	}
}
func (e *followEnv) review(actor, id, decision string) *connection.Relationship {
	e.t.Helper()
	r, err := e.svc.Review(e.ctx, actor, id, decision)
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

func TestFollowTransitions(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			var events atomic.Int32
			e.svc.SetNotifier(func(tenant, user, peer string) {
				if tenant != "default" || user == "" {
					t.Error("bad event scope")
				}
				events.Add(1)
			})
			r := e.mutate("a", "b", "follow")
			if r.Outgoing != "accepted" || r.IsMutual {
				t.Fatalf("public: %+v", r)
			}
			e.mutate("a", "b", "follow")
			if events.Load() != 2 {
				t.Fatal("retry emitted duplicate invalidation")
			}
			if r = e.mutate("b", "a", "follow"); !r.IsMutual || !r.CanCall {
				t.Fatalf("mutual %+v", r)
			}
			e.private("b", true)
			r, _ = e.svc.Status(e.ctx, "a", "b")
			if r.Outgoing != "accepted" {
				t.Fatal("private conversion removed follow")
			}
			e.mutate("a", "b", "unfollow")
			e.mutate("a", "b", "unfollow")
			r = e.mutate("a", "b", "follow")
			old := r.OutgoingRequestID
			if r.Outgoing != "pending" || old == "" || r.CanCall {
				t.Fatalf("private pending %+v", r)
			}
			counts, err := e.svc.Counts(e.ctx, "a", "b")
			if err != nil || counts.Followers != 0 || counts.Following != nil || counts.FollowingTotal != 1 ||
				!counts.Private || counts.CanViewProfile || counts.Blocked {
				t.Fatalf("pending counts %+v %v", counts, err)
			}
			if _, err = e.svc.Review(e.ctx, "c", old, "accept"); !errors.Is(err, connection.ErrForbidden) {
				t.Fatal(err)
			}
			e.mutate("a", "b", "unfollow")
			r = e.mutate("a", "b", "follow")
			if r.OutgoingRequestID == old {
				t.Fatal("reused request identity")
			}
			if _, err = e.svc.Review(e.ctx, "b", old, "accept"); !errors.Is(err, connection.ErrFollowStale) {
				t.Fatalf("stale accepted: %v", err)
			}
			e.private("b", false)
			status, _ := e.svc.Status(e.ctx, "a", "b")
			if status.Outgoing != "pending" {
				t.Fatal("public conversion approved request")
			}
			e.review("b", r.OutgoingRequestID, "accept")
			e.private("b", true)
			counts, err = e.svc.Counts(e.ctx, "a", "b")
			if err != nil || !counts.CanViewProfile || counts.Following != nil || counts.FollowingTotal != 1 {
				t.Fatalf("approved guest counts %+v %v", counts, err)
			}
			counts, err = e.svc.Counts(e.ctx, "b", "b")
			if err != nil || counts.Followers != 1 || counts.Following == nil || *counts.Following != 1 || !counts.CanViewProfile {
				t.Fatalf("owner counts %+v %v", counts, err)
			}
			e.private("a", true)
			e.mutate("b", "a", "unfollow")
			e.mutate("a", "b", "unfollow")
			e.private("b", true)
			ab := e.mutate("a", "b", "follow")
			ba := e.mutate("b", "a", "follow")
			if ab.IsMutual || ba.IsMutual {
				t.Fatal("crossed pending became mutual")
			}
			if e.review("b", ab.OutgoingRequestID, "accept").IsMutual {
				t.Fatal("one approval became mutual")
			}
			if !e.review("a", ba.OutgoingRequestID, "accept").IsMutual {
				t.Fatal("both approvals not mutual")
			}
		})
	}
}

func TestFollowQuotaCooldownTenantAndPages(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			e.private("b", true)
			id := e.mutate("a", "b", "follow").OutgoingRequestID
			e.review("b", id, "decline")
			e.mutate("a", "b", "unfollow") // cannot erase a rejection's cooldown
			if _, err := e.svc.Mutate(e.ctx, "a", "b", "follow"); !errors.Is(err, connection.ErrCooldownActive) {
				t.Fatal(err)
			}
			e.exec(`UPDATE user_follows SET updated_at=?`, time.Now().UTC().Add(-169*time.Hour))
			if fresh := e.mutate("a", "b", "follow").OutgoingRequestID; fresh == id {
				t.Fatal("decline reused ID")
			}
			for _, op := range []string{"follow", "unfollow", "block", "unblock"} {
				if _, err := e.svc.Mutate(e.ctx, "a", "x", op); !errors.Is(err, connection.ErrConnectionNotFound) {
					t.Fatalf("cross tenant %s %v", op, err)
				}
			}
			if _, err := e.svc.Status(e.ctx, "a", "x"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal(err)
			}
			if _, err := e.svc.Counts(e.ctx, "a", "x"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal(err)
			}
			if _, err := e.svc.List(tenantshared.WithTenant(e.ctx, "other"), "a", "followers", "", 2); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal(err)
			}
			e.cfg.MaxPendingRequests = 1
			limited := e.service()
			if _, err := limited.Mutate(e.ctx, "c", "b", "follow"); !errors.Is(err, connection.ErrMaxPendingExceeded) {
				t.Fatal(err)
			}
			e.mutate("a", "c", "follow")
			e.mutate("a", "d", "follow")
			e.cfg.DailyLimit = 1
			limited = e.service()
			e.mutate("a", "c", "unfollow")
			if _, err := limited.Mutate(e.ctx, "a", "c", "follow"); !errors.Is(err, connection.ErrDailyLimitExceeded) {
				t.Fatalf("cancel bypassed daily quota %v", err)
			}
			e.cfg.DailyLimit = 500
			e.cfg.RateLimitPerMinute = 1
			limited = e.service()
			if _, err := limited.Mutate(e.ctx, "a", "c", "follow"); !errors.Is(err, connection.ErrRateLimitExceeded) {
				t.Fatal(err)
			}
			e.mutate("a", "c", "follow")
			// Stable tie-breaker even when all timestamps are identical.
			e.exec(`UPDATE user_follows SET created_at=?`, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
			p, err := e.svc.List(e.ctx, "a", "following", "", 1)
			if err != nil || !p.HasMore || len(p.Items) != 1 || p.NextCursor == nil {
				t.Fatalf("page %+v %v", p, err)
			}
			p2, err := e.svc.List(e.ctx, "a", "following", *p.NextCursor, 1)
			if err != nil || p2.HasMore || p2.NextCursor != nil || p2.Items[0].User.ID == p.Items[0].User.ID {
				t.Fatalf("page2 %+v %v", p2, err)
			}
			for _, tc := range []struct {
				actor, kind string
				ctx         context.Context
			}{{"b", "following", e.ctx}, {"a", "followers", e.ctx}, {"a", "following", tenantshared.WithTenant(e.ctx, "other")}} {
				if _, err = e.svc.List(tc.ctx, tc.actor, tc.kind, *p.NextCursor, 1); !errors.Is(err, connection.ErrInvalidFollow) {
					t.Fatalf("cursor scope accepted %v", err)
				}
			}
			empty, err := e.svc.List(e.ctx, "d", "following", "", 1)
			if err != nil || empty.Items == nil || empty.HasMore || empty.NextCursor != nil {
				t.Fatalf("empty %+v %v", empty, err)
			}
			e.exec(`UPDATE users SET username='deleted_c',password_hash='' WHERE id='c'`)
			p, err = e.svc.List(e.ctx, "a", "following", "", 3)
			if err != nil || len(p.Items) != 1 || p.Items[0].User.ID != "d" {
				t.Fatalf("tombstone %+v %v", p, err)
			}
		})
	}
}

func TestFollowBlockConcurrencyAndReplyRevocation(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			e.exec(`INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES('dm_ab','default','direct',?,?)`, time.Now().UTC(), time.Now().UTC())
			for _, id := range []string{"a", "b"} {
				e.exec(`INSERT INTO conversation_members(conversation_id,user_id,reply_permission,joined_at) VALUES('dm_ab',?,'allowed',?)`, id, time.Now().UTC())
			}
			other := e.service() // independent service/cache, same database lock protocol
			for range 12 {
				e.private("b", true)
				req := e.mutate("a", "b", "follow").OutgoingRequestID
				start := make(chan struct{})
				errs := make(chan error, 3)
				var wg sync.WaitGroup
				for _, fn := range []func() error{
					func() error { _, err := other.Mutate(e.ctx, "b", "a", "block"); return err },
					func() error { _, err := e.svc.Review(e.ctx, "b", req, "accept"); return err },
					func() error { _, err := other.Mutate(e.ctx, "b", "a", "follow"); return err },
				} {
					wg.Go(func() { <-start; errs <- fn() })
				}
				close(start)
				wg.Wait()
				close(errs)
				for err := range errs {
					if err != nil && !errors.Is(err, connection.ErrContactRestricted) && !errors.Is(err, connection.ErrFollowStale) {
						t.Fatal(err)
					}
				}
				e.count(`SELECT COUNT(*) FROM user_follows`, 0)
				e.count(`SELECT COUNT(*) FROM conversation_members WHERE reply_permission='revoked'`, 2)
				blocked, err := e.svc.Status(e.ctx, "a", "b")
				if err != nil || blocked.Outgoing != "none" || blocked.Incoming != "none" || blocked.CanSendDM || blocked.CanCall || blocked.BlockedByMe {
					t.Fatalf("blocked projection %+v %v", blocked, err)
				}
				if _, err = e.svc.Mutate(e.ctx, "a", "b", "unblock"); !errors.Is(err, connection.ErrConnectionNotFound) {
					t.Fatal("target removed block")
				}
				if _, err = e.svc.Mutate(e.ctx, "a", "b", "block"); !errors.Is(err, connection.ErrContactRestricted) {
					t.Fatal("target stole block")
				}
				e.mutate("b", "a", "unblock")
				e.count(`SELECT COUNT(*) FROM user_follows`, 0)
				e.count(`SELECT COUNT(*) FROM conversation_members WHERE reply_permission='revoked'`, 2)
			}
			// Existing block URLs/services use exactly the same atomic implementation.
			legacy := connection.NewConnectionService(connectioninfra.NewSQLConnectionRepository(e.ms.DB(), driver), nil, e.cfg)
			e.mutate("a", "b", "follow")
			if err := legacy.BlockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			if err := legacy.UnblockUser(e.ctx, "a", "b"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFollowHTTPPrivacyProfilesAndGates(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			h := &api.FollowHandler{Service: e.svc, Ready: true}
			request := func(actor, method, path, body string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, path, strings.NewReader(body))
				r = r.WithContext(auth.SetUserContext(e.ctx, &auth.UserClaims{UserID: actor, TenantID: "default"}))
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			for _, body := range []string{`null`, `{"call_privacy":null}`, `{"dm_privacy":"nobody","is_private_account":true}`, `{"unknown":true}`, `{"call_privacy":42}`, `{} {}`} {
				if w := request("a", "PATCH", "/api/auth/me/contact-privacy", body); w.Code != 400 {
					t.Fatalf("%s => %d %s", body, w.Code, w.Body)
				}
			}
			p, err := e.svc.Privacy(e.ctx, "a", nil)
			if err != nil || p.IsPrivate || p.DM != "everyone" || p.Call != "friends" {
				t.Fatalf("partial invalid save %+v %v", p, err)
			}
			if w := request("a", "PATCH", "/api/auth/me/contact-privacy", `{"call_privacy":"nobody"}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"dm_privacy":"everyone"`) {
				t.Fatalf("patch %d %s", w.Code, w.Body)
			}
			// Metadata from a legacy client cannot replace the enum.
			us := store.NewSQLUserStore(e.ms.DB(), driver)
			if _, err = us.UpdateProfileExtended("a", "Alice", "", "", "", "", json.RawMessage(`{"privacy":{"allow_calls":"everyone"}}`)); err != nil {
				t.Fatal(err)
			}
			p, _ = e.svc.Privacy(e.ctx, "a", nil)
			if p.Call != "nobody" {
				t.Fatal("legacy metadata replaced preference")
			}
			for _, path := range []string{"/api/follows/following?owner_id=b&limit=1", "/api/follows/requests", "/api/follows/requests?direction=all", "/api/follows/following?cursor=bad", "/api/follows/followers?limit=bad"} {
				if w := request("a", "GET", path, ""); w.Code != 400 {
					t.Fatalf("%s => %d %s", path, w.Code, w.Body)
				}
			}
			if w := request("a", "PUT", "/api/follows/b", `{}`); w.Code != 200 {
				t.Fatalf("put %d %s", w.Code, w.Body)
			}
			if w := request("a", "PUT", "/api/follows/x", `{}`); w.Code != 404 {
				t.Fatal(w.Code, w.Body)
			}
			if w := request("a", "DELETE", "/api/follows/b", ""); w.Code != 204 {
				t.Fatal(w.Code)
			}
			e.mutate("a", "b", "follow")
			chat := api.NewChatHandler(us, e.ms)
			chat.SetFollowHandler(h)
			for _, actor := range []string{"a", "b"} {
				r := httptest.NewRequest("GET", "/api/users/profile?id=b", nil)
				r = r.WithContext(auth.SetUserContext(e.ctx, &auth.UserClaims{UserID: actor}))
				w := httptest.NewRecorder()
				chat.GetUserProfile(w, r)
				var fields map[string]any
				if err = json.Unmarshal(w.Body.Bytes(), &fields); err != nil || w.Code != 200 || fields["follower_count"] != float64(1) {
					t.Fatalf("profile %d %s %v", w.Code, w.Body, err)
				}
				_, exists := fields["following_count"]
				if exists != (actor == "b") {
					t.Fatalf("following count disclosure %s", w.Body)
				}
			}
			me := api.NewAuthHandler(us)
			me.SetFollowHandler(h)
			r := httptest.NewRequest("GET", "/api/auth/me", nil)
			r = r.WithContext(auth.SetUserContext(e.ctx, &auth.UserClaims{UserID: "a"}))
			wMe := httptest.NewRecorder()
			me.Me(wMe, r)
			if wMe.Code != 200 || !strings.Contains(wMe.Body.String(), `"following_count":1`) || !strings.Contains(wMe.Body.String(), `"follower_count":0`) {
				t.Fatalf("me %d %s", wMe.Code, wMe.Body)
			}
			// Followers-only permissions require the accepted direction into the target.
			e.private("c", true)
			followers := "followers"
			if _, err = e.svc.Privacy(e.ctx, "c", &connection.PrivacyPatch{DM: &followers, Call: &followers}); err != nil {
				t.Fatal(err)
			}
			pending := e.mutate("a", "c", "follow")
			if pending.CanStartDM || pending.CanSendDM || pending.CanCall {
				t.Fatalf("pending gained access %+v", pending)
			}
			e.review("c", pending.OutgoingRequestID, "accept")
			status, _ := e.svc.Status(e.ctx, "a", "c")
			if !status.CanStartDM || !status.CanCall {
				t.Fatal("accepted follower denied")
			}
			back, _ := e.svc.Status(e.ctx, "c", "a")
			if back.CanCall {
				t.Fatal("outgoing nobody incorrectly allowed incoming call")
			}
			h.Limiter = ratelimit.NewIPRateLimiter(1, time.Minute)
			if w := request("a", "GET", "/api/follows/followers", ""); w.Code != 200 {
				t.Fatal(w.Code)
			}
			if w := request("a", "GET", "/api/follows/followers", ""); w.Code != 429 || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), `"code":"RATE_LIMITED"`) {
				t.Fatalf("rate %d %s", w.Code, w.Body)
			}
			e.mutate("a", "c", "unfollow")
			h.Ready = false
			if w := request("a", "PUT", "/api/follows/c", `{}`); w.Code != 503 {
				t.Fatal("gate allowed mutation")
			}
			e.count(`SELECT COUNT(*) FROM user_follows WHERE followee_id='c'`, 0)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/follows/followers", nil))
			if w.Code != 401 {
				t.Fatal("missing authentication")
			}
		})
	}
}

func TestContactPolicyMatrix(t *testing.T) {
	for _, rule := range []string{"everyone", "friends", "followers", "nobody", "invalid"} {
		for _, out := range []bool{false, true} {
			for _, in := range []bool{false, true} {
				want := rule == "everyone" || rule == "followers" && out || rule == "friends" && out && in
				if connection.AllowsContact(rule, out, out && in) != want {
					t.Fatalf("%s %v %v", rule, out, in)
				}
			}
		}
	}
}

func TestFollowRollbackCancelRaceAndErasure(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			var events atomic.Int32
			e.svc.SetNotifier(func(_, _, _ string) { events.Add(1) })
			if driver == "sqlite" {
				e.exec(`CREATE TRIGGER fail_follow_attempt BEFORE INSERT ON follow_attempts BEGIN SELECT RAISE(ABORT,'fixture failure'); END`)
			} else {
				e.exec(`CREATE FUNCTION fail_follow_attempt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture failure'; END $$`)
				e.exec(`CREATE TRIGGER fail_follow_attempt BEFORE INSERT ON follow_attempts FOR EACH ROW EXECUTE FUNCTION fail_follow_attempt()`)
			}
			if _, err := e.svc.Mutate(e.ctx, "a", "b", "follow"); err == nil {
				t.Fatal("expected persistence failure")
			}
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			e.count(`SELECT COUNT(*) FROM follow_attempts`, 0)
			if events.Load() != 0 {
				t.Fatal("event before commit")
			}
			if driver == "sqlite" {
				e.exec(`DROP TRIGGER fail_follow_attempt`)
			} else {
				e.exec(`DROP TRIGGER fail_follow_attempt ON follow_attempts`)
			}
			e.private("b", true)
			for range 8 {
				id := e.mutate("a", "b", "follow").OutgoingRequestID
				start := make(chan struct{})
				results := make(chan error, 2)
				var wg sync.WaitGroup
				wg.Go(func() { <-start; _, err := e.svc.Review(e.ctx, "b", id, "accept"); results <- err })
				wg.Go(func() { <-start; _, err := e.svc.Mutate(e.ctx, "a", "b", "unfollow"); results <- err })
				close(start)
				wg.Wait()
				close(results)
				for err := range results {
					if err != nil && !errors.Is(err, connection.ErrFollowStale) {
						t.Fatal(err)
					}
				}
				e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			}
			// A database failure while revoking must roll back BOTH the block and follow deletion.
			e.mutate("a", "b", "follow")
			e.exec(`INSERT INTO conversations(id,tenant_id,type,created_at,updated_at) VALUES('dm_rollback','default','direct',?,?)`, time.Now().UTC(), time.Now().UTC())
			for _, id := range []string{"a", "b"} {
				e.exec(`INSERT INTO conversation_members(conversation_id,user_id,reply_permission,joined_at) VALUES('dm_rollback',?,'allowed',?)`, id, time.Now().UTC())
			}
			if driver == "sqlite" {
				e.exec(`CREATE TRIGGER fail_revoke BEFORE UPDATE ON conversation_members BEGIN SELECT RAISE(ABORT,'fixture failure'); END`)
			} else {
				e.exec(`CREATE TRIGGER fail_revoke BEFORE UPDATE ON conversation_members FOR EACH ROW EXECUTE FUNCTION fail_follow_attempt()`)
			}
			before := events.Load()
			if _, err := e.svc.Mutate(e.ctx, "b", "a", "block"); err == nil {
				t.Fatal("expected revoke failure")
			}
			e.count(`SELECT COUNT(*) FROM user_follows`, 1)
			e.count(`SELECT COUNT(*) FROM user_connections WHERE status='blocked'`, 0)
			e.count(`SELECT COUNT(*) FROM conversation_members WHERE reply_permission='allowed'`, 2)
			if events.Load() != before {
				t.Fatal("failed block notified")
			}
			if driver == "sqlite" {
				e.exec(`DROP TRIGGER fail_revoke`)
			} else {
				e.exec(`DROP TRIGGER fail_revoke ON conversation_members`)
			}
			// Account tombstone wins regardless of a simultaneous new follow.
			var wg sync.WaitGroup
			results := make(chan error, 2)
			start := make(chan struct{})
			wg.Go(func() { <-start; results <- store.NewSQLAccountEraser(e.ms.DB(), driver).EraseUser(e.ctx, "b") })
			wg.Go(func() { <-start; _, err := e.svc.Mutate(e.ctx, "c", "b", "follow"); results <- err })
			close(start)
			wg.Wait()
			close(results)
			for err := range results {
				if err != nil && !errors.Is(err, connection.ErrConnectionNotFound) {
					t.Fatal(err)
				}
			}
			e.count(`SELECT COUNT(*) FROM user_follows`, 0)
			if _, err := e.svc.Status(e.ctx, "a", "b"); !errors.Is(err, connection.ErrConnectionNotFound) {
				t.Fatal("erased user visible", err)
			}
		})
	}
}

func TestRemoveFollower(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			e := newFollowEnv(t, driver)
			h := &api.FollowHandler{Service: e.svc, Ready: true}
			request := func(actor, method, path string, want int) string {
				t.Helper()
				req := httptest.NewRequest(method, "/api/follows/"+path, nil)
				if actor != "" {
					req = req.WithContext(auth.SetUserContext(e.ctx, &auth.UserClaims{UserID: actor, TenantID: "default"}))
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != want {
					t.Fatalf("%s %s as %s got %d, want %d: %s", method, path, actor, w.Code, want, w.Body)
				}
				return w.Body.String()
			}
			e.mutate("b", "a", "follow")
			e.private("b", true)
			pending := e.mutate("a", "b", "follow").OutgoingRequestID
			path := "followers/a?follow_id=" + pending
			request("b", "DELETE", path, 404)
			e.review("b", pending, "accept")
			var page connection.FollowPage
			if err := json.Unmarshal([]byte(request("b", "GET", "followers", 200)), &page); err != nil || len(page.Items) != 1 || page.Items[0].FollowID != pending || page.Items[0].RequestID != "" {
				t.Fatal("missing accepted edge identifier")
			}
			if strings.Contains(request("a", "GET", "following", 200), "follow_id") {
				t.Fatal("id exposed outside follower list")
			}
			room := dmRoom(t, e, "a", "b")
			dmSave(t, e, "existing-chat", room, "a")
			e.exec("UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=?", room)
			var events []string
			e.svc.SetNotifier(func(tenant, user, peer string) { events = append(events, tenant+"/"+user+"/"+peer) })
			request("", "DELETE", path, 401)
			request("b", "GET", path, 405)
			request("b", "DELETE", "followers/a", 400)
			request("b", "DELETE", path+"&owner_id=c", 400)
			request("b", "DELETE", path+"&follow_id=other", 400)
			request("a", "DELETE", path, 400)
			request("c", "DELETE", path, 404)
			request("b", "DELETE", "followers/x?follow_id="+pending, 404)
			request("b", "DELETE", "followers/a?follow_id=expired", 404)
			h.Ready = false
			request("b", "DELETE", path, 503)
			h.Ready = true
			if len(events) != 0 {
				t.Fatal("failed mutation emitted events")
			}
			if request("b", "DELETE", path, 204) != "" {
				t.Fatal("unexpected payload")
			}
			request("b", "DELETE", path, 404)
			if strings.Join(events, ",") != "default/b/a,default/a/b" {
				t.Fatalf("unexpected invalidations: %v", events)
			}
			e.count("SELECT COUNT(*) FROM messages WHERE id='existing-chat'", 1)
			dmPerm(t, e, room, "a", "allowed")
			dmPerm(t, e, room, "b", "allowed")
			e.count("SELECT COUNT(*) FROM user_connections WHERE status='blocked'", 0)
			e.count("SELECT COUNT(*) FROM follow_attempts", 2)
			counts, err := e.svc.Counts(e.ctx, "b", "b")
			if err != nil || counts.Followers != 0 || counts.Following == nil || *counts.Following != 1 {
				t.Fatalf("counts: %+v %v", counts, err)
			}
			r, err := e.svc.Status(e.ctx, "a", "b")
			if err != nil || r.Outgoing != "none" || r.Incoming != "accepted" || r.IsMutual || r.BlockedByMe || r.CanCall {
				t.Fatalf("unexpected relationship: %+v %v", r, err)
			}
			again := e.mutate("a", "b", "follow")
			if again.Outgoing != "pending" || again.OutgoingRequestID == pending {
				t.Fatal("private follow must request approval again")
			}
			e.review("b", again.OutgoingRequestID, "accept")
			request("b", "DELETE", path, 404)
			e.count("SELECT COUNT(*) FROM user_follows WHERE status='accepted'", 2)
			e.private("b", false)
			request("b", "DELETE", "followers/a?follow_id="+again.OutgoingRequestID, 204)
			if e.mutate("a", "b", "follow").Outgoing != "accepted" {
				t.Fatal("public refollow failed")
			}
		})
	}
}

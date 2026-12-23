package playbilling

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/store"
)

type staticTokenSource string

func (s staticTokenSource) Token(context.Context) (string, error) { return string(s), nil }

func TestClient_ListVoidedUsesTokenParam(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"voidedPurchases":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "com.wuzzchat.mobile", staticTokenSource("tok"), srv.Client())
	_, _, err := c.ListVoided(context.Background(), time.Now().Add(-time.Hour), time.Now(), "next-page-123")
	if err != nil {
		t.Fatalf("ListVoided: %v", err)
	}
	if !strings.Contains(gotQuery, "token=next-page-123") || strings.Contains(gotQuery, "pageSelection") {
		t.Fatalf("expected query param token=next-page-123 without pageSelection, got %q", gotQuery)
	}
}

type fakeVoidLoopAPI struct{}

func (f *fakeVoidLoopAPI) GetProductPurchase(context.Context, string) (*ProductPurchase, error) {
	return nil, nil
}
func (f *fakeVoidLoopAPI) Consume(context.Context, string, string) error { return nil }
func (f *fakeVoidLoopAPI) ListVoided(context.Context, time.Time, time.Time, string) ([]VoidedPurchase, string, error) {
	return []VoidedPurchase{{PurchaseToken: "p1", Reason: 1}}, "stuck-token", nil
}

type fakeLiveTicketVoidStore struct {
	called bool
}

func (f *fakeLiveTicketVoidStore) GetSettings(context.Context) (store.StarSettings, error) {
	return store.StarSettings{}, nil
}
func (f *fakeLiveTicketVoidStore) PlayPurchaseByHash(context.Context, string) (*store.PlayPurchase, error) {
	return nil, nil
}
func (f *fakeLiveTicketVoidStore) CreditPlayPurchase(context.Context, store.PlayCreditInput) (*store.PlayCreditResult, error) {
	return nil, nil
}
func (f *fakeLiveTicketVoidStore) MarkPlayConsumed(context.Context, string) error { return nil }
func (f *fakeLiveTicketVoidStore) PlayConsumePending(context.Context, int) ([]store.PlayPurchase, error) {
	return nil, nil
}
func (f *fakeLiveTicketVoidStore) VoidPlayPurchase(context.Context, string, int) (bool, error) {
	return false, nil
}
func (f *fakeLiveTicketVoidStore) PlayVoidedCursor(context.Context) (time.Time, error) {
	return time.Now().Add(-time.Hour), nil
}
func (f *fakeLiveTicketVoidStore) SetPlayVoidedCursor(context.Context, time.Time) error { return nil }
func (f *fakeLiveTicketVoidStore) Debt(context.Context, string) (int, error)            { return 0, nil }
func (f *fakeLiveTicketVoidStore) VoidPlayPurchaseDetailed(context.Context, string, int) (store.VoidPlayResult, error) {
	if f.called {
		return store.VoidPlayResult{}, nil
	}
	f.called = true
	return store.VoidPlayResult{
		Voided:                 true,
		RevokedLiveTickets:     1,
		RevokedLiveTicketsList: []store.RevokedLiveTicket{{LiveID: "live_1", UserID: "buyer_1"}},
	}, nil
}

func TestSweep_DuplicateTokenBreaksAndEvictsLiveTicket(t *testing.T) {
	st := &fakeLiveTicketVoidStore{}
	svc := NewService(&fakeVoidLoopAPI{}, st)
	var evicted []string
	svc.SetOnLiveTicketVoided(func(liveID, userID string) {
		evicted = append(evicted, liveID+":"+userID)
	})
	res, err := svc.Sweep(context.Background())
	if err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	if !res.Truncated {
		t.Fatal("expected duplicate nextPageToken to mark Truncated=true")
	}
	if len(evicted) != 1 || evicted[0] != "live_1:buyer_1" {
		t.Fatalf("expected live_1:buyer_1 evicted, got %v", evicted)
	}
}

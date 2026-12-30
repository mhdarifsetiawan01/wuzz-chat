package ws

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/broker"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type slowClusterBroker struct {
	*broker.InMemoryBroker
	delay time.Duration
	calls atomic.Int32
}

func (b *slowClusterBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	time.Sleep(b.delay)
	b.calls.Add(1)
	return nil
}

func TestAsyncBrokerPublish_DoesNotBlockOnMessageAckOrLocalFanout(t *testing.T) {
	sb := &slowClusterBroker{
		InMemoryBroker: broker.NewInMemoryBroker(),
		delay:          250 * time.Millisecond,
	}
	defer sb.Close()

	h := NewHub(store.NewMemoryClientStore(), store.NewMemoryMessageStore())
	h.SetBroker(sb)
	h.SetAsyncBrokerPublish(true)

	a := newTypingTestClient(h, "a", "default", "A")
	b := newTypingTestClient(h, "b", "default", "B")
	h.Register(a)
	h.Register(b)
	h.JoinRoom(a, "room-async")
	h.JoinRoom(b, "room-async")
	for len(a.send) > 0 {
		<-a.send
	}
	for len(b.send) > 0 {
		<-b.send
	}

	start := time.Now()
	a.onMessage(Message{
		Type:      TypeMessage,
		ID:        "msg-async-1",
		RequestID: "req-async-1",
		Room:      "room-async",
		Content:   "pesan kilat",
	})
	elapsed := time.Since(start)
	if elapsed > 100*time.Millisecond {
		t.Fatalf("onMessage was blocked by slow broker publish: elapsed=%v", elapsed)
	}

	// Sender must immediately have BOTH receipt and ack in its send buffer.
	var gotReceipt, gotAck bool
	for len(a.send) > 0 {
		m := <-a.send
		if m.Type == TypeReceipt && m.ID == "msg-async-1" {
			gotReceipt = true
		}
		if m.Type == TypeAck && m.RequestID == "req-async-1" && m.Status == "ok" {
			gotAck = true
		}
	}
	if !gotReceipt || !gotAck {
		t.Fatalf("expected immediate receipt & ack, got receipt=%v ack=%v", gotReceipt, gotAck)
	}

	// Local peer must immediately receive the message without waiting for Redis publish.
	var gotMsg bool
	for len(b.send) > 0 {
		m := <-b.send
		if m.Type == TypeMessage && m.ID == "msg-async-1" {
			gotMsg = true
		}
	}
	if !gotMsg {
		t.Fatal("expected immediate local peer delivery")
	}

	// Background worker must still complete the broker Publish asynchronously.
	deadline := time.Now().Add(time.Second)
	for sb.calls.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if sb.calls.Load() != 1 {
		t.Fatalf("expected async broker publish count=1, got %d", sb.calls.Load())
	}
}

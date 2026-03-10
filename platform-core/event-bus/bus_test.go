package eventbus

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

// newTestBus creates an EventBus with an embedded NATS server on a random port
// for isolated testing. The caller must call Close on the returned bus.
func newTestBus(t *testing.T) *EventBus {
	t.Helper()
	bus, err := New(Config{
		EmbeddedMode: true,
		Port:         0, // let OS assign a free port
		ClusterName:  "test-cluster",
	})
	if err != nil {
		t.Fatalf("failed to create test event bus: %v", err)
	}
	t.Cleanup(func() { bus.Close() })
	return bus
}

func TestPublishSubscribe(t *testing.T) {
	bus := newTestBus(t)

	type payload struct {
		Message string `json:"message"`
	}

	received := make(chan Event, 1)

	_, err := bus.Subscribe("test.publish", func(event Event) {
		received <- event
	})
	if err != nil {
		t.Fatalf("failed to subscribe: %v", err)
	}

	// Allow subscription to propagate.
	bus.conn.Flush()

	data, _ := json.Marshal(payload{Message: "hello world"})
	event := NewEvent("test.event", "test-suite", data)

	if err := bus.Publish(context.Background(), "test.publish", event); err != nil {
		t.Fatalf("failed to publish: %v", err)
	}

	select {
	case got := <-received:
		if got.ID != event.ID {
			t.Errorf("event ID mismatch: got %s, want %s", got.ID, event.ID)
		}
		if got.Type != "test.event" {
			t.Errorf("event Type mismatch: got %s, want %s", got.Type, "test.event")
		}
		if got.Source != "test-suite" {
			t.Errorf("event Source mismatch: got %s, want %s", got.Source, "test-suite")
		}
		if got.Subject != "test.publish" {
			t.Errorf("event Subject mismatch: got %s, want %s", got.Subject, "test.publish")
		}

		var p payload
		if err := json.Unmarshal(got.Data, &p); err != nil {
			t.Fatalf("failed to unmarshal event data: %v", err)
		}
		if p.Message != "hello world" {
			t.Errorf("payload mismatch: got %q, want %q", p.Message, "hello world")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestQueueSubscription(t *testing.T) {
	bus := newTestBus(t)

	const (
		numSubscribers = 5
		numMessages    = 50
	)

	var counts [numSubscribers]atomic.Int64
	var wg sync.WaitGroup
	wg.Add(numMessages)

	for i := 0; i < numSubscribers; i++ {
		idx := i
		_, err := bus.SubscribeQueue("test.queue", "workers", func(event Event) {
			counts[idx].Add(1)
			wg.Done()
		})
		if err != nil {
			t.Fatalf("failed to queue-subscribe (subscriber %d): %v", i, err)
		}
	}

	bus.conn.Flush()

	// Publish messages.
	for i := 0; i < numMessages; i++ {
		data, _ := json.Marshal(map[string]int{"seq": i})
		event := NewEvent("test.queue.event", "test-suite", data)
		if err := bus.Publish(context.Background(), "test.queue", event); err != nil {
			t.Fatalf("failed to publish message %d: %v", i, err)
		}
	}

	// Wait for all messages to be received.
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for queue messages")
	}

	// Verify total count.
	var total int64
	for i := 0; i < numSubscribers; i++ {
		c := counts[i].Load()
		t.Logf("subscriber %d received %d messages", i, c)
		total += c
	}

	if total != numMessages {
		t.Errorf("total messages received: got %d, want %d", total, numMessages)
	}

	// In a queue group, each message should go to exactly one subscriber,
	// so at least 2 subscribers should have received messages (with 50
	// messages and 5 subscribers, statistically very likely).
	activeSubscribers := 0
	for i := 0; i < numSubscribers; i++ {
		if counts[i].Load() > 0 {
			activeSubscribers++
		}
	}
	if activeSubscribers < 2 {
		t.Errorf("expected at least 2 active subscribers in queue group, got %d", activeSubscribers)
	}
}

func TestRequestReply(t *testing.T) {
	bus := newTestBus(t)

	// Set up a responder that echoes the request with an added "reply" field.
	_, err := bus.conn.Subscribe("test.request", func(msg *nats.Msg) {
		var reqEvent Event
		if err := json.Unmarshal(msg.Data, &reqEvent); err != nil {
			t.Errorf("responder: failed to unmarshal: %v", err)
			return
		}

		replyData, _ := json.Marshal(map[string]string{
			"echo":   string(reqEvent.Data),
			"status": "ok",
		})

		reply := NewEvent("test.reply", "responder", replyData)
		replyBytes, _ := json.Marshal(reply)

		if err := msg.Respond(replyBytes); err != nil {
			t.Errorf("responder: failed to respond: %v", err)
		}
	})
	if err != nil {
		t.Fatalf("failed to set up responder: %v", err)
	}

	bus.conn.Flush()

	// Make the request.
	reqData, _ := json.Marshal(map[string]string{"question": "ping"})
	reqEvent := NewEvent("test.request", "test-suite", reqData)

	reply, err := bus.Request(context.Background(), "test.request", reqEvent, 5*time.Second)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}

	if reply.Type != "test.reply" {
		t.Errorf("reply Type mismatch: got %s, want %s", reply.Type, "test.reply")
	}
	if reply.Source != "responder" {
		t.Errorf("reply Source mismatch: got %s, want %s", reply.Source, "responder")
	}

	var replyPayload map[string]string
	if err := json.Unmarshal(reply.Data, &replyPayload); err != nil {
		t.Fatalf("failed to unmarshal reply data: %v", err)
	}
	if replyPayload["status"] != "ok" {
		t.Errorf("reply status mismatch: got %q, want %q", replyPayload["status"], "ok")
	}
}

func TestEmbeddedServer(t *testing.T) {
	// This test verifies that an embedded NATS server can be started and
	// that basic pub/sub works through it.
	bus, err := New(Config{
		EmbeddedMode: true,
		Port:         0,
		ClusterName:  "embedded-test",
	})
	if err != nil {
		t.Fatalf("failed to create event bus with embedded server: %v", err)
	}
	defer bus.Close()

	// Verify the embedded server is running.
	if bus.server == nil {
		t.Fatal("embedded server should not be nil")
	}

	// Verify the connection is alive.
	if !bus.conn.IsConnected() {
		t.Fatal("NATS connection should be connected")
	}

	// Test a publish/subscribe round trip.
	received := make(chan Event, 1)

	_, err = bus.Subscribe("embedded.test", func(event Event) {
		received <- event
	})
	if err != nil {
		t.Fatalf("failed to subscribe: %v", err)
	}

	bus.conn.Flush()

	data, _ := json.Marshal(map[string]string{"embedded": "true"})
	event := NewEvent("embedded.test.event", "test-suite", data)

	if err := bus.Publish(context.Background(), "embedded.test", event); err != nil {
		t.Fatalf("failed to publish on embedded server: %v", err)
	}

	select {
	case got := <-received:
		if got.ID != event.ID {
			t.Errorf("event ID mismatch: got %s, want %s", got.ID, event.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event on embedded server")
	}

	// Verify graceful shutdown.
	bus.Close()

	if !bus.isClosed() {
		t.Error("bus should be closed after Close()")
	}
}

func TestUnsubscribe(t *testing.T) {
	bus := newTestBus(t)

	var count atomic.Int64

	sub, err := bus.Subscribe("test.unsub", func(event Event) {
		count.Add(1)
	})
	if err != nil {
		t.Fatalf("failed to subscribe: %v", err)
	}

	bus.conn.Flush()

	// Publish first message - should be received.
	data, _ := json.Marshal(map[string]string{"seq": "1"})
	if err := bus.Publish(context.Background(), "test.unsub", NewEvent("test", "test", data)); err != nil {
		t.Fatalf("failed to publish: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	if c := count.Load(); c != 1 {
		t.Fatalf("expected 1 message before unsubscribe, got %d", c)
	}

	// Unsubscribe.
	if err := sub.Unsubscribe(); err != nil {
		t.Fatalf("failed to unsubscribe: %v", err)
	}

	// Publish second message - should NOT be received.
	data, _ = json.Marshal(map[string]string{"seq": "2"})
	if err := bus.Publish(context.Background(), "test.unsub", NewEvent("test", "test", data)); err != nil {
		t.Fatalf("failed to publish: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	if c := count.Load(); c != 1 {
		t.Errorf("expected still 1 message after unsubscribe, got %d", c)
	}
}

func TestPublishOnClosedBus(t *testing.T) {
	bus := newTestBus(t)
	bus.Close()

	data, _ := json.Marshal(map[string]string{"test": "closed"})
	err := bus.Publish(context.Background(), "test.closed", NewEvent("test", "test", data))
	if err == nil {
		t.Error("expected error when publishing on closed bus")
	}
}

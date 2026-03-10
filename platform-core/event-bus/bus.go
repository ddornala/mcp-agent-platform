// Package eventbus provides an embedded NATS-based event bus for platform-wide
// pub/sub messaging. It supports embedded NATS server mode for single-binary
// deployments, queue group subscriptions for load balancing, and request/reply
// patterns for synchronous communication.
package eventbus

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
)

// Config holds the configuration for the EventBus.
type Config struct {
	// NatsURL is the NATS server URL to connect to (e.g., "nats://localhost:4222").
	// Ignored when EmbeddedMode is true.
	NatsURL string

	// EmbeddedMode starts an in-process NATS server. Useful for single-binary
	// deployments and integration tests.
	EmbeddedMode bool

	// Port is the port for the embedded NATS server. Defaults to 4222.
	Port int

	// ClusterName is the name of the NATS cluster for JetStream domain isolation.
	ClusterName string
}

// Event represents a platform event transported over the bus.
type Event struct {
	// ID is a unique identifier for the event (UUID v4).
	ID string `json:"id"`

	// Type classifies the event (e.g., "agent.started", "deployment.completed").
	Type string `json:"type"`

	// Source identifies the component that produced the event.
	Source string `json:"source"`

	// Subject is the NATS subject the event was published to.
	Subject string `json:"subject"`

	// Data carries the event payload as raw JSON.
	Data json.RawMessage `json:"data"`

	// Timestamp is when the event was created.
	Timestamp time.Time `json:"timestamp"`

	// Metadata holds optional key-value pairs for routing, tracing, etc.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// NewEvent creates an Event with a generated UUID and the current timestamp.
func NewEvent(eventType, source string, data json.RawMessage) Event {
	return Event{
		ID:        uuid.New().String(),
		Type:      eventType,
		Source:    source,
		Data:      data,
		Timestamp: time.Now().UTC(),
		Metadata:  make(map[string]string),
	}
}

// Subscription represents an active subscription that can be unsubscribed.
type Subscription interface {
	// Unsubscribe removes the subscription. After calling Unsubscribe the
	// handler will no longer be invoked.
	Unsubscribe() error
}

// natsSubscription wraps a *nats.Subscription to satisfy the Subscription interface.
type natsSubscription struct {
	sub *nats.Subscription
}

func (s *natsSubscription) Unsubscribe() error {
	return s.sub.Unsubscribe()
}

// EventBus is the central message broker for the platform. It wraps a NATS
// connection and optionally manages an embedded NATS server.
type EventBus struct {
	conn   *nats.Conn
	server *server.Server
	logger *slog.Logger

	mu            sync.RWMutex
	subscriptions map[string]Subscription
	closed        bool
}

// New creates and returns a new EventBus. When Config.EmbeddedMode is true an
// in-process NATS server is started before connecting. The caller must call
// Close when the EventBus is no longer needed.
func New(cfg Config) (*EventBus, error) {
	logger := slog.Default().With("component", "event-bus")

	bus := &EventBus{
		logger:        logger,
		subscriptions: make(map[string]Subscription),
	}

	natsURL := cfg.NatsURL

	// Start embedded server if requested.
	if cfg.EmbeddedMode {
		port := cfg.Port
		if port == 0 {
			port = 4222
		}

		clusterName := cfg.ClusterName
		if clusterName == "" {
			clusterName = "mcp-platform"
		}

		opts := &server.Options{
			Host:       "0.0.0.0",
			Port:       port,
			ServerName: clusterName,
			NoLog:      false,
			NoSigs:     true,
			MaxPayload: 8 * 1024 * 1024, // 8 MB
		}

		ns, err := server.NewServer(opts)
		if err != nil {
			return nil, fmt.Errorf("failed to create embedded NATS server: %w", err)
		}

		ns.ConfigureLogger()
		go ns.Start()

		// Wait for the server to be ready.
		if !ns.ReadyForConnections(10 * time.Second) {
			ns.Shutdown()
			return nil, fmt.Errorf("embedded NATS server failed to become ready within timeout")
		}

		bus.server = ns
		natsURL = ns.ClientURL()
		logger.Info("embedded NATS server started", "url", natsURL, "port", port)
	}

	if natsURL == "" {
		natsURL = nats.DefaultURL
	}

	// Connect to NATS with resilient options.
	conn, err := nats.Connect(natsURL,
		nats.Name("mcp-event-bus"),
		nats.ReconnectWait(2*time.Second),
		nats.MaxReconnects(-1), // reconnect indefinitely
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if err != nil {
				logger.Warn("NATS disconnected", "error", err)
			}
		}),
		nats.ReconnectHandler(func(c *nats.Conn) {
			logger.Info("NATS reconnected", "url", c.ConnectedUrl())
		}),
		nats.ErrorHandler(func(_ *nats.Conn, sub *nats.Subscription, err error) {
			subject := ""
			if sub != nil {
				subject = sub.Subject
			}
			logger.Error("NATS async error", "subject", subject, "error", err)
		}),
	)
	if err != nil {
		if bus.server != nil {
			bus.server.Shutdown()
		}
		return nil, fmt.Errorf("failed to connect to NATS at %s: %w", natsURL, err)
	}

	bus.conn = conn
	logger.Info("connected to NATS", "url", natsURL)

	return bus, nil
}

// Publish serialises the event to JSON and publishes it on the given subject.
// The event's Subject field is set to the provided subject before publishing.
func (b *EventBus) Publish(ctx context.Context, subject string, event Event) error {
	if b.isClosed() {
		return fmt.Errorf("event bus is closed")
	}

	event.Subject = subject
	if event.ID == "" {
		event.ID = uuid.New().String()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	if err := b.conn.Publish(subject, data); err != nil {
		return fmt.Errorf("failed to publish to %s: %w", subject, err)
	}

	b.logger.Debug("event published", "subject", subject, "event_id", event.ID, "type", event.Type)
	return nil
}

// Subscribe creates a subscription on the given subject. The handler is called
// for every event received. Returns a Subscription that can be used to
// unsubscribe.
func (b *EventBus) Subscribe(subject string, handler func(Event)) (Subscription, error) {
	if b.isClosed() {
		return nil, fmt.Errorf("event bus is closed")
	}

	sub, err := b.conn.Subscribe(subject, b.messageHandler(subject, handler))
	if err != nil {
		return nil, fmt.Errorf("failed to subscribe to %s: %w", subject, err)
	}

	s := &natsSubscription{sub: sub}

	b.mu.Lock()
	b.subscriptions[subject+":"+sub.Subject] = s
	b.mu.Unlock()

	b.logger.Info("subscribed", "subject", subject)
	return s, nil
}

// SubscribeQueue creates a queue group subscription. Within a queue group only
// one subscriber receives each message, enabling load-balanced consumption.
func (b *EventBus) SubscribeQueue(subject, queue string, handler func(Event)) (Subscription, error) {
	if b.isClosed() {
		return nil, fmt.Errorf("event bus is closed")
	}

	sub, err := b.conn.QueueSubscribe(subject, queue, b.messageHandler(subject, handler))
	if err != nil {
		return nil, fmt.Errorf("failed to queue-subscribe to %s (queue %s): %w", subject, queue, err)
	}

	s := &natsSubscription{sub: sub}

	b.mu.Lock()
	b.subscriptions[subject+":"+queue+":"+sub.Subject] = s
	b.mu.Unlock()

	b.logger.Info("queue subscribed", "subject", subject, "queue", queue)
	return s, nil
}

// Request publishes an event and waits for a reply, implementing the
// request/reply pattern. The timeout controls how long to wait for a response.
func (b *EventBus) Request(ctx context.Context, subject string, event Event, timeout time.Duration) (*Event, error) {
	if b.isClosed() {
		return nil, fmt.Errorf("event bus is closed")
	}

	event.Subject = subject
	if event.ID == "" {
		event.ID = uuid.New().String()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	data, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request event: %w", err)
	}

	msg, err := b.conn.Request(subject, data, timeout)
	if err != nil {
		return nil, fmt.Errorf("request to %s failed: %w", subject, err)
	}

	var reply Event
	if err := json.Unmarshal(msg.Data, &reply); err != nil {
		return nil, fmt.Errorf("failed to unmarshal reply from %s: %w", subject, err)
	}

	b.logger.Debug("request/reply completed", "subject", subject, "request_id", event.ID, "reply_id", reply.ID)
	return &reply, nil
}

// Close gracefully shuts down the EventBus. It drains the NATS connection to
// ensure in-flight messages are processed, then stops the embedded server if
// one was started.
func (b *EventBus) Close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	b.mu.Unlock()

	b.logger.Info("shutting down event bus")

	// Drain ensures in-flight messages are processed before closing.
	if b.conn != nil && !b.conn.IsClosed() {
		if err := b.conn.Drain(); err != nil {
			b.logger.Warn("error draining NATS connection", "error", err)
		}
		b.conn.Close()
	}

	// Shutdown embedded server.
	if b.server != nil {
		b.server.Shutdown()
		b.server.WaitForShutdown()
		b.logger.Info("embedded NATS server stopped")
	}

	b.logger.Info("event bus shut down")
}

// Conn returns the underlying NATS connection for advanced use cases.
func (b *EventBus) Conn() *nats.Conn {
	return b.conn
}

// isClosed reports whether the bus has been closed.
func (b *EventBus) isClosed() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.closed
}

// messageHandler returns a nats.MsgHandler that unmarshals the message into an
// Event and calls the user-provided handler. Malformed messages are logged and
// dropped.
func (b *EventBus) messageHandler(subject string, handler func(Event)) nats.MsgHandler {
	return func(msg *nats.Msg) {
		var event Event
		if err := json.Unmarshal(msg.Data, &event); err != nil {
			b.logger.Error("failed to unmarshal event", "subject", subject, "error", err)
			return
		}
		handler(event)
	}
}

package eventbus

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// HTTPBridge exposes a subset of EventBus functionality over HTTP so that
// services written in languages without a NATS client (e.g., Python) can
// publish and subscribe to events via simple REST calls.
type HTTPBridge struct {
	bus    *EventBus
	addr   string
	server *http.Server
	logger *slog.Logger

	mu       sync.RWMutex
	webhooks map[string][]webhookEntry // subject -> webhook URLs
}

// webhookEntry represents a registered webhook callback.
type webhookEntry struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	URL     string `json:"url"`
}

// publishRequest is the JSON body for the publish endpoint.
type publishRequest struct {
	Subject string          `json:"subject"`
	Type    string          `json:"type"`
	Source  string          `json:"source"`
	Data    json.RawMessage `json:"data"`
}

// subscribeRequest is the JSON body for the subscribe endpoint.
type subscribeRequest struct {
	Subject    string `json:"subject"`
	WebhookURL string `json:"webhook_url"`
}

// apiResponse is a generic JSON response wrapper.
type apiResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
	Data    any    `json:"data,omitempty"`
}

// NewHTTPBridge creates a new HTTPBridge that serves on the given address
// (e.g., ":8080"). Call ListenAndServe to start accepting requests.
func NewHTTPBridge(bus *EventBus, addr string) *HTTPBridge {
	logger := slog.Default().With("component", "http-bridge")

	bridge := &HTTPBridge{
		bus:      bus,
		addr:     addr,
		logger:   logger,
		webhooks: make(map[string][]webhookEntry),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/events/publish", bridge.handlePublish)
	mux.HandleFunc("POST /api/v1/events/subscribe", bridge.handleSubscribe)
	mux.HandleFunc("GET /api/v1/events/health", bridge.handleHealth)

	bridge.server = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	return bridge
}

// ListenAndServe starts the HTTP bridge server. It blocks until the server is
// shut down. Returns http.ErrServerClosed on graceful shutdown.
func (h *HTTPBridge) ListenAndServe() error {
	h.logger.Info("HTTP bridge listening", "addr", h.addr)
	return h.server.ListenAndServe()
}

// Shutdown gracefully shuts down the HTTP bridge server.
func (h *HTTPBridge) Shutdown(ctx context.Context) error {
	h.logger.Info("shutting down HTTP bridge")
	return h.server.Shutdown(ctx)
}

// handlePublish accepts a JSON payload containing a subject and event data,
// then publishes it on the event bus.
//
//	POST /api/v1/events/publish
//	{
//	  "subject": "agents.deploy",
//	  "type": "agent.deploy.requested",
//	  "source": "api-gateway",
//	  "data": { ... }
//	}
func (h *HTTPBridge) handlePublish(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // 1 MB limit
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer r.Body.Close()

	var req publishRequest
	if err := json.Unmarshal(body, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return
	}

	if req.Subject == "" {
		h.writeError(w, http.StatusBadRequest, "subject is required")
		return
	}

	event := NewEvent(req.Type, req.Source, req.Data)

	if err := h.bus.Publish(r.Context(), req.Subject, event); err != nil {
		h.logger.Error("failed to publish via HTTP bridge", "subject", req.Subject, "error", err)
		h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("publish failed: %v", err))
		return
	}

	h.logger.Info("event published via HTTP bridge", "subject", req.Subject, "event_id", event.ID)
	h.writeJSON(w, http.StatusOK, apiResponse{
		OK:      true,
		Message: "event published",
		Data:    map[string]string{"event_id": event.ID},
	})
}

// handleSubscribe registers a webhook URL to receive events for a given
// subject. When an event is published on that subject, the bridge POSTs the
// event JSON to the registered webhook URL.
//
//	POST /api/v1/events/subscribe
//	{
//	  "subject": "agents.deploy",
//	  "webhook_url": "http://my-python-service:9000/hooks/deploy"
//	}
func (h *HTTPBridge) handleSubscribe(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer r.Body.Close()

	var req subscribeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, fmt.Sprintf("invalid JSON: %v", err))
		return
	}

	if req.Subject == "" {
		h.writeError(w, http.StatusBadRequest, "subject is required")
		return
	}
	if req.WebhookURL == "" {
		h.writeError(w, http.StatusBadRequest, "webhook_url is required")
		return
	}

	entry := webhookEntry{
		ID:      fmt.Sprintf("wh-%s", time.Now().UnixNano()),
		Subject: req.Subject,
		URL:     req.WebhookURL,
	}

	// Check if we already have a bus subscription for this subject.
	needSubscribe := false
	h.mu.Lock()
	if _, exists := h.webhooks[req.Subject]; !exists {
		needSubscribe = true
	}
	h.webhooks[req.Subject] = append(h.webhooks[req.Subject], entry)
	h.mu.Unlock()

	// Create a bus subscription for this subject if this is the first webhook.
	if needSubscribe {
		subject := req.Subject
		_, err := h.bus.Subscribe(subject, func(event Event) {
			h.dispatchToWebhooks(subject, event)
		})
		if err != nil {
			h.logger.Error("failed to subscribe for webhook delivery", "subject", subject, "error", err)
			h.writeError(w, http.StatusInternalServerError, fmt.Sprintf("subscribe failed: %v", err))
			return
		}
	}

	h.logger.Info("webhook registered", "subject", req.Subject, "url", req.WebhookURL, "id", entry.ID)
	h.writeJSON(w, http.StatusCreated, apiResponse{
		OK:      true,
		Message: "webhook registered",
		Data:    entry,
	})
}

// handleHealth returns the health status of the event bus and bridge.
//
//	GET /api/v1/events/health
func (h *HTTPBridge) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := "healthy"
	httpCode := http.StatusOK

	if h.bus.isClosed() || !h.bus.conn.IsConnected() {
		status = "unhealthy"
		httpCode = http.StatusServiceUnavailable
	}

	h.writeJSON(w, httpCode, apiResponse{
		OK: status == "healthy",
		Data: map[string]any{
			"status":         status,
			"nats_connected": h.bus.conn.IsConnected(),
			"timestamp":      time.Now().UTC(),
		},
	})
}

// dispatchToWebhooks sends the event to all registered webhook URLs for the
// given subject. Delivery failures are logged but do not block other webhooks.
func (h *HTTPBridge) dispatchToWebhooks(subject string, event Event) {
	h.mu.RLock()
	hooks := make([]webhookEntry, len(h.webhooks[subject]))
	copy(hooks, h.webhooks[subject])
	h.mu.RUnlock()

	eventData, err := json.Marshal(event)
	if err != nil {
		h.logger.Error("failed to marshal event for webhook", "subject", subject, "error", err)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}

	for _, hook := range hooks {
		go func(hook webhookEntry) {
			req, reqErr := http.NewRequest(http.MethodPost, hook.URL, bytes.NewReader(eventData))
			if reqErr != nil {
				h.logger.Error("failed to create webhook request",
					"url", hook.URL, "subject", subject, "error", reqErr)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Event-ID", event.ID)
			req.Header.Set("X-Event-Type", event.Type)
			req.Header.Set("X-Event-Subject", subject)

			resp, doErr := client.Do(req)
			if doErr != nil {
				h.logger.Error("webhook delivery failed",
					"url", hook.URL, "subject", subject, "error", doErr)
				return
			}
			defer resp.Body.Close()
			// Drain the body to allow connection reuse.
			_, _ = io.Copy(io.Discard, resp.Body)

			if resp.StatusCode >= 300 {
				h.logger.Warn("webhook returned non-success status",
					"url", hook.URL, "subject", subject, "status", resp.StatusCode)
			} else {
				h.logger.Debug("webhook delivered",
					"url", hook.URL, "subject", subject, "event_id", event.ID)
			}
		}(hook)
	}
}

// writeJSON writes a JSON response with the given status code.
func (h *HTTPBridge) writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.logger.Error("failed to write JSON response", "error", err)
	}
}

// writeError writes an error JSON response.
func (h *HTTPBridge) writeError(w http.ResponseWriter, code int, msg string) {
	h.writeJSON(w, code, apiResponse{
		OK:    false,
		Error: msg,
	})
}


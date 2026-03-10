// Command event-bus starts a standalone EventBus server with an optional HTTP
// bridge for language-agnostic event publishing and subscribing.
//
// Configuration is read from environment variables:
//
//	NATS_URL         - NATS server URL (default: nats://localhost:4222)
//	NATS_EMBEDDED    - Start an embedded NATS server (default: true)
//	NATS_PORT        - Port for the embedded NATS server (default: 4222)
//	NATS_CLUSTER     - Cluster name for the embedded NATS server (default: mcp-platform)
//	HTTP_BRIDGE_ADDR - Address for the HTTP bridge server (default: :8080)
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

func main() {
	// Configure structured logging.
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel(),
	}))
	slog.SetDefault(logger)

	logger.Info("starting event bus server",
		"version", "1.0.0",
		"pid", os.Getpid(),
	)

	cfg := eventbus.Config{
		NatsURL:      envOrDefault("NATS_URL", "nats://localhost:4222"),
		EmbeddedMode: envBool("NATS_EMBEDDED", true),
		Port:         envInt("NATS_PORT", 4222),
		ClusterName:  envOrDefault("NATS_CLUSTER", "mcp-platform"),
	}

	logger.Info("configuration loaded",
		"nats_url", cfg.NatsURL,
		"embedded_mode", cfg.EmbeddedMode,
		"port", cfg.Port,
		"cluster_name", cfg.ClusterName,
	)

	// Create the event bus.
	bus, err := eventbus.New(cfg)
	if err != nil {
		logger.Error("failed to create event bus", "error", err)
		os.Exit(1)
	}

	// Start HTTP bridge.
	bridgeAddr := envOrDefault("HTTP_BRIDGE_ADDR", ":8080")
	bridge := eventbus.NewHTTPBridge(bus, bridgeAddr)

	go func() {
		logger.Info("starting HTTP bridge", "addr", bridgeAddr)
		if err := bridge.ListenAndServe(); err != nil && err.Error() != "http: Server closed" {
			logger.Error("HTTP bridge failed", "error", err)
			os.Exit(1)
		}
	}()

	logger.Info("event bus server is ready",
		"nats_embedded", cfg.EmbeddedMode,
		"http_bridge", bridgeAddr,
	)

	// Wait for termination signal.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	sig := <-sigCh

	logger.Info("received shutdown signal", "signal", sig.String())

	// Graceful shutdown with a timeout.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown HTTP bridge first.
	if err := bridge.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP bridge shutdown error", "error", err)
	}

	// Close event bus (drains NATS, stops embedded server).
	bus.Close()

	logger.Info("event bus server stopped")
}

// envOrDefault returns the value of the environment variable named by key,
// or defaultVal if the variable is not set or is empty.
func envOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// envBool returns the boolean value of the environment variable named by key,
// or defaultVal if the variable is not set or cannot be parsed.
func envBool(key string, defaultVal bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	switch strings.ToLower(v) {
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		return defaultVal
	}
}

// envInt returns the integer value of the environment variable named by key,
// or defaultVal if the variable is not set or cannot be parsed.
func envInt(key string, defaultVal int) int {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return defaultVal
	}
	return n
}

// logLevel returns the slog.Level based on the LOG_LEVEL environment variable.
func logLevel() slog.Level {
	switch strings.ToUpper(os.Getenv("LOG_LEVEL")) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	deployment "github.com/mcp-platform/mcp-agents/deployment-agent"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slogLevel(),
	}))
	slog.SetDefault(logger)

	logger.Info("starting deployment-agent")

	busAddr := os.Getenv("EVENT_BUS_ADDR")
	if busAddr == "" {
		busAddr = "localhost:4222"
	}

	bus, err := eventbus.Connect(busAddr)
	if err != nil {
		logger.Error("failed to connect to event bus", "addr", busAddr, "error", err)
		os.Exit(1)
	}
	defer bus.Close()

	logger.Info("connected to event bus", "addr", busAddr)

	da := deployment.NewDeploymentAgent(bus, logger)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start the observe phase to begin tracking deployments and metrics.
	if err := da.Observe(ctx); err != nil {
		logger.Error("failed to start observation", "error", err)
		os.Exit(1)
	}

	// Run the agent loop: analyze -> plan -> act -> learn on a ticker.
	interval := 10 * time.Second
	if v := os.Getenv("AGENT_LOOP_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			interval = d
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	logger.Info("deployment-agent loop started", "interval", interval)

	for {
		select {
		case <-ticker.C:
			if err := runCycle(ctx, da, logger); err != nil {
				logger.Error("agent cycle failed", "error", err)
			}
		case sig := <-sigCh:
			logger.Info("received shutdown signal", "signal", sig)
			cancel()
			return
		case <-ctx.Done():
			logger.Info("context cancelled, shutting down")
			return
		}
	}
}

func runCycle(ctx context.Context, da *deployment.DeploymentAgent, logger *slog.Logger) error {
	logger.Debug("starting agent cycle")

	if err := da.Analyze(ctx); err != nil {
		return err
	}
	if err := da.Plan(ctx); err != nil {
		return err
	}
	if err := da.Act(ctx); err != nil {
		return err
	}
	if err := da.Learn(ctx); err != nil {
		return err
	}

	logger.Debug("agent cycle complete")
	return nil
}

func slogLevel() slog.Level {
	switch os.Getenv("LOG_LEVEL") {
	case "debug", "DEBUG":
		return slog.LevelDebug
	case "warn", "WARN":
		return slog.LevelWarn
	case "error", "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

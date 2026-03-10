package agentframework

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// Event topics published by agents during their OODA loop.
const (
	TopicObservation = "agent.observation"
	TopicFinding     = "agent.finding"
	TopicAction      = "agent.action"
	TopicResult      = "agent.result"
)

// BaseAgentConfig holds configuration for the base agent behavior.
type BaseAgentConfig struct {
	// ObserveInterval is how often the agent runs its observation cycle.
	ObserveInterval time.Duration
	// AnalyzeThreshold is the minimum number of observations to accumulate
	// before triggering analysis. This avoids analyzing sparse data.
	AnalyzeThreshold int
	// AutoAct controls whether the agent automatically executes planned actions.
	// When false, actions are published as events but not executed.
	AutoAct bool
	// DryRunMode forces all actions into dry-run mode regardless of the
	// individual action's DryRun field.
	DryRunMode bool
}

// DefaultBaseAgentConfig returns a BaseAgentConfig with sensible defaults.
func DefaultBaseAgentConfig() BaseAgentConfig {
	return BaseAgentConfig{
		ObserveInterval:  30 * time.Second,
		AnalyzeThreshold: 1,
		AutoAct:          false,
		DryRunMode:       true,
	}
}

// BaseAgent provides common functionality for all agents. Concrete agent
// implementations embed BaseAgent and provide their own Observe, Analyze,
// Plan, Act, and Learn methods.
type BaseAgent struct {
	id        string
	agentType AgentType
	state     AgentState
	bus       *eventbus.EventBus
	logger    *slog.Logger
	config    BaseAgentConfig

	mu       sync.RWMutex
	cancel   context.CancelFunc
	stopped  chan struct{}
	running  bool
}

// NewBaseAgent creates a new BaseAgent with the given parameters.
func NewBaseAgent(id string, agentType AgentType, bus *eventbus.EventBus, cfg BaseAgentConfig) *BaseAgent {
	logger := slog.Default().With(
		slog.String("agent_id", id),
		slog.String("agent_type", string(agentType)),
	)

	return &BaseAgent{
		id:        id,
		agentType: agentType,
		state:     Idle,
		bus:       bus,
		logger:    logger,
		config:    cfg,
		stopped:   make(chan struct{}),
	}
}

// ID returns the unique identifier of this agent.
func (b *BaseAgent) ID() string {
	return b.id
}

// Type returns the agent type.
func (b *BaseAgent) Type() AgentType {
	return b.agentType
}

// State returns the current agent state in a thread-safe manner.
func (b *BaseAgent) State() AgentState {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.state
}

// SetState updates the agent state and logs the transition.
func (b *BaseAgent) SetState(newState AgentState) {
	b.mu.Lock()
	oldState := b.state
	b.state = newState
	b.mu.Unlock()

	b.logger.Info("agent state transition",
		slog.String("from", oldState.String()),
		slog.String("to", newState.String()),
	)
}

// Bus returns the event bus reference for subclasses to publish custom events.
func (b *BaseAgent) Bus() *eventbus.EventBus {
	return b.bus
}

// Logger returns the agent's structured logger for subclasses.
func (b *BaseAgent) Logger() *slog.Logger {
	return b.logger
}

// Config returns the agent's base configuration.
func (b *BaseAgent) Config() BaseAgentConfig {
	return b.config
}

// IsRunning returns whether the agent's run loop is active.
func (b *BaseAgent) IsRunning() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.running
}

// RunLoop executes the main OODA loop for the given agent on the configured
// interval. It runs Observe -> Analyze -> Plan -> Act -> Learn in sequence,
// publishing events to the event bus at each stage. The loop continues until
// the context is cancelled or Stop is called.
//
// The agent parameter should be the concrete agent implementation (which embeds
// BaseAgent) so that the correct Observe/Analyze/Plan/Act/Learn methods are called.
func (b *BaseAgent) RunLoop(ctx context.Context, agent Agent) {
	b.logger.Info("starting agent OODA loop",
		slog.Duration("interval", b.config.ObserveInterval),
		slog.Int("analyze_threshold", b.config.AnalyzeThreshold),
		slog.Bool("auto_act", b.config.AutoAct),
		slog.Bool("dry_run", b.config.DryRunMode),
	)

	ticker := time.NewTicker(b.config.ObserveInterval)
	defer ticker.Stop()

	// Run one cycle immediately, then on the ticker.
	b.runCycle(ctx, agent)

	for {
		select {
		case <-ctx.Done():
			b.logger.Info("agent loop context cancelled", slog.String("reason", ctx.Err().Error()))
			return
		case <-ticker.C:
			b.runCycle(ctx, agent)
		}
	}
}

// runCycle executes a single OODA cycle.
func (b *BaseAgent) runCycle(ctx context.Context, agent Agent) {
	// --- Observe ---
	b.SetState(Observing)
	observations, err := agent.Observe(ctx)
	if err != nil {
		b.logger.Error("observe phase failed", slog.String("error", err.Error()))
		b.SetState(Idle)
		return
	}
	b.logger.Info("observations collected", slog.Int("count", len(observations)))
	b.publishObservations(observations)

	// Check threshold before analysis.
	if len(observations) < b.config.AnalyzeThreshold {
		b.logger.Debug("below analyze threshold, skipping cycle",
			slog.Int("observations", len(observations)),
			slog.Int("threshold", b.config.AnalyzeThreshold),
		)
		b.SetState(Idle)
		return
	}

	// --- Analyze ---
	b.SetState(Analyzing)
	findings, err := agent.Analyze(ctx, observations)
	if err != nil {
		b.logger.Error("analyze phase failed", slog.String("error", err.Error()))
		b.SetState(Idle)
		return
	}
	b.logger.Info("findings produced", slog.Int("count", len(findings)))
	b.publishFindings(findings)

	if len(findings) == 0 {
		b.logger.Debug("no findings, skipping plan/act/learn")
		b.SetState(Idle)
		return
	}

	// --- Plan ---
	b.SetState(Planning)
	actions, err := agent.Plan(ctx, findings)
	if err != nil {
		b.logger.Error("plan phase failed", slog.String("error", err.Error()))
		b.SetState(Idle)
		return
	}
	b.logger.Info("actions planned", slog.Int("count", len(actions)))

	// Apply global dry-run mode if configured.
	if b.config.DryRunMode {
		for i := range actions {
			actions[i].DryRun = true
		}
	}
	b.publishActions(actions)

	if len(actions) == 0 {
		b.logger.Debug("no actions planned, skipping act/learn")
		b.SetState(Idle)
		return
	}

	// --- Act ---
	var results []Result
	if b.config.AutoAct {
		b.SetState(Acting)
		results, err = agent.Act(ctx, actions)
		if err != nil {
			b.logger.Error("act phase failed", slog.String("error", err.Error()))
			b.SetState(Idle)
			return
		}
		b.logger.Info("actions executed", slog.Int("count", len(results)))
		b.publishResults(results)
	} else {
		b.logger.Info("auto-act disabled, skipping execution",
			slog.Int("pending_actions", len(actions)),
		)
		// Mark all actions as pending.
		results = make([]Result, len(actions))
		for i, action := range actions {
			results[i] = Result{
				ID:        uuid.New().String(),
				ActionID:  action.ID,
				Status:    StatusPending,
				Output:    "auto-act disabled; awaiting manual approval",
				Timestamp: time.Now().UTC(),
			}
		}
		b.publishResults(results)
	}

	// --- Learn ---
	b.SetState(Learning)
	if err := agent.Learn(ctx, results); err != nil {
		b.logger.Error("learn phase failed", slog.String("error", err.Error()))
	} else {
		b.logger.Info("learn phase completed")
	}

	b.SetState(Idle)
}

// publishObservations sends each observation as an event on the bus.
func (b *BaseAgent) publishObservations(observations []Observation) {
	for _, obs := range observations {
		data, err := json.Marshal(obs)
		if err != nil {
			b.logger.Error("failed to marshal observation", slog.String("error", err.Error()))
			continue
		}
		event := eventbus.Event{
			ID:        uuid.New().String(),
			Topic:     TopicObservation,
			Source:    fmt.Sprintf("agent/%s", b.id),
			Type:      obs.Type,
			Data:      data,
			Timestamp: obs.Timestamp,
			Metadata: map[string]string{
				"agent_id":   b.id,
				"agent_type": string(b.agentType),
				"obs_source": obs.Source,
			},
		}
		if err := b.bus.Publish(event); err != nil {
			b.logger.Error("failed to publish observation event",
				slog.String("error", err.Error()),
				slog.String("observation_id", obs.ID),
			)
		}
	}
}

// publishFindings sends each finding as an event on the bus.
func (b *BaseAgent) publishFindings(findings []Finding) {
	for _, f := range findings {
		data, err := json.Marshal(f)
		if err != nil {
			b.logger.Error("failed to marshal finding", slog.String("error", err.Error()))
			continue
		}
		event := eventbus.Event{
			ID:        uuid.New().String(),
			Topic:     TopicFinding,
			Source:    fmt.Sprintf("agent/%s", b.id),
			Type:      string(f.Severity),
			Data:      data,
			Timestamp: f.Timestamp,
			Metadata: map[string]string{
				"agent_id":   b.id,
				"agent_type": string(b.agentType),
				"severity":   string(f.Severity),
				"resource":   f.Resource,
			},
		}
		if err := b.bus.Publish(event); err != nil {
			b.logger.Error("failed to publish finding event",
				slog.String("error", err.Error()),
				slog.String("finding_id", f.ID),
			)
		}
	}
}

// publishActions sends each action as an event on the bus.
func (b *BaseAgent) publishActions(actions []Action) {
	for _, a := range actions {
		data, err := json.Marshal(a)
		if err != nil {
			b.logger.Error("failed to marshal action", slog.String("error", err.Error()))
			continue
		}
		event := eventbus.Event{
			ID:        uuid.New().String(),
			Topic:     TopicAction,
			Source:    fmt.Sprintf("agent/%s", b.id),
			Type:      a.Type,
			Data:      data,
			Timestamp: a.Timestamp,
			Metadata: map[string]string{
				"agent_id":         b.id,
				"agent_type":       string(b.agentType),
				"target":           a.Target,
				"requires_approval": fmt.Sprintf("%t", a.RequiresApproval),
				"dry_run":          fmt.Sprintf("%t", a.DryRun),
			},
		}
		if err := b.bus.Publish(event); err != nil {
			b.logger.Error("failed to publish action event",
				slog.String("error", err.Error()),
				slog.String("action_id", a.ID),
			)
		}
	}
}

// publishResults sends each result as an event on the bus.
func (b *BaseAgent) publishResults(results []Result) {
	for _, r := range results {
		data, err := json.Marshal(r)
		if err != nil {
			b.logger.Error("failed to marshal result", slog.String("error", err.Error()))
			continue
		}
		event := eventbus.Event{
			ID:        uuid.New().String(),
			Topic:     TopicResult,
			Source:    fmt.Sprintf("agent/%s", b.id),
			Type:      string(r.Status),
			Data:      data,
			Timestamp: r.Timestamp,
			Metadata: map[string]string{
				"agent_id":   b.id,
				"agent_type": string(b.agentType),
				"action_id":  r.ActionID,
				"status":     string(r.Status),
			},
		}
		if err := b.bus.Publish(event); err != nil {
			b.logger.Error("failed to publish result event",
				slog.String("error", err.Error()),
				slog.String("result_id", r.ID),
			)
		}
	}
}

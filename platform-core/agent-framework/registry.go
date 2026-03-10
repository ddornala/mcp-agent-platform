package agentframework

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// AgentInfo provides a read-only summary of a registered agent.
type AgentInfo struct {
	// ID is the unique identifier of the agent.
	ID string `json:"id"`
	// Type is the category of the agent.
	Type AgentType `json:"type"`
	// State is the current operational state.
	State AgentState `json:"state"`
	// StartedAt records when the agent was registered. Zero value if not started.
	StartedAt time.Time `json:"started_at,omitempty"`
}

// Registry manages the lifecycle of all registered agents. It provides
// thread-safe registration, lookup, and bulk start/stop operations.
type Registry struct {
	mu     sync.RWMutex
	agents map[string]agentEntry
	logger *slog.Logger
}

// agentEntry holds an agent and its associated metadata.
type agentEntry struct {
	agent     Agent
	startedAt time.Time
	cancel    context.CancelFunc
}

// NewRegistry creates a new, empty agent registry.
func NewRegistry() *Registry {
	return &Registry{
		agents: make(map[string]agentEntry),
		logger: slog.Default().With(slog.String("component", "agent-registry")),
	}
}

// Register adds an agent to the registry. Returns an error if an agent with
// the same ID is already registered.
func (r *Registry) Register(agent Agent) error {
	if agent == nil {
		return fmt.Errorf("agent must not be nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	id := agent.ID()
	if _, exists := r.agents[id]; exists {
		return fmt.Errorf("agent already registered: %s", id)
	}

	r.agents[id] = agentEntry{
		agent: agent,
	}

	r.logger.Info("agent registered",
		slog.String("agent_id", id),
		slog.String("agent_type", string(agent.Type())),
	)

	return nil
}

// Unregister removes an agent from the registry. If the agent is running, it
// will be stopped first. Returns an error if the agent is not found.
func (r *Registry) Unregister(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, exists := r.agents[id]
	if !exists {
		return fmt.Errorf("agent not found: %s", id)
	}

	// If the agent has an active cancel function, stop it.
	if entry.cancel != nil {
		entry.cancel()
	}

	delete(r.agents, id)

	r.logger.Info("agent unregistered", slog.String("agent_id", id))

	return nil
}

// Get retrieves an agent by its ID. The second return value indicates whether
// the agent was found.
func (r *Registry) Get(id string) (Agent, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entry, exists := r.agents[id]
	if !exists {
		return nil, false
	}
	return entry.agent, true
}

// GetByType returns all registered agents matching the given type.
func (r *Registry) GetByType(agentType AgentType) []Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []Agent
	for _, entry := range r.agents {
		if entry.agent.Type() == agentType {
			result = append(result, entry.agent)
		}
	}
	return result
}

// List returns summary information for all registered agents.
func (r *Registry) List() []AgentInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	infos := make([]AgentInfo, 0, len(r.agents))
	for _, entry := range r.agents {
		infos = append(infos, AgentInfo{
			ID:        entry.agent.ID(),
			Type:      entry.agent.Type(),
			State:     entry.agent.State(),
			StartedAt: entry.startedAt,
		})
	}
	return infos
}

// StartAll starts all registered agents. Each agent's Start method is called,
// and the agent is associated with a cancellable context for later shutdown.
// If any agent fails to start, previously started agents in this call are not
// rolled back, but the error is returned.
func (r *Registry) StartAll(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	var firstErr error
	for id, entry := range r.agents {
		agentCtx, cancel := context.WithCancel(ctx)

		if err := entry.agent.Start(agentCtx); err != nil {
			cancel()
			r.logger.Error("failed to start agent",
				slog.String("agent_id", id),
				slog.String("error", err.Error()),
			)
			if firstErr == nil {
				firstErr = fmt.Errorf("failed to start agent %s: %w", id, err)
			}
			continue
		}

		entry.cancel = cancel
		entry.startedAt = time.Now().UTC()
		r.agents[id] = entry

		r.logger.Info("agent started",
			slog.String("agent_id", id),
			slog.String("agent_type", string(entry.agent.Type())),
		)
	}

	return firstErr
}

// StopAll gracefully stops all registered agents by calling their Stop methods
// and cancelling their contexts. Errors from individual agents are logged but
// only the first error is returned.
func (r *Registry) StopAll(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	var firstErr error
	for id, entry := range r.agents {
		// Cancel the agent's context to signal the run loop to stop.
		if entry.cancel != nil {
			entry.cancel()
		}

		if err := entry.agent.Stop(ctx); err != nil {
			r.logger.Error("failed to stop agent",
				slog.String("agent_id", id),
				slog.String("error", err.Error()),
			)
			if firstErr == nil {
				firstErr = fmt.Errorf("failed to stop agent %s: %w", id, err)
			}
			continue
		}

		entry.cancel = nil
		entry.startedAt = time.Time{}
		r.agents[id] = entry

		r.logger.Info("agent stopped", slog.String("agent_id", id))
	}

	return firstErr
}

// Count returns the number of registered agents.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.agents)
}

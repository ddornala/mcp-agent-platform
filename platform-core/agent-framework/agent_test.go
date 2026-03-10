package agentframework

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// ---------------------------------------------------------------------------
// Mock Agent
// ---------------------------------------------------------------------------

// mockAgent implements the Agent interface for testing purposes.
type mockAgent struct {
	*BaseAgent

	mu             sync.Mutex
	observeCalls   int
	analyzeCalls   int
	planCalls      int
	actCalls       int
	learnCalls     int
	stateLog       []AgentState
	started        atomic.Bool
	observeFunc    func(ctx context.Context) ([]Observation, error)
	analyzeFunc    func(ctx context.Context, obs []Observation) ([]Finding, error)
	planFunc       func(ctx context.Context, findings []Finding) ([]Action, error)
	actFunc        func(ctx context.Context, actions []Action) ([]Result, error)
	learnFunc      func(ctx context.Context, results []Result) error
}

func newMockAgent(id string, agentType AgentType, bus *eventbus.EventBus, cfg BaseAgentConfig) *mockAgent {
	m := &mockAgent{
		BaseAgent: NewBaseAgent(id, agentType, bus, cfg),
	}

	// Default implementations that return minimal data.
	m.observeFunc = func(ctx context.Context) ([]Observation, error) {
		return []Observation{
			{
				ID:        uuid.New().String(),
				Source:    "test",
				Type:      "metric",
				Data:      json.RawMessage(`{"cpu": 85}`),
				Timestamp: time.Now().UTC(),
				Metadata:  map[string]string{"env": "test"},
			},
		}, nil
	}
	m.analyzeFunc = func(ctx context.Context, obs []Observation) ([]Finding, error) {
		findings := make([]Finding, 0, len(obs))
		for _, o := range obs {
			findings = append(findings, Finding{
				ID:        uuid.New().String(),
				AgentID:   id,
				Severity:  SeverityMedium,
				Title:     "Test finding",
				Description: fmt.Sprintf("Finding from observation %s", o.ID),
				Resource:  "test-resource",
				Timestamp: time.Now().UTC(),
			})
		}
		return findings, nil
	}
	m.planFunc = func(ctx context.Context, findings []Finding) ([]Action, error) {
		actions := make([]Action, 0, len(findings))
		for _, f := range findings {
			actions = append(actions, Action{
				ID:        uuid.New().String(),
				AgentID:   id,
				Type:      "scale",
				Target:    f.Resource,
				Parameters: map[string]interface{}{"replicas": 3},
				Timestamp: time.Now().UTC(),
			})
		}
		return actions, nil
	}
	m.actFunc = func(ctx context.Context, actions []Action) ([]Result, error) {
		results := make([]Result, 0, len(actions))
		for _, a := range actions {
			results = append(results, Result{
				ID:        uuid.New().String(),
				ActionID:  a.ID,
				Status:    StatusSuccess,
				Output:    "action executed",
				Duration:  50 * time.Millisecond,
				Timestamp: time.Now().UTC(),
			})
		}
		return results, nil
	}
	m.learnFunc = func(ctx context.Context, results []Result) error {
		return nil
	}

	return m
}

func (m *mockAgent) Observe(ctx context.Context) ([]Observation, error) {
	m.mu.Lock()
	m.observeCalls++
	m.stateLog = append(m.stateLog, m.BaseAgent.State())
	m.mu.Unlock()
	return m.observeFunc(ctx)
}

func (m *mockAgent) Analyze(ctx context.Context, obs []Observation) ([]Finding, error) {
	m.mu.Lock()
	m.analyzeCalls++
	m.stateLog = append(m.stateLog, m.BaseAgent.State())
	m.mu.Unlock()
	return m.analyzeFunc(ctx, obs)
}

func (m *mockAgent) Plan(ctx context.Context, findings []Finding) ([]Action, error) {
	m.mu.Lock()
	m.planCalls++
	m.stateLog = append(m.stateLog, m.BaseAgent.State())
	m.mu.Unlock()
	return m.planFunc(ctx, findings)
}

func (m *mockAgent) Act(ctx context.Context, actions []Action) ([]Result, error) {
	m.mu.Lock()
	m.actCalls++
	m.stateLog = append(m.stateLog, m.BaseAgent.State())
	m.mu.Unlock()
	return m.actFunc(ctx, actions)
}

func (m *mockAgent) Learn(ctx context.Context, results []Result) error {
	m.mu.Lock()
	m.learnCalls++
	m.stateLog = append(m.stateLog, m.BaseAgent.State())
	m.mu.Unlock()
	return m.learnFunc(ctx, results)
}

func (m *mockAgent) Start(ctx context.Context) error {
	if m.started.Load() {
		return fmt.Errorf("agent already started")
	}
	m.started.Store(true)
	return nil
}

func (m *mockAgent) Stop(ctx context.Context) error {
	if !m.started.Load() {
		return fmt.Errorf("agent not started")
	}
	m.started.Store(false)
	return nil
}

func (m *mockAgent) callCounts() (int, int, int, int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.observeCalls, m.analyzeCalls, m.planCalls, m.actCalls, m.learnCalls
}

func (m *mockAgent) getStateLog() []AgentState {
	m.mu.Lock()
	defer m.mu.Unlock()
	log := make([]AgentState, len(m.stateLog))
	copy(log, m.stateLog)
	return log
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func newTestBus(t *testing.T) *eventbus.EventBus {
	t.Helper()
	bus := eventbus.New(eventbus.Config{
		BufferSize: 256,
		Workers:    2,
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = bus.Shutdown(ctx)
	})
	return bus
}

func TestRegistry(t *testing.T) {
	bus := newTestBus(t)
	cfg := DefaultBaseAgentConfig()

	registry := NewRegistry()

	// Create agents.
	agent1 := newMockAgent("agent-1", InfraAgent, bus, cfg)
	agent2 := newMockAgent("agent-2", CostAgent, bus, cfg)
	agent3 := newMockAgent("agent-3", InfraAgent, bus, cfg)

	// --- Register ---
	if err := registry.Register(agent1); err != nil {
		t.Fatalf("expected no error registering agent-1, got: %v", err)
	}
	if err := registry.Register(agent2); err != nil {
		t.Fatalf("expected no error registering agent-2, got: %v", err)
	}
	if err := registry.Register(agent3); err != nil {
		t.Fatalf("expected no error registering agent-3, got: %v", err)
	}

	// Duplicate registration should fail.
	if err := registry.Register(agent1); err == nil {
		t.Fatal("expected error registering duplicate agent, got nil")
	}

	// Nil registration should fail.
	if err := registry.Register(nil); err == nil {
		t.Fatal("expected error registering nil agent, got nil")
	}

	// --- Get ---
	got, ok := registry.Get("agent-1")
	if !ok {
		t.Fatal("expected to find agent-1")
	}
	if got.ID() != "agent-1" {
		t.Fatalf("expected agent ID agent-1, got %s", got.ID())
	}

	_, ok = registry.Get("nonexistent")
	if ok {
		t.Fatal("expected not to find nonexistent agent")
	}

	// --- GetByType ---
	infraAgents := registry.GetByType(InfraAgent)
	if len(infraAgents) != 2 {
		t.Fatalf("expected 2 infra agents, got %d", len(infraAgents))
	}

	costAgents := registry.GetByType(CostAgent)
	if len(costAgents) != 1 {
		t.Fatalf("expected 1 cost agent, got %d", len(costAgents))
	}

	secAgents := registry.GetByType(SecurityAgent)
	if len(secAgents) != 0 {
		t.Fatalf("expected 0 security agents, got %d", len(secAgents))
	}

	// --- List ---
	infos := registry.List()
	if len(infos) != 3 {
		t.Fatalf("expected 3 agents in list, got %d", len(infos))
	}

	// --- Count ---
	if registry.Count() != 3 {
		t.Fatalf("expected count 3, got %d", registry.Count())
	}

	// --- StartAll / StopAll ---
	ctx := context.Background()
	if err := registry.StartAll(ctx); err != nil {
		t.Fatalf("expected no error starting all agents, got: %v", err)
	}

	// Verify agents are started.
	if !agent1.started.Load() {
		t.Fatal("agent-1 should be started")
	}
	if !agent2.started.Load() {
		t.Fatal("agent-2 should be started")
	}

	if err := registry.StopAll(ctx); err != nil {
		t.Fatalf("expected no error stopping all agents, got: %v", err)
	}

	// Verify agents are stopped.
	if agent1.started.Load() {
		t.Fatal("agent-1 should be stopped")
	}
	if agent2.started.Load() {
		t.Fatal("agent-2 should be stopped")
	}

	// --- Unregister ---
	if err := registry.Unregister("agent-2"); err != nil {
		t.Fatalf("expected no error unregistering agent-2, got: %v", err)
	}
	if registry.Count() != 2 {
		t.Fatalf("expected count 2 after unregister, got %d", registry.Count())
	}

	// Unregister nonexistent should fail.
	if err := registry.Unregister("nonexistent"); err == nil {
		t.Fatal("expected error unregistering nonexistent agent, got nil")
	}
}

func TestBaseAgentLoop(t *testing.T) {
	bus := newTestBus(t)

	// Track events published to the bus.
	var publishedEvents []eventbus.Event
	var eventMu sync.Mutex

	topics := []string{TopicObservation, TopicFinding, TopicAction, TopicResult}
	for _, topic := range topics {
		topicCopy := topic
		if err := bus.Subscribe(topicCopy, func(e eventbus.Event) error {
			eventMu.Lock()
			publishedEvents = append(publishedEvents, e)
			eventMu.Unlock()
			return nil
		}); err != nil {
			t.Fatalf("failed to subscribe to %s: %v", topicCopy, err)
		}
	}

	cfg := BaseAgentConfig{
		ObserveInterval:  50 * time.Millisecond,
		AnalyzeThreshold: 1,
		AutoAct:          true,
		DryRunMode:       false,
	}

	agent := newMockAgent("loop-agent", SecurityAgent, bus, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	// Run the OODA loop in a goroutine.
	done := make(chan struct{})
	go func() {
		agent.BaseAgent.RunLoop(ctx, agent)
		close(done)
	}()

	// Wait for the loop to finish (context timeout).
	<-done

	// Verify all OODA phases were called at least once.
	observe, analyze, plan, act, learn := agent.callCounts()

	if observe < 1 {
		t.Fatalf("expected at least 1 observe call, got %d", observe)
	}
	if analyze < 1 {
		t.Fatalf("expected at least 1 analyze call, got %d", analyze)
	}
	if plan < 1 {
		t.Fatalf("expected at least 1 plan call, got %d", plan)
	}
	if act < 1 {
		t.Fatalf("expected at least 1 act call, got %d", act)
	}
	if learn < 1 {
		t.Fatalf("expected at least 1 learn call, got %d", learn)
	}

	// Verify events were published.
	eventMu.Lock()
	eventCount := len(publishedEvents)
	eventMu.Unlock()

	// We expect at least 4 events per cycle (observation, finding, action, result).
	if eventCount < 4 {
		t.Fatalf("expected at least 4 published events, got %d", eventCount)
	}

	// Verify event topics are represented.
	topicSeen := make(map[string]bool)
	eventMu.Lock()
	for _, e := range publishedEvents {
		topicSeen[e.Topic] = true
	}
	eventMu.Unlock()

	for _, topic := range topics {
		if !topicSeen[topic] {
			t.Errorf("expected events on topic %s, but none found", topic)
		}
	}
}

func TestBaseAgentLoopAutoActDisabled(t *testing.T) {
	bus := newTestBus(t)

	cfg := BaseAgentConfig{
		ObserveInterval:  50 * time.Millisecond,
		AnalyzeThreshold: 1,
		AutoAct:          false,
		DryRunMode:       true,
	}

	agent := newMockAgent("noact-agent", DeploymentAgent, bus, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		agent.BaseAgent.RunLoop(ctx, agent)
		close(done)
	}()

	<-done

	// Act should NOT have been called because AutoAct is disabled.
	_, _, _, actCalls, learnCalls := agent.callCounts()
	if actCalls != 0 {
		t.Fatalf("expected 0 act calls with auto-act disabled, got %d", actCalls)
	}
	// Learn should still have been called with pending results.
	if learnCalls < 1 {
		t.Fatalf("expected at least 1 learn call, got %d", learnCalls)
	}
}

func TestAgentStateTransitions(t *testing.T) {
	bus := newTestBus(t)

	cfg := BaseAgentConfig{
		ObserveInterval:  100 * time.Millisecond,
		AnalyzeThreshold: 1,
		AutoAct:          true,
		DryRunMode:       false,
	}

	agent := newMockAgent("state-agent", InfraAgent, bus, cfg)

	// Run a single cycle by using a very short context.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		agent.BaseAgent.RunLoop(ctx, agent)
		close(done)
	}()

	<-done

	// The state log should show the OODA sequence.
	stateLog := agent.getStateLog()

	if len(stateLog) < 5 {
		t.Fatalf("expected at least 5 state log entries (one per OODA phase), got %d: %v", len(stateLog), stateLog)
	}

	// Verify the first cycle's state sequence.
	expectedSequence := []AgentState{Observing, Analyzing, Planning, Acting, Learning}
	for i, expected := range expectedSequence {
		if i >= len(stateLog) {
			t.Fatalf("state log too short: expected %s at index %d", expected.String(), i)
		}
		if stateLog[i] != expected {
			t.Errorf("state at index %d: expected %s, got %s", i, expected.String(), stateLog[i].String())
		}
	}

	// After the loop completes, state should be Idle.
	finalState := agent.BaseAgent.State()
	if finalState != Idle {
		t.Errorf("expected final state Idle, got %s", finalState.String())
	}
}

func TestAgentStateString(t *testing.T) {
	tests := []struct {
		state AgentState
		want  string
	}{
		{Idle, "idle"},
		{Observing, "observing"},
		{Analyzing, "analyzing"},
		{Planning, "planning"},
		{Acting, "acting"},
		{Learning, "learning"},
		{AgentState(99), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.state.String(); got != tt.want {
				t.Errorf("AgentState(%d).String() = %s, want %s", tt.state, got, tt.want)
			}
		})
	}
}

func TestBaseAgentFields(t *testing.T) {
	bus := newTestBus(t)
	cfg := DefaultBaseAgentConfig()

	agent := NewBaseAgent("test-id", CostAgent, bus, cfg)

	if agent.ID() != "test-id" {
		t.Errorf("expected ID test-id, got %s", agent.ID())
	}
	if agent.Type() != CostAgent {
		t.Errorf("expected type %s, got %s", CostAgent, agent.Type())
	}
	if agent.State() != Idle {
		t.Errorf("expected state Idle, got %s", agent.State().String())
	}
	if agent.Bus() != bus {
		t.Error("expected bus reference to match")
	}
	if agent.Logger() == nil {
		t.Error("expected non-nil logger")
	}
	if agent.Config().ObserveInterval != cfg.ObserveInterval {
		t.Error("expected config to match")
	}

	// Test SetState.
	agent.SetState(Observing)
	if agent.State() != Observing {
		t.Errorf("expected state Observing after SetState, got %s", agent.State().String())
	}
}

func TestObservationTypes(t *testing.T) {
	obs := Observation{
		ID:        "obs-1",
		Source:    "aws.cloudwatch",
		Type:      "metric",
		Data:      json.RawMessage(`{"value": 42}`),
		Timestamp: time.Now().UTC(),
		Metadata:  map[string]string{"region": "us-east-1"},
	}

	data, err := json.Marshal(obs)
	if err != nil {
		t.Fatalf("failed to marshal observation: %v", err)
	}

	var decoded Observation
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal observation: %v", err)
	}

	if decoded.ID != obs.ID {
		t.Errorf("expected ID %s, got %s", obs.ID, decoded.ID)
	}
	if decoded.Source != obs.Source {
		t.Errorf("expected Source %s, got %s", obs.Source, decoded.Source)
	}
	if decoded.Metadata["region"] != "us-east-1" {
		t.Errorf("expected metadata region us-east-1, got %s", decoded.Metadata["region"])
	}
}

func TestFindingSerialization(t *testing.T) {
	f := Finding{
		ID:          "finding-1",
		AgentID:     "agent-1",
		Severity:    SeverityCritical,
		Title:       "High CPU",
		Description: "CPU usage exceeded 90%",
		Resource:    "arn:aws:ec2:us-east-1:123456789:instance/i-abc123",
		Evidence:    json.RawMessage(`{"cpu_percent": 95}`),
		Timestamp:   time.Now().UTC(),
	}

	data, err := json.Marshal(f)
	if err != nil {
		t.Fatalf("failed to marshal finding: %v", err)
	}

	var decoded Finding
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal finding: %v", err)
	}

	if decoded.Severity != SeverityCritical {
		t.Errorf("expected severity critical, got %s", decoded.Severity)
	}
	if decoded.Resource != f.Resource {
		t.Errorf("expected resource %s, got %s", f.Resource, decoded.Resource)
	}
}

func TestResultSerialization(t *testing.T) {
	r := Result{
		ID:        "result-1",
		ActionID:  "action-1",
		Status:    StatusFailed,
		Output:    "",
		Error:     "permission denied",
		Duration:  2 * time.Second,
		Timestamp: time.Now().UTC(),
	}

	data, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("failed to marshal result: %v", err)
	}

	var decoded Result
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("failed to unmarshal result: %v", err)
	}

	if decoded.Status != StatusFailed {
		t.Errorf("expected status failed, got %s", decoded.Status)
	}
	if decoded.Error != "permission denied" {
		t.Errorf("expected error 'permission denied', got %s", decoded.Error)
	}
}

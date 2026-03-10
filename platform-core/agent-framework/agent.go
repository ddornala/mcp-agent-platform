// Package agentframework provides the base agent interface and types for all
// MCP agents. Every agent in the platform implements the Agent interface, which
// follows the OODA (Observe-Orient/Analyze-Decide/Plan-Act) loop pattern with
// an additional Learn phase for continuous improvement.
package agentframework

import (
	"context"
	"encoding/json"
	"time"
)

// AgentType identifies the category of an agent.
type AgentType string

const (
	// InfraAgent manages infrastructure provisioning and monitoring.
	InfraAgent AgentType = "infra"
	// CostAgent handles cost analysis, optimization, and budgeting.
	CostAgent AgentType = "cost"
	// SecurityAgent performs security scanning, compliance, and remediation.
	SecurityAgent AgentType = "security"
	// DeploymentAgent orchestrates application deployments and rollbacks.
	DeploymentAgent AgentType = "deployment"
)

// AgentState represents the current phase of an agent's OODA loop.
type AgentState int

const (
	// Idle indicates the agent is registered but not actively running.
	Idle AgentState = iota
	// Observing indicates the agent is collecting data from its environment.
	Observing
	// Analyzing indicates the agent is processing observations into findings.
	Analyzing
	// Planning indicates the agent is creating an action plan from findings.
	Planning
	// Acting indicates the agent is executing planned actions.
	Acting
	// Learning indicates the agent is updating internal models from results.
	Learning
)

// String returns the human-readable name of the agent state.
func (s AgentState) String() string {
	switch s {
	case Idle:
		return "idle"
	case Observing:
		return "observing"
	case Analyzing:
		return "analyzing"
	case Planning:
		return "planning"
	case Acting:
		return "acting"
	case Learning:
		return "learning"
	default:
		return "unknown"
	}
}

// Agent defines the interface that all MCP agents must implement. The lifecycle
// follows an OODA loop: Observe -> Analyze -> Plan -> Act -> Learn.
type Agent interface {
	// ID returns the unique identifier of this agent.
	ID() string

	// Type returns the category of this agent.
	Type() AgentType

	// State returns the current operational state of this agent.
	State() AgentState

	// Observe collects data from the agent's environment. This is the first
	// phase of the OODA loop where raw data is gathered from cloud providers,
	// monitoring systems, or other sources.
	Observe(ctx context.Context) ([]Observation, error)

	// Analyze processes observations into actionable findings. This phase
	// correlates data, detects anomalies, and identifies issues that may
	// require intervention.
	Analyze(ctx context.Context, observations []Observation) ([]Finding, error)

	// Plan creates an ordered set of actions to address the findings. The
	// planning phase considers dependencies, risk, and approval requirements.
	Plan(ctx context.Context, findings []Finding) ([]Action, error)

	// Act executes the planned actions against target systems. Actions may be
	// run in dry-run mode or require human approval before execution.
	Act(ctx context.Context, actions []Action) ([]Result, error)

	// Learn updates internal models and heuristics based on action results.
	// This enables continuous improvement of the agent's decision-making.
	Learn(ctx context.Context, results []Result) error

	// Start initializes the agent and begins its observation loop.
	Start(ctx context.Context) error

	// Stop gracefully shuts down the agent, completing any in-flight work.
	Stop(ctx context.Context) error
}

// Severity represents the severity level of a finding.
type Severity string

const (
	// SeverityCritical indicates an issue requiring immediate attention.
	SeverityCritical Severity = "critical"
	// SeverityHigh indicates a significant issue that should be addressed soon.
	SeverityHigh Severity = "high"
	// SeverityMedium indicates a moderate issue for planned remediation.
	SeverityMedium Severity = "medium"
	// SeverityLow indicates a minor issue or improvement opportunity.
	SeverityLow Severity = "low"
	// SeverityInfo indicates an informational finding with no action required.
	SeverityInfo Severity = "info"
)

// ResultStatus represents the outcome of an action execution.
type ResultStatus string

const (
	// StatusSuccess indicates the action completed successfully.
	StatusSuccess ResultStatus = "success"
	// StatusFailed indicates the action failed during execution.
	StatusFailed ResultStatus = "failed"
	// StatusSkipped indicates the action was skipped (e.g., dry-run or not approved).
	StatusSkipped ResultStatus = "skipped"
	// StatusPending indicates the action is awaiting approval or execution.
	StatusPending ResultStatus = "pending"
)

// Observation represents a single data point collected during the Observe phase.
type Observation struct {
	// ID is the unique identifier of this observation.
	ID string `json:"id"`
	// Source identifies where this observation originated (e.g., "aws.cloudwatch", "gcp.monitoring").
	Source string `json:"source"`
	// Type categorizes the observation (e.g., "metric", "event", "log", "config").
	Type string `json:"type"`
	// Data holds the raw observation payload as JSON.
	Data json.RawMessage `json:"data"`
	// Timestamp is when the observation was collected.
	Timestamp time.Time `json:"timestamp"`
	// Metadata holds additional key-value pairs for filtering and correlation.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// Finding represents an actionable insight produced during the Analyze phase.
type Finding struct {
	// ID is the unique identifier of this finding.
	ID string `json:"id"`
	// AgentID identifies the agent that produced this finding.
	AgentID string `json:"agent_id"`
	// Severity indicates the urgency of this finding.
	Severity Severity `json:"severity"`
	// Title is a short human-readable summary of the finding.
	Title string `json:"title"`
	// Description provides detailed information about the finding.
	Description string `json:"description"`
	// Resource identifies the affected cloud resource (e.g., ARN, resource ID).
	Resource string `json:"resource"`
	// Evidence holds supporting data as JSON for audit and debugging.
	Evidence json.RawMessage `json:"evidence,omitempty"`
	// Timestamp is when the finding was produced.
	Timestamp time.Time `json:"timestamp"`
}

// Action represents a planned operation to be executed during the Act phase.
type Action struct {
	// ID is the unique identifier of this action.
	ID string `json:"id"`
	// AgentID identifies the agent that planned this action.
	AgentID string `json:"agent_id"`
	// Type categorizes the action (e.g., "scale", "patch", "terminate", "notify").
	Type string `json:"type"`
	// Target identifies the resource or system the action will affect.
	Target string `json:"target"`
	// Parameters holds action-specific configuration.
	Parameters map[string]interface{} `json:"parameters,omitempty"`
	// RequiresApproval indicates whether human approval is needed before execution.
	RequiresApproval bool `json:"requires_approval"`
	// DryRun indicates whether this action should be simulated without side effects.
	DryRun bool `json:"dry_run"`
	// Timestamp is when the action was planned.
	Timestamp time.Time `json:"timestamp"`
}

// Result represents the outcome of executing an action.
type Result struct {
	// ID is the unique identifier of this result.
	ID string `json:"id"`
	// ActionID references the action that produced this result.
	ActionID string `json:"action_id"`
	// Status indicates the outcome of the action.
	Status ResultStatus `json:"status"`
	// Output holds any output produced by the action.
	Output string `json:"output,omitempty"`
	// Error holds an error message if the action failed.
	Error string `json:"error,omitempty"`
	// Duration is how long the action took to execute.
	Duration time.Duration `json:"duration"`
	// Timestamp is when the result was produced.
	Timestamp time.Time `json:"timestamp"`
}

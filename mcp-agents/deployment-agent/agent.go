package deployment

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	agent "github.com/mcp-platform/platform-core/agent-framework"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// DeploymentStatus represents the current state of a deployment.
type DeploymentStatus string

const (
	StatusInProgress DeploymentStatus = "in_progress"
	StatusSucceeded  DeploymentStatus = "succeeded"
	StatusFailed     DeploymentStatus = "failed"
	StatusRolledBack DeploymentStatus = "rolled_back"
)

// Deployment tracks the state and health of a single deployment.
type Deployment struct {
	Name       string
	Version    string
	StartedAt  time.Time
	Status     DeploymentStatus
	ErrorRate  float64
	Latency    float64
	PodCrashes int
	HealthOK   bool
}

// DeploymentIssue represents a detected problem with a deployment.
type DeploymentIssue struct {
	ID           string
	DeploymentID string
	Type         string // error_rate_spike, latency_increase, crash_loop, health_check_failure
	Severity     string // critical, warning
	Description  string
	Value        float64
	Threshold    float64
	Timestamp    time.Time
}

// DeploymentAction holds a planned deployment remediation action.
type DeploymentAction struct {
	ID               string
	IssueID          string
	DeploymentID     string
	Action           string // rollback, abort_canary, promote_canary, scale_up, restart_pods
	Reason           string
	RequiresApproval bool
	Priority         int
	Timestamp        time.Time
}

// DeploymentRiskProfile tracks historical deployment outcomes for risk assessment.
type DeploymentRiskProfile struct {
	Name            string
	TotalDeploys    int
	SuccessCount    int
	FailureCount    int
	RollbackCount   int
	AvgErrorRate    float64
	AvgLatency      float64
	SuccessRate     float64
	LastDeployedAt  time.Time
}

// DeploymentAgent monitors deployments and takes autonomous rollback or scaling actions.
type DeploymentAgent struct {
	agent.BaseAgent

	bus    eventbus.EventBus
	logger *slog.Logger

	mu            sync.RWMutex
	deployments   map[string]*Deployment
	issues        []DeploymentIssue
	actions       []DeploymentAction
	riskProfiles  map[string]*DeploymentRiskProfile

	// Configurable thresholds.
	errorRateThreshold   float64
	latencyMultiplier    float64
	rollbackWindowMinutes float64
	crashLoopThreshold   int
}

// NewDeploymentAgent creates a new deployment monitoring agent.
func NewDeploymentAgent(bus eventbus.EventBus, logger *slog.Logger) *DeploymentAgent {
	if logger == nil {
		logger = slog.Default()
	}

	return &DeploymentAgent{
		BaseAgent: agent.BaseAgent{
			AgentID:   "deployment-agent-" + uuid.New().String()[:8],
			AgentType: "deployment",
		},
		bus:                   bus,
		logger:                logger,
		deployments:           make(map[string]*Deployment),
		riskProfiles:          make(map[string]*DeploymentRiskProfile),
		errorRateThreshold:    5.0,  // 5% error rate triggers rollback consideration
		latencyMultiplier:     2.0,  // 2x latency increase triggers alert
		rollbackWindowMinutes: 10.0, // Rollback decision window after deploy
		crashLoopThreshold:    3,    // 3+ crash restarts triggers alert
	}
}

// Observe subscribes to telemetry.deployment.* and telemetry.metrics.* events
// to track deployment status and health metrics.
func (da *DeploymentAgent) Observe(ctx context.Context) error {
	da.logger.Info("starting observation phase", "agent", da.AgentID)

	deployHandler := func(evt eventbus.Event) error {
		da.mu.Lock()
		defer da.mu.Unlock()

		deployID := evt.ResourceID
		dep, exists := da.deployments[deployID]
		if !exists {
			dep = &Deployment{
				StartedAt: evt.Timestamp,
				Status:    StatusInProgress,
				HealthOK:  true,
			}
			da.deployments[deployID] = dep
		}

		if name, ok := evt.Payload["name"].(string); ok {
			dep.Name = name
		}
		if version, ok := evt.Payload["version"].(string); ok {
			dep.Version = version
		}
		if status, ok := evt.Payload["status"].(string); ok {
			dep.Status = DeploymentStatus(status)
		}

		da.logger.Debug("deployment event received",
			"deployment", deployID,
			"name", dep.Name,
			"version", dep.Version,
			"status", dep.Status,
		)

		return nil
	}

	metricsHandler := func(evt eventbus.Event) error {
		da.mu.Lock()
		defer da.mu.Unlock()

		// Match metrics to active deployments by resource ID.
		dep, exists := da.deployments[evt.ResourceID]
		if !exists {
			return nil
		}

		if errorRate, ok := evt.Payload["error_rate"].(float64); ok {
			dep.ErrorRate = errorRate
		}
		if latency, ok := evt.Payload["latency_ms"].(float64); ok {
			dep.Latency = latency
		}
		if crashes, ok := evt.Payload["pod_crashes"].(float64); ok {
			dep.PodCrashes = int(crashes)
		}
		if health, ok := evt.Payload["health_check_passed"].(bool); ok {
			dep.HealthOK = health
		}

		da.logger.Debug("deployment metrics updated",
			"deployment", evt.ResourceID,
			"error_rate", dep.ErrorRate,
			"latency", dep.Latency,
			"pod_crashes", dep.PodCrashes,
			"health_ok", dep.HealthOK,
		)

		return nil
	}

	if err := da.bus.Subscribe(ctx, "telemetry.deployment.*", deployHandler); err != nil {
		return fmt.Errorf("failed to subscribe to deployment events: %w", err)
	}

	if err := da.bus.Subscribe(ctx, "telemetry.metrics.*", metricsHandler); err != nil {
		return fmt.Errorf("failed to subscribe to metrics events: %w", err)
	}

	da.logger.Info("observation phase active",
		"topics", []string{"telemetry.deployment.*", "telemetry.metrics.*"},
	)
	return nil
}

// Analyze monitors deployment health and detects issues such as error rate spikes,
// latency increases, pod crash loops, and failed health checks.
func (da *DeploymentAgent) Analyze(ctx context.Context) error {
	da.logger.Info("starting analysis phase", "agent", da.AgentID)

	da.mu.Lock()
	defer da.mu.Unlock()

	da.issues = da.issues[:0]

	for deployID, dep := range da.deployments {
		// Only analyze active deployments.
		if dep.Status != StatusInProgress {
			continue
		}

		deployAge := time.Since(dep.StartedAt)

		// Check error rate spike after deployment.
		if dep.ErrorRate > da.errorRateThreshold {
			severity := "warning"
			if dep.ErrorRate > da.errorRateThreshold*2 {
				severity = "critical"
			}
			// Within the rollback window, error rate spikes are more critical.
			if deployAge.Minutes() <= da.rollbackWindowMinutes {
				severity = "critical"
			}

			da.issues = append(da.issues, DeploymentIssue{
				ID:           uuid.New().String(),
				DeploymentID: deployID,
				Type:         "error_rate_spike",
				Severity:     severity,
				Description:  fmt.Sprintf("Error rate %.2f%% exceeds threshold %.2f%% (deploy age: %s)", dep.ErrorRate, da.errorRateThreshold, deployAge.Round(time.Second)),
				Value:        dep.ErrorRate,
				Threshold:    da.errorRateThreshold,
				Timestamp:    time.Now(),
			})
			da.logger.Warn("error rate spike detected",
				"deployment", deployID,
				"error_rate", dep.ErrorRate,
				"threshold", da.errorRateThreshold,
				"deploy_age", deployAge,
			)
		}

		// Check latency increase. Use risk profile baseline if available.
		baselineLatency := 100.0 // Default baseline in ms.
		if profile, ok := da.riskProfiles[dep.Name]; ok && profile.AvgLatency > 0 {
			baselineLatency = profile.AvgLatency
		}

		latencyThreshold := baselineLatency * da.latencyMultiplier
		if dep.Latency > latencyThreshold {
			da.issues = append(da.issues, DeploymentIssue{
				ID:           uuid.New().String(),
				DeploymentID: deployID,
				Type:         "latency_increase",
				Severity:     "warning",
				Description:  fmt.Sprintf("Latency %.0fms exceeds %.1fx baseline (%.0fms threshold)", dep.Latency, da.latencyMultiplier, latencyThreshold),
				Value:        dep.Latency,
				Threshold:    latencyThreshold,
				Timestamp:    time.Now(),
			})
			da.logger.Warn("latency increase detected",
				"deployment", deployID,
				"latency", dep.Latency,
				"baseline", baselineLatency,
				"threshold", latencyThreshold,
			)
		}

		// Check pod crash loops.
		if dep.PodCrashes >= da.crashLoopThreshold {
			da.issues = append(da.issues, DeploymentIssue{
				ID:           uuid.New().String(),
				DeploymentID: deployID,
				Type:         "crash_loop",
				Severity:     "critical",
				Description:  fmt.Sprintf("Pod crash loop detected: %d crashes (threshold: %d)", dep.PodCrashes, da.crashLoopThreshold),
				Value:        float64(dep.PodCrashes),
				Threshold:    float64(da.crashLoopThreshold),
				Timestamp:    time.Now(),
			})
			da.logger.Warn("pod crash loop detected",
				"deployment", deployID,
				"crashes", dep.PodCrashes,
				"threshold", da.crashLoopThreshold,
			)
		}

		// Check health check failures.
		if !dep.HealthOK {
			da.issues = append(da.issues, DeploymentIssue{
				ID:           uuid.New().String(),
				DeploymentID: deployID,
				Type:         "health_check_failure",
				Severity:     "critical",
				Description:  "Health check failing for deployment",
				Value:        0,
				Threshold:    1,
				Timestamp:    time.Now(),
			})
			da.logger.Warn("health check failure detected", "deployment", deployID)
		}
	}

	da.logger.Info("analysis complete", "issue_count", len(da.issues))
	return nil
}

// Plan generates rollback decisions, canary actions, and scaling recommendations.
func (da *DeploymentAgent) Plan(ctx context.Context) error {
	da.logger.Info("starting planning phase", "agent", da.AgentID, "issue_count", len(da.issues))

	da.mu.Lock()
	defer da.mu.Unlock()

	da.actions = da.actions[:0]

	for _, issue := range da.issues {
		dep := da.deployments[issue.DeploymentID]
		if dep == nil {
			continue
		}

		var action DeploymentAction
		deployAge := time.Since(dep.StartedAt)

		switch issue.Type {
		case "error_rate_spike":
			if deployAge.Minutes() <= da.rollbackWindowMinutes && dep.ErrorRate > da.errorRateThreshold {
				// Within rollback window with high error rate: rollback.
				action = DeploymentAction{
					ID:               uuid.New().String(),
					IssueID:          issue.ID,
					DeploymentID:     issue.DeploymentID,
					Action:           "rollback",
					Reason:           fmt.Sprintf("Error rate %.2f%% within %s of deployment, initiating rollback", dep.ErrorRate, deployAge.Round(time.Second)),
					RequiresApproval: dep.ErrorRate < da.errorRateThreshold*3, // Auto-approve extreme cases.
					Priority:         0,
					Timestamp:        time.Now(),
				}
			} else {
				// Outside rollback window: abort canary if applicable.
				action = DeploymentAction{
					ID:               uuid.New().String(),
					IssueID:          issue.ID,
					DeploymentID:     issue.DeploymentID,
					Action:           "abort_canary",
					Reason:           fmt.Sprintf("Error rate %.2f%% detected, aborting canary promotion", dep.ErrorRate),
					RequiresApproval: true,
					Priority:         1,
					Timestamp:        time.Now(),
				}
			}

		case "latency_increase":
			action = DeploymentAction{
				ID:               uuid.New().String(),
				IssueID:          issue.ID,
				DeploymentID:     issue.DeploymentID,
				Action:           "scale_up",
				Reason:           fmt.Sprintf("Latency increase to %.0fms, scaling up to compensate", dep.Latency),
				RequiresApproval: false,
				Priority:         1,
				Timestamp:        time.Now(),
			}

		case "crash_loop":
			action = DeploymentAction{
				ID:               uuid.New().String(),
				IssueID:          issue.ID,
				DeploymentID:     issue.DeploymentID,
				Action:           "rollback",
				Reason:           fmt.Sprintf("Pod crash loop with %d restarts, rolling back deployment", dep.PodCrashes),
				RequiresApproval: false, // Auto-approve crash loop rollbacks.
				Priority:         0,
				Timestamp:        time.Now(),
			}

		case "health_check_failure":
			if deployAge.Minutes() <= da.rollbackWindowMinutes {
				action = DeploymentAction{
					ID:               uuid.New().String(),
					IssueID:          issue.ID,
					DeploymentID:     issue.DeploymentID,
					Action:           "rollback",
					Reason:           "Health check failure within rollback window, rolling back deployment",
					RequiresApproval: false,
					Priority:         0,
					Timestamp:        time.Now(),
				}
			} else {
				action = DeploymentAction{
					ID:               uuid.New().String(),
					IssueID:          issue.ID,
					DeploymentID:     issue.DeploymentID,
					Action:           "restart_pods",
					Reason:           "Health check failure outside rollback window, restarting pods",
					RequiresApproval: true,
					Priority:         1,
					Timestamp:        time.Now(),
				}
			}
		}

		if action.ID != "" {
			da.actions = append(da.actions, action)
			da.logger.Info("deployment action planned",
				"action_id", action.ID,
				"deployment", action.DeploymentID,
				"action", action.Action,
				"requires_approval", action.RequiresApproval,
				"priority", action.Priority,
			)
		}
	}

	// Check for healthy canary deployments that can be promoted.
	for deployID, dep := range da.deployments {
		if dep.Status != StatusInProgress {
			continue
		}

		deployAge := time.Since(dep.StartedAt)

		// If deployment is healthy after the rollback window, consider promotion.
		hasIssues := false
		for _, issue := range da.issues {
			if issue.DeploymentID == deployID {
				hasIssues = true
				break
			}
		}

		if !hasIssues && deployAge.Minutes() > da.rollbackWindowMinutes && dep.HealthOK {
			action := DeploymentAction{
				ID:               uuid.New().String(),
				DeploymentID:     deployID,
				Action:           "promote_canary",
				Reason:           fmt.Sprintf("Deployment healthy for %s with error rate %.2f%% and latency %.0fms, promoting canary", deployAge.Round(time.Second), dep.ErrorRate, dep.Latency),
				RequiresApproval: true,
				Priority:         2,
				Timestamp:        time.Now(),
			}
			da.actions = append(da.actions, action)
			da.logger.Info("canary promotion planned",
				"deployment", deployID,
				"deploy_age", deployAge,
			)
		}
	}

	da.logger.Info("planning complete", "action_count", len(da.actions))
	return nil
}

// Act publishes deployment actions to the agent.action.deployment topic.
func (da *DeploymentAgent) Act(ctx context.Context) error {
	da.logger.Info("starting action phase", "agent", da.AgentID, "action_count", len(da.actions))

	da.mu.RLock()
	actions := make([]DeploymentAction, len(da.actions))
	copy(actions, da.actions)
	da.mu.RUnlock()

	for _, action := range actions {
		evt := eventbus.Event{
			ID:         uuid.New().String(),
			Type:       "agent.action.deployment",
			Source:     da.AgentID,
			ResourceID: action.DeploymentID,
			Timestamp:  time.Now(),
			Payload: map[string]interface{}{
				"action_id":         action.ID,
				"issue_id":          action.IssueID,
				"action":            action.Action,
				"reason":            action.Reason,
				"requires_approval": action.RequiresApproval,
				"priority":          action.Priority,
			},
		}

		if err := da.bus.Publish(ctx, "agent.action.deployment", evt); err != nil {
			da.logger.Error("failed to publish deployment action",
				"action_id", action.ID,
				"error", err,
			)
			continue
		}

		// Update deployment status based on action taken.
		da.mu.Lock()
		if dep, ok := da.deployments[action.DeploymentID]; ok {
			switch action.Action {
			case "rollback":
				dep.Status = StatusRolledBack
			case "promote_canary":
				dep.Status = StatusSucceeded
			case "abort_canary":
				dep.Status = StatusFailed
			}
		}
		da.mu.Unlock()

		da.logger.Info("deployment action published",
			"action_id", action.ID,
			"deployment", action.DeploymentID,
			"action", action.Action,
			"requires_approval", action.RequiresApproval,
		)
	}

	return nil
}

// Learn tracks deployment success rates and builds risk profiles for future deployments.
func (da *DeploymentAgent) Learn(ctx context.Context) error {
	da.logger.Info("starting learning phase", "agent", da.AgentID)

	da.mu.Lock()
	defer da.mu.Unlock()

	for deployID, dep := range da.deployments {
		// Only learn from completed deployments.
		if dep.Status == StatusInProgress {
			continue
		}

		if dep.Name == "" {
			continue
		}

		profile, exists := da.riskProfiles[dep.Name]
		if !exists {
			profile = &DeploymentRiskProfile{
				Name: dep.Name,
			}
			da.riskProfiles[dep.Name] = profile
		}

		profile.TotalDeploys++
		profile.LastDeployedAt = dep.StartedAt

		switch dep.Status {
		case StatusSucceeded:
			profile.SuccessCount++
		case StatusFailed:
			profile.FailureCount++
		case StatusRolledBack:
			profile.RollbackCount++
		}

		// Update running averages.
		n := float64(profile.TotalDeploys)
		profile.AvgErrorRate += (dep.ErrorRate - profile.AvgErrorRate) / n
		profile.AvgLatency += (dep.Latency - profile.AvgLatency) / n

		if profile.TotalDeploys > 0 {
			profile.SuccessRate = float64(profile.SuccessCount) / float64(profile.TotalDeploys) * 100
		}

		da.logger.Info("deployment risk profile updated",
			"service", dep.Name,
			"total_deploys", profile.TotalDeploys,
			"success_rate", fmt.Sprintf("%.1f%%", profile.SuccessRate),
			"avg_error_rate", fmt.Sprintf("%.2f%%", profile.AvgErrorRate),
			"avg_latency", fmt.Sprintf("%.0fms", profile.AvgLatency),
		)

		// Remove completed deployments from active tracking.
		delete(da.deployments, deployID)
	}

	// Prune stale in-progress deployments older than 24 hours.
	for deployID, dep := range da.deployments {
		if dep.Status == StatusInProgress && time.Since(dep.StartedAt) > 24*time.Hour {
			da.logger.Warn("pruning stale deployment",
				"deployment", deployID,
				"started_at", dep.StartedAt,
			)
			delete(da.deployments, deployID)
		}
	}

	da.logger.Info("learning phase complete", "risk_profiles", len(da.riskProfiles))
	return nil
}

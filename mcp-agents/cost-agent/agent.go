package cost

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	agent "github.com/mcp-platform/platform-core/agent-framework"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// CostRecord captures a single cost data point for a resource.
type CostRecord struct {
	ResourceID   string
	Provider     string
	Region       string
	Service      string
	InstanceType string
	HourlyCost   float64
	CPUPercent   float64
	Timestamp    time.Time
}

// ResourceCostProfile tracks cost and utilization history for a single resource.
type ResourceCostProfile struct {
	ResourceID      string
	Provider        string
	Region          string
	Service         string
	InstanceType    string
	Records         []CostRecord
	DailyBaseline   float64
	TotalCost       float64
	AvgCPU          float64
	IdleSince       *time.Time
	SampleCount     int
	LastUpdated     time.Time
}

// CostAnomaly represents a detected cost issue.
type CostAnomaly struct {
	ID           string
	ResourceID   string
	Type         string // idle_resource, oversized_instance, unused_storage, cost_spike
	Severity     string // critical, warning, info
	Description  string
	CurrentCost  float64
	ExpectedCost float64
	Savings      float64
	Timestamp    time.Time
}

// CostOptimizationPlan holds a planned cost reduction action.
type CostOptimizationPlan struct {
	ID              string
	AnomalyID       string
	ResourceID      string
	Action          string // rightsize, terminate, purchase_reserved, cleanup_storage
	Recommendation  string
	EstimatedSaving float64
	Priority        int
	Timestamp       time.Time
}

// CostAgent monitors cloud spending, detects waste, and recommends optimizations.
type CostAgent struct {
	agent.BaseAgent

	bus    eventbus.EventBus
	logger *slog.Logger

	mu        sync.RWMutex
	profiles  map[string]*ResourceCostProfile
	anomalies []CostAnomaly
	plans     []CostOptimizationPlan
}

// NewCostAgent creates a new cost optimization agent.
func NewCostAgent(bus eventbus.EventBus, logger *slog.Logger) *CostAgent {
	if logger == nil {
		logger = slog.Default()
	}

	return &CostAgent{
		BaseAgent: agent.BaseAgent{
			AgentID:   "cost-agent-" + uuid.New().String()[:8],
			AgentType: "cost",
		},
		bus:      bus,
		logger:   logger,
		profiles: make(map[string]*ResourceCostProfile),
	}
}

// Observe subscribes to telemetry.cost.* events and collects cost records.
func (ca *CostAgent) Observe(ctx context.Context) error {
	ca.logger.Info("starting observation phase", "agent", ca.AgentID)

	handler := func(evt eventbus.Event) error {
		record := CostRecord{
			ResourceID: evt.ResourceID,
			Provider:   evt.Provider,
			Region:     evt.Region,
			Timestamp:  evt.Timestamp,
		}

		if svc, ok := evt.Payload["service"].(string); ok {
			record.Service = svc
		}
		if it, ok := evt.Payload["instance_type"].(string); ok {
			record.InstanceType = it
		}
		if cost, ok := evt.Payload["hourly_cost"].(float64); ok {
			record.HourlyCost = cost
		}
		if cpu, ok := evt.Payload["cpu_percent"].(float64); ok {
			record.CPUPercent = cpu
		}

		ca.mu.Lock()
		ca.ingestRecord(record)
		ca.mu.Unlock()

		ca.logger.Debug("cost record ingested",
			"resource", record.ResourceID,
			"cost", record.HourlyCost,
			"cpu", record.CPUPercent,
		)

		return nil
	}

	if err := ca.bus.Subscribe(ctx, "telemetry.cost.*", handler); err != nil {
		return fmt.Errorf("failed to subscribe to cost events: %w", err)
	}

	ca.logger.Info("observation phase active", "topic", "telemetry.cost.*")
	return nil
}

// ingestRecord adds a cost record to the resource profile, maintaining a rolling window.
func (ca *CostAgent) ingestRecord(record CostRecord) {
	profile, exists := ca.profiles[record.ResourceID]
	if !exists {
		profile = &ResourceCostProfile{
			ResourceID:   record.ResourceID,
			Provider:     record.Provider,
			Region:       record.Region,
			Service:      record.Service,
			InstanceType: record.InstanceType,
		}
		ca.profiles[record.ResourceID] = profile
	}

	// Keep a 24-hour rolling window of records.
	cutoff := time.Now().Add(-24 * time.Hour)
	filtered := profile.Records[:0]
	for _, r := range profile.Records {
		if r.Timestamp.After(cutoff) {
			filtered = append(filtered, r)
		}
	}
	profile.Records = append(filtered, record)

	// Update aggregates.
	profile.TotalCost += record.HourlyCost
	profile.SampleCount++
	profile.AvgCPU += (record.CPUPercent - profile.AvgCPU) / float64(profile.SampleCount)
	profile.LastUpdated = time.Now()

	// Recalculate daily baseline from the rolling window.
	var totalCostInWindow float64
	for _, r := range profile.Records {
		totalCostInWindow += r.HourlyCost
	}
	if len(profile.Records) > 0 {
		windowHours := time.Since(profile.Records[0].Timestamp).Hours()
		if windowHours > 0 {
			profile.DailyBaseline = (totalCostInWindow / windowHours) * 24
		}
	}

	// Track idle status.
	if record.CPUPercent < 5.0 {
		if profile.IdleSince == nil {
			now := time.Now()
			profile.IdleSince = &now
		}
	} else {
		profile.IdleSince = nil
	}
}

// Analyze detects idle resources, oversized instances, unused storage, and cost anomalies.
func (ca *CostAgent) Analyze(ctx context.Context) error {
	ca.logger.Info("starting analysis phase", "agent", ca.AgentID)

	ca.mu.Lock()
	defer ca.mu.Unlock()

	ca.anomalies = ca.anomalies[:0]

	for resourceID, profile := range ca.profiles {
		// Check for idle resources: CPU < 5% for more than 1 hour.
		if profile.IdleSince != nil && time.Since(*profile.IdleSince) > time.Hour {
			ca.anomalies = append(ca.anomalies, CostAnomaly{
				ID:           uuid.New().String(),
				ResourceID:   resourceID,
				Type:         "idle_resource",
				Severity:     "warning",
				Description:  fmt.Sprintf("Resource idle (CPU < 5%%) for %s", time.Since(*profile.IdleSince).Round(time.Minute)),
				CurrentCost:  profile.DailyBaseline,
				ExpectedCost: 0,
				Savings:      profile.DailyBaseline,
				Timestamp:    time.Now(),
			})
			ca.logger.Warn("idle resource detected",
				"resource", resourceID,
				"idle_duration", time.Since(*profile.IdleSince),
				"daily_cost", profile.DailyBaseline,
			)
		}

		// Check for oversized instances: average CPU < 20%.
		if profile.SampleCount >= 10 && profile.AvgCPU < 20.0 && profile.AvgCPU >= 5.0 {
			estimatedSavings := profile.DailyBaseline * 0.5
			ca.anomalies = append(ca.anomalies, CostAnomaly{
				ID:           uuid.New().String(),
				ResourceID:   resourceID,
				Type:         "oversized_instance",
				Severity:     "info",
				Description:  fmt.Sprintf("Instance oversized with avg CPU %.1f%%, consider rightsizing", profile.AvgCPU),
				CurrentCost:  profile.DailyBaseline,
				ExpectedCost: profile.DailyBaseline * 0.5,
				Savings:      estimatedSavings,
				Timestamp:    time.Now(),
			})
			ca.logger.Info("oversized instance detected",
				"resource", resourceID,
				"avg_cpu", profile.AvgCPU,
				"estimated_savings", estimatedSavings,
			)
		}

		// Check for unused storage: service is storage with zero CPU.
		if profile.Service == "storage" && profile.AvgCPU == 0 && profile.SampleCount >= 5 {
			ca.anomalies = append(ca.anomalies, CostAnomaly{
				ID:           uuid.New().String(),
				ResourceID:   resourceID,
				Type:         "unused_storage",
				Severity:     "info",
				Description:  "Storage volume with no access activity detected",
				CurrentCost:  profile.DailyBaseline,
				ExpectedCost: 0,
				Savings:      profile.DailyBaseline,
				Timestamp:    time.Now(),
			})
		}

		// Check for cost anomalies: current hourly cost > 2x daily average hourly rate.
		if len(profile.Records) >= 2 && profile.DailyBaseline > 0 {
			latest := profile.Records[len(profile.Records)-1]
			avgHourlyCost := profile.DailyBaseline / 24
			if avgHourlyCost > 0 && latest.HourlyCost > avgHourlyCost*2 {
				ca.anomalies = append(ca.anomalies, CostAnomaly{
					ID:           uuid.New().String(),
					ResourceID:   resourceID,
					Type:         "cost_spike",
					Severity:     "critical",
					Description:  fmt.Sprintf("Cost spike detected: $%.2f/hr vs avg $%.2f/hr (%.1fx)", latest.HourlyCost, avgHourlyCost, latest.HourlyCost/avgHourlyCost),
					CurrentCost:  latest.HourlyCost * 24,
					ExpectedCost: profile.DailyBaseline,
					Savings:      (latest.HourlyCost - avgHourlyCost) * 24,
					Timestamp:    time.Now(),
				})
				ca.logger.Warn("cost spike detected",
					"resource", resourceID,
					"current_hourly", latest.HourlyCost,
					"avg_hourly", avgHourlyCost,
					"ratio", latest.HourlyCost/avgHourlyCost,
				)
			}
		}
	}

	ca.logger.Info("analysis complete", "anomaly_count", len(ca.anomalies))
	return nil
}

// Plan generates cost optimization recommendations based on detected anomalies.
func (ca *CostAgent) Plan(ctx context.Context) error {
	ca.logger.Info("starting planning phase", "agent", ca.AgentID, "anomaly_count", len(ca.anomalies))

	ca.mu.Lock()
	defer ca.mu.Unlock()

	ca.plans = ca.plans[:0]

	for _, anomaly := range ca.anomalies {
		var action, recommendation string
		priority := 2

		switch anomaly.Type {
		case "idle_resource":
			action = "terminate"
			recommendation = fmt.Sprintf("Terminate idle resource %s. Estimated daily savings: $%.2f", anomaly.ResourceID, anomaly.Savings)
			priority = 1

		case "oversized_instance":
			action = "rightsize"
			recommendation = fmt.Sprintf("Rightsize instance %s from current size. Estimated daily savings: $%.2f", anomaly.ResourceID, anomaly.Savings)
			priority = 2

		case "unused_storage":
			action = "cleanup_storage"
			recommendation = fmt.Sprintf("Clean up unused storage %s. Estimated daily savings: $%.2f", anomaly.ResourceID, anomaly.Savings)
			priority = 3

		case "cost_spike":
			action = "investigate"
			recommendation = fmt.Sprintf("Investigate cost spike on %s: %s", anomaly.ResourceID, anomaly.Description)
			priority = 0
		}

		// Suggest reserved instances for resources with stable, high utilization.
		profile := ca.profiles[anomaly.ResourceID]
		if profile != nil && profile.SampleCount > 100 && profile.AvgCPU > 50 {
			action = "purchase_reserved"
			recommendation = fmt.Sprintf("Resource %s shows stable high utilization (avg CPU %.1f%%). Consider reserved instance purchase for ~30%% savings.", anomaly.ResourceID, profile.AvgCPU)
			priority = 2
		}

		plan := CostOptimizationPlan{
			ID:              uuid.New().String(),
			AnomalyID:       anomaly.ID,
			ResourceID:      anomaly.ResourceID,
			Action:          action,
			Recommendation:  recommendation,
			EstimatedSaving: math.Round(anomaly.Savings*100) / 100,
			Priority:        priority,
			Timestamp:       time.Now(),
		}

		ca.plans = append(ca.plans, plan)
		ca.logger.Info("optimization plan created",
			"plan_id", plan.ID,
			"resource", plan.ResourceID,
			"action", plan.Action,
			"estimated_saving", plan.EstimatedSaving,
		)
	}

	ca.logger.Info("planning complete", "plan_count", len(ca.plans))
	return nil
}

// Act publishes cost optimization actions to the agent.action.cost topic.
func (ca *CostAgent) Act(ctx context.Context) error {
	ca.logger.Info("starting action phase", "agent", ca.AgentID, "plan_count", len(ca.plans))

	ca.mu.RLock()
	plans := make([]CostOptimizationPlan, len(ca.plans))
	copy(plans, ca.plans)
	ca.mu.RUnlock()

	for _, plan := range plans {
		evt := eventbus.Event{
			ID:         uuid.New().String(),
			Type:       "agent.action.cost",
			Source:     ca.AgentID,
			ResourceID: plan.ResourceID,
			Timestamp:  time.Now(),
			Payload: map[string]interface{}{
				"plan_id":          plan.ID,
				"anomaly_id":       plan.AnomalyID,
				"action":           plan.Action,
				"recommendation":   plan.Recommendation,
				"estimated_saving": plan.EstimatedSaving,
				"priority":         plan.Priority,
			},
		}

		if err := ca.bus.Publish(ctx, "agent.action.cost", evt); err != nil {
			ca.logger.Error("failed to publish cost optimization action",
				"plan_id", plan.ID,
				"error", err,
			)
			continue
		}

		ca.logger.Info("cost optimization action published",
			"plan_id", plan.ID,
			"action", plan.Action,
			"resource", plan.ResourceID,
			"saving", plan.EstimatedSaving,
		)
	}

	return nil
}

// Learn tracks cost trends and builds per-resource baselines for better anomaly detection.
func (ca *CostAgent) Learn(ctx context.Context) error {
	ca.logger.Info("starting learning phase", "agent", ca.AgentID)

	ca.mu.Lock()
	defer ca.mu.Unlock()

	var totalTracked int
	var totalDailyCost float64

	for resourceID, profile := range ca.profiles {
		totalTracked++
		totalDailyCost += profile.DailyBaseline

		// Prune stale profiles with no recent data.
		if time.Since(profile.LastUpdated) > 48*time.Hour {
			ca.logger.Info("pruning stale resource profile",
				"resource", resourceID,
				"last_updated", profile.LastUpdated,
			)
			delete(ca.profiles, resourceID)
			continue
		}

		// Recalculate daily baseline from the latest window for higher accuracy.
		if len(profile.Records) > 1 {
			var totalCost float64
			for _, r := range profile.Records {
				totalCost += r.HourlyCost
			}
			windowHours := profile.Records[len(profile.Records)-1].Timestamp.Sub(profile.Records[0].Timestamp).Hours()
			if windowHours > 0 {
				profile.DailyBaseline = (totalCost / windowHours) * 24
			}
		}
	}

	ca.logger.Info("learning phase complete",
		"tracked_resources", totalTracked,
		"total_daily_cost", fmt.Sprintf("$%.2f", totalDailyCost),
	)
	return nil
}

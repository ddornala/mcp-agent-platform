package infra

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	agent "github.com/mcp-platform/platform-core/agent-framework"
	eventbus "github.com/mcp-platform/platform-core/event-bus"
)

// Threshold levels for infrastructure metrics.
type ThresholdConfig struct {
	CPUCritical    float64
	CPUWarning     float64
	MemoryCritical float64
	MemoryWarning  float64
	DiskCritical   float64
	DiskWarning    float64
}

// MetricSnapshot holds a point-in-time capture of infrastructure metrics.
type MetricSnapshot struct {
	ResourceID string
	Provider   string
	Region     string
	CPU        float64
	Memory     float64
	Disk       float64
	Timestamp  time.Time
}

// MetricTrend tracks historical metric data for adaptive threshold tuning.
type MetricTrend struct {
	ResourceID    string
	CPUAvg        float64
	MemoryAvg     float64
	DiskAvg       float64
	SampleCount   int
	LastUpdated   time.Time
	AdjustedCPU   float64
	AdjustedMem   float64
	AdjustedDisk  float64
}

// Alert represents a detected infrastructure issue.
type Alert struct {
	ID         string
	ResourceID string
	MetricType string // cpu, memory, disk
	Severity   string // critical, warning
	Value      float64
	Threshold  float64
	Timestamp  time.Time
}

// RemediationPlan holds a planned infrastructure action.
type RemediationPlan struct {
	ID         string
	AlertID    string
	ResourceID string
	Action     string // scale_up, add_node, resize_disk
	Reason     string
	Priority   int
	Timestamp  time.Time
}

// InfraAgent monitors infrastructure metrics and takes autonomous remediation actions.
type InfraAgent struct {
	agent.BaseAgent

	bus        eventbus.EventBus
	thresholds ThresholdConfig
	logger     *slog.Logger

	mu        sync.RWMutex
	metrics   map[string]*MetricSnapshot
	alerts    []Alert
	plans     []RemediationPlan
	trends    map[string]*MetricTrend
}

// NewInfraAgent creates a new infrastructure monitoring agent with configurable thresholds.
func NewInfraAgent(bus eventbus.EventBus, logger *slog.Logger) *InfraAgent {
	if logger == nil {
		logger = slog.Default()
	}

	ia := &InfraAgent{
		BaseAgent: agent.BaseAgent{
			AgentID:   "infra-agent-" + uuid.New().String()[:8],
			AgentType: "infrastructure",
		},
		bus:    bus,
		logger: logger,
		thresholds: ThresholdConfig{
			CPUCritical:    envFloat("CPU_CRITICAL_THRESHOLD", 80.0),
			CPUWarning:     envFloat("CPU_WARNING_THRESHOLD", 60.0),
			MemoryCritical: envFloat("MEMORY_CRITICAL_THRESHOLD", 85.0),
			MemoryWarning:  envFloat("MEMORY_WARNING_THRESHOLD", 70.0),
			DiskCritical:   envFloat("DISK_CRITICAL_THRESHOLD", 90.0),
			DiskWarning:    envFloat("DISK_WARNING_THRESHOLD", 80.0),
		},
		metrics: make(map[string]*MetricSnapshot),
		trends:  make(map[string]*MetricTrend),
	}

	return ia
}

// Observe subscribes to telemetry.metrics.* events and collects CPU/memory/disk metrics.
func (ia *InfraAgent) Observe(ctx context.Context) error {
	ia.logger.Info("starting observation phase", "agent", ia.AgentID)

	handler := func(evt eventbus.Event) error {
		snapshot := MetricSnapshot{
			ResourceID: evt.ResourceID,
			Provider:   evt.Provider,
			Region:     evt.Region,
			Timestamp:  evt.Timestamp,
		}

		if cpu, ok := evt.Payload["cpu_percent"].(float64); ok {
			snapshot.CPU = cpu
		}
		if mem, ok := evt.Payload["memory_percent"].(float64); ok {
			snapshot.Memory = mem
		}
		if disk, ok := evt.Payload["disk_percent"].(float64); ok {
			snapshot.Disk = disk
		}

		ia.mu.Lock()
		ia.metrics[evt.ResourceID] = &snapshot
		ia.mu.Unlock()

		ia.logger.Debug("metric snapshot recorded",
			"resource", evt.ResourceID,
			"cpu", snapshot.CPU,
			"memory", snapshot.Memory,
			"disk", snapshot.Disk,
		)

		return nil
	}

	if err := ia.bus.Subscribe(ctx, "telemetry.metrics.*", handler); err != nil {
		return fmt.Errorf("failed to subscribe to metrics events: %w", err)
	}

	ia.logger.Info("observation phase active", "topic", "telemetry.metrics.*")
	return nil
}

// Analyze checks current metrics against thresholds and generates alerts.
func (ia *InfraAgent) Analyze(ctx context.Context) error {
	ia.logger.Info("starting analysis phase", "agent", ia.AgentID)

	ia.mu.Lock()
	defer ia.mu.Unlock()

	ia.alerts = ia.alerts[:0]

	for resourceID, snapshot := range ia.metrics {
		// CPU analysis
		cpuThresholdCrit := ia.effectiveThreshold(resourceID, "cpu", ia.thresholds.CPUCritical)
		cpuThresholdWarn := ia.effectiveThreshold(resourceID, "cpu", ia.thresholds.CPUWarning)

		if snapshot.CPU > cpuThresholdCrit {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "cpu",
				Severity:   "critical",
				Value:      snapshot.CPU,
				Threshold:  cpuThresholdCrit,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("CPU critical threshold exceeded",
				"resource", resourceID,
				"value", snapshot.CPU,
				"threshold", cpuThresholdCrit,
			)
		} else if snapshot.CPU > cpuThresholdWarn {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "cpu",
				Severity:   "warning",
				Value:      snapshot.CPU,
				Threshold:  cpuThresholdWarn,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("CPU warning threshold exceeded",
				"resource", resourceID,
				"value", snapshot.CPU,
				"threshold", cpuThresholdWarn,
			)
		}

		// Memory analysis
		memThresholdCrit := ia.effectiveThreshold(resourceID, "memory", ia.thresholds.MemoryCritical)
		memThresholdWarn := ia.effectiveThreshold(resourceID, "memory", ia.thresholds.MemoryWarning)

		if snapshot.Memory > memThresholdCrit {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "memory",
				Severity:   "critical",
				Value:      snapshot.Memory,
				Threshold:  memThresholdCrit,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("memory critical threshold exceeded",
				"resource", resourceID,
				"value", snapshot.Memory,
				"threshold", memThresholdCrit,
			)
		} else if snapshot.Memory > memThresholdWarn {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "memory",
				Severity:   "warning",
				Value:      snapshot.Memory,
				Threshold:  memThresholdWarn,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("memory warning threshold exceeded",
				"resource", resourceID,
				"value", snapshot.Memory,
				"threshold", memThresholdWarn,
			)
		}

		// Disk analysis
		diskThresholdCrit := ia.effectiveThreshold(resourceID, "disk", ia.thresholds.DiskCritical)
		diskThresholdWarn := ia.effectiveThreshold(resourceID, "disk", ia.thresholds.DiskWarning)

		if snapshot.Disk > diskThresholdCrit {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "disk",
				Severity:   "critical",
				Value:      snapshot.Disk,
				Threshold:  diskThresholdCrit,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("disk critical threshold exceeded",
				"resource", resourceID,
				"value", snapshot.Disk,
				"threshold", diskThresholdCrit,
			)
		} else if snapshot.Disk > diskThresholdWarn {
			ia.alerts = append(ia.alerts, Alert{
				ID:         uuid.New().String(),
				ResourceID: resourceID,
				MetricType: "disk",
				Severity:   "warning",
				Value:      snapshot.Disk,
				Threshold:  diskThresholdWarn,
				Timestamp:  time.Now(),
			})
			ia.logger.Warn("disk warning threshold exceeded",
				"resource", resourceID,
				"value", snapshot.Disk,
				"threshold", diskThresholdWarn,
			)
		}
	}

	ia.logger.Info("analysis complete", "alert_count", len(ia.alerts))
	return nil
}

// Plan generates scaling recommendations based on detected alerts.
func (ia *InfraAgent) Plan(ctx context.Context) error {
	ia.logger.Info("starting planning phase", "agent", ia.AgentID, "alert_count", len(ia.alerts))

	ia.mu.Lock()
	defer ia.mu.Unlock()

	ia.plans = ia.plans[:0]

	for _, alert := range ia.alerts {
		var action, reason string
		priority := 1

		switch alert.MetricType {
		case "cpu":
			action = "scale_up"
			reason = fmt.Sprintf("CPU utilization at %.1f%% exceeds %s threshold of %.1f%%",
				alert.Value, alert.Severity, alert.Threshold)
			if alert.Severity == "critical" {
				priority = 0
			}

		case "memory":
			action = "add_node"
			reason = fmt.Sprintf("Memory utilization at %.1f%% exceeds %s threshold of %.1f%%",
				alert.Value, alert.Severity, alert.Threshold)
			if alert.Severity == "critical" {
				priority = 0
				action = "scale_up"
			}

		case "disk":
			action = "resize_disk"
			reason = fmt.Sprintf("Disk utilization at %.1f%% exceeds %s threshold of %.1f%%",
				alert.Value, alert.Severity, alert.Threshold)
			if alert.Severity == "critical" {
				priority = 0
			}
		}

		plan := RemediationPlan{
			ID:         uuid.New().String(),
			AlertID:    alert.ID,
			ResourceID: alert.ResourceID,
			Action:     action,
			Reason:     reason,
			Priority:   priority,
			Timestamp:  time.Now(),
		}

		ia.plans = append(ia.plans, plan)
		ia.logger.Info("remediation plan created",
			"plan_id", plan.ID,
			"resource", plan.ResourceID,
			"action", plan.Action,
			"priority", plan.Priority,
		)
	}

	ia.logger.Info("planning complete", "plan_count", len(ia.plans))
	return nil
}

// Act publishes remediation actions to the agent.action.infra topic.
func (ia *InfraAgent) Act(ctx context.Context) error {
	ia.logger.Info("starting action phase", "agent", ia.AgentID, "plan_count", len(ia.plans))

	ia.mu.RLock()
	plans := make([]RemediationPlan, len(ia.plans))
	copy(plans, ia.plans)
	ia.mu.RUnlock()

	for _, plan := range plans {
		evt := eventbus.Event{
			ID:         uuid.New().String(),
			Type:       "agent.action.infra",
			Source:     ia.AgentID,
			ResourceID: plan.ResourceID,
			Timestamp:  time.Now(),
			Payload: map[string]interface{}{
				"plan_id":           plan.ID,
				"alert_id":          plan.AlertID,
				"action":            plan.Action,
				"reason":            plan.Reason,
				"priority":          plan.Priority,
				"requires_approval": plan.Priority == 0,
			},
		}

		if err := ia.bus.Publish(ctx, "agent.action.infra", evt); err != nil {
			ia.logger.Error("failed to publish remediation action",
				"plan_id", plan.ID,
				"error", err,
			)
			continue
		}

		ia.logger.Info("remediation action published",
			"plan_id", plan.ID,
			"action", plan.Action,
			"resource", plan.ResourceID,
		)
	}

	return nil
}

// Learn tracks metric trends and adjusts thresholds based on historical data.
func (ia *InfraAgent) Learn(ctx context.Context) error {
	ia.logger.Info("starting learning phase", "agent", ia.AgentID)

	ia.mu.Lock()
	defer ia.mu.Unlock()

	for resourceID, snapshot := range ia.metrics {
		trend, exists := ia.trends[resourceID]
		if !exists {
			trend = &MetricTrend{
				ResourceID:   resourceID,
				AdjustedCPU:  ia.thresholds.CPUCritical,
				AdjustedMem:  ia.thresholds.MemoryCritical,
				AdjustedDisk: ia.thresholds.DiskCritical,
			}
			ia.trends[resourceID] = trend
		}

		// Update running averages using incremental mean calculation.
		trend.SampleCount++
		n := float64(trend.SampleCount)
		trend.CPUAvg += (snapshot.CPU - trend.CPUAvg) / n
		trend.MemoryAvg += (snapshot.Memory - trend.MemoryAvg) / n
		trend.DiskAvg += (snapshot.Disk - trend.DiskAvg) / n
		trend.LastUpdated = time.Now()

		// Adjust thresholds based on observed patterns. If a resource consistently
		// operates near the threshold, tighten it to provide earlier warning.
		if trend.SampleCount >= 10 {
			if trend.CPUAvg > ia.thresholds.CPUWarning*0.8 {
				trend.AdjustedCPU = ia.thresholds.CPUCritical * 0.95
				ia.logger.Info("adjusted CPU threshold for resource",
					"resource", resourceID,
					"new_threshold", trend.AdjustedCPU,
					"avg_cpu", trend.CPUAvg,
				)
			}
			if trend.MemoryAvg > ia.thresholds.MemoryWarning*0.8 {
				trend.AdjustedMem = ia.thresholds.MemoryCritical * 0.95
				ia.logger.Info("adjusted memory threshold for resource",
					"resource", resourceID,
					"new_threshold", trend.AdjustedMem,
					"avg_memory", trend.MemoryAvg,
				)
			}
			if trend.DiskAvg > ia.thresholds.DiskWarning*0.8 {
				trend.AdjustedDisk = ia.thresholds.DiskCritical * 0.95
				ia.logger.Info("adjusted disk threshold for resource",
					"resource", resourceID,
					"new_threshold", trend.AdjustedDisk,
					"avg_disk", trend.DiskAvg,
				)
			}
		}
	}

	ia.logger.Info("learning phase complete", "tracked_resources", len(ia.trends))
	return nil
}

// effectiveThreshold returns the threshold for a resource, using adjusted values
// from the learning phase if available.
func (ia *InfraAgent) effectiveThreshold(resourceID, metricType string, defaultThreshold float64) float64 {
	trend, exists := ia.trends[resourceID]
	if !exists || trend.SampleCount < 10 {
		return defaultThreshold
	}

	switch metricType {
	case "cpu":
		if trend.AdjustedCPU > 0 && trend.AdjustedCPU < defaultThreshold {
			return trend.AdjustedCPU
		}
	case "memory":
		if trend.AdjustedMem > 0 && trend.AdjustedMem < defaultThreshold {
			return trend.AdjustedMem
		}
	case "disk":
		if trend.AdjustedDisk > 0 && trend.AdjustedDisk < defaultThreshold {
			return trend.AdjustedDisk
		}
	}

	return defaultThreshold
}

// envFloat reads a float64 from an environment variable, returning the default if not set.
func envFloat(key string, defaultVal float64) float64 {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return defaultVal
	}
	return f
}

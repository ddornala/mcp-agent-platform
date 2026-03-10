package common

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// MockAdapter is a CloudAdapter implementation that returns realistic synthetic
// data. It is intended for development, testing, and demo environments. Enable
// it by setting MockMode to true in AdapterConfig, or use it directly in unit
// tests.
type MockAdapter struct {
	mu          sync.RWMutex
	provider    CloudProvider
	config      AdapterConfig
	initialized bool
	rng         *rand.Rand

	// resources is the synthetic resource inventory.
	resources []Resource
}

// NewMockAdapter creates a MockAdapter for the given provider. The adapter
// must still be initialized before use.
func NewMockAdapter(provider CloudProvider) *MockAdapter {
	return &MockAdapter{
		provider: provider,
	}
}

// Provider returns the cloud provider this mock targets.
func (m *MockAdapter) Provider() CloudProvider {
	return m.provider
}

// Initialize sets up the mock adapter with synthetic resources.
func (m *MockAdapter) Initialize(_ context.Context, cfg AdapterConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.config = cfg
	m.rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	m.resources = m.generateResources()
	m.initialized = true

	return nil
}

// CollectMetrics returns synthetic metric data points for the requested
// resources and metric names. Metric values are randomized within realistic
// ranges.
func (m *MockAdapter) CollectMetrics(_ context.Context, opts MetricQuery) ([]Metric, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := m.checkInitialized(); err != nil {
		return nil, err
	}

	resources := m.matchResources(opts.ResourceIDs)
	metricNames := opts.MetricNames
	if len(metricNames) == 0 {
		metricNames = []string{"cpu_utilization", "memory_usage", "disk_io_read", "disk_io_write", "network_in", "network_out"}
	}

	interval := opts.Interval
	if interval == 0 {
		interval = 5 * time.Minute
	}

	var metrics []Metric
	for _, res := range resources {
		for _, name := range metricNames {
			current := opts.StartTime
			for current.Before(opts.EndTime) {
				metrics = append(metrics, Metric{
					Name:       name,
					Value:      m.syntheticMetricValue(name),
					Unit:       metricUnit(name),
					Dimensions: map[string]string{"resource_type": res.Type},
					Timestamp:  current,
					ResourceID: res.ID,
					Provider:   m.provider,
				})
				current = current.Add(interval)
			}
		}
	}

	return metrics, nil
}

// CollectCostData returns synthetic billing records with realistic service
// names and cost ranges.
func (m *MockAdapter) CollectCostData(_ context.Context, opts CostQuery) ([]CostRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := m.checkInitialized(); err != nil {
		return nil, err
	}

	services := m.providerServices()

	var records []CostRecord
	for _, svc := range services {
		cost := 10.0 + m.rng.Float64()*490.0 // $10 - $500
		records = append(records, CostRecord{
			ResourceID:   fmt.Sprintf("%s-%s-%04d", m.provider, svc.rtype, m.rng.Intn(10000)),
			ResourceType: svc.rtype,
			Service:      svc.name,
			Cost:         float64(int(cost*100)) / 100, // round to cents
			Currency:     "USD",
			PeriodStart:  opts.StartDate,
			PeriodEnd:    opts.EndDate,
			Tags:         map[string]string{"environment": m.randomEnv()},
			Provider:     m.provider,
		})
	}

	return records, nil
}

// CollectLogs returns synthetic log entries with varying severities.
func (m *MockAdapter) CollectLogs(_ context.Context, opts LogQuery) ([]LogEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := m.checkInitialized(); err != nil {
		return nil, err
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}

	resources := m.matchResources(opts.ResourceIDs)
	if len(resources) == 0 {
		resources = m.resources
	}

	messages := []struct {
		msg   string
		level LogLevel
	}{
		{"Request processed successfully", LogLevelInfo},
		{"Connection pool health check passed", LogLevelInfo},
		{"Cache hit ratio below threshold: 62%", LogLevelWarn},
		{"Slow query detected: 2340ms on users table", LogLevelWarn},
		{"TLS certificate expires in 14 days", LogLevelWarn},
		{"Failed to connect to downstream service: timeout after 30s", LogLevelError},
		{"Out of memory: container killed by OOM killer", LogLevelError},
		{"Garbage collection completed in 45ms", LogLevelDebug},
		{"Health endpoint returned 200 OK", LogLevelDebug},
		{"Auto-scaling triggered: current load 78%", LogLevelInfo},
		{"Deployment rollout completed for v2.4.1", LogLevelInfo},
		{"Rate limit exceeded for client 10.0.3.42", LogLevelWarn},
		{"Disk usage at 87%, consider expanding volume", LogLevelWarn},
		{"Unhandled exception in request handler", LogLevelError},
		{"Database replication lag: 340ms", LogLevelWarn},
	}

	var entries []LogEntry
	ts := opts.StartTime
	step := opts.EndTime.Sub(opts.StartTime) / time.Duration(limit)
	if step <= 0 {
		step = time.Second
	}

	for i := 0; i < limit; i++ {
		msg := messages[m.rng.Intn(len(messages))]
		res := resources[m.rng.Intn(len(resources))]

		entries = append(entries, LogEntry{
			Message:    msg.msg,
			Level:      msg.level,
			Source:     fmt.Sprintf("%s/%s", res.Type, res.Name),
			Timestamp:  ts,
			ResourceID: res.ID,
			Attributes: map[string]string{
				"region":      m.config.Region,
				"environment": m.randomEnv(),
			},
			Provider: m.provider,
		})
		ts = ts.Add(step)
	}

	return entries, nil
}

// ListResources returns the synthetic resource inventory, filtered by the
// provided query parameters.
func (m *MockAdapter) ListResources(_ context.Context, opts ResourceQuery) ([]Resource, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := m.checkInitialized(); err != nil {
		return nil, err
	}

	var result []Resource
	for _, r := range m.resources {
		if !matchesResourceQuery(r, opts) {
			continue
		}
		result = append(result, r)
	}

	return result, nil
}

// ExecuteAction pretends to execute the given action and returns a successful
// result. In DryRun mode it reports what would happen.
func (m *MockAdapter) ExecuteAction(_ context.Context, action CloudAction) (*ActionResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := m.checkInitialized(); err != nil {
		return nil, err
	}

	duration := time.Duration(200+m.rng.Intn(1800)) * time.Millisecond

	if action.DryRun {
		return &ActionResult{
			ActionID: action.ID,
			Status:   ActionStatusPending,
			Output:   fmt.Sprintf("[dry-run] would execute %s on resource %s", action.Type, action.TargetResourceID),
			Duration: duration,
		}, nil
	}

	return &ActionResult{
		ActionID: action.ID,
		Status:   ActionStatusSuccess,
		Output:   fmt.Sprintf("successfully executed %s on resource %s", action.Type, action.TargetResourceID),
		Duration: duration,
	}, nil
}

// HealthCheck always succeeds for the mock adapter.
func (m *MockAdapter) HealthCheck(_ context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.checkInitialized()
}

// Close marks the adapter as no longer initialized.
func (m *MockAdapter) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.initialized = false
	m.resources = nil
	return nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

func (m *MockAdapter) checkInitialized() error {
	if !m.initialized {
		return fmt.Errorf("mock adapter (%s): not initialized, call Initialize first", m.provider)
	}
	return nil
}

// syntheticMetricValue returns a randomized but realistic value for the named
// metric.
func (m *MockAdapter) syntheticMetricValue(name string) float64 {
	switch name {
	case "cpu_utilization":
		return 20.0 + m.rng.Float64()*60.0 // 20-80%
	case "memory_usage":
		return 30.0 + m.rng.Float64()*60.0 // 30-90%
	case "disk_io_read":
		return m.rng.Float64() * 100.0 // 0-100 MB/s
	case "disk_io_write":
		return m.rng.Float64() * 80.0 // 0-80 MB/s
	case "network_in":
		return m.rng.Float64() * 500.0 // 0-500 MB/s
	case "network_out":
		return m.rng.Float64() * 300.0 // 0-300 MB/s
	case "request_count":
		return float64(m.rng.Intn(10000))
	case "error_rate":
		return m.rng.Float64() * 5.0 // 0-5%
	case "latency_p99":
		return 10.0 + m.rng.Float64()*490.0 // 10-500 ms
	default:
		return m.rng.Float64() * 100.0
	}
}

// metricUnit returns the conventional unit string for a metric name.
func metricUnit(name string) string {
	switch name {
	case "cpu_utilization", "memory_usage", "error_rate":
		return "Percent"
	case "disk_io_read", "disk_io_write", "network_in", "network_out":
		return "MBps"
	case "request_count":
		return "Count"
	case "latency_p99":
		return "Milliseconds"
	default:
		return "None"
	}
}

type mockService struct {
	name  string
	rtype string
}

func (m *MockAdapter) providerServices() []mockService {
	switch m.provider {
	case Azure:
		return []mockService{
			{"Azure Virtual Machines", "vm"},
			{"Azure SQL Database", "database"},
			{"Azure Blob Storage", "storage"},
			{"Azure Kubernetes Service", "kubernetes"},
			{"Azure Functions", "serverless"},
			{"Azure Cosmos DB", "database"},
			{"Azure App Service", "app_service"},
		}
	case AWS:
		return []mockService{
			{"Amazon EC2", "vm"},
			{"Amazon RDS", "database"},
			{"Amazon S3", "storage"},
			{"Amazon EKS", "kubernetes"},
			{"AWS Lambda", "serverless"},
			{"Amazon DynamoDB", "database"},
			{"Amazon CloudFront", "cdn"},
		}
	case GCP:
		return []mockService{
			{"Compute Engine", "vm"},
			{"Cloud SQL", "database"},
			{"Cloud Storage", "storage"},
			{"Google Kubernetes Engine", "kubernetes"},
			{"Cloud Functions", "serverless"},
			{"Cloud Spanner", "database"},
			{"Cloud CDN", "cdn"},
		}
	default:
		return []mockService{
			{"Compute", "vm"},
			{"Database", "database"},
			{"Storage", "storage"},
		}
	}
}

func (m *MockAdapter) generateResources() []Resource {
	now := time.Now().UTC()
	region := m.config.Region
	if region == "" {
		region = "us-east-1"
	}

	statuses := []ResourceStatus{
		ResourceStatusRunning,
		ResourceStatusRunning,
		ResourceStatusRunning,
		ResourceStatusStopped,
		ResourceStatusRunning,
	}

	services := m.providerServices()
	resources := make([]Resource, 0, len(services)*2)

	for i, svc := range services {
		status := statuses[i%len(statuses)]
		id := fmt.Sprintf("%s-%s-%04d", m.provider, svc.rtype, 1000+i)
		name := fmt.Sprintf("%s-%s-%02d", svc.rtype, m.config.Region, i+1)
		createdAt := now.Add(-time.Duration(30+m.rng.Intn(335)) * 24 * time.Hour)

		resources = append(resources, Resource{
			ID:       id,
			Name:     name,
			Type:     svc.rtype,
			Region:   region,
			Status:   status,
			Provider: m.provider,
			Tags: map[string]string{
				"environment": m.randomEnv(),
				"service":     svc.name,
				"managed_by":  "mcp-platform",
			},
			Properties: map[string]interface{}{
				"service_name": svc.name,
			},
			CreatedAt: createdAt,
			UpdatedAt: now.Add(-time.Duration(m.rng.Intn(48)) * time.Hour),
		})
	}

	return resources
}

func (m *MockAdapter) randomEnv() string {
	envs := []string{"production", "staging", "development"}
	return envs[m.rng.Intn(len(envs))]
}

// matchResources returns resources whose ID appears in the given list. If the
// list is empty, all resources are returned.
func (m *MockAdapter) matchResources(ids []string) []Resource {
	if len(ids) == 0 {
		return m.resources
	}

	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}

	var out []Resource
	for _, r := range m.resources {
		if _, ok := set[r.ID]; ok {
			out = append(out, r)
		}
	}

	if len(out) == 0 {
		return m.resources
	}
	return out
}

// matchesResourceQuery checks whether a resource satisfies the filter criteria.
func matchesResourceQuery(r Resource, q ResourceQuery) bool {
	if len(q.Types) > 0 && !containsString(q.Types, r.Type) {
		return false
	}
	if len(q.Regions) > 0 && !containsString(q.Regions, r.Region) {
		return false
	}
	if len(q.Status) > 0 && !containsString(q.Status, string(r.Status)) {
		return false
	}
	for k, v := range q.Tags {
		if r.Tags[k] != v {
			return false
		}
	}
	return true
}

func containsString(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}

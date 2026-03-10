// Package common defines the shared interface and types that all cloud adapters
// (Azure, AWS, GCP) must implement. It provides a normalized abstraction layer
// for multi-cloud metric collection, cost analysis, log aggregation, resource
// management, and operational actions.
package common

import "context"

// CloudProvider identifies a cloud infrastructure provider.
type CloudProvider string

const (
	// Azure represents Microsoft Azure.
	Azure CloudProvider = "azure"
	// AWS represents Amazon Web Services.
	AWS CloudProvider = "aws"
	// GCP represents Google Cloud Platform.
	GCP CloudProvider = "gcp"
)

// CloudAdapter is the interface that every cloud provider adapter must implement.
// It provides a unified contract for interacting with heterogeneous cloud
// environments through normalized data types.
type CloudAdapter interface {
	// Provider returns the cloud provider this adapter targets.
	Provider() CloudProvider

	// Initialize configures the adapter with the given settings and credentials.
	// It must be called before any other method. Implementations should validate
	// connectivity and credentials during initialization.
	Initialize(ctx context.Context, cfg AdapterConfig) error

	// CollectMetrics gathers infrastructure and application metrics from the
	// cloud provider, returning them in a normalized format.
	CollectMetrics(ctx context.Context, opts MetricQuery) ([]Metric, error)

	// CollectCostData retrieves billing and cost allocation records for the
	// specified period and grouping criteria.
	CollectCostData(ctx context.Context, opts CostQuery) ([]CostRecord, error)

	// CollectLogs fetches log entries matching the provided query filters.
	CollectLogs(ctx context.Context, opts LogQuery) ([]LogEntry, error)

	// ListResources enumerates cloud resources matching the given filters,
	// returning them with normalized status and metadata.
	ListResources(ctx context.Context, opts ResourceQuery) ([]Resource, error)

	// ExecuteAction performs an operational action (scale, restart, etc.) on a
	// target resource. When DryRun is set on the action, the adapter must
	// validate and report what would happen without making changes.
	ExecuteAction(ctx context.Context, action CloudAction) (*ActionResult, error)

	// HealthCheck verifies that the adapter can reach the cloud provider API
	// and that credentials remain valid.
	HealthCheck(ctx context.Context) error

	// Close releases any resources held by the adapter, such as HTTP clients,
	// gRPC connections, or credential caches.
	Close() error
}

// AdapterConfig holds the configuration required to initialize a CloudAdapter.
type AdapterConfig struct {
	// Provider identifies which cloud this configuration targets.
	Provider CloudProvider `json:"provider"`

	// Region is the primary cloud region the adapter operates in.
	Region string `json:"region"`

	// AccountID is a provider-agnostic identifier for the target account.
	// For Azure this is the Subscription ID, for AWS the Account ID, and for
	// GCP the Project ID.
	AccountID string `json:"account_id"`

	// Credentials stores authentication material keyed by purpose.
	// Typical keys include "client_id", "client_secret", "tenant_id" (Azure),
	// "access_key_id", "secret_access_key" (AWS), or "service_account_json" (GCP).
	Credentials map[string]string `json:"credentials,omitempty"`

	// MockMode, when true, instructs the adapter to return synthetic data
	// instead of calling the real cloud API. Useful for development and testing.
	MockMode bool `json:"mock_mode"`
}

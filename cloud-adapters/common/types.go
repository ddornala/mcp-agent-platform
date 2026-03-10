package common

import "time"

// ---------------------------------------------------------------------------
// Metric types
// ---------------------------------------------------------------------------

// Metric represents a single normalized metric data point collected from any
// cloud provider.
type Metric struct {
	// Name is the metric identifier (e.g. "cpu_utilization", "memory_usage").
	Name string `json:"name"`

	// Value is the measured quantity.
	Value float64 `json:"value"`

	// Unit describes the measurement unit (e.g. "Percent", "Bytes", "Count").
	Unit string `json:"unit"`

	// Dimensions are key-value pairs that further qualify the metric
	// (e.g. "instance_id", "disk_name").
	Dimensions map[string]string `json:"dimensions,omitempty"`

	// Timestamp is when the measurement was taken.
	Timestamp time.Time `json:"timestamp"`

	// ResourceID identifies the cloud resource this metric belongs to.
	ResourceID string `json:"resource_id"`

	// Provider indicates which cloud produced this metric.
	Provider CloudProvider `json:"provider"`
}

// ---------------------------------------------------------------------------
// Cost types
// ---------------------------------------------------------------------------

// CostRecord represents a normalized billing record for a cloud resource or
// service over a defined period.
type CostRecord struct {
	// ResourceID identifies the resource incurring the cost.
	ResourceID string `json:"resource_id"`

	// ResourceType describes the kind of resource (e.g. "vm", "storage", "database").
	ResourceType string `json:"resource_type"`

	// Service is the cloud service name (e.g. "EC2", "Azure VM", "Compute Engine").
	Service string `json:"service"`

	// Cost is the monetary amount for the period.
	Cost float64 `json:"cost"`

	// Currency is the ISO 4217 currency code (e.g. "USD").
	Currency string `json:"currency"`

	// PeriodStart marks the beginning of the billing period.
	PeriodStart time.Time `json:"period_start"`

	// PeriodEnd marks the end of the billing period.
	PeriodEnd time.Time `json:"period_end"`

	// Tags are user-defined labels attached to the resource.
	Tags map[string]string `json:"tags,omitempty"`

	// Provider indicates which cloud produced this record.
	Provider CloudProvider `json:"provider"`
}

// ---------------------------------------------------------------------------
// Log types
// ---------------------------------------------------------------------------

// LogLevel classifies the severity of a log entry.
type LogLevel string

const (
	LogLevelError LogLevel = "error"
	LogLevelWarn  LogLevel = "warn"
	LogLevelInfo  LogLevel = "info"
	LogLevelDebug LogLevel = "debug"
)

// LogEntry represents a single normalized log record from any cloud provider.
type LogEntry struct {
	// Message is the log payload.
	Message string `json:"message"`

	// Level indicates the severity.
	Level LogLevel `json:"level"`

	// Source identifies where the log originated (e.g. service name, function).
	Source string `json:"source"`

	// Timestamp is when the log was emitted.
	Timestamp time.Time `json:"timestamp"`

	// ResourceID identifies the cloud resource that produced the log.
	ResourceID string `json:"resource_id"`

	// Attributes carry additional structured data attached to the log.
	Attributes map[string]string `json:"attributes,omitempty"`

	// Provider indicates which cloud produced this entry.
	Provider CloudProvider `json:"provider"`
}

// ---------------------------------------------------------------------------
// Resource types
// ---------------------------------------------------------------------------

// ResourceStatus represents the normalized lifecycle state of a cloud resource.
type ResourceStatus string

const (
	ResourceStatusRunning    ResourceStatus = "running"
	ResourceStatusStopped    ResourceStatus = "stopped"
	ResourceStatusTerminated ResourceStatus = "terminated"
	ResourceStatusUnknown    ResourceStatus = "unknown"
)

// Resource represents a normalized cloud resource (VM, database, storage, etc.).
type Resource struct {
	// ID is the provider-assigned unique identifier.
	ID string `json:"id"`

	// Name is the human-readable resource name.
	Name string `json:"name"`

	// Type categorizes the resource (e.g. "vm", "storage_account", "rds").
	Type string `json:"type"`

	// Region is the cloud region where the resource is deployed.
	Region string `json:"region"`

	// Status is the normalized lifecycle state.
	Status ResourceStatus `json:"status"`

	// Provider indicates which cloud owns this resource.
	Provider CloudProvider `json:"provider"`

	// Tags are user-defined labels.
	Tags map[string]string `json:"tags,omitempty"`

	// Properties holds provider-specific attributes that do not map to a
	// common field.
	Properties map[string]interface{} `json:"properties,omitempty"`

	// CreatedAt records when the resource was provisioned.
	CreatedAt time.Time `json:"created_at"`

	// UpdatedAt records the most recent modification.
	UpdatedAt time.Time `json:"updated_at"`
}

// ---------------------------------------------------------------------------
// Action types
// ---------------------------------------------------------------------------

// ActionType identifies the kind of operational action to perform.
type ActionType string

const (
	ActionScaleUp      ActionType = "scale_up"
	ActionScaleDown    ActionType = "scale_down"
	ActionRestart      ActionType = "restart"
	ActionDelete       ActionType = "delete"
	ActionUpdateConfig ActionType = "update_config"
)

// CloudAction describes an operational action to execute against a cloud
// resource.
type CloudAction struct {
	// ID is a caller-assigned unique identifier for tracking the action.
	ID string `json:"id"`

	// Type specifies which operation to perform.
	Type ActionType `json:"type"`

	// TargetResourceID identifies the resource the action targets.
	TargetResourceID string `json:"target_resource_id"`

	// Parameters provides action-specific configuration (e.g. new instance
	// count for scale operations).
	Parameters map[string]interface{} `json:"parameters,omitempty"`

	// DryRun, when true, validates the action without executing it.
	DryRun bool `json:"dry_run"`
}

// ActionStatus represents the outcome of an executed action.
type ActionStatus string

const (
	ActionStatusSuccess ActionStatus = "success"
	ActionStatusFailed  ActionStatus = "failed"
	ActionStatusPending ActionStatus = "pending"
)

// ActionResult contains the outcome of a CloudAction execution.
type ActionResult struct {
	// ActionID echoes the ID from the originating CloudAction.
	ActionID string `json:"action_id"`

	// Status reports whether the action succeeded, failed, or is still pending.
	Status ActionStatus `json:"status"`

	// Output holds human-readable detail about what the action did.
	Output string `json:"output,omitempty"`

	// Error contains an error message when Status is Failed.
	Error string `json:"error,omitempty"`

	// Duration records how long the action took to complete.
	Duration time.Duration `json:"duration"`
}

// ---------------------------------------------------------------------------
// Query types
// ---------------------------------------------------------------------------

// MetricQuery specifies filters for collecting metrics.
type MetricQuery struct {
	// ResourceIDs restricts collection to these resources. An empty slice
	// means all resources.
	ResourceIDs []string `json:"resource_ids,omitempty"`

	// MetricNames restricts collection to these metric names. An empty slice
	// means all available metrics.
	MetricNames []string `json:"metric_names,omitempty"`

	// StartTime is the beginning of the query window.
	StartTime time.Time `json:"start_time"`

	// EndTime is the end of the query window.
	EndTime time.Time `json:"end_time"`

	// Interval is the desired granularity between data points.
	Interval time.Duration `json:"interval"`
}

// CostQuery specifies filters for retrieving cost data.
type CostQuery struct {
	// StartDate is the beginning of the billing period to query.
	StartDate time.Time `json:"start_date"`

	// EndDate is the end of the billing period to query.
	EndDate time.Time `json:"end_date"`

	// GroupBy controls how costs are aggregated (e.g. "service", "resource",
	// "tag:environment").
	GroupBy string `json:"group_by,omitempty"`

	// Filters restricts results by key-value criteria (e.g. "region" -> "us-east-1").
	Filters map[string]string `json:"filters,omitempty"`
}

// LogQuery specifies filters for retrieving log entries.
type LogQuery struct {
	// ResourceIDs restricts logs to these resources. An empty slice means all.
	ResourceIDs []string `json:"resource_ids,omitempty"`

	// Levels restricts logs to these severity levels.
	Levels []string `json:"levels,omitempty"`

	// StartTime is the beginning of the query window.
	StartTime time.Time `json:"start_time"`

	// EndTime is the end of the query window.
	EndTime time.Time `json:"end_time"`

	// Query is a free-text search string applied to log messages.
	Query string `json:"query,omitempty"`

	// Limit caps the number of returned entries. Zero means no limit.
	Limit int `json:"limit,omitempty"`
}

// ResourceQuery specifies filters for listing cloud resources.
type ResourceQuery struct {
	// Types restricts results to these resource types (e.g. "vm", "database").
	Types []string `json:"types,omitempty"`

	// Regions restricts results to these cloud regions.
	Regions []string `json:"regions,omitempty"`

	// Tags restricts results to resources carrying all specified tags.
	Tags map[string]string `json:"tags,omitempty"`

	// Status restricts results to resources in these lifecycle states.
	Status []string `json:"status,omitempty"`
}

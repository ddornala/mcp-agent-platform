package gcp

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/mcp-platform/cloud-adapters/common"
)

// GCPAdapter implements common.CloudAdapter for Google Cloud Platform.
type GCPAdapter struct {
	cfg       common.AdapterConfig
	projectID string
	zone      string
	mock      *common.MockAdapter
}

// NewGCPAdapter creates a new GCP cloud adapter.
func NewGCPAdapter(cfg common.AdapterConfig) *GCPAdapter {
	return &GCPAdapter{
		cfg: cfg,
	}
}

// Provider returns the cloud provider identifier.
func (a *GCPAdapter) Provider() common.CloudProvider {
	return common.GCP
}

// Initialize reads GCP configuration from environment variables and prepares the adapter.
func (a *GCPAdapter) Initialize(ctx context.Context) error {
	// Read GCP-specific configuration from environment or config overrides.
	a.projectID = a.cfg.Credentials["GCP_PROJECT_ID"]
	if a.projectID == "" {
		a.projectID = os.Getenv("GCP_PROJECT_ID")
	}

	a.zone = a.cfg.Credentials["GCP_ZONE"]
	if a.zone == "" {
		a.zone = os.Getenv("GCP_ZONE")
	}
	if a.zone == "" {
		a.zone = "us-central1-a"
	}

	if a.cfg.MockMode {
		a.mock = common.NewMockAdapter(common.GCP)
		if err := a.mock.Initialize(ctx); err != nil {
			return fmt.Errorf("gcp: failed to initialize mock adapter: %w", err)
		}
		log.Println("gcp: initialized in mock mode")
		return nil
	}

	if a.projectID == "" {
		return fmt.Errorf("gcp: GCP_PROJECT_ID is required")
	}

	// In real mode, GCP SDK clients (Cloud Monitoring, Billing, etc.) would be initialized here.
	log.Printf("gcp: initialized for project=%s zone=%s", a.projectID, a.zone)
	return nil
}

// CollectMetrics gathers metrics from Google Cloud Monitoring.
func (a *GCPAdapter) CollectMetrics(ctx context.Context) ([]common.Metric, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectMetrics(ctx)
	}
	return nil, fmt.Errorf("gcp: CollectMetrics not implemented: configure GCP SDK (Cloud Monitoring)")
}

// CollectCosts gathers cost data from Google Cloud Billing.
func (a *GCPAdapter) CollectCosts(ctx context.Context) ([]common.CostRecord, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectCosts(ctx)
	}
	return nil, fmt.Errorf("gcp: CollectCosts not implemented: configure GCP SDK (Cloud Billing)")
}

// CollectLogs gathers log entries from Google Cloud Logging.
func (a *GCPAdapter) CollectLogs(ctx context.Context) ([]common.LogEntry, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectLogs(ctx)
	}
	return nil, fmt.Errorf("gcp: CollectLogs not implemented: configure GCP SDK (Cloud Logging)")
}

// CollectResources discovers resources via Compute Engine and GKE APIs.
func (a *GCPAdapter) CollectResources(ctx context.Context) ([]common.Resource, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectResources(ctx)
	}
	return nil, fmt.Errorf("gcp: CollectResources not implemented: configure GCP SDK (Compute/GKE)")
}

// HealthCheck verifies connectivity to GCP APIs.
func (a *GCPAdapter) HealthCheck(ctx context.Context) error {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.HealthCheck(ctx)
	}
	return fmt.Errorf("gcp: HealthCheck not implemented: configure GCP SDK")
}

// Close releases any GCP SDK resources.
func (a *GCPAdapter) Close() error {
	if a.mock != nil {
		return a.mock.Close()
	}
	return nil
}

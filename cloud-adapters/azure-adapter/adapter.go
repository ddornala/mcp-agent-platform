package azure

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/mcp-platform/cloud-adapters/common"
)

// AzureAdapter implements common.CloudAdapter for Microsoft Azure.
type AzureAdapter struct {
	cfg            common.AdapterConfig
	subscriptionID string
	tenantID       string
	mock           *common.MockAdapter
}

// NewAzureAdapter creates a new Azure cloud adapter.
func NewAzureAdapter(cfg common.AdapterConfig) *AzureAdapter {
	return &AzureAdapter{
		cfg: cfg,
	}
}

// Provider returns the cloud provider identifier.
func (a *AzureAdapter) Provider() common.CloudProvider {
	return common.Azure
}

// Initialize reads Azure configuration from environment variables and prepares the adapter.
func (a *AzureAdapter) Initialize(ctx context.Context) error {
	// Read Azure-specific configuration from environment or config overrides.
	a.subscriptionID = a.cfg.Credentials["AZURE_SUBSCRIPTION_ID"]
	if a.subscriptionID == "" {
		a.subscriptionID = os.Getenv("AZURE_SUBSCRIPTION_ID")
	}

	a.tenantID = a.cfg.Credentials["AZURE_TENANT_ID"]
	if a.tenantID == "" {
		a.tenantID = os.Getenv("AZURE_TENANT_ID")
	}

	if a.cfg.MockMode {
		a.mock = common.NewMockAdapter(common.Azure)
		if err := a.mock.Initialize(ctx); err != nil {
			return fmt.Errorf("azure: failed to initialize mock adapter: %w", err)
		}
		log.Println("azure: initialized in mock mode")
		return nil
	}

	if a.subscriptionID == "" {
		return fmt.Errorf("azure: AZURE_SUBSCRIPTION_ID is required")
	}
	if a.tenantID == "" {
		return fmt.Errorf("azure: AZURE_TENANT_ID is required")
	}

	// In real mode, Azure SDK clients would be initialized here.
	log.Printf("azure: initialized for subscription=%s tenant=%s", a.subscriptionID, a.tenantID)
	return nil
}

// CollectMetrics gathers metrics from Azure Monitor.
func (a *AzureAdapter) CollectMetrics(ctx context.Context) ([]common.Metric, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectMetrics(ctx)
	}
	return nil, fmt.Errorf("azure: CollectMetrics not implemented: configure Azure SDK (Monitor metrics)")
}

// CollectCosts gathers cost data from Azure Cost Management.
func (a *AzureAdapter) CollectCosts(ctx context.Context) ([]common.CostRecord, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectCosts(ctx)
	}
	return nil, fmt.Errorf("azure: CollectCosts not implemented: configure Azure SDK (Cost Management)")
}

// CollectLogs gathers log entries from Azure Activity Log.
func (a *AzureAdapter) CollectLogs(ctx context.Context) ([]common.LogEntry, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectLogs(ctx)
	}
	return nil, fmt.Errorf("azure: CollectLogs not implemented: configure Azure SDK (Activity Log)")
}

// CollectResources discovers resources via Azure Resource Graph.
func (a *AzureAdapter) CollectResources(ctx context.Context) ([]common.Resource, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectResources(ctx)
	}
	return nil, fmt.Errorf("azure: CollectResources not implemented: configure Azure SDK (Resource Graph)")
}

// HealthCheck verifies connectivity to Azure APIs.
func (a *AzureAdapter) HealthCheck(ctx context.Context) error {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.HealthCheck(ctx)
	}
	return fmt.Errorf("azure: HealthCheck not implemented: configure Azure SDK")
}

// Close releases any Azure SDK resources.
func (a *AzureAdapter) Close() error {
	if a.mock != nil {
		return a.mock.Close()
	}
	return nil
}

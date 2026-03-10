package aws

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/mcp-platform/cloud-adapters/common"
)

// AWSAdapter implements common.CloudAdapter for Amazon Web Services.
type AWSAdapter struct {
	cfg       common.AdapterConfig
	region    string
	accountID string
	mock      *common.MockAdapter
}

// NewAWSAdapter creates a new AWS cloud adapter.
func NewAWSAdapter(cfg common.AdapterConfig) *AWSAdapter {
	return &AWSAdapter{
		cfg: cfg,
	}
}

// Provider returns the cloud provider identifier.
func (a *AWSAdapter) Provider() common.CloudProvider {
	return common.AWS
}

// Initialize reads AWS configuration from environment variables and prepares the adapter.
func (a *AWSAdapter) Initialize(ctx context.Context) error {
	// Read AWS-specific configuration from environment or config overrides.
	a.region = a.cfg.Credentials["AWS_REGION"]
	if a.region == "" {
		a.region = os.Getenv("AWS_REGION")
	}
	if a.region == "" {
		a.region = "us-east-1"
	}

	a.accountID = a.cfg.Credentials["AWS_ACCOUNT_ID"]
	if a.accountID == "" {
		a.accountID = os.Getenv("AWS_ACCOUNT_ID")
	}

	if a.cfg.MockMode {
		a.mock = common.NewMockAdapter(common.AWS)
		if err := a.mock.Initialize(ctx); err != nil {
			return fmt.Errorf("aws: failed to initialize mock adapter: %w", err)
		}
		log.Println("aws: initialized in mock mode")
		return nil
	}

	if a.accountID == "" {
		return fmt.Errorf("aws: AWS_ACCOUNT_ID is required")
	}

	// In real mode, AWS SDK clients (CloudWatch, Cost Explorer, etc.) would be initialized here.
	log.Printf("aws: initialized for account=%s region=%s", a.accountID, a.region)
	return nil
}

// CollectMetrics gathers metrics from Amazon CloudWatch.
func (a *AWSAdapter) CollectMetrics(ctx context.Context) ([]common.Metric, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectMetrics(ctx)
	}
	return nil, fmt.Errorf("aws: CollectMetrics not implemented: configure AWS SDK (CloudWatch)")
}

// CollectCosts gathers cost data from AWS Cost Explorer.
func (a *AWSAdapter) CollectCosts(ctx context.Context) ([]common.CostRecord, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectCosts(ctx)
	}
	return nil, fmt.Errorf("aws: CollectCosts not implemented: configure AWS SDK (Cost Explorer)")
}

// CollectLogs gathers log entries from Amazon CloudWatch Logs.
func (a *AWSAdapter) CollectLogs(ctx context.Context) ([]common.LogEntry, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectLogs(ctx)
	}
	return nil, fmt.Errorf("aws: CollectLogs not implemented: configure AWS SDK (CloudWatch Logs)")
}

// CollectResources discovers resources via EC2, ECS, and EKS APIs.
func (a *AWSAdapter) CollectResources(ctx context.Context) ([]common.Resource, error) {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.CollectResources(ctx)
	}
	return nil, fmt.Errorf("aws: CollectResources not implemented: configure AWS SDK (EC2/ECS/EKS)")
}

// HealthCheck verifies connectivity to AWS APIs.
func (a *AWSAdapter) HealthCheck(ctx context.Context) error {
	if a.cfg.MockMode && a.mock != nil {
		return a.mock.HealthCheck(ctx)
	}
	return fmt.Errorf("aws: HealthCheck not implemented: configure AWS SDK")
}

// Close releases any AWS SDK resources.
func (a *AWSAdapter) Close() error {
	if a.mock != nil {
		return a.mock.Close()
	}
	return nil
}

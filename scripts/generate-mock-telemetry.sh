#!/usr/bin/env bash
set -euo pipefail

# =============================================================================
# MCP Agent Platform - Mock Telemetry Generator
# =============================================================================
# Generates mock metrics, logs, and events to simulate real cloud telemetry
# flowing through the platform. Useful for demos and local testing.
# =============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Service URLs
TELEMETRY_URL="${TELEMETRY_URL:-http://localhost:8091}"
EVENT_BUS_URL="${EVENT_BUS_URL:-http://localhost:8080}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m'

log_info()    { echo -e "${BLUE}[INFO]${NC}  $*"; }
log_success() { echo -e "${GREEN}[OK]${NC}    $*"; }
log_warn()    { echo -e "${YELLOW}[WARN]${NC}  $*"; }
log_error()   { echo -e "${RED}[ERROR]${NC} $*"; }
log_data()    { echo -e "${CYAN}[DATA]${NC}  $*"; }
log_header()  { echo -e "\n${BLUE}=== $* ===${NC}\n"; }

TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
ERRORS=0

send_metric() {
    local description="$1"
    local payload="$2"

    log_data "Sending: ${description}"
    if curl -sf -X POST "${TELEMETRY_URL}/api/v1/metrics" \
        -H "Content-Type: application/json" \
        -d "${payload}" > /dev/null 2>&1; then
        log_success "  Delivered"
    else
        log_warn "  Failed to deliver (service may not be running)"
        ERRORS=$((ERRORS + 1))
    fi
}

send_log() {
    local description="$1"
    local payload="$2"

    log_data "Sending: ${description}"
    if curl -sf -X POST "${TELEMETRY_URL}/api/v1/logs" \
        -H "Content-Type: application/json" \
        -d "${payload}" > /dev/null 2>&1; then
        log_success "  Delivered"
    else
        log_warn "  Failed to deliver (service may not be running)"
        ERRORS=$((ERRORS + 1))
    fi
}

send_event() {
    local description="$1"
    local payload="$2"

    log_data "Publishing: ${description}"
    if curl -sf -X POST "${EVENT_BUS_URL}/publish" \
        -H "Content-Type: application/json" \
        -d "${payload}" > /dev/null 2>&1; then
        log_success "  Published"
    else
        log_warn "  Failed to publish (service may not be running)"
        ERRORS=$((ERRORS + 1))
    fi
}

# =============================================================================
# Health Check
# =============================================================================
log_header "Checking Service Availability"

for svc_url in "${TELEMETRY_URL}/health" "${EVENT_BUS_URL}/health"; do
    if curl -sf "${svc_url}" > /dev/null 2>&1; then
        log_success "${svc_url} is reachable"
    else
        log_warn "${svc_url} is not reachable -- data may not be delivered"
    fi
done

# =============================================================================
# CPU Spike Simulation
# =============================================================================
log_header "Generating CPU Spike Metrics"

# Normal CPU readings
for i in 1 2 3; do
    send_metric "Normal CPU reading (vm-prod-web-0${i})" '{
        "metric": "cpu_usage_percent",
        "value": '"$((35 + RANDOM % 15))"'.'"$((RANDOM % 9))"',
        "source": "azure",
        "resource_id": "vm-prod-web-0'"${i}"'",
        "resource_type": "virtual_machine",
        "cloud_provider": "azure",
        "region": "eastus",
        "tags": {"environment": "production", "team": "platform"},
        "timestamp": "'"${TIMESTAMP}"'"
    }'
done

# CPU spike
send_metric "CPU SPIKE on vm-prod-web-01 (92.7%)" '{
    "metric": "cpu_usage_percent",
    "value": 92.7,
    "source": "azure",
    "resource_id": "vm-prod-web-01",
    "resource_type": "virtual_machine",
    "cloud_provider": "azure",
    "region": "eastus",
    "tags": {"environment": "production", "team": "platform"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_metric "CPU SPIKE on vm-prod-web-01 (95.3%)" '{
    "metric": "cpu_usage_percent",
    "value": 95.3,
    "source": "azure",
    "resource_id": "vm-prod-web-01",
    "resource_type": "virtual_machine",
    "cloud_provider": "azure",
    "region": "eastus",
    "tags": {"environment": "production", "team": "platform"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Memory Warning Simulation
# =============================================================================
log_header "Generating Memory Warning Metrics"

send_metric "High memory usage on vm-prod-api-01 (87.2%)" '{
    "metric": "memory_usage_percent",
    "value": 87.2,
    "source": "aws",
    "resource_id": "i-0a1b2c3d4e5f67890",
    "resource_type": "ec2_instance",
    "cloud_provider": "aws",
    "region": "us-east-1",
    "tags": {"environment": "production", "service": "api-gateway"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_metric "Critical memory usage on vm-prod-api-01 (94.1%)" '{
    "metric": "memory_usage_percent",
    "value": 94.1,
    "source": "aws",
    "resource_id": "i-0a1b2c3d4e5f67890",
    "resource_type": "ec2_instance",
    "cloud_provider": "aws",
    "region": "us-east-1",
    "tags": {"environment": "production", "service": "api-gateway"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Disk Usage Simulation
# =============================================================================
log_header "Generating Disk Usage Metrics"

send_metric "Disk usage on gke-node-01 (78.5%)" '{
    "metric": "disk_usage_percent",
    "value": 78.5,
    "source": "gcp",
    "resource_id": "gke-prod-cluster-node-01",
    "resource_type": "gke_node",
    "cloud_provider": "gcp",
    "region": "us-central1",
    "tags": {"environment": "production", "cluster": "prod-cluster"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Error Log Simulation
# =============================================================================
log_header "Generating Error Logs"

send_log "Application error - connection timeout" '{
    "level": "error",
    "message": "Connection timeout to database server: exceeded 30s deadline",
    "source": "api-gateway",
    "resource_id": "i-0a1b2c3d4e5f67890",
    "cloud_provider": "aws",
    "region": "us-east-1",
    "service": "api-gateway",
    "trace_id": "trace-abc123def456",
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_log "Application error - out of memory" '{
    "level": "error",
    "message": "OutOfMemoryError: Java heap space - container killed by OOM killer",
    "source": "payment-service",
    "resource_id": "gke-prod-cluster-payment-pod-7b4f9",
    "cloud_provider": "gcp",
    "region": "us-central1",
    "service": "payment-service",
    "trace_id": "trace-789ghi012jkl",
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_log "Security warning - unauthorized access attempt" '{
    "level": "warning",
    "message": "Unauthorized access attempt from IP 203.0.113.42 to admin endpoint /api/admin/users",
    "source": "auth-service",
    "resource_id": "vm-prod-web-02",
    "cloud_provider": "azure",
    "region": "eastus",
    "service": "auth-service",
    "trace_id": "trace-345mno678pqr",
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_log "Critical - SSL certificate expiring" '{
    "level": "critical",
    "message": "SSL certificate for api.example.com expires in 7 days",
    "source": "cert-monitor",
    "resource_id": "cert-api-example-com",
    "cloud_provider": "aws",
    "region": "us-east-1",
    "service": "certificate-manager",
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Cost Anomaly Simulation
# =============================================================================
log_header "Generating Cost Anomaly Metrics"

send_metric "Normal daily spend (Azure)" '{
    "metric": "daily_spend_usd",
    "value": 1247.50,
    "source": "azure",
    "resource_id": "subscription-prod-001",
    "resource_type": "subscription",
    "cloud_provider": "azure",
    "region": "global",
    "tags": {"environment": "production", "cost_center": "engineering"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_metric "Cost anomaly - spike in AWS spend" '{
    "metric": "daily_spend_usd",
    "value": 4892.30,
    "source": "aws",
    "resource_id": "account-prod-001",
    "resource_type": "account",
    "cloud_provider": "aws",
    "region": "global",
    "tags": {"environment": "production", "cost_center": "engineering", "anomaly": "true"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_metric "Unused resource cost - idle load balancer" '{
    "metric": "resource_cost_usd",
    "value": 18.50,
    "source": "aws",
    "resource_id": "elb-staging-deprecated-api",
    "resource_type": "load_balancer",
    "cloud_provider": "aws",
    "region": "us-west-2",
    "tags": {"environment": "staging", "status": "idle", "idle_days": "45"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Network Metrics
# =============================================================================
log_header "Generating Network Metrics"

send_metric "Network ingress spike" '{
    "metric": "network_ingress_mbps",
    "value": 850.3,
    "source": "azure",
    "resource_id": "vm-prod-web-01",
    "resource_type": "virtual_machine",
    "cloud_provider": "azure",
    "region": "eastus",
    "tags": {"environment": "production", "baseline": "120"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

send_metric "High error rate on API endpoint" '{
    "metric": "http_error_rate_percent",
    "value": 12.4,
    "source": "gcp",
    "resource_id": "gke-prod-api-service",
    "resource_type": "kubernetes_service",
    "cloud_provider": "gcp",
    "region": "us-central1",
    "tags": {"environment": "production", "endpoint": "/api/v1/orders"},
    "timestamp": "'"${TIMESTAMP}"'"
}'

# =============================================================================
# Event Bus Events
# =============================================================================
log_header "Publishing Events to Event Bus"

send_event "Infrastructure finding: high CPU" '{
    "topic": "mcp.agent.infra.findings",
    "data": {
        "finding_id": "find-001",
        "type": "high_cpu",
        "severity": "critical",
        "resource_id": "vm-prod-web-01",
        "cloud_provider": "azure",
        "region": "eastus",
        "description": "CPU usage exceeded 90% for more than 10 minutes",
        "cpu_percent": 95.3,
        "duration_minutes": 12,
        "recommended_action": "scale_horizontally"
    },
    "metadata": {
        "source": "infra-agent",
        "timestamp": "'"${TIMESTAMP}"'",
        "correlation_id": "corr-cpu-001"
    }
}'

send_event "Cost finding: spending anomaly" '{
    "topic": "mcp.agent.cost.findings",
    "data": {
        "finding_id": "find-002",
        "type": "cost_anomaly",
        "severity": "warning",
        "resource_id": "account-prod-001",
        "cloud_provider": "aws",
        "description": "Daily AWS spending 292% above 30-day average",
        "current_spend": 4892.30,
        "average_spend": 1248.60,
        "deviation_percent": 292,
        "recommended_action": "investigate_top_services"
    },
    "metadata": {
        "source": "cost-agent",
        "timestamp": "'"${TIMESTAMP}"'",
        "correlation_id": "corr-cost-001"
    }
}'

send_event "Security finding: unauthorized access" '{
    "topic": "mcp.agent.security.findings",
    "data": {
        "finding_id": "find-003",
        "type": "unauthorized_access",
        "severity": "high",
        "resource_id": "vm-prod-web-02",
        "cloud_provider": "azure",
        "description": "Multiple unauthorized access attempts detected from IP 203.0.113.42",
        "source_ip": "203.0.113.42",
        "attempt_count": 47,
        "time_window_minutes": 5,
        "recommended_action": "block_ip_and_investigate"
    },
    "metadata": {
        "source": "security-agent",
        "timestamp": "'"${TIMESTAMP}"'",
        "correlation_id": "corr-sec-001"
    }
}'

send_event "Deployment finding: unhealthy pods" '{
    "topic": "mcp.agent.deployment.findings",
    "data": {
        "finding_id": "find-004",
        "type": "unhealthy_deployment",
        "severity": "warning",
        "resource_id": "gke-prod-payment-deployment",
        "cloud_provider": "gcp",
        "description": "2 of 5 pods in payment-service deployment are in CrashLoopBackOff",
        "total_pods": 5,
        "healthy_pods": 3,
        "unhealthy_pods": 2,
        "restart_count": 14,
        "recommended_action": "rollback_to_previous_version"
    },
    "metadata": {
        "source": "deployment-agent",
        "timestamp": "'"${TIMESTAMP}"'",
        "correlation_id": "corr-dep-001"
    }
}'

# =============================================================================
# Summary
# =============================================================================
log_header "Mock Telemetry Generation Complete"

echo ""
echo "  Data generated:"
echo "  ---------------------------------------------------"
echo "  CPU metrics:          5  (including 2 spike readings)"
echo "  Memory metrics:       2  (including 1 critical)"
echo "  Disk metrics:         1"
echo "  Cost metrics:         3  (including 1 anomaly)"
echo "  Network metrics:      2"
echo "  Error logs:           4  (error, warning, critical)"
echo "  Agent findings:       4  (infra, cost, security, deployment)"
echo "  ---------------------------------------------------"
echo "  Total data points:    21"
echo ""

if [ "${ERRORS}" -gt 0 ]; then
    log_warn "${ERRORS} delivery failure(s). Ensure the platform is running: docker-compose up -d"
else
    log_success "All data points delivered successfully."
    echo ""
    echo "  Check the AI Engine for analysis:  curl http://localhost:8090/api/v1/anomalies"
    echo "  Check agent findings:              curl http://localhost:8100/api/v1/findings"
fi
echo ""

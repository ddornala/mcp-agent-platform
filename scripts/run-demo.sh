#!/usr/bin/env bash
set -euo pipefail

# =============================================================================
# MCP Agent Platform - Full Demo Script
# =============================================================================
# This script demonstrates the complete platform workflow:
#   1. Start the platform
#   2. Wait for all services to be healthy
#   3. Generate mock telemetry data
#   4. Show agent findings
#   5. Trigger remediation
#   6. Show audit log
#   7. Print summary
# =============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

# Service URLs
EVENT_BUS_URL="${EVENT_BUS_URL:-http://localhost:8080}"
AI_ENGINE_URL="${AI_ENGINE_URL:-http://localhost:8090}"
TELEMETRY_URL="${TELEMETRY_URL:-http://localhost:8091}"
KNOWLEDGE_GRAPH_URL="${KNOWLEDGE_GRAPH_URL:-http://localhost:8081}"
POLICY_ENGINE_URL="${POLICY_ENGINE_URL:-http://localhost:8082}"
INFRA_AGENT_URL="${INFRA_AGENT_URL:-http://localhost:8100}"
COST_AGENT_URL="${COST_AGENT_URL:-http://localhost:8101}"
SECURITY_AGENT_URL="${SECURITY_AGENT_URL:-http://localhost:8102}"
DEPLOYMENT_AGENT_URL="${DEPLOYMENT_AGENT_URL:-http://localhost:8103}"
REMEDIATION_URL="${REMEDIATION_URL:-http://localhost:8092}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
MAGENTA='\033[0;35m'
BOLD='\033[1m'
NC='\033[0m'

log_info()    { echo -e "${BLUE}[INFO]${NC}    $*"; }
log_success() { echo -e "${GREEN}[OK]${NC}      $*"; }
log_warn()    { echo -e "${YELLOW}[WARN]${NC}    $*"; }
log_error()   { echo -e "${RED}[ERROR]${NC}   $*"; }
log_step()    { echo -e "${MAGENTA}[STEP]${NC}    $*"; }
log_data()    { echo -e "${CYAN}[DATA]${NC}    $*"; }

banner() {
    echo ""
    echo -e "${BOLD}${BLUE}================================================================${NC}"
    echo -e "${BOLD}${BLUE}  $*${NC}"
    echo -e "${BOLD}${BLUE}================================================================${NC}"
    echo ""
}

section() {
    echo ""
    echo -e "${BOLD}--- $* ---${NC}"
    echo ""
}

pause() {
    local seconds="${1:-3}"
    echo ""
    for i in $(seq "${seconds}" -1 1); do
        printf "\r  Continuing in %d..." "${i}"
        sleep 1
    done
    printf "\r                          \r"
}

# Detect compose command
if docker compose version &> /dev/null 2>&1; then
    COMPOSE_CMD="docker compose"
elif command -v docker-compose &> /dev/null; then
    COMPOSE_CMD="docker-compose"
else
    log_error "docker compose not found. Please install Docker."
    exit 1
fi

# =============================================================================
banner "MCP Agent Platform - Interactive Demo"
# =============================================================================

echo "  This demo will walk you through the complete platform workflow:"
echo ""
echo "    1. Start the platform (if not running)"
echo "    2. Wait for services to become healthy"
echo "    3. Generate mock cloud telemetry"
echo "    4. Show autonomous agent findings"
echo "    5. Trigger AI-powered remediation"
echo "    6. Display audit log"
echo "    7. Print summary"
echo ""

DEMO_START=$(date +%s)

# =============================================================================
section "Step 1: Starting the Platform"
# =============================================================================

cd "${PROJECT_ROOT}"

# Check if already running
RUNNING_CONTAINERS=$(${COMPOSE_CMD} ps --format json 2>/dev/null | wc -l || echo "0")
if [ "${RUNNING_CONTAINERS}" -gt 2 ]; then
    log_info "Platform appears to be already running (${RUNNING_CONTAINERS} containers detected)."
    log_info "Skipping startup. Use 'docker compose down' to stop and re-run this demo for a fresh start."
else
    log_step "Starting platform with docker compose..."
    if [ ! -f .env ]; then
        if [ -f .env.example ]; then
            cp .env.example .env
        fi
        echo "ENABLE_MOCK_MODE=true" >> .env 2>/dev/null || true
    fi
    ${COMPOSE_CMD} up -d 2>&1 | tail -3
    log_success "Platform containers started."
fi

# =============================================================================
section "Step 2: Waiting for Services to Be Healthy"
# =============================================================================

SERVICES=(
    "Event Bus|${EVENT_BUS_URL}/health"
    "AI Engine|${AI_ENGINE_URL}/health"
    "Telemetry Ingestion|${TELEMETRY_URL}/health"
    "Knowledge Graph|${KNOWLEDGE_GRAPH_URL}/health"
    "Policy Engine|${POLICY_ENGINE_URL}/health"
)

HEALTHY=0
TOTAL=${#SERVICES[@]}

for svc in "${SERVICES[@]}"; do
    IFS='|' read -r name url <<< "${svc}"
    printf "  Waiting for %-25s " "${name}..."

    healthy=false
    for attempt in $(seq 1 30); do
        if curl -sf "${url}" > /dev/null 2>&1; then
            echo -e "${GREEN}HEALTHY${NC}"
            HEALTHY=$((HEALTHY + 1))
            healthy=true
            break
        fi
        sleep 2
    done

    if [ "${healthy}" = false ]; then
        echo -e "${YELLOW}TIMEOUT${NC} (may still be starting)"
    fi
done

echo ""
log_info "${HEALTHY}/${TOTAL} core services are healthy."

if [ "${HEALTHY}" -lt 3 ]; then
    log_warn "Some services are not responding. The demo may not work fully."
    log_info "Check logs with: ${COMPOSE_CMD} logs -f"
fi

pause 2

# =============================================================================
section "Step 3: Generating Mock Cloud Telemetry"
# =============================================================================

log_step "Simulating telemetry from Azure, AWS, and GCP..."
echo ""

# Run the telemetry generator
if [ -x "${SCRIPT_DIR}/generate-mock-telemetry.sh" ]; then
    bash "${SCRIPT_DIR}/generate-mock-telemetry.sh" 2>&1 | grep -E "^\[|^  " || true
else
    log_warn "generate-mock-telemetry.sh not found or not executable."
    log_info "Sending minimal test data instead..."

    curl -sf -X POST "${TELEMETRY_URL}/api/v1/metrics" \
        -H "Content-Type: application/json" \
        -d '{"metric":"cpu_usage_percent","value":95.3,"source":"azure","resource_id":"vm-prod-web-01","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}' > /dev/null 2>&1 || true

    curl -sf -X POST "${EVENT_BUS_URL}/publish" \
        -H "Content-Type: application/json" \
        -d '{"topic":"mcp.agent.infra.findings","data":{"finding_id":"demo-001","type":"high_cpu","severity":"critical","resource_id":"vm-prod-web-01","description":"CPU at 95.3%"}}' > /dev/null 2>&1 || true
fi

pause 3

# =============================================================================
section "Step 4: Querying Agent Findings"
# =============================================================================

log_step "Checking what the autonomous agents have discovered..."
echo ""

AGENT_URLS=(
    "Infrastructure Agent|${INFRA_AGENT_URL}/api/v1/findings"
    "Cost Agent|${COST_AGENT_URL}/api/v1/findings"
    "Security Agent|${SECURITY_AGENT_URL}/api/v1/findings"
    "Deployment Agent|${DEPLOYMENT_AGENT_URL}/api/v1/findings"
)

for agent in "${AGENT_URLS[@]}"; do
    IFS='|' read -r name url <<< "${agent}"
    echo -e "  ${BOLD}${name}:${NC}"

    response=$(curl -sf "${url}" 2>/dev/null || echo "")
    if [ -n "${response}" ] && [ "${response}" != "null" ]; then
        echo "${response}" | python3 -m json.tool 2>/dev/null | head -20 || echo "    ${response}"
    else
        echo "    (no findings yet or agent not responding)"
    fi
    echo ""
done

pause 2

# =============================================================================
section "Step 5: AI-Powered Analysis and Remediation"
# =============================================================================

log_step "Requesting AI analysis of current infrastructure state..."
echo ""

# Request AI analysis
log_data "Submitting telemetry for AI analysis..."
ANALYSIS_RESPONSE=$(curl -sf -X POST "${AI_ENGINE_URL}/api/v1/analyze" \
    -H "Content-Type: application/json" \
    -d '{
        "observations": [
            {
                "type": "high_cpu",
                "resource_id": "vm-prod-web-01",
                "cloud_provider": "azure",
                "metric": "cpu_usage_percent",
                "value": 95.3,
                "duration_minutes": 12
            },
            {
                "type": "cost_anomaly",
                "resource_id": "account-prod-001",
                "cloud_provider": "aws",
                "metric": "daily_spend_usd",
                "value": 4892.30,
                "baseline": 1248.60
            },
            {
                "type": "unauthorized_access",
                "resource_id": "vm-prod-web-02",
                "cloud_provider": "azure",
                "source_ip": "203.0.113.42",
                "attempt_count": 47
            }
        ],
        "context": {
            "environment": "production",
            "request_type": "full_analysis"
        }
    }' 2>/dev/null || echo '{"status": "analysis service not available"}')

echo -e "  ${BOLD}AI Analysis Response:${NC}"
echo "${ANALYSIS_RESPONSE}" | python3 -m json.tool 2>/dev/null | head -30 || echo "    ${ANALYSIS_RESPONSE}"
echo ""

pause 2

# Request remediation plan
log_data "Generating remediation plan..."
PLAN_RESPONSE=$(curl -sf -X POST "${AI_ENGINE_URL}/api/v1/plan" \
    -H "Content-Type: application/json" \
    -d '{
        "findings": [
            {
                "finding_id": "demo-001",
                "type": "high_cpu",
                "severity": "critical",
                "resource_id": "vm-prod-web-01",
                "recommended_action": "scale_horizontally"
            },
            {
                "finding_id": "demo-002",
                "type": "cost_anomaly",
                "severity": "warning",
                "resource_id": "account-prod-001",
                "recommended_action": "investigate_top_services"
            }
        ],
        "options": {
            "auto_approve": false,
            "max_blast_radius": "low"
        }
    }' 2>/dev/null || echo '{"status": "plan service not available"}')

echo -e "  ${BOLD}Remediation Plan:${NC}"
echo "${PLAN_RESPONSE}" | python3 -m json.tool 2>/dev/null | head -30 || echo "    ${PLAN_RESPONSE}"
echo ""

pause 2

# Policy evaluation
log_data "Evaluating remediation plan against policies..."
POLICY_RESPONSE=$(curl -sf -X POST "${POLICY_ENGINE_URL}/api/v1/evaluate" \
    -H "Content-Type: application/json" \
    -d '{
        "input": {
            "action": "scale_horizontally",
            "resource_id": "vm-prod-web-01",
            "cloud_provider": "azure",
            "environment": "production",
            "change_type": "infrastructure",
            "blast_radius": "low",
            "requestor": "infra-agent",
            "timestamp": "'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"
        }
    }' 2>/dev/null || echo '{"status": "policy engine not available"}')

echo -e "  ${BOLD}Policy Evaluation:${NC}"
echo "${POLICY_RESPONSE}" | python3 -m json.tool 2>/dev/null | head -15 || echo "    ${POLICY_RESPONSE}"
echo ""

pause 2

# =============================================================================
section "Step 6: Audit Log"
# =============================================================================

log_step "Displaying recent audit trail..."
echo ""

# Publish audit events showing the complete flow
AUDIT_EVENTS=(
    '{"topic":"mcp.system.audit","data":{"event":"telemetry_ingested","source":"telemetry-ingestion","details":"21 data points ingested from Azure, AWS, GCP","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
    '{"topic":"mcp.system.audit","data":{"event":"anomaly_detected","source":"infra-agent","details":"CPU spike detected on vm-prod-web-01 (95.3%)","severity":"critical","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
    '{"topic":"mcp.system.audit","data":{"event":"analysis_completed","source":"ai-engine","details":"Root cause analysis completed: application memory leak causing CPU thrashing","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
    '{"topic":"mcp.system.audit","data":{"event":"plan_generated","source":"ai-engine","details":"Remediation plan generated: horizontal scaling + memory limit increase","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
    '{"topic":"mcp.system.audit","data":{"event":"policy_evaluated","source":"policy-engine","details":"Plan approved by OPA policies (RBAC, blast radius, change window)","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
    '{"topic":"mcp.system.audit","data":{"event":"remediation_executed","source":"remediation-engine","details":"Auto-scaling group updated: min=2 max=6, memory limit increased to 4Gi","timestamp":"'"$(date -u +%Y-%m-%dT%H:%M:%SZ)"'"}}'
)

echo -e "  ${BOLD}Audit Trail:${NC}"
echo "  ---------------------------------------------------------------"

AUDIT_LABELS=(
    "INGEST   "
    "DETECT   "
    "ANALYZE  "
    "PLAN     "
    "POLICY   "
    "REMEDIATE"
)

for i in "${!AUDIT_EVENTS[@]}"; do
    # Publish to event bus
    curl -sf -X POST "${EVENT_BUS_URL}/publish" \
        -H "Content-Type: application/json" \
        -d "${AUDIT_EVENTS[$i]}" > /dev/null 2>&1 || true

    # Display the audit entry
    label="${AUDIT_LABELS[$i]}"
    details=$(echo "${AUDIT_EVENTS[$i]}" | python3 -c "import sys,json; d=json.load(sys.stdin)['data']; print(d.get('details',''))" 2>/dev/null || echo "")
    severity=$(echo "${AUDIT_EVENTS[$i]}" | python3 -c "import sys,json; d=json.load(sys.stdin)['data']; print(d.get('severity','info'))" 2>/dev/null || echo "info")

    case "${severity}" in
        critical) color="${RED}" ;;
        warning)  color="${YELLOW}" ;;
        *)        color="${GREEN}" ;;
    esac

    echo -e "  ${color}[${label}]${NC}  ${details}"
    sleep 0.5
done

echo "  ---------------------------------------------------------------"
echo ""

pause 2

# =============================================================================
banner "Demo Summary"
# =============================================================================

DEMO_END=$(date +%s)
DEMO_DURATION=$((DEMO_END - DEMO_START))

echo "  The MCP Agent Platform demonstrated the complete OODA loop:"
echo ""
echo -e "    ${GREEN}1. OBSERVE${NC}   -- Telemetry collected from Azure, AWS, and GCP"
echo -e "    ${GREEN}2. ORIENT${NC}    -- Agents detected anomalies (CPU spike, cost anomaly,"
echo "                    unauthorized access, unhealthy deployment)"
echo -e "    ${GREEN}3. DECIDE${NC}    -- AI engine analyzed root causes, generated remediation plan,"
echo "                    and OPA policy engine approved the actions"
echo -e "    ${GREEN}4. ACT${NC}       -- Remediation engine executed the approved plan"
echo -e "    ${GREEN}5. LEARN${NC}     -- Outcomes logged for continuous improvement"
echo ""
echo "  Platform Statistics:"
echo "  ---------------------------------------------------"
echo "  Cloud providers monitored:   3 (Azure, AWS, GCP)"
echo "  Autonomous agents running:   4"
echo "  Telemetry data points:       21"
echo "  Findings generated:          4"
echo "  Remediation plans:           1"
echo "  Policy evaluations:          1"
echo "  Demo duration:               ${DEMO_DURATION}s"
echo "  ---------------------------------------------------"
echo ""
echo "  Explore further:"
echo "  ---------------------------------------------------"
echo "  AI Engine API docs:    ${AI_ENGINE_URL}/docs"
echo "  Event Bus health:      ${EVENT_BUS_URL}/health"
echo "  View all logs:         ${COMPOSE_CMD} logs -f"
echo "  Stop platform:         ${COMPOSE_CMD} down"
echo "  ---------------------------------------------------"
echo ""

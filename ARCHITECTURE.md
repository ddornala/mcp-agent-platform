# MCP Agent Platform - Architecture Guide

This document provides a deep-dive into the architecture of the MCP Agent Platform, covering the 7-layer design, agent behavior model, data flows, technology decisions, and deployment patterns.

---

## Table of Contents

- [7-Layer Architecture](#7-layer-architecture)
- [Agent OODA Loop](#agent-ooda-loop)
- [Data Flow](#data-flow)
- [Event Bus Architecture](#event-bus-architecture)
- [Technology Decisions](#technology-decisions)
- [Security Architecture](#security-architecture)
- [Deployment Architecture](#deployment-architecture)

---

## 7-Layer Architecture

The platform is organized into seven layers, each with clear responsibility boundaries and well-defined interfaces. This separation enables independent scaling, testing, and evolution of each layer.

```mermaid
graph TB
    subgraph "Layer 7: User Interface"
        UI[Dashboard / API Gateway]
        CLI[CLI Tool]
    end

    subgraph "Layer 6: Automation"
        TF[Terraform Controller<br/>:8110]
        ARGO[ArgoCD Controller<br/>:8111]
        REM[Remediation Engine<br/>:8092]
    end

    subgraph "Layer 5: Policy & Governance"
        OPA[OPA Policy Engine<br/>:8082]
        RBAC[RBAC Manager]
        COMP[Compliance Rules]
    end

    subgraph "Layer 4: AI Intelligence"
        LLM[LLM Interface]
        AD[Anomaly Detection]
        DP[Decision Planner]
        AI[AI Engine API<br/>:8090]
    end

    subgraph "Layer 3: Autonomous Agents"
        IA[Infra Agent<br/>:8100]
        CA[Cost Agent<br/>:8101]
        SA[Security Agent<br/>:8102]
        DA[Deployment Agent<br/>:8103]
    end

    subgraph "Layer 2: Data Pipeline"
        EB[Event Bus - NATS<br/>:8080]
        KG[Knowledge Graph<br/>:8081]
        TI[Telemetry Ingestion<br/>:8091]
    end

    subgraph "Layer 1: Cloud Adapters"
        AZ[Azure Adapter<br/>:8200]
        AWS_A[AWS Adapter<br/>:8201]
        GCP_A[GCP Adapter<br/>:8202]
    end

    UI --> AI
    UI --> OPA
    CLI --> AI

    TF --> OPA
    ARGO --> OPA
    REM --> AI
    REM --> OPA

    AI --> LLM
    AI --> AD
    AI --> DP

    DP --> IA
    DP --> CA
    DP --> SA
    DP --> DA

    IA --> EB
    CA --> EB
    SA --> EB
    DA --> EB

    IA --> KG
    CA --> KG
    SA --> KG
    DA --> KG

    EB --> TI
    EB --> AI

    TI --> AZ
    TI --> AWS_A
    TI --> GCP_A

    IA --> AZ
    IA --> AWS_A
    IA --> GCP_A

    REM --> TF
    REM --> ARGO

    OPA --> RBAC
    OPA --> COMP

    style UI fill:#4A90D9,color:#fff
    style CLI fill:#4A90D9,color:#fff
    style TF fill:#E8A838,color:#fff
    style ARGO fill:#E8A838,color:#fff
    style REM fill:#E8A838,color:#fff
    style OPA fill:#9B59B6,color:#fff
    style RBAC fill:#9B59B6,color:#fff
    style COMP fill:#9B59B6,color:#fff
    style LLM fill:#E74C3C,color:#fff
    style AD fill:#E74C3C,color:#fff
    style DP fill:#E74C3C,color:#fff
    style AI fill:#E74C3C,color:#fff
    style IA fill:#2ECC71,color:#fff
    style CA fill:#2ECC71,color:#fff
    style SA fill:#2ECC71,color:#fff
    style DA fill:#2ECC71,color:#fff
    style EB fill:#1ABC9C,color:#fff
    style KG fill:#1ABC9C,color:#fff
    style TI fill:#1ABC9C,color:#fff
    style AZ fill:#0078D4,color:#fff
    style AWS_A fill:#FF9900,color:#fff
    style GCP_A fill:#4285F4,color:#fff
```

### Layer Descriptions

**Layer 1: Cloud Adapters** -- Provides a unified interface to interact with cloud providers. Each adapter translates provider-specific APIs into a common resource model, enabling agents to work across clouds without provider-specific logic.

**Layer 2: Data Pipeline** -- The nervous system of the platform. The NATS-based event bus carries all inter-service communication. The knowledge graph maintains a real-time model of all infrastructure resources and their relationships. Telemetry ingestion normalizes metrics, logs, and traces from all sources.

**Layer 3: Autonomous Agents** -- Four specialized agents, each running an independent OODA loop. They subscribe to relevant events, analyze infrastructure state, and publish findings and recommendations. Agents are stateless; all state lives in the knowledge graph.

**Layer 4: AI Intelligence** -- The brain of the platform. The AI engine integrates with LLM providers for natural-language reasoning, runs anomaly detection models against telemetry data, and uses a decision planner to synthesize agent findings into actionable plans.

**Layer 5: Policy & Governance** -- Every action flows through the OPA policy engine before execution. Policies define what changes are allowed, enforce compliance requirements, and implement role-based access control.

**Layer 6: Automation** -- Executes approved changes. The Terraform controller manages infrastructure provisioning, the ArgoCD controller handles application deployments, and the remediation engine orchestrates multi-step runbooks.

**Layer 7: User Interface** -- Provides human access to the platform via a web dashboard and API gateway. Supports monitoring agent activity, reviewing plans, approving changes, and querying the AI engine.

---

## Agent OODA Loop

Every agent in the platform operates on a continuous Observe-Orient-Decide-Act (OODA) loop. This military-inspired decision cycle enables agents to continuously adapt to changing infrastructure conditions.

```mermaid
sequenceDiagram
    participant Cloud as Cloud Provider
    participant Adapter as Cloud Adapter
    participant Bus as Event Bus
    participant Agent as MCP Agent
    participant KG as Knowledge Graph
    participant AI as AI Engine
    participant Policy as Policy Engine
    participant Rem as Remediation Engine

    Note over Agent: OBSERVE Phase
    Cloud->>Adapter: Resource state / metrics
    Adapter->>Bus: Publish cloud.{provider}.telemetry
    Bus->>Agent: Deliver telemetry event
    Agent->>KG: Query current resource state

    Note over Agent: ORIENT Phase (Analyze)
    Agent->>AI: Submit observations for analysis
    AI->>AI: Run anomaly detection
    AI->>AI: LLM reasoning over context
    AI-->>Agent: Analysis result + confidence score

    Note over Agent: DECIDE Phase (Plan)
    Agent->>Agent: Generate remediation candidates
    Agent->>Policy: Evaluate candidates against policies
    Policy-->>Agent: Approved / denied actions
    Agent->>Bus: Publish agent.{type}.finding

    Note over Agent: ACT Phase
    Agent->>Rem: Submit approved remediation plan
    Rem->>Rem: Execute runbook steps
    Rem->>Bus: Publish remediation.executed

    Note over Agent: LEARN Phase
    Bus->>Agent: Receive remediation outcome
    Agent->>KG: Update resource state
    Agent->>AI: Feed outcome for model improvement
    AI->>AI: Update anomaly baselines

    Note over Agent: Loop restarts
```

### OODA Phase Details

| Phase   | Duration    | Activities                                                                  |
|---------|-------------|-----------------------------------------------------------------------------|
| Observe | 10-30s      | Collect telemetry, poll cloud APIs, receive events                         |
| Orient  | 5-15s       | Anomaly detection, LLM analysis, context enrichment                        |
| Decide  | 2-5s        | Generate candidates, policy evaluation, risk scoring                       |
| Act     | 1s-5min     | Execute remediation, apply Terraform, trigger deployment                   |
| Learn   | Continuous  | Update baselines, retrain models, adjust thresholds                        |

---

## Data Flow

The following diagram shows how telemetry data flows from cloud providers through the platform to produce remediation actions.

```mermaid
flowchart LR
    subgraph Sources
        AZ[Azure APIs]
        AWS[AWS APIs]
        GCP[GCP APIs]
    end

    subgraph Ingestion
        CA1[Azure Adapter]
        CA2[AWS Adapter]
        CA3[GCP Adapter]
        TI[Telemetry Ingestion]
    end

    subgraph Processing
        EB[Event Bus<br/>NATS]
        KG[Knowledge Graph]
    end

    subgraph Intelligence
        AGENTS[MCP Agents]
        AI[AI Engine]
        POLICY[Policy Engine]
    end

    subgraph Action
        REM[Remediation Engine]
        TF[Terraform Controller]
        ARGO[ArgoCD Controller]
    end

    AZ --> CA1
    AWS --> CA2
    GCP --> CA3

    CA1 --> TI
    CA2 --> TI
    CA3 --> TI

    TI -->|metrics, logs, traces| EB

    EB -->|telemetry events| AGENTS
    EB -->|telemetry events| KG

    AGENTS -->|analysis requests| AI
    AI -->|findings| AGENTS
    AGENTS -->|policy checks| POLICY
    POLICY -->|approved actions| AGENTS

    AGENTS -->|remediation plans| REM
    REM -->|infra changes| TF
    REM -->|app deployments| ARGO

    TF -->|state updates| EB
    ARGO -->|status updates| EB
```

### Data Types

| Data Type  | Format          | Retention | Storage                  |
|------------|-----------------|-----------|--------------------------|
| Metrics    | OpenTelemetry   | 30 days   | Time-series DB           |
| Logs       | Structured JSON | 90 days   | Log aggregation          |
| Traces     | OpenTelemetry   | 7 days    | Trace storage            |
| Events     | CloudEvents     | 24 hours  | NATS JetStream           |
| Resources  | Unified Model   | Current   | Knowledge Graph (memory) |
| Findings   | JSON            | 365 days  | Persistent storage       |
| Audit Logs | JSON            | 365 days  | Immutable storage        |

---

## Event Bus Architecture

The event bus is the backbone of inter-service communication. It uses an embedded NATS server with a custom HTTP bridge, enabling both Go services (native NATS client) and Python services (HTTP) to participate in the event mesh.

### Topic Hierarchy

```
mcp/
├── cloud/
│   ├── azure/
│   │   ├── telemetry          # Azure metrics and resource state
│   │   ├── events             # Azure resource change events
│   │   └── errors             # Azure adapter errors
│   ├── aws/
│   │   ├── telemetry
│   │   ├── events
│   │   └── errors
│   └── gcp/
│       ├── telemetry
│       ├── events
│       └── errors
├── agent/
│   ├── infra/
│   │   ├── findings           # Infrastructure findings
│   │   ├── status             # Agent heartbeat and state
│   │   └── actions            # Requested actions
│   ├── cost/
│   │   ├── findings
│   │   ├── status
│   │   └── actions
│   ├── security/
│   │   ├── findings
│   │   ├── status
│   │   └── actions
│   └── deployment/
│       ├── findings
│       ├── status
│       └── actions
├── ai/
│   ├── analysis               # AI analysis results
│   ├── anomalies              # Detected anomalies
│   └── plans                  # Generated remediation plans
├── policy/
│   ├── evaluations            # Policy evaluation results
│   └── violations             # Policy violations
├── remediation/
│   ├── requested              # Remediation requests
│   ├── executing              # Currently executing
│   ├── completed              # Completed remediations
│   └── failed                 # Failed remediations
└── system/
    ├── health                 # Service health events
    ├── audit                  # Audit log events
    └── errors                 # System-level errors
```

### HTTP Bridge

The HTTP bridge enables Python services to interact with NATS without a native client:

| Endpoint                     | Method | Description                              |
|------------------------------|--------|------------------------------------------|
| `POST /publish`              | POST   | Publish a message to a topic             |
| `POST /subscribe`            | POST   | Register an HTTP webhook for a topic     |
| `DELETE /subscribe/{id}`     | DELETE | Unsubscribe a webhook                    |
| `GET /subscriptions`         | GET    | List active subscriptions                |

**Publish Payload:**
```json
{
  "topic": "mcp.agent.infra.findings",
  "data": {
    "type": "high_cpu",
    "resource_id": "vm-abc123",
    "severity": "warning",
    "details": { "cpu_percent": 92.5, "duration_minutes": 15 }
  },
  "metadata": {
    "source": "infra-agent",
    "timestamp": "2024-01-15T10:30:00Z",
    "correlation_id": "corr-xyz789"
  }
}
```

**Subscribe Payload:**
```json
{
  "topic": "mcp.agent.*.findings",
  "webhook_url": "http://ai-engine:8090/api/v1/webhook/findings",
  "filter": { "severity": ["warning", "critical"] }
}
```

### Message Flow Guarantees

| Guarantee       | Implementation                                              |
|-----------------|-------------------------------------------------------------|
| At-least-once   | NATS JetStream with acknowledgment                          |
| Ordering        | Per-subject ordering within a stream                        |
| Persistence     | JetStream file-based storage with configurable retention    |
| Dead Letter     | Failed messages routed to `mcp.system.errors.dlq`          |
| Retry           | Exponential backoff with configurable max retries           |

---

## Technology Decisions

| Decision                   | Choice           | Rationale                                                                                         |
|----------------------------|------------------|---------------------------------------------------------------------------------------------------|
| Agent runtime language     | Go 1.22          | High performance, low memory footprint, excellent concurrency model, strong cloud SDK ecosystem    |
| AI/ML language             | Python 3.12      | Best ecosystem for ML/AI libraries, LLM client SDKs, rapid prototyping of analysis pipelines      |
| Event bus                  | Embedded NATS    | Zero-dependency messaging, built-in JetStream persistence, lightweight, embeddable in Go binary    |
| Policy engine              | Embedded OPA     | Industry standard for policy-as-code, embeddable, declarative Rego language, audit trail support   |
| Knowledge graph            | In-memory (Go)   | Sub-millisecond queries, no external dependency, sufficient for resource topology at scale         |
| AI framework               | FastAPI          | High-performance async Python framework, automatic OpenAPI docs, native Pydantic validation        |
| LLM integration            | Multi-provider   | Support OpenAI, Azure OpenAI, Anthropic -- avoid vendor lock-in, enable model comparison           |
| Container orchestration    | Kubernetes/Helm  | Industry standard, self-healing, horizontal scaling, rich ecosystem                                |
| Infrastructure as Code     | Terraform        | Multi-cloud support, declarative, state management, large provider ecosystem                       |
| GitOps                     | ArgoCD           | Declarative, Git-driven, automatic sync, health assessment, rollback support                       |
| CI/CD                      | GitHub Actions   | Integrated with repository, matrix builds, reusable workflows, large action marketplace            |
| Telemetry format           | OpenTelemetry    | Vendor-neutral, unified metrics/logs/traces, wide adoption, strong SDK support                     |
| API specification          | OpenAPI 3.1      | Auto-generated docs, client generation, validation, industry standard                              |
| Inter-service protocol     | HTTP/JSON + NATS | HTTP for request/response, NATS for async events -- polyglot-friendly, debuggable                  |

---

## Security Architecture

### Defense in Depth

The platform implements security at every layer:

```mermaid
flowchart TB
    subgraph "Perimeter"
        GW[API Gateway<br/>TLS termination<br/>Rate limiting]
    end

    subgraph "Authentication"
        AUTH[Auth Service<br/>JWT validation<br/>API key management]
    end

    subgraph "Authorization"
        OPA[OPA Policy Engine<br/>RBAC enforcement<br/>Resource-level access]
    end

    subgraph "Service Mesh"
        MTLS[mTLS between services<br/>Service identity<br/>Traffic encryption]
    end

    subgraph "Data Protection"
        ENC[Encryption at rest<br/>Secret management<br/>Key rotation]
    end

    subgraph "Audit"
        AUDIT[Immutable audit log<br/>Change tracking<br/>Compliance reporting]
    end

    GW --> AUTH --> OPA --> MTLS --> ENC --> AUDIT
```

### OPA Policy Structure

```
policies/
├── rbac/
│   ├── roles.rego              # Role definitions
│   ├── bindings.rego           # Role-to-user bindings
│   └── permissions.rego        # Permission checks
├── compliance/
│   ├── cis_benchmark.rego      # CIS benchmark rules
│   ├── soc2.rego               # SOC2 compliance
│   └── hipaa.rego              # HIPAA compliance
├── cost/
│   ├── budget_limits.rego      # Budget enforcement
│   └── approval_thresholds.rego # Spending approval rules
├── security/
│   ├── network_policies.rego   # Network access rules
│   ├── encryption.rego         # Encryption requirements
│   └── vulnerability.rego      # Vulnerability thresholds
└── remediation/
    ├── auto_approve.rego       # Auto-approval criteria
    ├── change_window.rego      # Change window enforcement
    └── blast_radius.rego       # Blast radius limits
```

### RBAC Model

| Role              | Permissions                                                      |
|-------------------|------------------------------------------------------------------|
| `platform-admin`  | Full access to all resources, policies, and configurations       |
| `cloud-admin`     | Manage cloud adapters, view all agents, approve remediations     |
| `sre-engineer`    | View findings, trigger agents, approve/execute remediations      |
| `developer`       | View deployment agent, trigger deployments, read-only elsewhere  |
| `auditor`         | Read-only access to all findings, audit logs, compliance reports |
| `viewer`          | Read-only access to dashboards and agent status                  |

### Network Policies

In Kubernetes deployments, network policies restrict communication to defined paths:

- Cloud adapters can only communicate with the event bus and telemetry ingestion.
- Agents can communicate with the event bus, knowledge graph, and AI engine.
- The AI engine can communicate with the event bus and external LLM providers.
- The policy engine accepts connections from agents and automation controllers.
- The remediation engine can communicate with Terraform and ArgoCD controllers.
- External ingress is limited to the API gateway on designated ports.

---

## Deployment Architecture

### Local Development (Docker Compose)

For local development, all services run as Docker containers orchestrated by Docker Compose:

```mermaid
graph TB
    subgraph "Docker Compose Network"
        EB[Event Bus<br/>:8080/:4222]
        KG[Knowledge Graph<br/>:8081]
        PE[Policy Engine<br/>:8082]

        AI[AI Engine<br/>:8090]
        TI[Telemetry<br/>:8091]
        REM[Remediation<br/>:8092]

        IA[Infra Agent<br/>:8100]
        CA[Cost Agent<br/>:8101]
        SA[Security Agent<br/>:8102]
        DA[Deployment Agent<br/>:8103]

        TF[Terraform Ctrl<br/>:8110]
        ARGO[ArgoCD Ctrl<br/>:8111]
    end

    EB --> KG
    EB --> AI
    EB --> TI
    IA --> EB
    CA --> EB
    SA --> EB
    DA --> EB
    REM --> TF
    REM --> ARGO
```

Key characteristics:
- All services on a shared Docker network
- Mock cloud providers enabled by default (`ENABLE_MOCK_MODE=true`)
- Hot-reload for Python services via volume mounts
- No external dependencies required

### Kubernetes (Helm)

Production deployments use Helm charts with the following topology:

```mermaid
graph TB
    subgraph "Kubernetes Cluster"
        subgraph "mcp-platform namespace"
            subgraph "Core Services"
                EB_D[event-bus<br/>Deployment: 3 replicas]
                KG_D[knowledge-graph<br/>Deployment: 2 replicas]
                PE_D[policy-engine<br/>Deployment: 2 replicas]
            end

            subgraph "AI Services"
                AI_D[ai-engine<br/>Deployment: 2 replicas]
                TI_D[telemetry<br/>Deployment: 3 replicas]
            end

            subgraph "Agent Pool"
                IA_D[infra-agent<br/>Deployment: 2 replicas]
                CA_D[cost-agent<br/>Deployment: 1 replica]
                SA_D[security-agent<br/>Deployment: 2 replicas]
                DA_D[deployment-agent<br/>Deployment: 1 replica]
            end

            subgraph "Automation"
                REM_D[remediation<br/>Deployment: 2 replicas]
                TF_D[terraform-ctrl<br/>Deployment: 1 replica]
                ARGO_D[argocd-ctrl<br/>Deployment: 1 replica]
            end
        end

        ING[Ingress Controller]
        ING --> AI_D
        ING --> EB_D
    end
```

Helm values enable configuration of:
- Replica counts per service
- Resource requests and limits
- Autoscaling policies (HPA)
- Persistent volume claims
- Ingress and TLS configuration
- Cloud provider credentials via Kubernetes secrets
- LLM provider configuration

### Cloud (Terraform)

Each cloud provider has a dedicated Terraform module that provisions:

| Resource              | Azure           | AWS            | GCP              |
|-----------------------|-----------------|----------------|------------------|
| Kubernetes cluster    | AKS             | EKS            | GKE              |
| Container registry    | ACR             | ECR            | Artifact Registry|
| Virtual network       | VNet + Subnets  | VPC + Subnets  | VPC + Subnets    |
| Load balancer         | Azure LB        | ALB            | Cloud LB         |
| IAM                   | Managed Identity| IAM Roles      | Service Account  |
| Key management        | Key Vault       | KMS            | Cloud KMS        |
| Monitoring            | Azure Monitor   | CloudWatch     | Cloud Monitoring |
| Logging               | Log Analytics   | CloudWatch Logs| Cloud Logging    |
| DNS                   | Azure DNS       | Route 53       | Cloud DNS        |

After Terraform provisions the infrastructure, the Helm chart is deployed to the Kubernetes cluster to run the platform services.

---

## Appendix: Communication Patterns

### Synchronous (Request/Response)

Used for operations requiring immediate feedback:
- Policy evaluation (agent -> policy engine)
- AI analysis requests (agent -> AI engine)
- Knowledge graph queries (agent -> knowledge graph)
- API gateway requests (user -> services)

### Asynchronous (Event-Driven)

Used for decoupled, fire-and-forget operations:
- Telemetry ingestion (adapters -> event bus -> consumers)
- Agent findings publication (agents -> event bus -> AI engine)
- Remediation execution (engine -> event bus -> status updates)
- Audit logging (all services -> event bus -> audit store)

### Hybrid

Some operations use a combination:
1. Agent publishes a finding (async) to the event bus.
2. AI engine receives the finding, performs analysis (sync with LLM), and publishes the result (async).
3. Remediation engine receives the plan, evaluates policy (sync with OPA), and executes steps (async).
4. Completion status is published (async) back to the event bus for all interested subscribers.

# MCP Agent Platform - Multi-Cloud AI DevOps

[![CI](https://github.com/your-org/mcp-agent-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/your-org/mcp-agent-platform/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Python](https://img.shields.io/badge/Python-3.12+-3776AB?logo=python&logoColor=white)](https://www.python.org/)

---

## Overview

MCP Agent Platform is an AI-driven DevOps platform built around autonomous agents that **observe, analyze, plan, act, and learn** across multi-cloud infrastructure. It provides a unified control plane for managing Azure, AWS, and GCP environments through intelligent automation.

The platform combines high-performance Go services for infrastructure operations with Python-based AI/ML capabilities, connected through an embedded NATS event bus. Policy enforcement is handled by an integrated OPA engine, while LLM-powered intelligence enables natural-language reasoning about infrastructure state, cost optimization, security posture, and deployment strategies.

### Key Capabilities

- **Autonomous Infrastructure Management** -- Agents continuously monitor cloud resources, detect anomalies, and execute remediation actions without human intervention.
- **Multi-Cloud Native** -- First-class support for Azure, AWS, and GCP through dedicated cloud adapters with a unified resource model.
- **Policy-as-Code Governance** -- OPA-based policy engine enforces organizational standards, compliance requirements, and security baselines.
- **LLM-Powered Reasoning** -- Integrated AI engine provides natural-language analysis, root cause identification, and remediation planning.
- **OODA Loop Architecture** -- Each agent operates on an Observe-Orient-Decide-Act loop, enabling continuous learning and adaptive behavior.
- **Event-Driven Architecture** -- NATS-based event bus with HTTP bridge enables seamless communication between Go and Python services.

---

## Architecture Overview

The platform is organized into 7 distinct layers, each with a clear responsibility boundary:

| Layer | Name                  | Responsibility                                                 |
|-------|-----------------------|----------------------------------------------------------------|
| 7     | User Interface        | Dashboard, API gateway, CLI access                             |
| 6     | Automation            | Terraform controller, ArgoCD controller, remediation engine    |
| 5     | Policy & Governance   | OPA policy engine, RBAC, compliance rules                      |
| 4     | AI Intelligence       | LLM interface, anomaly detection, decision planner             |
| 3     | Autonomous Agents     | Infrastructure, cost, security, and deployment agents          |
| 2     | Data Pipeline         | NATS event bus, knowledge graph, telemetry ingestion           |
| 1     | Cloud Adapters        | Azure, AWS, GCP adapters with unified resource model           |

```
                          +-------------------+
                          |   Layer 7: UI     |
                          |  Dashboard / API  |
                          +--------+----------+
                                   |
                    +--------------+--------------+
                    |              |              |
              +-----+------+ +----+-----+ +-----+------+
              | Terraform  | |  ArgoCD  | |Remediation |
              | Controller | |Controller| |  Engine    |
              +-----+------+ +----+-----+ +-----+------+
                    |              |              |
                    +--------------+--------------+
                                   |
                          +--------+----------+
                          |  Layer 5: Policy  |
                          |   OPA Engine      |
                          +--------+----------+
                                   |
                    +--------------+--------------+
                    |              |              |
              +-----+------+ +----+-----+ +-----+------+
              |    LLM     | | Anomaly  | | Decision   |
              | Interface  | |Detection | |  Planner   |
              +-----+------+ +----+-----+ +-----+------+
                    |              |              |
                    +--------------+--------------+
                                   |
              +------+------+------+------+
              |      |      |             |
          +---+--+ +-+--+ +-+---+ +------+---+
          |Infra | |Cost| | Sec | |Deployment|
          |Agent | |Agnt| |Agent| |  Agent   |
          +---+--+ +-+--+ +-+---+ +------+---+
              |      |      |             |
              +------+------+------+------+
                                   |
                    +--------------+--------------+
                    |              |              |
              +-----+------+ +----+-----+ +-----+------+
              | Event Bus  | |Knowledge | | Telemetry  |
              |   (NATS)   | |  Graph   | | Ingestion  |
              +-----+------+ +----+-----+ +-----+------+
                    |              |              |
                    +--------------+--------------+
                                   |
                    +--------------+--------------+
                    |              |              |
              +-----+------+ +----+-----+ +-----+------+
              |   Azure    | |   AWS    | |   GCP      |
              |  Adapter   | | Adapter  | |  Adapter   |
              +------------+ +----------+ +------------+
```

---

## Quick Start

```bash
git clone https://github.com/your-org/mcp-agent-platform.git
cd mcp-agent-platform
cp .env.example .env
docker-compose up -d
# Visit http://localhost:8090/docs for AI Engine API
```

---

## Component Guide

| Component             | Language | Port  | Description                                                  |
|-----------------------|----------|-------|--------------------------------------------------------------|
| Event Bus             | Go       | 8080  | Embedded NATS server with HTTP bridge for publish/subscribe  |
| Agent Framework       | Go       | --    | Shared library for agent lifecycle, OODA loop, registration  |
| Knowledge Graph       | Go       | 8081  | In-memory graph database for resource relationships          |
| Policy Engine         | Go       | 8082  | Embedded OPA engine for policy evaluation and enforcement    |
| Infra Agent           | Go       | 8100  | Monitors compute, storage, networking across clouds          |
| Cost Agent            | Go       | 8101  | Tracks spending, detects anomalies, recommends optimization  |
| Security Agent        | Go       | 8102  | Scans for vulnerabilities, misconfigurations, compliance     |
| Deployment Agent      | Go       | 8103  | Manages deployments, canary releases, rollbacks              |
| AI Engine             | Python   | 8090  | FastAPI service with LLM integration, anomaly detection      |
| Telemetry Ingestion   | Python   | 8091  | Collects metrics, logs, traces from cloud providers          |
| Remediation Engine    | Python   | 8092  | Executes remediation playbooks and tracks outcomes            |
| Terraform Controller  | Go       | 8110  | Manages Terraform plan/apply lifecycle                       |
| ArgoCD Controller     | Go       | 8111  | Manages GitOps deployments via ArgoCD                        |
| Azure Adapter         | Go       | 8200  | Azure Resource Manager integration                           |
| AWS Adapter           | Go       | 8201  | AWS SDK integration                                          |
| GCP Adapter           | Go       | 8202  | Google Cloud SDK integration                                 |

---

## Configuration

Key environment variables (configure in `.env`):

| Variable                    | Default                | Description                                      |
|-----------------------------|------------------------|--------------------------------------------------|
| `NATS_URL`                  | `nats://localhost:4222`| NATS server connection URL                       |
| `EVENT_BUS_HTTP_PORT`       | `8080`                 | Event bus HTTP bridge port                       |
| `AI_ENGINE_PORT`            | `8090`                 | AI engine FastAPI port                           |
| `LLM_PROVIDER`              | `openai`               | LLM provider (openai, azure_openai, anthropic)   |
| `LLM_MODEL`                 | `gpt-4`                | LLM model identifier                            |
| `LLM_API_KEY`               | --                     | API key for the LLM provider                    |
| `TELEMETRY_PORT`            | `8091`                 | Telemetry ingestion port                         |
| `KNOWLEDGE_GRAPH_PORT`      | `8081`                 | Knowledge graph API port                         |
| `POLICY_ENGINE_PORT`        | `8082`                 | Policy engine API port                           |
| `AZURE_SUBSCRIPTION_ID`     | --                     | Azure subscription for cloud adapter             |
| `AWS_REGION`                | `us-east-1`            | AWS region for cloud adapter                     |
| `GCP_PROJECT_ID`            | --                     | GCP project for cloud adapter                    |
| `LOG_LEVEL`                 | `info`                 | Logging level (debug, info, warn, error)         |
| `ENABLE_MOCK_MODE`          | `true`                 | Use mock cloud providers for local development   |

---

## API Endpoints

### Event Bus (`:8080`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| POST   | `/publish`             | Publish event to a topic             |
| POST   | `/subscribe`           | Subscribe to a topic via HTTP        |
| GET    | `/health`              | Health check                         |
| GET    | `/metrics`             | Prometheus metrics                   |

### AI Engine (`:8090`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| POST   | `/api/v1/analyze`      | Submit telemetry for AI analysis     |
| POST   | `/api/v1/plan`         | Generate remediation plan            |
| GET    | `/api/v1/anomalies`    | List detected anomalies              |
| GET    | `/api/v1/models`       | List available LLM models            |
| GET    | `/health`              | Health check                         |
| GET    | `/docs`                | Swagger UI                           |

### Knowledge Graph (`:8081`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| GET    | `/api/v1/resources`    | List all resources                   |
| GET    | `/api/v1/resources/:id`| Get resource by ID                   |
| POST   | `/api/v1/resources`    | Create or update a resource          |
| GET    | `/api/v1/graph`        | Get full graph topology              |
| GET    | `/health`              | Health check                         |

### Policy Engine (`:8082`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| POST   | `/api/v1/evaluate`     | Evaluate input against policies      |
| GET    | `/api/v1/policies`     | List loaded policies                 |
| POST   | `/api/v1/policies`     | Upload a new policy                  |
| GET    | `/health`              | Health check                         |

### Telemetry Ingestion (`:8091`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| POST   | `/api/v1/metrics`      | Ingest metrics data                  |
| POST   | `/api/v1/logs`         | Ingest log data                      |
| POST   | `/api/v1/traces`       | Ingest trace data                    |
| GET    | `/health`              | Health check                         |

### MCP Agents (`:8100-8103`)
| Method | Path                   | Description                          |
|--------|------------------------|--------------------------------------|
| GET    | `/api/v1/status`       | Agent status and current state       |
| GET    | `/api/v1/findings`     | List agent findings                  |
| POST   | `/api/v1/trigger`      | Manually trigger agent cycle         |
| GET    | `/health`              | Health check                         |

---

## Development

### Prerequisites

- **Go 1.22+** -- [Install Go](https://go.dev/dl/)
- **Python 3.12+** -- [Install Python](https://www.python.org/downloads/)
- **Docker & Docker Compose** -- [Install Docker](https://docs.docker.com/get-docker/)
- **Make** -- Available on most systems by default

### Building

```bash
# Build all Go services
make build-go

# Build all Python services
make build-python

# Build everything
make build

# Build Docker images
make docker-build
```

### Testing

```bash
# Run all Go tests with race detection
make test-go

# Run all Python tests with coverage
make test-python

# Run all tests
make test
```

### Linting

```bash
# Lint Go code with golangci-lint
make lint-go

# Lint Python code with ruff and mypy
make lint-python

# Lint everything
make lint
```

### Running Locally

```bash
# Start all services with docker-compose
docker-compose up -d

# Start with rebuild
docker-compose up -d --build

# View logs
docker-compose logs -f

# Stop all services
docker-compose down
```

---

## Deployment

### Local Development

The simplest way to run the platform is via Docker Compose:

```bash
./scripts/setup-local.sh
```

This script checks prerequisites, builds images, and starts all services. The platform will be available at:

- AI Engine API: http://localhost:8090/docs
- Event Bus: http://localhost:8080/health
- Telemetry: http://localhost:8091/health

### Kubernetes (Helm)

Deploy to any Kubernetes cluster using the included Helm chart:

```bash
# Add required Helm repos
helm repo add nats https://nats-io.github.io/k8s/helm/charts/
helm repo update

# Install the platform
helm install mcp-platform ./infrastructure/helm/mcp-platform \
  --namespace mcp-platform \
  --create-namespace \
  --values ./infrastructure/helm/mcp-platform/values-production.yaml

# Verify deployment
kubectl get pods -n mcp-platform
```

### Cloud (Terraform)

Deploy cloud infrastructure using the provided Terraform modules:

```bash
# Azure
cd infrastructure/terraform/azure
terraform init
terraform plan -var-file=terraform.tfvars
terraform apply

# AWS
cd infrastructure/terraform/aws
terraform init
terraform plan -var-file=terraform.tfvars
terraform apply

# GCP
cd infrastructure/terraform/gcp
terraform init
terraform plan -var-file=terraform.tfvars
terraform apply
```

Each Terraform module provisions:
- Kubernetes cluster (AKS/EKS/GKE)
- Container registry
- Networking (VPC/VNet, subnets, security groups)
- IAM roles and service accounts
- Monitoring and logging infrastructure

---

## Project Structure

```
mcp-agent-platform/
├── ai-engine/                        # Python - LLM integration & anomaly detection
│   ├── app/
│   │   ├── api/                      # FastAPI routes
│   │   ├── models/                   # AI/ML models
│   │   ├── services/                 # Business logic
│   │   └── main.py                   # Application entrypoint
│   ├── tests/
│   ├── Dockerfile
│   └── requirements.txt
├── cloud-adapters/                   # Go - Multi-cloud integrations
│   ├── common/                       # Shared adapter interfaces
│   ├── azure/                        # Azure Resource Manager adapter
│   ├── aws/                          # AWS SDK adapter
│   └── gcp/                          # GCP SDK adapter
├── devops-automation/                # Automation controllers
│   ├── terraform-controller/         # Go - Terraform lifecycle management
│   ├── argocd-controller/            # Go - GitOps deployment management
│   └── remediation-engine/           # Python - Remediation playbooks
├── infrastructure/                   # Infrastructure as Code
│   ├── helm/                         # Helm charts for Kubernetes
│   │   └── mcp-platform/
│   └── terraform/                    # Terraform modules
│       ├── azure/
│       ├── aws/
│       └── gcp/
├── mcp-agents/                       # Go - Autonomous OODA loop agents
│   ├── infra-agent/                  # Infrastructure monitoring
│   ├── cost-agent/                   # Cost optimization
│   ├── security-agent/               # Security scanning
│   └── deployment-agent/             # Deployment management
├── platform-core/                    # Go - Core platform services
│   ├── event-bus/                    # Embedded NATS with HTTP bridge
│   ├── agent-framework/             # Agent lifecycle & OODA loop
│   ├── knowledge-graph/             # In-memory resource graph
│   └── policy-engine/               # Embedded OPA engine
├── telemetry-ingestion/              # Python - Metrics, logs, traces
│   ├── app/
│   ├── tests/
│   ├── Dockerfile
│   └── requirements.txt
├── scripts/                          # Development & demo scripts
│   ├── setup-local.sh
│   ├── generate-mock-telemetry.sh
│   └── run-demo.sh
├── .github/workflows/                # CI/CD pipelines
│   ├── ci.yml
│   ├── docker-build.yml
│   ├── terraform-validate.yml
│   ├── helm-lint.yml
│   └── release.yml
├── docker-compose.yml                # Local development orchestration
├── go.work                           # Go workspace configuration
├── Makefile                          # Build, test, lint commands
├── .env.example                      # Environment variable template
├── LICENSE                           # Apache 2.0
├── README.md                         # This file
├── ARCHITECTURE.md                   # Deep-dive architecture guide
└── LINKEDIN_POST.md                  # Launch announcement post
```

---

## Contributing

We welcome contributions from the community. Here is how to get started:

1. **Fork** the repository and create your feature branch from `main`.
2. **Write tests** for any new functionality. Ensure all existing tests pass.
3. **Follow conventions** -- Go code should pass `golangci-lint`, Python code should pass `ruff` and `mypy`.
4. **Update documentation** if your changes affect APIs, configuration, or architecture.
5. **Submit a pull request** with a clear description of the changes and their motivation.

### Code of Conduct

This project adheres to the [Contributor Covenant Code of Conduct](https://www.contributor-covenant.org/version/2/1/code_of_conduct/). By participating, you are expected to uphold this code.

### Reporting Issues

Use [GitHub Issues](https://github.com/your-org/mcp-agent-platform/issues) to report bugs or request features. Include as much context as possible: logs, configuration, steps to reproduce.

---

## License

This project is licensed under the Apache License 2.0. See the [LICENSE](LICENSE) file for details.

```
Copyright 2024 MCP Agent Platform Contributors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
```

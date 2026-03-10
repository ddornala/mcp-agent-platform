# ============================================================================
# MCP Agent Platform - Makefile
# ============================================================================

SHELL := /bin/bash
.DEFAULT_GOAL := all

# Directories
ROOT_DIR       := $(shell pwd)
BIN_DIR        := $(ROOT_DIR)/bin
SCRIPTS_DIR    := $(ROOT_DIR)/scripts
INFRA_DIR      := $(ROOT_DIR)/infrastructure
HELM_DIR       := $(INFRA_DIR)/helm-charts

# Tools
GO             := go
PYTHON         := python3
PIP            := pip3
DOCKER_COMPOSE := docker compose
GOLANGCI_LINT  := golangci-lint
RUFF           := ruff
MYPY           := mypy
PYTEST         := pytest
HELM           := helm
TERRAFORM      := terraform

# Go module directories
GO_MODULES := \
	platform-core/event-bus \
	platform-core/agent-framework \
	platform-core/knowledge-graph \
	platform-core/policy-engine \
	mcp-agents/infra-agent \
	mcp-agents/cost-agent \
	mcp-agents/security-agent \
	mcp-agents/deployment-agent \
	cloud-adapters/common \
	cloud-adapters/azure-adapter \
	cloud-adapters/aws-adapter \
	cloud-adapters/gcp-adapter \
	devops-automation/terraform-controller \
	devops-automation/argocd-controller

# Python service directories
PYTHON_SERVICES := \
	ai-engine \
	telemetry-ingestion

# Docker image names
DOCKER_IMAGES := \
	event-bus \
	agent-framework \
	infra-agent \
	cost-agent \
	security-agent \
	deployment-agent \
	ai-engine \
	telemetry-ingestion

# Terraform module directories
TF_MODULES := $(wildcard $(INFRA_DIR)/terraform/*)

# ============================================================================
# Primary Targets
# ============================================================================

.PHONY: all
all: build-go build-python ## Build all Go and Python services

# ============================================================================
# Build Targets
# ============================================================================

.PHONY: build-go
build-go: ## Build all Go services using go.work
	@echo "==> Building all Go modules..."
	@mkdir -p $(BIN_DIR)
	@for mod in $(GO_MODULES); do \
		echo "  -> Building $$mod"; \
		(cd $(ROOT_DIR)/$$mod && $(GO) build ./...) || exit 1; \
	done
	@echo "==> Go build complete."

.PHONY: build-python
build-python: ## Install Python dependencies for all services
	@echo "==> Installing Python dependencies..."
	@for svc in $(PYTHON_SERVICES); do \
		if [ -f "$(ROOT_DIR)/$$svc/requirements.txt" ]; then \
			echo "  -> Installing dependencies for $$svc"; \
			$(PIP) install -r "$(ROOT_DIR)/$$svc/requirements.txt" --quiet; \
		fi; \
	done
	@echo "==> Python dependencies installed."

# ============================================================================
# Test Targets
# ============================================================================

.PHONY: test-go
test-go: ## Run Go tests across all modules
	@echo "==> Running Go tests..."
	@for mod in $(GO_MODULES); do \
		echo "  -> Testing $$mod"; \
		(cd $(ROOT_DIR)/$$mod && $(GO) test -race -coverprofile=coverage.out ./...) || exit 1; \
	done
	@echo "==> Go tests complete."

.PHONY: test-python
test-python: ## Run Python tests with pytest
	@echo "==> Running Python tests..."
	@for svc in $(PYTHON_SERVICES); do \
		if [ -d "$(ROOT_DIR)/$$svc/tests" ]; then \
			echo "  -> Testing $$svc"; \
			(cd $(ROOT_DIR)/$$svc && $(PYTEST) tests/ -v --tb=short) || exit 1; \
		fi; \
	done
	@echo "==> Python tests complete."

# ============================================================================
# Lint Targets
# ============================================================================

.PHONY: lint-go
lint-go: ## Run golangci-lint on all Go modules
	@echo "==> Linting Go code..."
	@for mod in $(GO_MODULES); do \
		echo "  -> Linting $$mod"; \
		(cd $(ROOT_DIR)/$$mod && $(GOLANGCI_LINT) run ./...) || exit 1; \
	done
	@echo "==> Go linting complete."

.PHONY: lint-python
lint-python: ## Run ruff and mypy on Python services
	@echo "==> Linting Python code with ruff..."
	@for svc in $(PYTHON_SERVICES); do \
		echo "  -> Linting $$svc with ruff"; \
		$(RUFF) check "$(ROOT_DIR)/$$svc" || exit 1; \
	done
	@echo "==> Running mypy type checks..."
	@for svc in $(PYTHON_SERVICES); do \
		echo "  -> Type-checking $$svc with mypy"; \
		$(MYPY) "$(ROOT_DIR)/$$svc" --ignore-missing-imports || exit 1; \
	done
	@echo "==> Python linting complete."

# ============================================================================
# Docker Targets
# ============================================================================

.PHONY: docker-build
docker-build: ## Build all Docker images
	@echo "==> Building Docker images..."
	$(DOCKER_COMPOSE) build
	@echo "==> Docker images built."

.PHONY: docker-up
docker-up: ## Start all services with Docker Compose
	@echo "==> Starting services..."
	$(DOCKER_COMPOSE) up -d
	@echo "==> Services started. Run 'make docker-down' to stop."

.PHONY: docker-down
docker-down: ## Stop all Docker Compose services
	@echo "==> Stopping services..."
	$(DOCKER_COMPOSE) down
	@echo "==> Services stopped."

# ============================================================================
# Infrastructure Targets
# ============================================================================

.PHONY: helm-lint
helm-lint: ## Lint all Helm charts
	@echo "==> Linting Helm charts..."
	@if [ -d "$(HELM_DIR)" ]; then \
		for chart in $(HELM_DIR)/*/; do \
			if [ -f "$$chart/Chart.yaml" ]; then \
				echo "  -> Linting $$(basename $$chart)"; \
				$(HELM) lint "$$chart" || exit 1; \
			fi; \
		done; \
	else \
		echo "  -> No Helm charts directory found at $(HELM_DIR), skipping."; \
	fi
	@echo "==> Helm linting complete."

.PHONY: terraform-validate
terraform-validate: ## Validate all Terraform modules
	@echo "==> Validating Terraform modules..."
	@if [ -d "$(INFRA_DIR)/terraform" ]; then \
		for tfmod in $(INFRA_DIR)/terraform/*/; do \
			if [ -f "$$tfmod/main.tf" ] || [ -f "$$tfmod/versions.tf" ]; then \
				echo "  -> Validating $$(basename $$tfmod)"; \
				(cd "$$tfmod" && $(TERRAFORM) init -backend=false -input=false > /dev/null 2>&1 && $(TERRAFORM) validate) || exit 1; \
			fi; \
		done; \
	else \
		echo "  -> No Terraform directory found at $(INFRA_DIR)/terraform, skipping."; \
	fi
	@echo "==> Terraform validation complete."

# ============================================================================
# Utility Targets
# ============================================================================

.PHONY: clean
clean: ## Clean build artifacts
	@echo "==> Cleaning build artifacts..."
	@rm -rf $(BIN_DIR)
	@for mod in $(GO_MODULES); do \
		rm -f "$(ROOT_DIR)/$$mod/coverage.out"; \
	done
	@find $(ROOT_DIR) -type d -name "__pycache__" -exec rm -rf {} + 2>/dev/null || true
	@find $(ROOT_DIR) -type d -name ".pytest_cache" -exec rm -rf {} + 2>/dev/null || true
	@find $(ROOT_DIR) -type d -name ".mypy_cache" -exec rm -rf {} + 2>/dev/null || true
	@find $(ROOT_DIR) -type d -name ".ruff_cache" -exec rm -rf {} + 2>/dev/null || true
	@find $(ROOT_DIR) -type d -name "*.egg-info" -exec rm -rf {} + 2>/dev/null || true
	@echo "==> Clean complete."

.PHONY: generate-mocks
generate-mocks: ## Generate mock telemetry data for development
	@echo "==> Generating mock telemetry data..."
	@if [ -f "$(SCRIPTS_DIR)/generate_mock_data.py" ]; then \
		$(PYTHON) $(SCRIPTS_DIR)/generate_mock_data.py; \
	elif [ -f "$(SCRIPTS_DIR)/generate-mock-data.sh" ]; then \
		bash $(SCRIPTS_DIR)/generate-mock-data.sh; \
	else \
		echo "  -> No mock data generation script found in $(SCRIPTS_DIR)."; \
		exit 1; \
	fi
	@echo "==> Mock data generated."

.PHONY: demo
demo: ## Run the platform demo
	@echo "==> Running MCP Agent Platform demo..."
	@if [ -f "$(SCRIPTS_DIR)/demo.sh" ]; then \
		bash $(SCRIPTS_DIR)/demo.sh; \
	elif [ -f "$(SCRIPTS_DIR)/demo.py" ]; then \
		$(PYTHON) $(SCRIPTS_DIR)/demo.py; \
	else \
		echo "  -> No demo script found in $(SCRIPTS_DIR)."; \
		exit 1; \
	fi

# ============================================================================
# Help
# ============================================================================

.PHONY: help
help: ## Show this help message
	@echo "MCP Agent Platform - Available Targets:"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'
	@echo ""

# ==============================================================================
# MCP Agent Platform - Azure Infrastructure
# ==============================================================================
# This module provisions the core Azure infrastructure for the MCP Agent Platform:
#   - Resource Group
#   - Azure Kubernetes Service (AKS) cluster
#   - Azure Container Registry (ACR)
#   - Azure Monitor workspace for observability
# ==============================================================================

# ------------------------------------------------------------------------------
# Resource Group
# ------------------------------------------------------------------------------
resource "azurerm_resource_group" "mcp" {
  name     = var.resource_group_name
  location = var.location

  tags = local.common_tags
}

# ------------------------------------------------------------------------------
# Azure Kubernetes Service (AKS)
# ------------------------------------------------------------------------------
resource "azurerm_kubernetes_cluster" "mcp" {
  name                = var.cluster_name
  location            = azurerm_resource_group.mcp.location
  resource_group_name = azurerm_resource_group.mcp.name
  dns_prefix          = var.cluster_name
  kubernetes_version  = var.kubernetes_version

  default_node_pool {
    name                = "default"
    node_count          = var.node_count
    vm_size             = var.node_vm_size
    os_disk_size_gb     = 50
    enable_auto_scaling = var.enable_auto_scaling
    min_count           = var.enable_auto_scaling ? var.node_min_count : null
    max_count           = var.enable_auto_scaling ? var.node_max_count : null

    tags = local.common_tags
  }

  identity {
    type = "SystemAssigned"
  }

  # Enable Azure Monitor for containers
  oms_agent {
    log_analytics_workspace_id = azurerm_log_analytics_workspace.mcp.id
  }

  # Network configuration
  network_profile {
    network_plugin    = "azure"
    network_policy    = "calico"
    load_balancer_sku = "standard"
  }

  tags = local.common_tags
}

# ------------------------------------------------------------------------------
# Azure Container Registry (ACR)
# ------------------------------------------------------------------------------
resource "azurerm_container_registry" "mcp" {
  name                = var.acr_name
  resource_group_name = azurerm_resource_group.mcp.name
  location            = azurerm_resource_group.mcp.location
  sku                 = var.acr_sku
  admin_enabled       = false

  tags = local.common_tags
}

# Grant AKS pull access to ACR
resource "azurerm_role_assignment" "aks_acr_pull" {
  principal_id                     = azurerm_kubernetes_cluster.mcp.kubelet_identity[0].object_id
  role_definition_name             = "AcrPull"
  scope                            = azurerm_container_registry.mcp.id
  skip_service_principal_aad_check = true
}

# ------------------------------------------------------------------------------
# Azure Monitor / Log Analytics Workspace
# ------------------------------------------------------------------------------
resource "azurerm_log_analytics_workspace" "mcp" {
  name                = "${var.cluster_name}-logs"
  location            = azurerm_resource_group.mcp.location
  resource_group_name = azurerm_resource_group.mcp.name
  sku                 = "PerGB2018"
  retention_in_days   = var.log_retention_days

  tags = local.common_tags
}

resource "azurerm_log_analytics_solution" "mcp_containers" {
  solution_name         = "ContainerInsights"
  location              = azurerm_resource_group.mcp.location
  resource_group_name   = azurerm_resource_group.mcp.name
  workspace_resource_id = azurerm_log_analytics_workspace.mcp.id
  workspace_name        = azurerm_log_analytics_workspace.mcp.name

  plan {
    publisher = "Microsoft"
    product   = "OMSGallery/ContainerInsights"
  }
}

# ------------------------------------------------------------------------------
# Local values
# ------------------------------------------------------------------------------
locals {
  common_tags = {
    Project     = "mcp-agent-platform"
    Environment = var.environment
    ManagedBy   = "terraform"
  }
}

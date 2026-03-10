# ==============================================================================
# MCP Agent Platform - Azure Outputs
# ==============================================================================

output "cluster_id" {
  description = "The ID of the AKS cluster"
  value       = azurerm_kubernetes_cluster.mcp.id
}

output "cluster_endpoint" {
  description = "The endpoint for the AKS cluster API server"
  value       = azurerm_kubernetes_cluster.mcp.fqdn
}

output "acr_login_server" {
  description = "The login server URL for the Azure Container Registry"
  value       = azurerm_container_registry.mcp.login_server
}

output "resource_group_id" {
  description = "The ID of the Azure Resource Group"
  value       = azurerm_resource_group.mcp.id
}

output "kube_config" {
  description = "The kubeconfig for connecting to the AKS cluster"
  value       = azurerm_kubernetes_cluster.mcp.kube_config_raw
  sensitive   = true
}

output "cluster_identity" {
  description = "The managed identity of the AKS cluster"
  value       = azurerm_kubernetes_cluster.mcp.identity[0].principal_id
}

output "log_analytics_workspace_id" {
  description = "The ID of the Log Analytics workspace"
  value       = azurerm_log_analytics_workspace.mcp.id
}

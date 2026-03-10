# ==============================================================================
# MCP Agent Platform - GCP Outputs
# ==============================================================================

output "cluster_id" {
  description = "The ID of the GKE cluster"
  value       = google_container_cluster.mcp.id
}

output "cluster_endpoint" {
  description = "The endpoint for the GKE cluster API server"
  value       = google_container_cluster.mcp.endpoint
}

output "cluster_ca_certificate" {
  description = "The CA certificate for the GKE cluster"
  value       = google_container_cluster.mcp.master_auth[0].cluster_ca_certificate
  sensitive   = true
}

output "artifact_registry_url" {
  description = "The URL of the Artifact Registry repository"
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.mcp.repository_id}"
}

output "vpc_id" {
  description = "The ID of the VPC network"
  value       = google_compute_network.mcp.id
}

output "subnet_id" {
  description = "The ID of the primary subnet"
  value       = google_compute_subnetwork.mcp.id
}

output "workload_identity_pool" {
  description = "The Workload Identity pool for the cluster"
  value       = "${var.project_id}.svc.id.goog"
}

# ==============================================================================
# MCP Agent Platform - GCP Provider Configuration
# ==============================================================================

provider "google" {
  project = var.project_id
  region  = var.region
}

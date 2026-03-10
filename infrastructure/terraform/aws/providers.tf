# ==============================================================================
# MCP Agent Platform - AWS Provider Configuration
# ==============================================================================

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project     = "mcp-agent-platform"
      Environment = var.environment
      ManagedBy   = "terraform"
    }
  }
}

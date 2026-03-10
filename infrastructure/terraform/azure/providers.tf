# ==============================================================================
# MCP Agent Platform - Azure Provider Configuration
# ==============================================================================

provider "azurerm" {
  features {
    # Graceful handling of resource group deletion
    resource_group {
      prevent_deletion_if_contains_resources = true
    }

    # Key Vault soft-delete and purge protection defaults
    key_vault {
      purge_soft_delete_on_destroy    = false
      recover_soft_deleted_key_vaults = true
    }

    # Prevent accidental log analytics workspace deletion
    log_analytics_workspace {
      permanently_delete_on_destroy = false
    }
  }
}

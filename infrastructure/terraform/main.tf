locals {
  deployment_inventory = {
    application     = "personal-finance"
    environment     = var.environment
    host            = var.host
    region          = var.region
    data_volume_gib = var.data_volume_gib
    topology        = "single-vps-docker-compose"
  }
}

output "deployment_inventory" {
  description = "Reviewed metadata for the externally provisioned low-cost host."
  value       = local.deployment_inventory
}

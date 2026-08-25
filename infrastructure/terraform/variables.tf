variable "environment" {
  description = "Deployment environment label."
  type        = string
  default     = "production"

  validation {
    condition     = contains(["staging", "production"], var.environment)
    error_message = "environment must be staging or production."
  }
}

variable "host" {
  description = "Already-provisioned VPS hostname or IP; Terraform does not create it."
  type        = string

  validation {
    condition     = length(trimspace(var.host)) > 0
    error_message = "host must not be empty."
  }
}

variable "region" {
  description = "Human-readable hosting region used in the deployment inventory."
  type        = string
}

variable "data_volume_gib" {
  description = "Planned encrypted persistent volume size; informational only."
  type        = number
  default     = 40

  validation {
    condition     = var.data_volume_gib >= 20
    error_message = "data_volume_gib must be at least 20 GiB."
  }
}

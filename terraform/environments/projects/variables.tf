variable "default_region" {
  description = "Default GCP region for the provider."
  type        = string
  default     = "asia-northeast1"
}

variable "billing_account" {
  description = "GCP Billing Account ID linked to provisioned projects (e.g. \"012345-6789AB-CDEF01\")."
  type        = string
}

variable "catalog_path" {
  description = "Path to projects/catalog.json containing project definitions."
  type        = string
  default     = "../../../projects/catalog.json"
}

variable "use_remote_state" {
  description = "Whether to read folder_ids from the org environment GCS remote state instead of var.folder_ids."
  type        = bool
  default     = false
}

variable "org_state_bucket" {
  description = "GCS bucket storing the org environment Terraform state (required when use_remote_state is true)."
  type        = string
  default     = ""
}

variable "org_state_prefix" {
  description = "GCS prefix for the org environment Terraform state."
  type        = string
  default     = "terraform/environments/org"
}

variable "folder_ids" {
  description = "Map of folder_key to numeric GCP folder ID (used when use_remote_state is false)."
  type        = map(string)
  default     = {}
}

variable "environment_tag_value_ids" {
  description = "Optional map of environment keys (prod, stg, dev, test, sandbox) to GCP Resource Manager Tag Value IDs (tagValues/<id>) when use_remote_state is false."
  type        = map(string)
  default     = {}
}

variable "deletion_policy" {
  description = "Deletion policy applied to projects when removed from active management (DELETE, PREVENT, or ABANDON). Defaults to DELETE (GCP retains deleted projects for up to 30 days for recovery)."
  type        = string
  default     = "DELETE"

  validation {
    condition     = contains(["PREVENT", "DELETE", "ABANDON"], var.deletion_policy)
    error_message = "deletion_policy must be one of PREVENT, DELETE, or ABANDON."
  }
}

variable "owner_role" {
  description = "Default IAM role granted to each project's owner_email."
  type        = string
  default     = "roles/editor"
}

variable "requester_role" {
  description = "Default IAM role granted to each project's requester_email (when different from owner_email)."
  type        = string
  default     = "roles/viewer"
}

variable "baseline_apis" {
  description = "Baseline GCP APIs enabled on every provisioned project."
  type        = list(string)
  default = [
    "cloudresourcemanager.googleapis.com",
    "serviceusage.googleapis.com",
    "logging.googleapis.com",
    "monitoring.googleapis.com",
  ]
}

variable "enable_budget_alert" {
  description = "Whether to create Cloud Billing monthly budgets for projects with monthly_budget_jpy > 0."
  type        = bool
  default     = true
}

variable "budget_alert_thresholds" {
  description = "List of actual spend budget threshold ratios for alerts (CURRENT_SPEND)."
  type        = list(number)
  default     = [0.5, 0.8, 1.0]
}

variable "budget_forecasted_thresholds" {
  description = "List of forecasted end-of-month budget threshold ratios for alerts (FORECASTED_SPEND)."
  type        = list(number)
  default     = [1.0]
}

variable "budget_notification_channels" {
  description = "Optional Cloud Monitoring notification channels for billing budget alerts."
  type        = list(string)
  default     = []
}

variable "budget_pubsub_topic" {
  description = "Optional Pub/Sub topic for billing budget alert notifications."
  type        = string
  default     = null
}

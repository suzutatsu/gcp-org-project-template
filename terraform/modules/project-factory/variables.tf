variable "project_id" {
  description = "Globally unique GCP project ID (6-30 lowercase letters, digits, or hyphens)."
  type        = string

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id must be 6-30 characters, start with a lowercase letter, and contain only lowercase letters, digits, and hyphens."
  }
}

variable "project_name" {
  description = "Human-readable display name of the GCP project."
  type        = string
}

variable "folder_id" {
  description = "Numeric GCP Folder ID where the project will be placed."
  type        = string
}

variable "billing_account" {
  description = "GCP Billing Account ID (e.g. \"012345-6789AB-CDEF01\")."
  type        = string
}

variable "environment" {
  description = "Environment identifier (e.g. dev, stg, prod, sandbox)."
  type        = string
}

variable "department" {
  description = "Owning department name."
  type        = string
}

variable "cost_center" {
  description = "Cost center code for chargeback/showback (e.g. CC-1001)."
  type        = string
}

variable "review_date" {
  description = "Next periodic inventory review date in YYYY-MM-DD format."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{4}-[0-9]{2}-[0-9]{2}$", var.review_date))
    error_message = "review_date must be formatted as YYYY-MM-DD."
  }
}

variable "owner_email" {
  description = "Primary project owner email address."
  type        = string
}

variable "requester_email" {
  description = "Project requester email address (optional; granted requester_role if different from owner_email)."
  type        = string
  default     = ""
}

variable "owner_role" {
  description = "IAM role granted to the project owner."
  type        = string
  default     = "roles/editor"
}

variable "requester_role" {
  description = "IAM role granted to the project requester."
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

variable "apis" {
  description = "Additional GCP APIs requested for this project."
  type        = list(string)
  default     = []
}

variable "deletion_policy" {
  description = "Deletion policy for the GCP project (DELETE, PREVENT, or ABANDON). Defaults to DELETE (GCP retains deleted projects for up to 30 days for recovery)."
  type        = string
  default     = "DELETE"

  validation {
    condition     = contains(["PREVENT", "DELETE", "ABANDON"], var.deletion_policy)
    error_message = "deletion_policy must be one of PREVENT, DELETE, or ABANDON."
  }
}

variable "extra_labels" {
  description = "Optional additional labels to attach to the GCP project."
  type        = map(string)
  default     = {}
}

variable "enable_budget_alert" {
  description = "Whether to create a Cloud Billing monthly budget alert when monthly_budget_jpy > 0."
  type        = bool
  default     = true
}

variable "monthly_budget_jpy" {
  description = "Monthly budget amount in JPY. Set to 0 to skip creating a budget alert."
  type        = number
  default     = 0
}

variable "budget_alert_thresholds" {
  description = "List of actual spend budget threshold ratios (CURRENT_SPEND, e.g. [0.5, 0.8, 1.0])."
  type        = list(number)
  default     = [0.5, 0.8, 1.0]
}

variable "budget_forecasted_thresholds" {
  description = "List of forecasted end-of-month budget threshold ratios (FORECASTED_SPEND, e.g. [1.0])."
  type        = list(number)
  default     = [1.0]
}

variable "budget_notification_channels" {
  description = "Optional Cloud Monitoring notification channel resource names for budget alerts."
  type        = list(string)
  default     = []
}

variable "budget_pubsub_topic" {
  description = "Optional Pub/Sub topic resource name for programmatic budget alert notifications."
  type        = string
  default     = null
}

variable "org_policy_overrides" {
  description = "Explicitly approved per-project organization policy exceptions."
  type = object({
    allow_external_ip      = optional(bool, false)
    allow_sa_key_creation  = optional(bool, false)
    allow_public_cloud_run = optional(bool, false)
  })
  default = {
    allow_external_ip      = false
    allow_sa_key_creation  = false
    allow_public_cloud_run = false
  }
}

variable "environment_tag_value_id" {
  description = "Optional GCP Resource Manager Tag Value ID (tagValues/<id>) for the organization-level environment tag."
  type        = string
  default     = null
}

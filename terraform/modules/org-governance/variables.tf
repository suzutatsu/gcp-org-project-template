variable "org_id" {
  description = "Numeric GCP Organization ID (e.g. \"123456789012\")."
  type        = string

  validation {
    condition     = can(regex("^[0-9]+$", var.org_id))
    error_message = "org_id must be a numeric GCP Organization ID."
  }
}

variable "essential_contacts" {
  description = "Map of email address to Essential Contacts subscription settings (free). Supported categories include ALL, SUSPENSION, SECURITY, TECHNICAL, BILLING, LEGAL, PRODUCT_UPDATES."
  type = map(object({
    notification_category_subscriptions = list(string)
    language_tag                        = optional(string, "ja")
  }))
  default = {}
}

variable "audit_log_services" {
  description = "Map of GCP service names to Data Access Audit Log types (e.g. ADMIN_READ, DATA_WRITE) to enable at the organization level. Keep scoped to high-sensitivity services (e.g. secretmanager, cloudkms, iam) to avoid log ingestion cost spikes."
  type        = map(list(string))
  default     = {}
}

variable "org_log_sink_name" {
  description = "Name of the optional organization-level aggregated Cloud Logging sink."
  type        = string
  default     = "org-audit-log-sink"
}

variable "org_log_sink_destination" {
  description = "Optional destination URI for the organization-level Cloud Logging sink (e.g. storage.googleapis.com/<bucket>, bigquery.googleapis.com/projects/<id>/datasets/<ds>, or logging.googleapis.com/projects/<id>/locations/global/buckets/<bucket>). Leave null to skip."
  type        = string
  default     = null
}

variable "org_log_sink_filter" {
  description = "Cloud Logging filter for the organization-level aggregated sink. Defaults to Admin Activity, System Event, and Policy Denied audit logs."
  type        = string
  default     = "logName:\"logs/cloudaudit.googleapis.com%2Factivity\" OR logName:\"logs/cloudaudit.googleapis.com%2Fsystem_event\" OR logName:\"logs/cloudaudit.googleapis.com%2Fpolicy\""
}

variable "org_id" {
  description = "Numeric GCP Organization ID (e.g. \"123456789012\")."
  type        = string

  validation {
    condition     = can(regex("^[0-9]+$", var.org_id))
    error_message = "org_id must be a numeric GCP Organization ID."
  }
}

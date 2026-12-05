variable "org_id" {
  description = "Numeric GCP Organization ID (e.g. \"123456789012\")."
  type        = string
}

variable "default_region" {
  description = "Default GCP region for the provider."
  type        = string
  default     = "asia-northeast1"
}

variable "catalog_path" {
  description = "Path to projects/catalog.json containing folder definitions."
  type        = string
  default     = "../../../projects/catalog.json"
}

variable "extra_folders" {
  description = "Optional additional folders to create outside projects/catalog.json."
  type = map(object({
    display_name = string
    description  = optional(string, "")
  }))
  default = {}
}

variable "folder_deletion_protection" {
  description = "Prevent accidental folder deletion via Terraform."
  type        = bool
  default     = true
}

variable "disabled_default_boolean_constraints" {
  description = "List of default boolean organization policy constraints to skip."
  type        = list(string)
  default     = []
}

variable "additional_boolean_constraints" {
  description = "Additional boolean organization policy constraints to enforce."
  type        = list(string)
  default     = []
}

variable "deny_vm_external_ip" {
  description = "Whether to deny VM external IP addresses across the organization by default."
  type        = bool
  default     = true
}

variable "allowed_customer_ids" {
  description = "List of allowed Cloud Identity / Google Workspace customer IDs for iam.allowedPolicyMemberDomains."
  type        = list(string)
  default     = []
}

variable "allowed_resource_locations" {
  description = "List of allowed GCP resource locations for gcp.resourceLocations. Defaults to [\"in:jp-locations\"]; global resources are automatically permitted by GCP without specifying \"global\". Set to [] to skip."
  type        = list(string)
  default     = ["in:jp-locations"]
}

variable "allowed_contact_domains" {
  description = "List of allowed email domains (e.g. [\"@example.com\"]) for essentialcontacts.allowedContactDomains."
  type        = list(string)
  default     = []
}

variable "custom_constraints" {
  description = "Optional custom Org Policy v2 constraints to create and enforce at the organization level."
  type = map(object({
    display_name   = string
    description    = string
    action_type    = string
    condition      = string
    method_types   = list(string)
    resource_types = list(string)
  }))
  default = {}
}

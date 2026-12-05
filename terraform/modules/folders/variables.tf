variable "org_id" {
  description = "Numeric GCP Organization ID under which folders are created (used when parent is not explicitly set)."
  type        = string

  validation {
    condition     = can(regex("^[0-9]+$", var.org_id))
    error_message = "org_id must be a numeric GCP Organization ID."
  }
}

variable "parent" {
  description = "Optional parent resource name (e.g. \"organizations/123456789012\" or \"folders/987654321\"). Defaults to \"organizations/<org_id>\"."
  type        = string
  default     = null
}

variable "folders" {
  description = "Map of folders to create, keyed by folder_key from projects/catalog.json."
  type = map(object({
    display_name = string
    description  = optional(string, "")
  }))
  default = {}
}

variable "extra_folders" {
  description = "Optional map of additional folders to create outside projects/catalog.json."
  type = map(object({
    display_name = string
    description  = optional(string, "")
  }))
  default = {}
}

variable "deletion_protection" {
  description = "Prevent accidental folder deletion via Terraform."
  type        = bool
  default     = true
}

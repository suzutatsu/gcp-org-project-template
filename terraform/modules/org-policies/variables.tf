variable "org_id" {
  description = "Numeric GCP Organization ID (e.g. \"123456789012\")."
  type        = string

  validation {
    condition     = can(regex("^[0-9]+$", var.org_id))
    error_message = "org_id must be a numeric GCP Organization ID."
  }
}

variable "disabled_default_boolean_constraints" {
  description = "List of default boolean organization policy constraint names to skip enforcing at the organization level."
  type        = list(string)
  default     = []
}

variable "additional_boolean_constraints" {
  description = "Additional boolean organization policy constraint names to enforce at the organization level."
  type        = list(string)
  default     = []
}

variable "deny_vm_external_ip" {
  description = "Whether to deny external IP addresses on all Compute Engine VMs by default (compute.vmExternalIpAccess)."
  type        = bool
  default     = true
}

variable "allowed_customer_ids" {
  description = "List of Google Workspace / Cloud Identity customer IDs (e.g. [\"C01234567\"]) allowed in IAM policies (iam.allowedPolicyMemberDomains). Leave empty to skip."
  type        = list(string)
  default     = []
}

variable "allowed_resource_locations" {
  description = "List of allowed GCP resource locations or value groups for gcp.resourceLocations. Defaults to Japan locations ([\"in:jp-locations\"]); GCP automatically permits global resources (e.g. IAM, Cloud DNS, Global LB) without specifying \"global\". Set to [] to skip."
  type        = list(string)
  default     = ["in:jp-locations"]
}

variable "allowed_contact_domains" {
  description = "List of allowed email domains (e.g. [\"@example.com\"]) for essentialcontacts.allowedContactDomains. Leave empty to skip."
  type        = list(string)
  default     = []
}

variable "allowed_cloud_run_ingress" {
  description = "List of allowed Cloud Run (and Cloud Functions Gen2) ingress values for run.allowedIngress. Defaults to internal and Cloud Load Balancing only (blocks direct public \"is:all\"). Set to [] to skip."
  type        = list(string)
  default     = ["is:internal", "is:internal-and-cloud-load-balancing"]
}

variable "allowed_cloudfunctions_ingress" {
  description = "List of allowed Cloud Functions Gen1 ingress values for cloudfunctions.allowedIngressSettings. Defaults to internal and GCLB only (blocks \"ALLOW_ALL\"). Set to [] to skip."
  type        = list(string)
  default     = ["is:ALLOW_INTERNAL_ONLY", "is:ALLOW_INTERNAL_AND_GCLB"]
}

variable "allowed_load_balancer_types" {
  description = "Optional list of allowed Cloud Load Balancer types (e.g. [\"in:INTERNAL\"]) for compute.restrictLoadBalancerCreationForTypes. Leave empty to skip."
  type        = list(string)
  default     = []
}

variable "custom_constraints" {
  description = "Map of custom Org Policy v2 constraints to create and enforce at the organization level."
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

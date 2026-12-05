variable "project_id" {
  description = "GCP project ID hosting the Admin UI Cloud Run service."
  type        = string
}

variable "region" {
  description = "GCP region for Cloud Run and Artifact Registry."
  type        = string
  default     = "asia-northeast1"
}

variable "enable_apis" {
  description = "Whether to enable required GCP APIs on the host project."
  type        = bool
  default     = true
}

variable "service_name" {
  description = "Name of the Cloud Run v2 service."
  type        = string
  default     = "gcp-project-admin-ui"
}

variable "artifact_registry_repository_id" {
  description = "Artifact Registry Docker repository ID."
  type        = string
  default     = "admin-ui"
}

variable "service_account_id" {
  description = "Account ID for the dedicated Cloud Run runtime service account."
  type        = string
  default     = "admin-ui-cloudrun"
}

variable "image_tag" {
  description = "Container image tag to deploy (or specify full image URI via var.image_override)."
  type        = string
  default     = "latest"
}

variable "image_override" {
  description = "Optional full container image URI overriding the Artifact Registry image path."
  type        = string
  default     = null
}

variable "github_repo" {
  description = "GitHub repository in \"owner/repo\" format."
  type        = string
}

variable "github_branch" {
  description = "Target GitHub base branch."
  type        = string
  default     = "main"
}

variable "github_token_secret_id" {
  description = "Secret Manager secret ID for GITHUB_TOKEN."
  type        = string
  default     = "admin-ui-github-token"
}

variable "enable_gemini_api_key_secret" {
  description = "Whether to create and mount the optional GEMINI_API_KEY secret."
  type        = bool
  default     = false
}

variable "gemini_api_key_secret_id" {
  description = "Secret Manager secret ID for GEMINI_API_KEY."
  type        = string
  default     = "admin-ui-gemini-api-key"
}

variable "ingress" {
  description = "Cloud Run ingress mode (INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER, INGRESS_TRAFFIC_INTERNAL_ONLY, or INGRESS_TRAFFIC_ALL)."
  type        = string
  default     = "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER"
}

variable "invoker_members" {
  description = "IAM members/groups allowed to invoke the Admin UI Cloud Run service (never allUsers)."
  type        = list(string)
  default     = []
}

variable "min_instances" {
  description = "Minimum number of Cloud Run instances."
  type        = number
  default     = 0
}

variable "max_instances" {
  description = "Maximum number of Cloud Run instances."
  type        = number
  default     = 3
}

variable "deletion_protection" {
  description = "Prevent accidental deletion of the Cloud Run service."
  type        = bool
  default     = true
}

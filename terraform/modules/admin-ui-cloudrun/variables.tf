variable "project_id" {
  description = "GCP project ID where the Admin UI Cloud Run service, Artifact Registry, and Secret Manager secrets will be hosted."
  type        = string
}

variable "region" {
  description = "GCP region for Cloud Run and Artifact Registry (e.g. asia-northeast1)."
  type        = string
  default     = "asia-northeast1"
}

variable "enable_apis" {
  description = "Whether to enable required GCP APIs (Cloud Run, Artifact Registry, Secret Manager, IAM) on the host project."
  type        = bool
  default     = true
}

variable "service_name" {
  description = "Name of the Cloud Run v2 service."
  type        = string
  default     = "gcp-project-admin-ui"
}

variable "artifact_registry_repository_id" {
  description = "Artifact Registry Docker repository ID for Admin UI container images."
  type        = string
  default     = "admin-ui"
}

variable "service_account_id" {
  description = "Account ID for the dedicated least-privilege Cloud Run runtime service account."
  type        = string
  default     = "admin-ui-cloudrun"
}

variable "image" {
  description = "Container image URI to deploy on Cloud Run (e.g. asia-northeast1-docker.pkg.dev/<project>/admin-ui/admin-ui:latest)."
  type        = string
}

variable "github_repo" {
  description = "GitHub repository in \"owner/repo\" format for reading/updating projects/catalog.json."
  type        = string

  validation {
    condition     = can(regex("^[^/]+/[^/]+$", var.github_repo))
    error_message = "github_repo must be formatted as \"owner/repo\"."
  }
}

variable "github_branch" {
  description = "Target GitHub base branch (e.g. main)."
  type        = string
  default     = "main"
}

variable "github_token_secret_id" {
  description = "Secret Manager secret ID storing the GitHub token (PAT or GitHub App token)."
  type        = string
  default     = "admin-ui-github-token"
}

variable "enable_gemini_api_key_secret" {
  description = "Whether to create and mount an optional Secret Manager secret for GEMINI_API_KEY."
  type        = bool
  default     = false
}

variable "gemini_api_key_secret_id" {
  description = "Secret Manager secret ID storing the optional Gemini API key."
  type        = string
  default     = "admin-ui-gemini-api-key"
}

variable "ingress" {
  description = "Cloud Run ingress setting. Defaults to INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER (use INGRESS_TRAFFIC_ALL only with IAM authentication)."
  type        = string
  default     = "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER"

  validation {
    condition = contains([
      "INGRESS_TRAFFIC_ALL",
      "INGRESS_TRAFFIC_INTERNAL_ONLY",
      "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER",
    ], var.ingress)
    error_message = "ingress must be one of INGRESS_TRAFFIC_ALL, INGRESS_TRAFFIC_INTERNAL_ONLY, or INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER."
  }
}

variable "invoker_members" {
  description = "List of IAM members/groups granted roles/run.invoker (e.g. [\"group:platform-admins@example.com\"]). Public access (allUsers / allAuthenticatedUsers) is forbidden."
  type        = list(string)
  default     = []

  validation {
    condition     = !contains(var.invoker_members, "allUsers") && !contains(var.invoker_members, "allAuthenticatedUsers")
    error_message = "invoker_members must never include allUsers or allAuthenticatedUsers."
  }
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

variable "cpu_limit" {
  description = "CPU limit per Cloud Run container instance."
  type        = string
  default     = "1"
}

variable "memory_limit" {
  description = "Memory limit per Cloud Run container instance."
  type        = string
  default     = "512Mi"
}

variable "deletion_protection" {
  description = "Prevent accidental deletion of the Cloud Run service."
  type        = bool
  default     = true
}

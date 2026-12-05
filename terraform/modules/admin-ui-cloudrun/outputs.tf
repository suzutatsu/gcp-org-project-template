output "service_name" {
  description = "Cloud Run v2 service name."
  value       = google_cloud_run_v2_service.admin_ui.name
}

output "service_uri" {
  description = "Cloud Run v2 service HTTPS URI."
  value       = google_cloud_run_v2_service.admin_ui.uri
}

output "service_account_email" {
  description = "Email of the dedicated Cloud Run runtime service account."
  value       = google_service_account.cloud_run.email
}

output "artifact_registry_repository" {
  description = "Artifact Registry Docker repository URL prefix."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.admin_ui.repository_id}"
}

output "github_token_secret_name" {
  description = "Full resource name of the GitHub token Secret Manager secret."
  value       = google_secret_manager_secret.github_token.name
}

output "gemini_api_key_secret_name" {
  description = "Full resource name of the optional Gemini API key Secret Manager secret, if enabled."
  value       = var.enable_gemini_api_key_secret ? google_secret_manager_secret.gemini_api_key[0].name : null
}

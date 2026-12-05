output "service_name" {
  description = "Cloud Run v2 service name."
  value       = module.admin_ui_cloudrun.service_name
}

output "service_uri" {
  description = "Cloud Run v2 service HTTPS URI."
  value       = module.admin_ui_cloudrun.service_uri
}

output "service_account_email" {
  description = "Email of the dedicated Cloud Run runtime service account."
  value       = module.admin_ui_cloudrun.service_account_email
}

output "artifact_registry_repository" {
  description = "Artifact Registry Docker repository URL prefix."
  value       = module.admin_ui_cloudrun.artifact_registry_repository
}

output "github_token_secret_name" {
  description = "Full resource name of the GitHub token Secret Manager secret."
  value       = module.admin_ui_cloudrun.github_token_secret_name
}

output "gemini_api_key_secret_name" {
  description = "Full resource name of the optional Gemini API key Secret Manager secret, if enabled."
  value       = module.admin_ui_cloudrun.gemini_api_key_secret_name
}

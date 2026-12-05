output "project_id" {
  description = "The GCP project ID."
  value       = google_project.this.project_id
}

output "project_number" {
  description = "The numeric GCP project number."
  value       = google_project.this.number
}

output "project_name" {
  description = "The display name of the GCP project."
  value       = google_project.this.name
}

output "enabled_apis" {
  description = "List of enabled GCP APIs on the project."
  value       = sort(keys(google_project_service.apis))
}

output "labels" {
  description = "Labels attached to the GCP project."
  value       = google_project.this.labels
}

output "budget_name" {
  description = "Resource name of the monthly billing budget, if created."
  value       = length(google_billing_budget.monthly) > 0 ? google_billing_budget.monthly[0].name : null
}

output "environment_tag_binding_id" {
  description = "Resource Manager tag binding ID for the environment tag, if bound."
  value       = length(google_tags_tag_binding.environment) > 0 ? google_tags_tag_binding.environment[0].id : null
}

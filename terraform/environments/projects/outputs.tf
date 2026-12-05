output "active_projects" {
  description = "Map of active GCP project IDs to their provisioned metadata."
  value = {
    for k, m in module.projects : k => {
      project_id                 = m.project_id
      project_number             = m.project_number
      project_name               = m.project_name
      enabled_apis               = m.enabled_apis
      labels                     = m.labels
      budget_name                = m.budget_name
      environment_tag_binding_id = m.environment_tag_binding_id
    }
  }
}

output "closed_project_ids" {
  description = "List of project IDs marked as closed in projects/catalog.json and excluded from active management."
  value       = local.closed_project_ids
}

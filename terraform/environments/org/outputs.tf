output "folder_ids" {
  description = "Map of folder keys to numeric GCP folder IDs (consumed by environments/projects)."
  value       = module.folders.folder_ids
}

output "folder_names" {
  description = "Map of folder keys to full GCP folder resource names."
  value       = module.folders.folder_names
}

output "enforced_boolean_policies" {
  description = "Map of enforced boolean organization policies."
  value       = module.org_policies.enforced_boolean_policies
}

output "list_policies" {
  description = "Map of active list organization policies."
  value       = module.org_policies.list_policies
}

output "custom_constraint_names" {
  description = "Map of custom organization policy constraint names."
  value       = module.org_policies.custom_constraint_names
}

output "environment_tag_key_id" {
  description = "Resource Manager Tag Key ID for the organization-level environment tag."
  value       = module.org_tags.environment_tag_key_id
}

output "environment_tag_value_ids" {
  description = "Map of environment keys (prod, stg, dev, test, sandbox) to Tag Value IDs (consumed by environments/projects)."
  value       = module.org_tags.environment_tag_value_ids
}

output "essential_contact_names" {
  description = "Map of registered Essential Contacts email addresses to their resource names."
  value       = module.org_governance.essential_contact_names
}

output "audit_log_services" {
  description = "List of GCP services configured with organization-level Data Access Audit Logs."
  value       = module.org_governance.audit_log_services
}

output "org_log_sink_writer_identity" {
  description = "Writer identity of the organization-level aggregated log sink, if created."
  value       = module.org_governance.org_log_sink_writer_identity
}

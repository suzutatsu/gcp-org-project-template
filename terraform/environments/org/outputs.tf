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

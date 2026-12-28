output "essential_contact_names" {
  description = "Map of registered Essential Contacts email addresses to their resource names."
  value       = { for k, v in google_essential_contacts_contact.this : k => v.name }
}

output "audit_log_services" {
  description = "List of GCP services configured with organization-level Data Access Audit Logs."
  value       = sort(keys(google_organization_iam_audit_config.this))
}

output "org_log_sink_writer_identity" {
  description = "Writer identity of the organization-level aggregated log sink (grant destination write permissions to this principal), if created."
  value       = length(google_logging_organization_sink.this) > 0 ? google_logging_organization_sink.this[0].writer_identity : null
}

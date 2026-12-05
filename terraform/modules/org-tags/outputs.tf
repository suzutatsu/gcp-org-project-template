output "environment_tag_key_id" {
  description = "Resource Manager Tag Key ID for the organization-level environment tag (tagKeys/<id>)."
  value       = google_tags_tag_key.environment.id
}

output "environment_tag_value_ids" {
  description = "Map of environment keys (prod, stg, dev, test, sandbox) to GCP Resource Manager Tag Value IDs (tagValues/<id>)."
  value = {
    prod    = google_tags_tag_value.environment["Production"].id
    stg     = google_tags_tag_value.environment["Staging"].id
    dev     = google_tags_tag_value.environment["Development"].id
    test    = google_tags_tag_value.environment["Test"].id
    sandbox = google_tags_tag_value.environment["Test"].id
  }
}

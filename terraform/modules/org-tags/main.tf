locals {
  environment_tag_values = {
    Production  = "Production environment (prod)"
    Staging     = "Staging environment (stg)"
    Development = "Development environment (dev)"
    Test        = "Test and Sandbox environment (test / sandbox)"
  }
}

resource "google_tags_tag_key" "environment" {
  parent      = "organizations/${var.org_id}"
  short_name  = "environment"
  description = "Standard GCP environment classification tag displayed as a badge in Google Cloud Console."
}

resource "google_tags_tag_value" "environment" {
  for_each = local.environment_tag_values

  parent      = google_tags_tag_key.environment.id
  short_name  = each.key
  description = each.value
}

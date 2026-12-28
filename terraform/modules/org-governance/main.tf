locals {
  parent              = "organizations/${var.org_id}"
  create_org_log_sink = var.org_log_sink_destination != null && var.org_log_sink_destination != ""
}

resource "google_essential_contacts_contact" "this" {
  for_each = var.essential_contacts

  parent                              = local.parent
  email                               = each.key
  language_tag                        = each.value.language_tag
  notification_category_subscriptions = each.value.notification_category_subscriptions
}

resource "google_organization_iam_audit_config" "this" {
  for_each = var.audit_log_services

  org_id  = var.org_id
  service = each.key

  dynamic "audit_log_config" {
    for_each = toset(each.value)
    content {
      log_type = audit_log_config.value
    }
  }
}

resource "google_logging_organization_sink" "this" {
  count = local.create_org_log_sink ? 1 : 0

  name             = var.org_log_sink_name
  org_id           = var.org_id
  destination      = var.org_log_sink_destination
  filter           = var.org_log_sink_filter
  include_children = true
}

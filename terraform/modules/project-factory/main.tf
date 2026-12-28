locals {
  sanitized_department  = substr(trim(lower(replace(var.department, "/[^a-zA-Z0-9_-]+/", "-")), "-_"), 0, 63)
  sanitized_environment = substr(trim(lower(replace(var.environment, "/[^a-zA-Z0-9_-]+/", "-")), "-_"), 0, 63)
  sanitized_cost_center = substr(trim(lower(replace(var.cost_center, "/[^a-zA-Z0-9_-]+/", "-")), "-_"), 0, 63)
  sanitized_review_date = substr(trim(lower(replace(var.review_date, "/[^a-zA-Z0-9_-]+/", "-")), "-_"), 0, 63)

  labels = merge(
    var.extra_labels,
    {
      department  = local.sanitized_department
      environment = local.sanitized_environment
      cost_center = local.sanitized_cost_center
      review_date = local.sanitized_review_date
      managed_by  = "terraform"
    }
  )

  enabled_apis = toset(distinct(concat(var.baseline_apis, var.apis)))

  create_requester_iam = var.requester_email != "" && lower(var.requester_email) != lower(var.owner_email)
  create_budget        = var.enable_budget_alert && var.monthly_budget_jpy > 0 && var.billing_account != ""
  has_budget_channels  = length(var.budget_notification_channels) > 0 || var.budget_pubsub_topic != null
}

resource "google_project" "this" {
  project_id          = var.project_id
  name                = var.project_name
  folder_id           = var.folder_id
  billing_account     = var.billing_account
  auto_create_network = false
  deletion_policy     = var.deletion_policy
  labels              = local.labels
}

resource "google_project_service" "apis" {
  for_each = local.enabled_apis

  project                    = google_project.this.project_id
  service                    = each.value
  disable_dependent_services = false
  disable_on_destroy         = false
}

resource "google_project_iam_member" "owner" {
  project = google_project.this.project_id
  role    = var.owner_role
  member  = "user:${var.owner_email}"
}

resource "google_project_iam_member" "requester" {
  count = local.create_requester_iam ? 1 : 0

  project = google_project.this.project_id
  role    = var.requester_role
  member  = "user:${var.requester_email}"
}

resource "google_billing_budget" "monthly" {
  count = local.create_budget ? 1 : 0

  billing_account = var.billing_account
  display_name    = "${var.project_id} Monthly Budget"

  budget_filter {
    projects        = ["projects/${google_project.this.number}"]
    calendar_period = "MONTH"
  }

  amount {
    specified_amount {
      currency_code = "JPY"
      units         = tostring(var.monthly_budget_jpy)
    }
  }

  dynamic "threshold_rules" {
    for_each = var.budget_alert_thresholds
    content {
      threshold_percent = threshold_rules.value
      spend_basis       = "CURRENT_SPEND"
    }
  }

  dynamic "threshold_rules" {
    for_each = var.budget_forecasted_thresholds
    content {
      threshold_percent = threshold_rules.value
      spend_basis       = "FORECASTED_SPEND"
    }
  }

  dynamic "all_updates_rule" {
    for_each = local.has_budget_channels ? [1] : []
    content {
      monitoring_notification_channels = var.budget_notification_channels
      pubsub_topic                     = var.budget_pubsub_topic
      disable_default_iam_recipients   = false
    }
  }
}

resource "google_org_policy_policy" "allow_external_ip" {
  count = coalesce(var.org_policy_overrides.allow_external_ip, false) ? 1 : 0

  name   = "projects/${google_project.this.project_id}/policies/compute.vmExternalIpAccess"
  parent = "projects/${google_project.this.project_id}"

  spec {
    inherit_from_parent = false
    rules {
      allow_all = "TRUE"
    }
  }
}

resource "google_org_policy_policy" "allow_sa_key_creation" {
  count = coalesce(var.org_policy_overrides.allow_sa_key_creation, false) ? 1 : 0

  name   = "projects/${google_project.this.project_id}/policies/iam.disableServiceAccountKeyCreation"
  parent = "projects/${google_project.this.project_id}"

  spec {
    inherit_from_parent = false
    rules {
      enforce = "FALSE"
    }
  }
}

resource "google_org_policy_policy" "allow_public_cloud_run" {
  count = coalesce(var.org_policy_overrides.allow_public_cloud_run, false) ? 1 : 0

  name   = "projects/${google_project.this.project_id}/policies/run.allowedIngress"
  parent = "projects/${google_project.this.project_id}"

  spec {
    inherit_from_parent = false
    rules {
      values {
        allowed_values = ["is:all", "is:internal", "is:internal-and-cloud-load-balancing"]
      }
    }
  }
}

resource "google_tags_tag_binding" "environment" {
  count = var.environment_tag_value_id != null && var.environment_tag_value_id != "" ? 1 : 0

  parent    = "//cloudresourcemanager.googleapis.com/projects/${google_project.this.number}"
  tag_value = var.environment_tag_value_id
}

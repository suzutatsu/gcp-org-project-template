data "terraform_remote_state" "org" {
  count   = var.use_remote_state ? 1 : 0
  backend = "gcs"

  config = {
    bucket = var.org_state_bucket
    prefix = var.org_state_prefix
  }
}

locals {
  catalog = jsondecode(file(var.catalog_path))

  # Provision projects in "active" or "pending_close" status (keep pending_close managed
  # until approval completes). Projects in "pending_approval", "closed", or "rejected" are
  # excluded so newly closed projects are decommissioned according to var.deletion_policy.
  active_projects = {
    for project in local.catalog.projects :
    project.project_id => project
    if contains(["active", "pending_close"], project.status)
  }

  closed_project_ids = [
    for project in local.catalog.projects :
    project.project_id
    if project.status == "closed"
  ]

  folder_ids                = var.use_remote_state ? data.terraform_remote_state.org[0].outputs.folder_ids : var.folder_ids
  environment_tag_value_ids = var.use_remote_state ? try(data.terraform_remote_state.org[0].outputs.environment_tag_value_ids, {}) : var.environment_tag_value_ids
}

module "projects" {
  source   = "../../modules/project-factory"
  for_each = local.active_projects

  project_id                   = each.value.project_id
  project_name                 = each.value.project_name
  folder_id                    = local.folder_ids[each.value.folder_key]
  billing_account              = var.billing_account
  environment                  = each.value.environment
  department                   = each.value.department
  cost_center                  = each.value.cost_center
  review_date                  = each.value.review_date
  owner_email                  = each.value.owner_email
  requester_email              = try(each.value.requester_email, "")
  owner_role                   = var.owner_role
  requester_role               = var.requester_role
  baseline_apis                = var.baseline_apis
  apis                         = try(each.value.apis, [])
  deletion_policy              = var.deletion_policy
  enable_budget_alert          = var.enable_budget_alert
  monthly_budget_jpy           = try(each.value.monthly_budget_jpy, 0)
  budget_alert_thresholds      = var.budget_alert_thresholds
  budget_forecasted_thresholds = var.budget_forecasted_thresholds
  budget_notification_channels = var.budget_notification_channels
  budget_pubsub_topic          = var.budget_pubsub_topic
  environment_tag_value_id     = lookup(local.environment_tag_value_ids, lower(each.value.environment), null)
  org_policy_overrides = {
    allow_external_ip      = try(each.value.org_policy_overrides.allow_external_ip, false)
    allow_sa_key_creation  = try(each.value.org_policy_overrides.allow_sa_key_creation, false)
    allow_public_cloud_run = try(each.value.org_policy_overrides.allow_public_cloud_run, false)
  }
}

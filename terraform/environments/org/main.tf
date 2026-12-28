locals {
  catalog = jsondecode(file(var.catalog_path))

  catalog_folders = {
    for folder in local.catalog.folders :
    folder.key => {
      display_name = folder.display_name
      description  = try(folder.description, "")
    }
  }
}

module "org_policies" {
  source = "../../modules/org-policies"

  org_id                               = var.org_id
  disabled_default_boolean_constraints = var.disabled_default_boolean_constraints
  additional_boolean_constraints       = var.additional_boolean_constraints
  deny_vm_external_ip                  = var.deny_vm_external_ip
  allowed_customer_ids                 = var.allowed_customer_ids
  allowed_resource_locations           = var.allowed_resource_locations
  allowed_contact_domains              = var.allowed_contact_domains
  allowed_cloud_run_ingress            = var.allowed_cloud_run_ingress
  allowed_cloudfunctions_ingress       = var.allowed_cloudfunctions_ingress
  allowed_load_balancer_types          = var.allowed_load_balancer_types
  custom_constraints                   = var.custom_constraints
}

module "folders" {
  source = "../../modules/folders"

  org_id              = var.org_id
  folders             = local.catalog_folders
  extra_folders       = var.extra_folders
  deletion_protection = var.folder_deletion_protection
}

module "org_tags" {
  source = "../../modules/org-tags"

  org_id = var.org_id
}

module "org_governance" {
  source = "../../modules/org-governance"

  org_id                   = var.org_id
  essential_contacts       = var.essential_contacts
  audit_log_services       = var.audit_log_services
  org_log_sink_name        = var.org_log_sink_name
  org_log_sink_destination = var.org_log_sink_destination
  org_log_sink_filter      = var.org_log_sink_filter
}

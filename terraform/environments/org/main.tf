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

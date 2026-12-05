locals {
  effective_parent = coalesce(var.parent, "organizations/${var.org_id}")
  all_folders      = merge(var.folders, var.extra_folders)
}

resource "google_folder" "this" {
  for_each = local.all_folders

  display_name        = each.value.display_name
  parent              = local.effective_parent
  deletion_protection = var.deletion_protection
}

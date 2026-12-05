locals {
  image = coalesce(
    var.image_override,
    "${var.region}-docker.pkg.dev/${var.project_id}/${var.artifact_registry_repository_id}/admin-ui:${var.image_tag}",
  )
}

module "admin_ui_cloudrun" {
  source = "../../modules/admin-ui-cloudrun"

  project_id                      = var.project_id
  region                          = var.region
  enable_apis                     = var.enable_apis
  service_name                    = var.service_name
  artifact_registry_repository_id = var.artifact_registry_repository_id
  service_account_id              = var.service_account_id
  image                           = local.image
  github_repo                     = var.github_repo
  github_branch                   = var.github_branch
  github_token_secret_id          = var.github_token_secret_id
  enable_gemini_api_key_secret    = var.enable_gemini_api_key_secret
  gemini_api_key_secret_id        = var.gemini_api_key_secret_id
  ingress                         = var.ingress
  invoker_members                 = var.invoker_members
  min_instances                   = var.min_instances
  max_instances                   = var.max_instances
  deletion_protection             = var.deletion_protection
}

output "folder_ids" {
  description = "Map of folder keys to numeric GCP folder IDs."
  value       = { for k, v in google_folder.this : k => v.folder_id }
}

output "folder_names" {
  description = "Map of folder keys to full GCP folder resource names (folders/<id>)."
  value       = { for k, v in google_folder.this : k => v.name }
}

output "folders" {
  description = "Full metadata map for created folders."
  value = {
    for k, v in google_folder.this : k => {
      folder_id    = v.folder_id
      name         = v.name
      display_name = v.display_name
      parent       = v.parent
    }
  }
}

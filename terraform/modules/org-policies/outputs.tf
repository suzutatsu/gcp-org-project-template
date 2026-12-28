output "enforced_boolean_policies" {
  description = "Map of enforced boolean organization policy names to their resource IDs."
  value       = { for k, v in google_org_policy_policy.boolean_enforced : k => v.name }
}

output "list_policies" {
  description = "Map of active list organization policy names to their resource IDs."
  value = merge(
    var.deny_vm_external_ip ? { "compute.vmExternalIpAccess" = google_org_policy_policy.deny_vm_external_ip[0].name } : {},
    length(var.allowed_customer_ids) > 0 ? { "iam.allowedPolicyMemberDomains" = google_org_policy_policy.allowed_policy_member_domains[0].name } : {},
    length(var.allowed_resource_locations) > 0 ? { "gcp.resourceLocations" = google_org_policy_policy.resource_locations[0].name } : {},
    length(var.allowed_contact_domains) > 0 ? { "essentialcontacts.allowedContactDomains" = google_org_policy_policy.allowed_contact_domains[0].name } : {},
    length(var.allowed_cloud_run_ingress) > 0 ? { "run.allowedIngress" = google_org_policy_policy.run_allowed_ingress[0].name } : {},
    length(var.allowed_cloudfunctions_ingress) > 0 ? { "cloudfunctions.allowedIngressSettings" = google_org_policy_policy.cloudfunctions_allowed_ingress[0].name } : {},
    length(var.allowed_load_balancer_types) > 0 ? { "compute.restrictLoadBalancerCreationForTypes" = google_org_policy_policy.restrict_load_balancer_types[0].name } : {},
  )
}

output "custom_constraint_names" {
  description = "Map of custom constraint keys to their full resource names."
  value       = { for k, v in google_org_policy_custom_constraint.custom : k => v.name }
}

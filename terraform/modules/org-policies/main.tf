locals {
  parent = "organizations/${var.org_id}"

  default_boolean_constraints = [
    # IAM hardening
    "iam.disableServiceAccountKeyCreation",
    "iam.disableServiceAccountKeyUpload",
    "iam.automaticIamGrantsForDefaultServiceAccounts",

    # Compute Engine hardening
    "compute.disableSerialPortAccess",
    "compute.disableNestedVirtualization",
    "compute.disableGuestAttributesAccess",
    "compute.requireOsLogin",
    "compute.requireShieldedVm",
    "compute.skipDefaultNetworkCreation",

    # Cloud Storage hardening
    "storage.uniformBucketLevelAccess",
    "storage.publicAccessPrevention",

    # Cloud SQL hardening
    "sql.restrictPublicIp",
    "sql.restrictAuthorizedNetworks",
  ]

  enforced_boolean_constraints = toset(concat(
    [
      for constraint in local.default_boolean_constraints :
      constraint
      if !contains(var.disabled_default_boolean_constraints, constraint)
    ],
    var.additional_boolean_constraints,
  ))
}

resource "google_org_policy_policy" "boolean_enforced" {
  for_each = local.enforced_boolean_constraints

  name   = "${local.parent}/policies/${each.value}"
  parent = local.parent

  spec {
    rules {
      enforce = "TRUE"
    }
  }
}

resource "google_org_policy_policy" "deny_vm_external_ip" {
  count = var.deny_vm_external_ip ? 1 : 0

  name   = "${local.parent}/policies/compute.vmExternalIpAccess"
  parent = local.parent

  spec {
    rules {
      deny_all = "TRUE"
    }
  }
}

resource "google_org_policy_policy" "allowed_policy_member_domains" {
  count = length(var.allowed_customer_ids) > 0 ? 1 : 0

  name   = "${local.parent}/policies/iam.allowedPolicyMemberDomains"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_customer_ids
      }
    }
  }
}

resource "google_org_policy_policy" "resource_locations" {
  count = length(var.allowed_resource_locations) > 0 ? 1 : 0

  name   = "${local.parent}/policies/gcp.resourceLocations"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_resource_locations
      }
    }
  }
}

resource "google_org_policy_policy" "allowed_contact_domains" {
  count = length(var.allowed_contact_domains) > 0 ? 1 : 0

  name   = "${local.parent}/policies/essentialcontacts.allowedContactDomains"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_contact_domains
      }
    }
  }
}

resource "google_org_policy_policy" "run_allowed_ingress" {
  count = length(var.allowed_cloud_run_ingress) > 0 ? 1 : 0

  name   = "${local.parent}/policies/run.allowedIngress"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_cloud_run_ingress
      }
    }
  }
}

resource "google_org_policy_policy" "cloudfunctions_allowed_ingress" {
  count = length(var.allowed_cloudfunctions_ingress) > 0 ? 1 : 0

  name   = "${local.parent}/policies/cloudfunctions.allowedIngressSettings"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_cloudfunctions_ingress
      }
    }
  }
}

resource "google_org_policy_policy" "restrict_load_balancer_types" {
  count = length(var.allowed_load_balancer_types) > 0 ? 1 : 0

  name   = "${local.parent}/policies/compute.restrictLoadBalancerCreationForTypes"
  parent = local.parent

  spec {
    rules {
      values {
        allowed_values = var.allowed_load_balancer_types
      }
    }
  }
}

resource "google_org_policy_custom_constraint" "custom" {
  for_each = var.custom_constraints

  name           = "custom.${each.key}"
  parent         = local.parent
  display_name   = each.value.display_name
  description    = each.value.description
  action_type    = each.value.action_type
  condition      = each.value.condition
  method_types   = each.value.method_types
  resource_types = each.value.resource_types
}

resource "google_org_policy_policy" "custom" {
  for_each = var.custom_constraints

  name   = "${local.parent}/policies/custom.${each.key}"
  parent = local.parent

  spec {
    rules {
      enforce = "TRUE"
    }
  }

  depends_on = [google_org_policy_custom_constraint.custom]
}

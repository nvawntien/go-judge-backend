variable "approved_subscription_ids" {}
variable "operations" {}
variable "network" {}
variable "target" {}

mock_provider "azurerm" {
  mock_data "azurerm_client_config" {
    defaults = {
      subscription_id = "00000000-0000-0000-0000-000000000002"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }
}

run "prepare_without_compute_or_schedules" {
  command = plan

  assert {
    condition = yamldecode(yamldecode(one([
      for f in yamldecode(local.cloud_config.app).write_files : f.content
      if f.path == "/var/lib/rancher/k3s/server/manifests/traefik-config.yaml"
    ])).spec.valuesContent).additionalArguments == ["--entryPoints.websecure.http2.maxConcurrentStreams=8"]
    error_message = "S2 HTTPS must advertise at most eight concurrent HTTP/2 streams without raising Grafana's upstream limit."
  }

  assert {
    condition = (
      length(azurerm_linux_virtual_machine.node) == 0 &&
      length(azurerm_virtual_machine_data_disk_attachment.app) == 0 &&
      azurerm_managed_disk.app.disk_size_gb == 64 &&
      !azurerm_managed_disk.app.public_network_access_enabled &&
      length(azurerm_dev_test_global_vm_shutdown_schedule.node) == 0 &&
      length(azurerm_role_assignment.delivery) == 0 &&
      alltrue(flatten([for nsg in azurerm_network_security_group.node : [
        for rule in nsg.security_rule : rule.destination_port_range != "587"
      ]]))
    )
    error_message = "Prepare the retained disk with compute, native schedules and delivery inactive."
  }

  assert {
    condition = (
      alltrue(flatten([for nsg in azurerm_network_security_group.node : [
        for rule in nsg.security_rule : rule.destination_address_prefix != "AzurePlatformDNS"
      ]])) &&
      alltrue(flatten([for nsg in azurerm_network_security_group.node : [for rule in nsg.security_rule :
        rule.destination_address_prefix != "AzurePlatformIMDS"
      ]]))
    )
    error_message = "Preserve the platform provisioning path; required host and workload guards deny metadata before admission."
  }

  assert {
    condition = (
      alltrue([for s in azurerm_subnet.network : !s.default_outbound_access_enabled]) &&
      length(azurerm_public_ip.node) == 2 &&
      alltrue([for rule in azurerm_network_security_group.node["judge"].security_rule :
        rule.direction != "Inbound" || rule.access != "Allow" || contains(["Flannel", "Kubelet"], rule.name)
      ]) &&
      !azurerm_key_vault.runtime.public_network_access_enabled
    )
    error_message = "Keep egress explicit, Judge ingress private and Key Vault network restricted."
  }

  assert {
    condition = length([for rule in azurerm_network_security_group.node["app"].security_rule : rule
      if rule.direction == "Inbound" && rule.access == "Allow" &&
      rule.source_address_prefix == "0.0.0.0/0" && rule.destination_port_range == "443" && rule.protocol == "Tcp"
      ]) == 1 && alltrue([for rule in azurerm_network_security_group.node["app"].security_rule :
      rule.direction != "Inbound" || rule.access != "Allow" ||
      rule.source_address_prefix != "0.0.0.0/0" || rule.destination_port_range == "443"
    ])
    error_message = "Only S2 App HTTPS may be public; no public management or backend ports."
  }

  assert {
    condition = (
      !contains(one(azurerm_role_definition.emergency.permissions).actions, "Microsoft.Compute/virtualMachines/start/action") &&
      contains(one(azurerm_role_definition.emergency.permissions).actions, "Microsoft.Compute/virtualMachines/deallocate/action") &&
      azurerm_resource_group_policy_assignment.vm_names.enforce
    )
    error_message = "Emergency permissions are pair-scoped and deallocate-only."
  }
}

run "smtp_is_opt_in_app_only" {
  command = plan

  variables {
    network = merge(var.network, { smtp_submission = true })
  }

  assert {
    condition = (
      length([for rule in azurerm_network_security_group.node["app"].security_rule : rule
        if rule.name == "Egress-Gmail-Submission" && rule.access == "Allow" &&
        rule.direction == "Outbound" && rule.protocol == "Tcp" &&
        rule.destination_port_range == "587" && rule.source_port_range == "*" &&
        rule.source_address_prefix == cidrhost(cidrsubnet(var.network.vnet_cidr, 3, 0), 4) &&
        rule.destination_address_prefix == "Internet" && rule.priority == 105
      ]) == 1 &&
      alltrue([for rule in azurerm_network_security_group.node["judge"].security_rule :
        rule.destination_port_range != "587"
      ])
    )
    error_message = "SMTP must be the exact App-source Internet TCP 587 exception and never reach Judge."
  }
}

run "s3_stays_in_separate_state" {
  command = plan

  variables {
    target = merge(var.target, {
      slot            = "S3"
      subscription_id = var.approved_subscription_ids.S3
      state_container = "s3-tfstate"
    })
  }

  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000003"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  assert {
    condition = !contains(keys(yamldecode(yamldecode(one([
      for f in yamldecode(local.cloud_config.app).write_files : f.content
      if f.path == "/var/lib/rancher/k3s/server/manifests/traefik-config.yaml"
    ])).spec.valuesContent)), "additionalArguments")
    error_message = "The S2 browser scheduling correction must not change S3 ingress."
  }

  assert {
    condition = (
      output.plan_target.state_container == "s3-tfstate" &&
      alltrue([for rule in azurerm_network_security_group.node["app"].security_rule :
        rule.direction != "Inbound" || rule.access != "Allow" || rule.source_address_prefix != "0.0.0.0/0"
      ]) &&
      length(azurerm_dev_test_global_vm_shutdown_schedule.node) == 0 &&
      length(azurerm_role_assignment.delivery) == 0
    )
    error_message = "S3 must target its own state with native schedules and federated delivery absent during preparation."
  }
}

run "reject_wrong_tenant" {
  command = plan

  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000002"
      tenant_id       = "00000000-0000-0000-0000-000000000099"
    }
  }

  expect_failures = [terraform_data.target]
}

run "reject_state_slot_mismatch" {
  command = plan

  variables {
    target = merge(var.target, { state_container = "s3-tfstate" })
  }

  expect_failures = [var.target]
}

run "reject_subscription_slot_mismatch" {
  command = plan

  variables {
    target = merge(var.target, { slot = "S3", state_container = "s3-tfstate" })
  }

  expect_failures = [var.target]
}

run "reject_k3s_network_overlap" {
  command = plan

  variables {
    network = merge(var.network, { vnet_cidr = "10.43.128.0/24" })
  }

  expect_failures = [terraform_data.compute_admission]
}

run "reject_stale_boundary_for_compute" {
  command = plan

  variables {
    compute = {
      enabled        = true
      app_data_uuid  = "00000000-0000-4000-8000-000000000001"
      ssh_public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
      os_image = {
        publisher = "Canonical"
        offer     = "ubuntu-24_04-lts"
        sku       = "server"
        version   = "24.04.1"
      }
      startup = {
        approval_ref = "synthetic-approval"
        target_vm_ids = [
          "/subscriptions/00000000-0000-0000-0000-000000000002/resourceGroups/astra-s2/providers/Microsoft.Compute/virtualMachines/astra-s2-app",
          "/subscriptions/00000000-0000-0000-0000-000000000002/resourceGroups/astra-s2/providers/Microsoft.Compute/virtualMachines/astra-s2-judge",
        ]
        expires_at = "9999-01-01T00:00:00Z"
      }
    }
  }

  expect_failures = [terraform_data.compute_admission]
}

run "plan_only_the_approved_vm_pair" {
  command = plan

  variables {
    compute = {
      enabled        = true
      app_data_uuid  = "00000000-0000-4000-8000-000000000001"
      ssh_public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
      os_image = {
        publisher = "Canonical"
        offer     = "ubuntu-24_04-lts"
        sku       = "server"
        version   = "24.04.1"
      }
      startup = {
        approval_ref = "synthetic-approval"
        target_vm_ids = [
          "/subscriptions/00000000-0000-0000-0000-000000000002/resourceGroups/astra-s2/providers/Microsoft.Compute/virtualMachines/astra-s2-app",
          "/subscriptions/00000000-0000-0000-0000-000000000002/resourceGroups/astra-s2/providers/Microsoft.Compute/virtualMachines/astra-s2-judge",
        ]
        expires_at = timeadd(timestamp(), "10m")
      }
    }
  }

  assert {
    condition = (
      toset(keys(azurerm_linux_virtual_machine.node)) == toset(["app", "judge"]) &&
      azurerm_linux_virtual_machine.node["app"].size == "Standard_B4s_v2" &&
      azurerm_linux_virtual_machine.node["judge"].size == "Standard_B2ls_v2" &&
      length(azurerm_virtual_machine_data_disk_attachment.app) == 1 &&
      length(azurerm_linux_virtual_machine.node["app"].identity) == 1 &&
      length(azurerm_linux_virtual_machine.node["judge"].identity) == 0 &&
      alltrue([for schedule in azurerm_dev_test_global_vm_shutdown_schedule.node :
        !schedule.enabled && !one(schedule.notification_settings).enabled
      ]) &&
      alltrue([for vm in azurerm_linux_virtual_machine.node :
        length(vm.boot_diagnostics) == 1 && one(vm.boot_diagnostics).storage_account_uri == null
      ])
    )
    error_message = "An approved compute plan must provision the exact App/Judge pair and attach storage and runtime identities to App only."
  }
}

run "s2_has_no_window_or_off_time_requirement" {
  command = plan
  variables {
    operations = merge(var.operations, { earliest_start = "0600", shutdown = "1830" })
  }
  assert {
    condition     = var.target.slot == "S2"
    error_message = "S2 accepts operating times without a minimum off-time under ADR-0017."
  }
}

run "delivery_role_cannot_start_or_deallocate" {
  command = plan
  variables {
    operations = merge(var.operations, {
      deployment_subject = "repository_id:2:environment:s2-delivery:ref:refs/heads/main:workflow_ref:example/astra/.github/workflows/staging-deploy.yml@refs/heads/main"
    })
  }
  assert {
    condition = (
      toset(one(azurerm_role_definition.delivery[0].permissions).actions) == toset([
        "Microsoft.Compute/virtualMachines/read",
        "Microsoft.Compute/virtualMachines/runCommand/action",
      ]) &&
      length(azurerm_role_assignment.delivery) == 0
    )
    error_message = "Delivery is narrowly scoped, and the role assignment awaits separate activation."
  }
}

run "s1_continuous_pair" {
  command = plan

  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network = { vnet_cidr = "10.71.0.0/24" }
    compute = {
      enabled        = true
      app_data_uuid  = "00000000-0000-4000-8000-000000000001"
      ssh_public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
      os_image = {
        publisher = "Canonical"
        offer     = "ubuntu-24_04-lts"
        sku       = "server"
        version   = "24.04.1"
      }
      startup = {
        approval_ref = "synthetic-approval"
        target_vm_ids = [
          "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/astra-s1/providers/Microsoft.Compute/virtualMachines/astra-s1-app",
          "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/astra-s1/providers/Microsoft.Compute/virtualMachines/astra-s1-judge",
        ]
        expires_at = timeadd(timestamp(), "10m")
      }
    }
  }

  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  assert {
    condition     = local.state_target.state_container == "s1-tfstate" && local.name == "astra-s1" && length(azurerm_user_assigned_identity.delivery) == 0 && alltrue([for r in azurerm_network_security_group.node["app"].security_rule : r.direction != "Inbound" || r.access != "Allow" || r.source_address_prefix != "0.0.0.0/0"])
    error_message = "Production must be private before launch."
  }
  assert {
    condition     = azurerm_role_definition.emergency.role_definition_id == "2083e8e7-5695-5a34-a210-de5949e6200e"
    error_message = "The S1 role must match the delegated assignment constraint."
  }
  assert {
    condition     = !strcontains(local.cloud_config["app"], "astra-poller.service") && !strcontains(local.cloud_config["app"], "tester-lease")
    error_message = "S1 must not install the old poller or staging tester lease."
  }
  assert {
    condition = (
      toset(keys(azurerm_linux_virtual_machine.node)) == toset(["app", "judge"]) &&
      azurerm_linux_virtual_machine.node["app"].size == "Standard_B4s_v2" &&
      azurerm_linux_virtual_machine.node["judge"].size == "Standard_B2ls_v2" &&
      length(azurerm_virtual_machine_data_disk_attachment.app) == 1 &&
      length(azurerm_linux_virtual_machine.node["app"].identity) == 1 &&
      length(azurerm_linux_virtual_machine.node["judge"].identity) == 0 &&
      alltrue([for schedule in azurerm_dev_test_global_vm_shutdown_schedule.node :
        !schedule.enabled && !one(schedule.notification_settings).enabled
      ]) &&
      alltrue([for vm in azurerm_linux_virtual_machine.node :
        length(vm.boot_diagnostics) == 1 && one(vm.boot_diagnostics).storage_account_uri == null
      ])
    )
    error_message = "An approved compute plan must provision the exact App/Judge pair and attach storage and runtime identities to App only."
  }
}

run "reject_s1_state" {
  command = plan
  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s2-tfstate", storage_prefix = "astras1mock"
    })
    network = { vnet_cidr = "10.71.0.0/24" }
  }
  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  expect_failures = [var.target]
}
run "reject_s1_peer" {
  command = plan
  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000001"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network = { vnet_cidr = "10.71.0.0/24" }
  }
  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  expect_failures = [var.approved_subscription_ids]
}
run "reject_s1_network" {
  command = plan
  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network = { vnet_cidr = "10.72.0.0/24" }
  }
  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  expect_failures = [var.network]
}

run "reject_s1_issuer" {
  command = plan
  variables {
    runtime_secret_names = ["s1-Issuer-api-offline"]
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network = { vnet_cidr = "10.71.0.0/24" }
  }
  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  expect_failures = [var.runtime_secret_names]
}

run "s1_private_auth_submission" {
  command = plan

  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network           = { vnet_cidr = "10.71.0.0/24" }
    s1_auth_smtp_ipv4 = "93.184.216.34"
  }

  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  assert {
    condition = (
      output.s1_auth_smtp_policy.metadata.namespace == "astracode-app" &&
      output.s1_auth_smtp_policy.spec.podSelector.matchLabels["app.kubernetes.io/name"] == "auth-service" &&
      one(one(output.s1_auth_smtp_policy.spec.egress).to).ipBlock.cidr == "93.184.216.34/32" &&
      one(one(output.s1_auth_smtp_policy.spec.egress).ports).port == 587
    )
    error_message = "Only Auth may use the same single SMTP target."
  }

  assert {
    condition = (
      length([for r in azurerm_network_security_group.node["app"].security_rule : r if
        r.destination_port_range == "587" && r.direction == "Outbound" && r.access == "Allow" &&
        r.protocol == "Tcp" && r.source_address_prefix == "10.71.0.4" &&
      r.destination_address_prefix == "93.184.216.34/32"]) == 1 &&
      alltrue([for r in azurerm_network_security_group.node["judge"].security_rule : r.destination_port_range != "587"])
    )
    error_message = "SMTP must bind the App IP and a single external address."
  }
}

run "reject_smtp_in_other_slot" {
  command = plan
  variables { s1_auth_smtp_ipv4 = "93.184.216.34" }
  expect_failures = [var.s1_auth_smtp_ipv4]
}

run "reject_internal_auth_submission" {
  command = plan

  variables {
    approved_subscription_ids = merge(var.approved_subscription_ids, {
      S1 = "00000000-0000-0000-0000-000000000001"
      S4 = "00000000-0000-0000-0000-000000000004"
    })
    operations = merge(var.operations, { approved = "s1-continuous" })
    target = merge(var.target, {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      slot            = "S1", state_container = "s1-tfstate", storage_prefix = "astras1mock"
    })
    network           = { vnet_cidr = "10.71.0.0/24" }
    s1_auth_smtp_ipv4 = "169.254.169.254"
  }

  override_data {
    target = data.azurerm_client_config.current
    values = {
      subscription_id = "00000000-0000-0000-0000-000000000001"
      tenant_id       = "00000000-0000-0000-0000-000000000010"
    }
  }

  expect_failures = [var.s1_auth_smtp_ipv4]
}

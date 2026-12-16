variable "target" {
  description = "Reviewed environment placement and the matching S4 state container."
  type = object({
    slot            = string
    subscription_id = string
    tenant_id       = string
    location        = string
    storage_prefix  = string
    state_container = string
  })

  validation {
    condition = (
      contains(["S1", "S2", "S3"], var.target.slot) &&
      lower(var.target.subscription_id) == lower(lookup(var.approved_subscription_ids, var.target.slot, "")) &&
      var.target.state_container == "${lower(var.target.slot)}-tfstate" &&
      can(regex("^[a-z0-9]{4,14}$", var.target.storage_prefix)) &&
      (var.target.slot != "S1" || startswith(var.target.storage_prefix, "astras1"))
    )
    error_message = "Use S1, S2 or S3, the independently approved subscription for that slot, its matching S4 state container and a lowercase alphanumeric storage prefix of 4 through 14 characters."
  }
}

variable "approved_subscription_ids" {
  description = "The approved slot mapping (include S1 and the independent S4 backend for production), kept separate from the selected target."
  type        = map(string)

  validation {
    condition = (
      (toset(keys(var.approved_subscription_ids)) == toset(["S1", "S2", "S3", "S4"]) ||
      (toset(keys(var.approved_subscription_ids)) == toset(["S2", "S3"]))) &&
      alltrue([for id in values(var.approved_subscription_ids) : can(regex("^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$", lower(id)))]) &&
      length(toset([for id in values(var.approved_subscription_ids) : lower(id)])) == length(var.approved_subscription_ids)
    )
    error_message = "Each slot must be mapped to different approved subscriptions."
  }
}

variable "network" {
  description = "VNet address space and approved IPv4 sources for App HTTPS."
  type = object({
    vnet_cidr        = string
    tester_ipv4      = optional(set(string), [])
    smtp_submission  = optional(bool, false)
    production_https = optional(bool, false)
  })

  validation {
    condition = (
      (var.target.slot == "S1" ? (
        var.network.vnet_cidr == "10.71.0.0/24" && length(var.network.tester_ipv4) == 0 && !var.network.smtp_submission
      ) : !var.network.production_https) &&
      can(cidrnetmask(var.network.vnet_cidr)) &&
      can(cidrsubnet(var.network.vnet_cidr, 3, 3)) &&
      try(tonumber(split("/", var.network.vnet_cidr)[1]) <= 24, false) &&
      alltrue([for cidr in var.network.tester_ipv4 : can(cidrnetmask(cidr)) && !endswith(cidr, "/0")])
    )
    error_message = "Use an IPv4 VNet of /24 or larger. Legacy tester CIDRs must be explicit IPv4 ranges; S2 public HTTPS is configured independently under ADR-0017."
  }
}

variable "compute" {
  description = "Reviewed VM configuration. Enabled manages VM existence. Use the reviewed-plan entry point for create and replacement, and Azure deallocation for shutdown."
  type = object({
    enabled           = optional(bool, false)
    app_size          = optional(string, "Standard_B4s_v2")
    judge_size        = optional(string, "Standard_B2ls_v2")
    app_os_disk_gib   = optional(number, 64)
    judge_os_disk_gib = optional(number, 64)
    app_data_disk_gib = optional(number, 64)
    app_data_uuid     = optional(string)
    ssh_public_key    = optional(string)
    os_image = optional(object({
      publisher = string
      offer     = string
      sku       = string
      version   = string
    }))
    startup = optional(object({
      approval_ref  = string
      target_vm_ids = set(string)
      expires_at    = string
    }))
  })
  default = {}

  validation {
    condition = alltrue([
      for size in [var.compute.app_os_disk_gib, var.compute.judge_os_disk_gib, var.compute.app_data_disk_gib] :
      size >= 32 && size == floor(size)
    ])
    error_message = "Use integer disk sizes of at least 32 GiB."
  }
}

variable "operations" {
  description = "Independent operator identities; legacy timing inputs apply only to S3. S2 operates on demand under ADR-0017."
  type = object({
    approved           = optional(string, "s2-on-demand-adr-0017")
    earliest_start     = optional(string, "0000")
    shutdown           = optional(string, "2359")
    alert_email        = string
    emergency_id       = string
    deployment_subject = optional(string)
    deployment_active  = optional(bool, false)
  })

  validation {
    condition = var.target.slot == "S1" ? (
      var.operations.approved == "s1-continuous" && !var.operations.deployment_active &&
      var.operations.deployment_subject == null && can(regex("^[^@ ]+@[^@ ]+$", var.operations.alert_email))
      ) : var.target.slot == "S2" ? can(regex("^[^@ ]+@[^@ ]+$", var.operations.alert_email)) : try(
      trimspace(var.operations.approved) != "" &&
      can(regex("^([01][0-9]|2[0-3])[0-5][0-9]$", var.operations.earliest_start)) &&
      can(regex("^([01][0-9]|2[0-3])[0-5][0-9]$", var.operations.shutdown)) &&
      timecmp(
        "2000-01-01T${substr(var.operations.shutdown, 0, 2)}:${substr(var.operations.shutdown, 2, 2)}:00Z",
        "2000-01-01T${substr(var.operations.earliest_start, 0, 2)}:${substr(var.operations.earliest_start, 2, 2)}:00Z"
      ) > 0 &&
      timecmp(
        "2000-01-01T${substr(var.operations.shutdown, 0, 2)}:${substr(var.operations.shutdown, 2, 2)}:00Z",
        timeadd("2000-01-01T${substr(var.operations.earliest_start, 0, 2)}:${substr(var.operations.earliest_start, 2, 2)}:00Z", "11h30m")
      ) <= 0 &&
      can(regex("^[^@ ]+@[^@ ]+$", var.operations.alert_email)),
      false
    )
    error_message = "Provide an operations alert email. Legacy S3 inputs require a same-day UTC window up to 11h30m; no timing restriction applies to S2."
  }
}

variable "runtime_secret_names" {
  description = "Existing Key Vault secret names approved for the App loader. Payloads are managed outside Terraform."
  type        = set(string)
  default     = []

  validation {
    condition = alltrue([for name in var.runtime_secret_names : can(regex("^[A-Za-z0-9-]{1,127}$", name)) &&
    (var.target.slot != "S1" || (startswith(name, "s1-") && !startswith(name, "s1-issuer-")))])
    error_message = "Use exact Key Vault secret names without paths or versions."
  }
}

variable "budget" {
  description = "Approved monthly budget for the target subscription."
  type = object({
    amount    = number
    starts_at = string
    email     = set(string)
  })
}

# Optional credential-free alternative for tenants without app registration rights.
# A separate approval is necessary to bind a runner to this identity.
variable "s1_managed_state_operator" {
  type    = bool
  default = false
}

resource "azurerm_user_assigned_identity" "s1_state" {
  count               = var.s1_managed_state_operator ? 1 : 0
  name                = "astracode-s1-state"
  location            = azurerm_resource_group.shared.location
  resource_group_name = azurerm_resource_group.shared.name

  lifecycle {
    prevent_destroy = true
    precondition {
      condition     = !contains(keys(var.access.state_operator_ids), "S1")
      error_message = "Select exactly one S1 state principal."
    }
  }
}

resource "azurerm_role_assignment" "s1_state" {
  count                = var.s1_managed_state_operator ? 1 : 0
  scope                = azurerm_storage_container.state["S1"].id
  role_definition_name = "Storage Blob Data Contributor"
  principal_id         = azurerm_user_assigned_identity.s1_state[0].principal_id
  principal_type       = "ServicePrincipal"
}

resource "azurerm_federated_identity_credential" "s1_state" {
  count               = var.s1_managed_state_operator ? 1 : 0
  name                = "protected-s1-state"
  parent_id           = azurerm_user_assigned_identity.s1_state[0].id
  resource_group_name = azurerm_resource_group.shared.name
  audience            = ["api://AzureADTokenExchange"]
  issuer              = "https://token.actions.githubusercontent.com"
  subject             = "repository_id:1157203560:environment:s1-state:ref:refs/heads/main:workflow_ref:nvawntien/astracode/.github/workflows/s1-state.yml@refs/heads/main"
}

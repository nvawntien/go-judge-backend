# M0-13 Azure Terraform

> Current S2 policy: [ADR-0017](../../docs/architecture/adr/0017-s2-on-demand-and-application-gitops.md) supersedes S2 operating windows, minimum off-time, maximum sessions, per-session startup grants, mandatory shutdown schedules and ordinary emergency timers throughout this runbook. Authorized operators may start/deallocate S2 through Azure Portal at any time, including 24/7 within credits/budget. Both S2 schedules stay Disabled. Retain RBAC, budgets, state locks/lineage, data and security. [Current procedure](../../docs/architecture/s2-operations.md). S3 Azure Testing is Deferred until features and production finish; its existing procedures are future/historical material, not deployment prerequisites.

> State policy: [ADR-0016](../../docs/architecture/adr/0016-authenticated-public-state-endpoint.md) supersedes historical state-IP allowlist instructions below. Use existing Entra/scoped-container access; never add temporary state IP rules or restore default-deny. Shared Key/anonymous access stay disabled; backup restrictions remain.

> Public ingress: the owner authorizes TCP443 from0.0.0.0/0 on S2 App only, using the existing staging hostname/TLS. S2 tester-IP, client-certificate and session-lease public access requirements below are superseded. Keep management, backends and Judge private; retain the NSG/firewall and other environments' restrictions. Argo requires authentication/RBAC and disabled anonymous/default-admin access.

`bootstrap` defines S4 state, recovery and immutable canonical release records in separate storage accounts. `environment` defines the S2/S3 network, App and Judge VMs, retained App disk, runtime Key Vault, Azure-native daily shutdown, and scoped delivery and emergency roles. Each root defines a subscription budget with 50%, 80% and 100% actual-spend alerts.

## Offline verification

Use Terraform 1.13.5. The dependency locks pin AzureRM 4.59.0. The checked-in input examples are synthetic and the test files mock AzureRM.

```sh
terraform fmt -check -recursive infra/azure
for root in bootstrap environment; do
  terraform -chdir="infra/azure/$root" init -backend=false -lockfile=readonly
  terraform -chdir="infra/azure/$root" validate
  terraform -chdir="infra/azure/$root" test -var-file=offline.tfvars.example
done
bash infra/azure/environment/tests/check-retained-disk.sh
python3 -B infra/azure/environment/tests/test_reviewed_apply.py
```

The retained-disk and compute test seeds state through the mock provider in a disposable directory. It checks that retargeting, disk replacement, expired startup inputs and toggling off existing VM resources fail. The operator fixture verifies saved-plan decisions and rejects stale approvals and proves initial creation and partial-replacement recovery against mocked instance views. Azure resource eligibility, operator reachability, role propagation, native deallocation and notification delivery require Phase B evidence.

## App and Judge bootstrap

The VM custom data renders separate cloud-init configurations from `cloud-init/`. The installer verifies the pinned Linux amd64 K3s binary before enabling the systemd service. Both roles wait for the host firewall. App runs the server, Traefik and ServiceLB and uses its verified retained disk for local volumes. Judge runs the tainted agent and requires an independently issued, CA-pinned agent token in a root-only file. The protected delivery and rotation procedure requires live Phase B verification. [K3s release and checksums](https://github.com/k3s-io/k3s/releases/tag/v1.35.10%2Bk3s1) · [K3s token roles and formats](https://docs.k3s.io/cli/token)

Set `compute.app_data_uuid` to the approved ext4 filesystem UUID for the App disk at Azure LUN 0. Initialize a fresh disk explicitly during authorized provisioning. The App disk check rejects an absent or mismatched device and the bootstrap performs no formatting. Reattach an existing approved disk as-is and confirm its identity before restarting the App K3s service, which requires the verified mount. Pod traffic to metadata and direct management ports is blocked at the host. The authenticated Kubernetes ClusterIP remains available for required system add-ons. App host IMDS is restricted to the activation issuer and secret loader service accounts. Live placement, boot, mount recovery, join and traffic checks belong to the S3 rehearsal. [Azure Linux disk device aliases](https://learn.microsoft.com/en-us/azure/virtual-machines/linux/azure-virtual-machine-utilities)

Run the bootstrap checks from the repository root after backend-disabled initialization. The Terraform output and container inputs below use synthetic fixtures.

```sh
(
  set -eu
  fixture_dir=$(mktemp -d)
  trap 'rm -rf -- "$fixture_dir"' EXIT
  terraform -chdir=infra/azure/environment test -var-file=offline.tfvars.example -json -verbose > "$fixture_dir/plan.json"
  python3 infra/azure/cloud-init/tests/extract-cloud-config.py "$fixture_dir" < "$fixture_dir/plan.json"
  python3 -B infra/azure/cloud-init/tests/host_fixtures.py
  docker build -t astra-bootstrap-check infra/azure/cloud-init/tests
  for role in app judge; do
    docker run --rm --network none --cap-add NET_ADMIN \
      --mount "type=bind,src=$fixture_dir,dst=/fixtures,readonly" \
      --mount "type=bind,src=$PWD/infra/azure/cloud-init/tests,dst=/tests,readonly" \
      astra-bootstrap-check python3 /tests/verify-rendered.py "/fixtures/$role.yaml"
  done
)
```

## Scope and activation

- Start S4 bootstrap with an isolated local backend, then migrate to its dedicated Blob state. Keep state, backups and write-once canonical receipts separate. [S4 procedure](#task-22-first-time-s4-bootstrap)
- S2 and S3 have distinct approved subscriptions and state scopes. Prepare the network, retained disk, Key Vault, budget and emergency authority with compute disabled. Azure requires each VM to exist before accepting its native shutdown schedule. The guarded compute apply creates and verifies both schedules before workload admission or delivery activation. Routine shutdown deallocates the pair and keeps the declared resources.
- Platform DNS and App IMDS use Azure's default platform connectivity. The Judge NSG explicitly denies the IMDS service tag, with the existing host firewall restrictions still in force. [Azure platform traffic and NSGs](https://learn.microsoft.com/en-us/azure/virtual-network/network-security-groups-overview#azure-platform-considerations)
- Each node has a static IPv4 for egress, with no unsolicited external Judge ingress. App permits HTTPS only from approved CIDRs. The scoped App identity reads the S4 receipt container over the authenticated HTTPS endpoint. The Kubernetes API and SSH remain private.
- The workload RG permits only the expected App/Judge VM names under Azure Policy. An emergency principal can read and deallocate only that pair. The delivery role has VM read and Action Run Command on App only.

## Task 2.1 review boundary

Use the approved mapping below. Carry forward the recorded permissions, Korea Central SKU restrictions and quotas. Repeat a completed lookup only if its scope or evidence changes. Keep subscription IDs, principal IDs and network addresses in the protected operator session. Record only sanitized results by slot. [Existing observations](../../docs/evidence/m0-13-phase-a.md#azure-preflight-observations) · [Accepted ADR-0013](../../docs/architecture/adr/0013-staging-lifecycle-control-plane-and-identity.md)

| Slot | CLI profile | Tenant | Preflight use |
| --- | --- | --- | --- |
| S1 | `.acc5` | A | Credit and expiry record |
| S2 | `.acc4` | A | Shutdown and delivery readiness |
| S3 | `.acc3` | A | Shutdown and delivery readiness |
| S4 | `.acc1` | A | State, receipts and budget readiness |
| S5 | `.acc2` | B | Credit and expiry record |

In Bash, load the already approved `S2_SUB`, `S3_SUB` and `S4_SUB` values. Keep shell tracing disabled. The account check also remains the scope check for the separately authorized S4 procedure.

```bash
set +x
: "${S2_SUB:?}" "${S3_SUB:?}" "${S4_SUB:?}"
m013_az() {
  local profile=$1 sub=$2
  shift 2
  AZURE_CONFIG_DIR="$HOME/.$profile" az "$@" --subscription "$sub" --only-show-errors
}
check_account() {
  az account show --subscription "$1" -o json |
    jq -e --arg sub "$1" --arg tenant "$2" \
      '.id == $sub and .tenantId == $tenant and .state == "Enabled"' >/dev/null
}
```

On S2/S3, confirm `Microsoft.DevTestLab` reports `Registered`, inspect its `schedules` catalog, and check the Compute operation catalog for the exact Action Run Command action. Catalog metadata proves the API is advertised. Tasks 2.3–2.4 verify schedule creation, actual authorization, notifications, deallocation and recovery with VMs. A location or registration issue stays open until resolved by the authorized operator.

```bash
for slot in S2 S3; do
  case "$slot" in S2) profile=acc4; sub=$S2_SUB;; S3) profile=acc3; sub=$S3_SUB;; esac
  printf '%s\n' "$slot"
  m013_az "$profile" "$sub" provider show --namespace Microsoft.DevTestLab \
    --query "{registration:registrationState,schedules:resourceTypes[?resourceType=='schedules'].{locations:locations,apiVersions:apiVersions}}" -o json
  m013_az "$profile" "$sub" provider operation show --namespace Microsoft.DevTestLab -o json |
    jq -r '.. | objects | .name? // empty | select(ascii_downcase | startswith("microsoft.devtestlab/schedules/"))'
  m013_az "$profile" "$sub" provider operation show --namespace Microsoft.Compute -o json |
    jq -r '.. | objects | .name? // empty | select(ascii_downcase == "microsoft.compute/virtualmachines/runcommand/action")'
done
```

Inspect any existing delivery custom role, UAMI and federation. A missing identity or role is expected for an empty environment and leaves live federation and effective-scope checks for S3. For an existing principal inspect all its Azure assignments in the target subscription, including parent scopes on App. The role must contain only `Microsoft.Compute/virtualMachines/read` and `Microsoft.Compute/virtualMachines/runCommand/action`. The assignment belongs on `astra-s2-app` or `astra-s3-app` exactly. Also review inherited and group access, and cross-subscription access to S4 where applicable. These are metadata checks. S3 must prove the actual approved action succeeds and Judge, VM power, IAM and state access are denied.

```bash
for slot in S2 S3; do
  case "$slot" in S2) profile=acc4; sub=$S2_SUB;; S3) profile=acc3; sub=$S3_SUB;; esac
  stem="astra-${slot,,}"
  app_scope="/subscriptions/$sub/resourceGroups/$stem/providers/Microsoft.Compute/virtualMachines/$stem-app"
  m013_az "$profile" "$sub" role definition list --name "AstraCode $slot App guest delivery" \
    --query '[].{name:roleName,permissions:permissions}' -o json
  if principal=$(m013_az "$profile" "$sub" identity show -g "$stem-ops" -n "$stem-delivery" --query principalId -o tsv); then
    m013_az "$profile" "$sub" identity federated-credential list -g "$stem-ops" --identity-name "$stem-delivery" \
      --query '[].{name:name,issuer:issuer,audiences:audiences,subject:subject}' -o json
    m013_az "$profile" "$sub" role assignment list --assignee-object-id "$principal" --fill-principal-name false --all \
      --query '[].{scope:scope,role:roleDefinitionName}' -o json
    m013_az "$profile" "$sub" role assignment list --assignee-object-id "$principal" --fill-principal-name false \
      --scope "$app_scope" --include-inherited --query '[].{scope:scope,role:roleDefinitionName}' -o json
    m013_az acc1 "$S4_SUB" role assignment list --assignee-object-id "$principal" --fill-principal-name false --all \
      --query '[].{scope:scope,role:roleDefinitionName}' -o json
  fi
done
```

Inspect GitHub Environment settings for both approved deployment administrators, protected `main`, `prevent_self_review=false` and `can_admins_bypass=false`, following the owner's recorded operational decision. Check workflow registration and the repository OIDC template. Compare the expected subject from `identity.tf`, including repository ID, environment, ref and workflow ref. The issuer is `https://token.actions.githubusercontent.com` and Azure audience is `api://AzureADTokenExchange`. Check GHCR package visibility and the approved pull and publisher identities. Repository-level OIDC changes, workflow registration and activation require separate authorization. The S3 run verifies the actual token and wrong-context denials. [GitHub OIDC reference](https://docs.github.com/en/actions/reference/security/oidc) · [Release workflow registration](../../scripts/release/README.md#separately-reviewed-default-branch-transition)

```bash
repo=nvawntien/astracode
gh api --method GET "repos/$repo" --jq '{id,visibility,default_branch}'
gh api --method GET "repos/$repo/environments" --jq '.environments[].name'
for env_name in s2-delivery s3-delivery canonical-publication; do
  gh api --method GET "repos/$repo/environments/$env_name" \
    --jq '{name,protection_rules:[.protection_rules[] | {type,prevent_self_review,reviewer_count:(.reviewers // [] | length)}],deployment_branch_policy,can_admins_bypass}'
  gh api --method GET "repos/$repo/environments/$env_name/deployment-branch-policies" \
    --jq '.branch_policies[] | {name,type}'
done
gh api --method GET "repos/$repo/actions/oidc/customization/sub" --jq '{use_default,include_claim_keys}'
gh api --method GET "repos/$repo/actions/workflows/staging-deploy.yml" --jq '{path,state}'
```

The Orchestrator verified that `astra-s4-shared` is absent and all three approved storage names are available. The initial S4 plan creates `astras4state`, `astras4backup` and `astras4receipts`. State and backup accept connections only from the approved operator IPv4 range. Only receipts allow ordinary Internet connections over HTTPS using Entra authentication and a container-scoped role. All accounts disable anonymous access and Shared Key. The locked `canonical-releases` container holds release metadata only. Keep credentials, secrets, backups and Terraform state outside it. This boundary preserves ADR-0004's restriction on public exposure of state and backups and its private cluster deployment path. [Owner observations](../../docs/evidence/m0-13-phase-a.md#simplified-architecture-preflight) · [Azure Storage authorization and firewall controls](https://learn.microsoft.com/en-us/troubleshoot/azure/azure-storage/blobs/networking/storage-network-security-faq)

The S4 operator's current public IPv4 is available as `S4_OPERATOR_IPV4` in the operator's session. Confirm that the distinct state operators and approved backup operator use that authorized path. Confirm the expected scope and tenant for each principal. Use Task 2.2 to prove state locking, unapproved network denial for state and backup, and Entra-only receipt access from the publisher and reader. S3 uses its protected rehearsal receipts and needs no S4 canonical receipt reader grant.

When a separately authorized operator-IP change affects state access alone, set the private `access.state_operator_ipv4` override. Keep `access.operator_ipv4` for backup at its existing approved values. Without the override, state uses the shared operator ranges. Verify the current source and existing allowlist before changing a state rule, preserve every other network setting, and reconcile the private Terraform inputs with a read-only plan after the change. Keep original saved plans and their reviewed input snapshots intact.

The Orchestrator found no budgets in S2, S3 or S4 and confirms the five subscriptions were registered on 2026-11-27 with USD 100 credit and one-year validity. Carry this owner-provided evidence forward. Use the proposed budgets of USD 80, USD 20 and USD 10 for S2, S3 and S4, with 50/80/100 actual-spend alerts. Check actual budget and notification behavior in the authorized live tasks. The following read-only command remains available if the budget evidence changes. [Azure budgets API](https://learn.microsoft.com/en-us/rest/api/consumption/budgets/list) · [Student credit balance and expiration](https://learn.microsoft.com/en-us/azure/cost-management-billing/manage/azurestudents-subscription-disabled)

```bash
for slot in S2 S3 S4; do
  case "$slot" in S2) profile=acc4; sub=$S2_SUB;; S3) profile=acc3; sub=$S3_SUB;; S4) profile=acc1; sub=$S4_SUB;; esac
  printf '%s\n' "$slot"
  m013_az "$profile" "$sub" rest --method get \
    --url "https://management.azure.com/subscriptions/$sub/providers/Microsoft.Consumption/budgets?api-version=2024-08-01" \
    -o json | jq '[.value[] | {name,amount: .properties.amount,timePeriod: .properties.timePeriod,
      spend: .properties.currentSpend,alerts: [(.properties.notifications // {})[] |
        {enabled,threshold,thresholdType}]}]'
done
```

Before requesting Task 2.2 authorization, account for existing S4 resources or confirm the target is empty. Prepare `S4_VARS` with the recorded S4 tenant, subscription and location, available prefix, distinct principals, approved source networks, receipt retention, budget date and recipients. Confirm the private identity and budget inputs and the protected directory for local state and plans. Terraform 1.13.5 on Linux amd64 is owner-verified. Keep the AzureRM provider lock pinned. After authorization, use the [S4 bootstrap procedure](#task-22-first-time-s4-bootstrap).

Before S3 allocation, complete S4 state migration and access checks, obtain separate S3 authorization, register the protected workflow and review the S3 candidate SHA and two isolated rehearsal receipts. Prepare the exact approved window in UTC, shutdown margin and emergency/notification paths, pinned Ubuntu image with VM Agent, App LUN 0 filesystem UUID, private ingress and Key Vault/registry access. Review preparation separately from compute, then verify both newly created schedules before workload admission. Keep S3 deployment and power-state proof in Tasks 2.3–2.4. [S3 procedure](#s3-provision-and-deploy)

## Provisioning privileges

Use separate protected identities and temporary grants. Centralized Reader access supports inspection. Use the owning operators or narrowly scoped, time-limited delegated grants for provisioning. The working Terraform requirements are below.

| Scope and duty | Minimum working authority to verify |
| --- | --- |
| S2/S3 subscription and approved RGs | Resource group read/create at subscription scope for initial RGs, or have the owner create the exact groups and import them with review. Use Contributor on the workload and operations RGs for Compute, Network, DevTestLab schedules, private DNS, Storage, Key Vault and user-assigned identity resources. Exclude storage `listKeys` and key regeneration in the provisioning identity and use separate limited identity-assignment authority for the exact UAMIs. Retain access to required network subnet joins. Use only approved Managed Run Command scripts with one-time scoped authority. |
| Azure Policy and RBAC | Use temporary Resource Policy Contributor or equivalent reviewed policy definition and RG assignment actions. Subscription custom role definitions need `Microsoft.Authorization/roleDefinitions/read,write` at the definition scope. Separate role assignment write/delete at exact RG/resource or S4 container scopes, constrained to reviewed roles and principal IDs where possible. If needed, the owning operator performs these narrow steps using the existing Owner authority and retires temporary grants. |
| S4 | Manage the dedicated shared RG and three storage accounts. Keep provider registration explicit. Require budget permissions at subscription scope. Scope state Blob Data Contributor to each independent slot container, backup contributor to `recovery`, receipt reader to `canonical-releases`. Verify whether the Terraform version uses ARM or Blob data operations for each storage resource. If bootstrap principal data-plane access is needed, grant it on the exact new account temporarily before rerunning the affected plan. |
| Budgets | Subscription-level `Microsoft.Consumption/budgets/read,write` and read access to the relevant Cost Management data. Verify offer support, recipient delivery and usage in a separately authorized task. |

Keep temporary infrastructure/bootstrap guest execution separate from routine delivery. For delivery, the custom role grants only `Microsoft.Compute/virtualMachines/read` and `Microsoft.Compute/virtualMachines/runCommand/action` on the exact App VM. Action Run Command is elevated guest execution, including scripts other than the installed delivery command if a principal holds that permission. Protect the exact GitHub workflow and its Environment and verify effective denials for wrong workflow/ref, start, deallocate, Judge, role assignment and S4 state. The VM agent needs outbound HTTPS to Azure. The S4 publisher and App receipt reader have separate roles on the canonical receipt container. [Azure Action Run Command](https://learn.microsoft.com/en-us/azure/virtual-machines/linux/run-command) · [Azure Compute RBAC actions](https://learn.microsoft.com/en-us/azure/role-based-access-control/permissions/compute)

## Task 2.2 first-time S4 bootstrap

Task 2.2 requires completed preflight and separate S4 authorization. The operator may prepare the private variables and review the plan beforehand. Use a protected directory outside the repository for variables, plan, state and receipt retention inputs. Terraform 1.13.5 and the AzureRM provider lock apply to both stages.

| Grant | Principal | Scope and order |
| --- | --- | --- |
| State contributor S4 | Signed-in tenant A principal in `.acc1` | `astras4state/s4-tfstate` at first bootstrap. |
| State contributor S3 | Distinct signed-in tenant A principal in `.acc3` | `astras4state/s3-tfstate` at first bootstrap. |
| State contributor S2 | Distinct signed-in tenant A principal in `.acc4` | `astras4state/s2-tfstate` at first bootstrap. S1 and S5 containers receive no initial grant. |
| Backup contributor | Proposed `.acc5` tenant A principal | `astras4backup/recovery` through a later plan after explicit approval. |
| Receipt publisher | Proposed S4 UAMI `astra-s4-receipt-publisher` | Custom Blob read/write role on `astras4receipts/canonical-releases`. Add after the UAMI exists and the immutable container is in place. Use exact GitHub OIDC subjects. |
| App receipt reader | S2 App `app-receipts` UAMI | Blob Data Reader on `astras4receipts/canonical-releases`. Add after S2 preparation creates the UAMI and before canonical S2 delivery. |
| GitHub receipt reader | Separate S4 UAMI for reconciliation discovery | Blob Data Reader on the same receipt container. Configure before enabling canonical reconciliation. Review any later eligibility credential separately. |

The first plan omits `backup_operator_id`, `receipt_publisher_id` and `receipt_reader_ids`. It creates all containers and locks receipt retention without granting those roles. After the S4 state migration, create the publisher and GitHub reader UAMIs and their federated credentials in the S4 group through separately authorized IAM work. Read the publisher's actual principal ID with `az identity show -g astra-s4-shared -n astra-s4-receipt-publisher --subscription "$S4_SUB" --query principalId -o tsv` under `.acc1`. Read the GitHub reader principal ID using its approved UAMI name. Load the S2 App reader's actual principal ID from the `receipt_reader_principal_id` output of the approved S2 environment preparation. Add only approved IDs to the private `access` object, preserving existing assignments, and review a fresh saved plan for each stage. Use each GitHub UAMI's client ID for GitHub configuration and its principal ID for Azure RBAC. [Exact OIDC credentials](../../scripts/release/README.md#separately-reviewed-default-branch-transition)

Export the approved subscription and tenant variables, `S4_OPERATOR_IPV4`, `S4_BUDGET_STARTS_AT` (first day of the budget month in UTC), `S4_BUDGET_EMAIL`, `S4_RECEIPT_RETENTION_DAYS` and `PRIVATE_DIR` in the operator's shell. Invoke `bash` for this procedure if the current shell is Zsh. Use the `m013_az` and `check_account` helpers from [Task 2.1](#task-21-review-boundary) in that Bash session. Run from the repository root. The budget recipient and locked retention require the approved values. This block builds private inputs and a saved plan.

```bash
set +x
set -euo pipefail
umask 077
: "${PRIVATE_DIR:?}" "${TENANT_A:?}" "${S4_OPERATOR_IPV4:?}" "${S4_BUDGET_STARTS_AT:?}"
: "${S4_BUDGET_EMAIL:?}" "${S4_RECEIPT_RETENTION_DAYS:?}"
AZURE_CONFIG_DIR="$HOME/.acc4" check_account "$S2_SUB" "$TENANT_A"
AZURE_CONFIG_DIR="$HOME/.acc3" check_account "$S3_SUB" "$TENANT_A"
export AZURE_CONFIG_DIR="$HOME/.acc1"
check_account "$S4_SUB" "$TENANT_A"
test "$(az account show --query id -o tsv)" = "$S4_SUB"
s2_principal=$(m013_az acc4 "$S2_SUB" ad signed-in-user show --query id -o tsv)
s3_principal=$(m013_az acc3 "$S3_SUB" ad signed-in-user show --query id -o tsv)
s4_principal=$(m013_az acc1 "$S4_SUB" ad signed-in-user show --query id -o tsv)
: "${s2_principal:?}" "${s3_principal:?}" "${s4_principal:?}"

repo_root=$(git rev-parse --show-toplevel)
private_root=$(realpath -e -- "$PRIVATE_DIR")
case "$private_root/" in "$repo_root/"*) exit 1;; esac
source_dir="$repo_root/infra/azure"
work=$(mktemp -d "$private_root/m013-s4.XXXXXXXX")
S4_STATE_ACCOUNT=astras4state
S4_VARS="$work/initial.tfvars.json"
jq -n \
  --arg subscription "$S4_SUB" --arg tenant "$TENANT_A" --arg ip "$S4_OPERATOR_IPV4" \
  --arg s2 "$s2_principal" --arg s3 "$s3_principal" --arg s4 "$s4_principal" \
  --arg start "$S4_BUDGET_STARTS_AT" --arg email "$S4_BUDGET_EMAIL" \
  --argjson retention "$S4_RECEIPT_RETENTION_DAYS" \
  '{target:{slot:"S4",subscription_id:$subscription,tenant_id:$tenant,
            location:"koreacentral",storage_prefix:"astras4"},
    access:{operator_ipv4:[$ip],state_operator_ids:{S2:$s2,S3:$s3,S4:$s4},
            receipt_retention_days:$retention},
    budget:{amount:10,starts_at:$start,email:[$email]}}' > "$S4_VARS"
unset s2_principal s3_principal s4_principal

mkdir "$work/bootstrap"
cp -R "$source_dir/modules" "$work/modules"
cp "$source_dir"/bootstrap/{main.tf,variables.tf,versions.tf,.terraform.lock.hcl} "$work/bootstrap/"
unset TF_DATA_DIR TF_WORKSPACE TF_CLI_ARGS TF_CLI_ARGS_init TF_CLI_ARGS_plan TF_CLI_ARGS_apply
terraform -chdir="$work/bootstrap" init -lockfile=readonly
terraform -chdir="$work/bootstrap" plan -input=false -var-file="$S4_VARS" -out="$work/bootstrap.plan"
terraform -chdir="$work/bootstrap" show -no-color "$work/bootstrap.plan" >"$work/bootstrap.review"
sha256sum "$work/bootstrap.plan"
```

After reviewing the exact saved plan and recording approval, verify its digest against the protected approved value and apply it from this same context.

```bash
check_account "$S4_SUB" "$TENANT_A"
printf '%s  %s\n' "${S4_APPROVED_PLAN_SHA256:?}" "$work/bootstrap.plan" | sha256sum -c -
terraform -chdir="$work/bootstrap" apply -input=false "$work/bootstrap.plan"
terraform -chdir="$work/bootstrap" output -json state_backend >"$work/backend.json"
jq -e --arg account "$S4_STATE_ACCOUNT" --arg tenant "$TENANT_A" \
  '.S4 == {storage_account_name:$account,tenant_id:$tenant,container_name:"s4-tfstate",key:"terraform.tfstate"}' \
  "$work/backend.json" >/dev/null
terraform -chdir="$work/bootstrap" state pull >"$work/local-before-migration.json"
az storage container show --account-name "$S4_STATE_ACCOUNT" --name s4-tfstate --auth-mode login -o none
cp "$source_dir/bootstrap/backend.tf" "$work/bootstrap/"
terraform -chdir="$work/bootstrap" init -migrate-state -lockfile=readonly \
  -backend-config="storage_account_name=$S4_STATE_ACCOUNT" \
  -backend-config="tenant_id=$TENANT_A" -backend-config="use_cli=true"
terraform -chdir="$work/bootstrap" state pull >"$work/remote-after-migration.json"
cmp -s <(jq -cS '[.lineage,.resources]' "$work/local-before-migration.json") \
        <(jq -cS '[.lineage,.resources]' "$work/remote-after-migration.json")
```

Complete migration only after the exact Blob scope is reachable with Entra and the S4 state principal's data-plane grant has propagated. Confirm the destination Blob is empty before accepting the first migration prompt. If any bootstrap operation fails after creating resources, inspect the local state and actual S4 resources and resume under review. Keep the protected original state until migration and recovery are verified.

Verify lock contention with a finite lease in the S4 maintenance window and no concurrent writer. Confirm the Terraform output reports a lock error. Then verify a normally locked refresh-only plan can proceed. Retain sanitized status and no state body.

```bash
(
  set -e
  lease=$(az storage blob lease acquire --account-name "$S4_STATE_ACCOUNT" \
    --container-name s4-tfstate --blob-name terraform.tfstate --lease-duration 60 --auth-mode login -o tsv)
  trap 'az storage blob lease release --account-name "$S4_STATE_ACCOUNT" --container-name s4-tfstate --blob-name terraform.tfstate --lease-id "$lease" --auth-mode login -o none' EXIT
  if terraform -chdir="$work/bootstrap" plan -refresh-only -input=false -lock-timeout=5s \
      -var-file="$S4_VARS" >"$work/lock-check.log" 2>&1; then
    exit 1
  fi
  rg -q 'Error acquiring the state lock|LeaseAlreadyPresent' "$work/lock-check.log"
)
terraform -chdir="$work/bootstrap" plan -refresh-only -input=false -var-file="$S4_VARS"
```

Verify each assignment using the actual distinct state principals and stable network path. `az storage blob list --account-name "$S4_STATE_ACCOUNT" --container-name s2-tfstate --auth-mode login --query 'length(@)' -o tsv` should work as S2 and receive a data-plane authorization error as S3, then reverse the checks. Repeat against S4. Under the backup principal test `az storage blob list` on the backup account's `recovery` container and verify denial on state and receipts. Verify receipt reader write denial and anonymous access denial. With authorization for a retained synthetic probe name in the receipt container, use `az storage blob upload --auth-mode login --if-none-match '*' --overwrite false` with the receipt publisher and a protected test file. Require the repeat conditional create and an explicit overwrite/delete of only that probe to fail, verify its bytes separately, and record retention and principal scope. Arrange disposition of that locked probe before writing it. On completion retire the temporary bootstrap grants. Retain the original local snapshot in approved encrypted recovery storage, or dispose of it using the storage medium’s approved deletion procedure after validating recovery. Remove saved plans and incidental local copies under the same policy. [Entra Blob authentication and locking](https://developer.hashicorp.com/terraform/language/backend/azurerm)

## S2/S3 VM maintenance

Configure `operations.earliest_start` and `operations.shutdown` from the recorded owner approval in UTC, with at least 12 hours off and a shutdown delay margin. No Azure auto-start. Verify that exact native schedules are enabled for both nodes, record measured deallocation times and wait for the minimum off interval before the next start. After a fresh owner approval for a window change, use a reviewed schedule-only plan while compute is closed and align the protected App host window configuration before startup.

Plan VM creation, replacement or recovery from the same checked, initialized Terraform scope. For power-on plans set `compute.startup` to the exact pair, short UTC expiry and approval reference. The protected approval JSON binds `plan_sha256`, `target` from `plan_target`, `backend_account`, `operation`, `role` for single-VM actions, `expires_at`, `approval_ref`, `startup_approval_ref` and `window_ref`. Run the apply in an attended terminal with `--emergency-cli` pointing to the separate scoped operator profile. Keep deployment activation and workload admission closed. The guard reserves two minutes in the approved window for Azure readback or a graceful stop. Initial creation needs no prior off-time record. Observe all existing VMs deallocated before a power-on plan.

For one replacement, use an isolated reviewed root with an override allowing replacement of `azurerm_linux_virtual_machine.node` and, for App only, `azurerm_virtual_machine_data_disk_attachment.app`. Leave `azurerm_managed_disk.app` protected. Save a plan with `-replace='azurerm_linux_virtual_machine.node["app"]'` plus `-replace='azurerm_virtual_machine_data_disk_attachment.app[0]'` for App, or use only the Judge VM address for Judge. Verify one delete-before-create VM, the same size, names, NIC/IP and original disk at LUN 0. Plan to replace that VM's existing schedule or create its missing schedule. The other VM and schedule stay in place. Remove the override after the apply and check the clean plan. Keep the original NICs, IPs and App disk in state.

If Terraform, native schedule creation or Azure readback fails or is interrupted, the guard stops Terraform and polls both exact VM targets using the independent emergency profile. It deallocates a visible VM once its provisioning operation settles, even if the other VM is pending or absent. Keep admission closed and inspect the Azure Activity Log, actual VM provisioning and power states, and remote state. An absent VM during an in-flight operation is uncertain. If the guard cannot resolve the state within its bounded reconciliation, resume the independent emergency check and record the observed result before any new apply. Once reconciled, review a fresh plan for the exact missing VM and required schedules, or an isolated maintenance plan to repair missing schedules and the App attachment on the existing deallocated pair. Verify the active schedules and the App LUN and UUID before workloads or testers return.

Use the deallocate-only emergency profile when an early or scheduled stop leaves either state uncertain. The script checks both Azure instance views and exits nonzero unless both are deallocated.

```bash
AZURE_CONFIG_DIR="$EMERGENCY_CLI" python3 infra/azure/lifecycle/emergency.py \
  --slot s3 --subscription "$S3_SUB"
```

For interrupted VM provisioning, add `--reconcile-creation` so the emergency path also checks Azure provisioning state before treating an instance view as settled.

## S3 provision and deploy

Run only following Task 2.1 clearance and separate authorization. Set the protected S3 CLI profile and verify its subscription and tenant. Keep the reviewed S3 variables, plans and approval files in a private operator directory. `S3_PREP_VARS` has compute and delivery disabled and creates neither VMs nor schedules. `S3_COMPUTE_VARS` binds the approved compute window, pinned image, operator public key and App disk filesystem UUID. The compute plan adds each VM and its dependent native schedule. Configure the S3 environment and repository workflow in the separately authorized registration step before live automated delivery. S4 bootstrap must already be verified. [Release workflow registration](../../scripts/release/README.md#separately-reviewed-default-branch-transition)

For an already verified preparation, use its initialized private Terraform root and skip the preparation apply. Save a fresh compute plan inside the approved UTC window with an exact-pair startup reference and expiry within 30 minutes. Reserve time for the bounded emergency reconciliation and at least 30 minutes before native shutdown. After final approval of that digest, open an attended terminal with the S3 infrastructure CLI profile and select S3 in the independently signed-in emergency profile. The guard checks both profiles and the approved emergency principal. Keep the App disk attachment, native schedules and both VM readbacks in the initial handoff before running any protected guest setup.

```bash
set -euo pipefail
set +x
export AZURE_CONFIG_DIR="$S3_CLI" TF_DATA_DIR="$S3_PRIVATE/terraform-data"
test "$(az account show --query id -o tsv)" = "$S3_SUB"
test "$(az account show --query tenantId -o tsv)" = "$TENANT_A"
s3root="$PWD/infra/azure/environment"
terraform -chdir="$s3root" init -input=false -lockfile=readonly \
  -backend-config="storage_account_name=$S4_STATE_ACCOUNT" \
  -backend-config="container_name=s3-tfstate" -backend-config="key=terraform.tfstate" \
  -backend-config="tenant_id=$TENANT_A" -backend-config="use_cli=true"
terraform -chdir="$s3root" plan -input=false -var-file="$S3_PREP_VARS" -out="$S3_PRIVATE/prep.tfplan"
terraform -chdir="$s3root" show -no-color "$S3_PRIVATE/prep.tfplan" > "$S3_PRIVATE/prep.review"
sha256sum "$S3_PRIVATE/prep.tfplan"
# After recording approval of the exact maintenance plan:
python3 "$s3root/reviewed-apply.py" --check "$S3_PRIVATE/prep.tfplan" "$S3_PREP_APPROVAL"
python3 "$s3root/reviewed-apply.py" "$S3_PRIVATE/prep.tfplan" "$S3_PREP_APPROVAL"

terraform -chdir="$s3root" plan -input=false -var-file="$S3_COMPUTE_VARS" -out="$S3_PRIVATE/compute.tfplan"
terraform -chdir="$s3root" show -no-color "$S3_PRIVATE/compute.tfplan" > "$S3_PRIVATE/compute.review"
sha256sum "$S3_PRIVATE/compute.tfplan"
# After fresh owner approval of the exact compute plan within its active window:
python3 "$s3root/reviewed-apply.py" --check "$S3_PRIVATE/compute.tfplan" "$S3_COMPUTE_APPROVAL"
python3 "$s3root/reviewed-apply.py" --emergency-cli "$EMERGENCY_CLI" \
  "$S3_PRIVATE/compute.tfplan" "$S3_COMPUTE_APPROVAL"
terraform -chdir="$s3root" output -json vm_ids > "$S3_PRIVATE/vm-ids.json"
APP_ID=$(jq -er .app "$S3_PRIVATE/vm-ids.json")
JUDGE_ID=$(jq -er .judge "$S3_PRIVATE/vm-ids.json")
az vm get-instance-view --ids "$APP_ID" --query "instanceView.statuses[?starts_with(code,'PowerState/')].code" -o tsv
az vm get-instance-view --ids "$JUDGE_ID" --query "instanceView.statuses[?starts_with(code,'PowerState/')].code" -o tsv
```

The initial App mount fails closed until the authorized operator initializes the new blank LUN 0 as ext4 with the previously approved UUID. Verify the target disk and blank state before formatting. Never format a retained disk. Complete protected host bootstrap, per-role credentials, backing services and installation of the exact reviewed rehearsal receipts under the [activation procedure](lifecycle/README.md#host-configuration-and-authority). Run the App mount check and `/usr/local/bin/k3s kubectl get nodes` through the approved private guest path. Keep workload admission closed until that verification and the separate deployment approval.

If Azure leaves a VM outside Terraform state after a failed creation, retain the failed plan, state pull and actual inventory. Reconcile outstanding operations and independently verify both power states as deallocated. Review adoption or recovery of that exact resource before another plan or apply. A subsequent `provisioningState=Succeeded` after deallocation does not prove guest provisioning. Do not retry creation over it, remove state, taint or destroy retained resources. Require both native schedules and VM-agent readiness before bootstrap or workload admission.

For the approved S3 Gmail path, set `network.smtp_submission=true` in the protected S3 inputs. It adds `Egress-Gmail-Submission` at priority 105 to the existing App NSG, outbound Allow TCP, source App's exact private IPv4, source port `*`, destination `Internet`, destination port `587`. Gmail addresses rotate, so an NSG cannot restrict this to `smtp.gmail.com` by FQDN. The testing overlay adds the corresponding public IPv4 TCP 587 egress to Auth only, excluding private, link-local and loopback ranges. SMTP remains opt-in at the NSG and absent from the S2 Pod policy. Apply only through the reviewed recovery plan and protected platform bootstrap. Preserve Judge rules, host metadata restrictions and all existing deny rules. Verify STARTTLS and authentication from S3 without sending a message. Operator authentication does not establish S3 egress.

For the failed initial Judge creation, prepare one consolidated approval that binds the exact orphan VM ID and unique `vmId`, its disposable OS disk, all retained resource IDs, the saved Terraform preview and the S3 Auth policy. Confirm Judge has no data disks or cloud identity, and that its NIC deletion option is detached or unspecified (Azure's detach default). Independently observe both VMs deallocated. After approval and the off-time/window checks, delete only that orphan and its now-unattached OS disk. Preserve App, both NICs and public IPs, the App disks and every tracked instance. Verify the exact Judge NIC is free and unchanged. Never remove state entries or disable retention protections to clear the orphan.

The corrected NSG preserves Azure's provisioning access to IMDS. Cloud-init uses IMDS for network configuration, SSH keys and its pre-provisioning gate; a pre-existing NSG deny can prevent it reaching the host bootstrap. The required host firewall runs after cloud-final and before k3s. It still denies all Judge host metadata, limits App metadata to its two service users, and denies Pod metadata and direct management access. Keep sandbox networking and Pod policy unchanged. Both VM definitions enable managed boot diagnostics without a separate storage account. Treat the generic provisioning error as a likely IMDS dependency failure until guest observations confirm it. [Cloud-init Azure datasource](https://docs.cloud-init.io/en/latest/reference/datasources/azure.html) · [Azure troubleshooting](https://learn.microsoft.com/en-us/azure/virtual-machines/linux/cloud-init-troubleshooting) · [Managed boot diagnostics](https://learn.microsoft.com/en-us/azure/virtual-machines/boot-diagnostics)

A recovery preview has no live startup grant. Its consolidated approval may explicitly permit a fresh saved plan at the eligible window with the same `scope_sha256`; only the short-lived `compute.startup` input is excluded from that binding. Variables, configuration, resource changes, drift and outputs remain bound. The runner also verifies the fresh plan's own SHA-256 and deadline. Stop for any changed scope. Keep the grant within 30 minutes and no later than 17:40 UTC, leaving bounded reconciliation and a further 30 minutes before the 18:30 cutoff. Verify at least 12 hours of observed off-time and audit intervening power operations before any creation or startup. A fresh grant does not waive off-time.

Run the attended guard with `.acc3` and independent `.acc1`. The consolidated Judge recovery permits only the exact IMDS-rule removal, App SMTP addition and managed-diagnostics-only App update alongside Judge and its schedules. It rejects other VM, NSG, disk, network or IAM mutations. Verify both native schedules immediately afterward; the survivor App must still be deallocated. Start only App under the same authorized pair/window grant after its off-time checks; the new Judge has already started through authorized creation. Reuse the existing blank-disk check and approved filesystem UUID, protected host package, exact receipts, verified MinIO archive, runtime credentials and fixtures. Never format an existing filesystem. Keep admission closed through bootstrap and stop/deallocate independently if a required gate fails or time is insufficient.

Before subsequent manual starts, require both schedules to match the current approved settings. Verify both actual deallocated states and at least 12 hours of observed off-time, then start within the approved UTC window. Use the current approved variables file if the window has since changed.

```bash
set -euo pipefail
for vm_id in "$APP_ID" "$JUDGE_ID"; do
  az resource show --resource-group astra-s3 --resource-type Microsoft.DevTestLab/schedules \
    --name "shutdown-computevm-${vm_id##*/}" -o json |
    jq -e --arg id "$vm_id" --slurpfile approved "$S3_PREP_VARS" '
      $approved[0].operations as $ops |
      .tags.owner_approval == $ops.approved and
      (.properties | .status == "Enabled" and .taskType == "ComputeVmShutdownTask" and
        (.targetResourceId | ascii_downcase) == ($id | ascii_downcase) and
        .timeZoneId == "UTC" and .dailyRecurrence.time == $ops.shutdown and
        (.notificationSettings | .status == "Enabled" and .timeInMinutes == 30 and
          .emailRecipient == $ops.alert_email and (.webhookUrl // "") == ""))
    '
done
```

After actual readiness, set `WINDOW_APPROVAL` to the recorded current owner approval reference. Send only this non-secret reference and UTC date through Azure Action Run Command. Initialize the journal only on the first new S3 setup. The routine workflow must remain disabled until the scoped role, federation and other live gates pass.

```bash
# Initial setup only, on the verified new App data disk:
az vm run-command invoke --ids "$APP_ID" --command-id RunShellScript \
  --scripts '/usr/bin/python3 -B /usr/local/libexec/astra/app/host_services.py delivery initialize' -o json
window_payload=$(jq -cn --arg approval "$WINDOW_APPROVAL" --arg date "$(date -u +%F)" \
  '{approval:$approval,date:$date}' | base64 -w0)
az vm run-command invoke --ids "$APP_ID" --command-id RunShellScript \
  --scripts "/usr/bin/python3 -B /usr/local/libexec/astra/app/host_services.py delivery open $window_payload" -o json
jq -ce '{slot:"s3",action:"deploy",source,digest:.bundle,fallback_source:.source,fallback:.bundle}' \
  "$S3_REHEARSAL_RECEIPT" > "$S3_PRIVATE/deployment.json"
gh workflow run staging-deploy.yml --repo nvawntien/astracode --ref main \
  -f "request=$(cat "$S3_PRIVATE/deployment.json")"
```

The maintainer reviews the frozen request in `s3-delivery`. Record the precise run ID, then use `gh run watch "$S3_DEPLOY_RUN" --repo nvawntien/astracode --exit-status` and confirm the staged release and smoke artifact. Stop at a missing mount, native schedule, protected transport or observed release mismatch and keep tester access closed. Verify standby and emergency shutdown using the scoped profile.

## Environment retirement

Close tester access before an early stop with the protected App guest command `host_services.py delivery close`. Observe the drain and deallocate both VMs. Retain the required data, state and receipts. Budget credits and expenses can continue while VMs are off. Review any disk, network, schedule or other resource removal separately after measuring final inventory and cost.

## Operational acceptance while compute is off

Reconcile the [Task 2.4 matrix](../../docs/evidence/m0-13-phase-a.md#november-30-task-24-read-only-acceptance) before proposing another live drill. Reuse actual prior early shutdown and emergency deallocation evidence. A configured native schedule does not prove a scheduled stop occurred, and configured budget recipients do not prove delivery. Preserve the original failed recreation clock; do not rebuild an environment to replace that result.

Use the approved private S3 binding and initialized Terraform root. Store raw responses under the protected operator directory with mode 0600; billing responses contain private identifiers and recipients. These Bash commands are read-only. The Cost Management query is a POST for retrieval, with an existing private request body containing `ActualCost`, the observation interval, daily `PreTaxCost` sum and `ResourceId`/`ServiceName` grouping.

```bash
set -euo pipefail
set +x
umask 077
export AZURE_CONFIG_DIR="$HOME/.acc3"
az monitor metrics list --resource "$APP_ID" --subscription "$S3_SUB" \
  --metric 'Percentage CPU' 'Available Memory Bytes' 'CPU Credits Remaining' \
  'OS Disk IOPS Consumed Percentage' 'Data Disk IOPS Consumed Percentage' \
  --start-time "$OBSERVATION_START" --end-time "$OBSERVATION_END" \
  --interval PT1M --aggregation Average -o json > "$S3_PRIVATE/app-metrics.json"
# Repeat for the exact Judge ID; retain null/zero samples and sampling intervals.
az rest --method post --url "https://management.azure.com/subscriptions/$S3_SUB/providers/Microsoft.CostManagement/query?api-version=2025-03-01" \
  --body "@$S3_PRIVATE/cost-query-input.json" -o json > "$S3_PRIVATE/actual-cost.json"
az rest --method get --url "https://management.azure.com/subscriptions/$S3_SUB/providers/Microsoft.Consumption/budgets?api-version=2024-08-01" \
  -o json > "$S3_PRIVATE/budgets.json"
az rest --method get --url "https://management.azure.com/subscriptions/$S3_SUB/providers/Microsoft.CostManagement/alerts?api-version=2025-03-01" \
  -o json > "$S3_PRIVATE/budget-alerts.json"
# First verify this private billing profile's subscription association is S3.
az rest --method get --url "https://management.azure.com$BILLING_PROFILE_ID/providers/Microsoft.Consumption/credits/balanceSummary?api-version=2024-08-01" \
  -o json > "$S3_PRIVATE/credit-balance.json"
az rest --method get --url "https://management.azure.com$BILLING_PROFILE_ID/providers/Microsoft.Consumption/lots?api-version=2024-08-01" \
  -o json > "$S3_PRIVATE/credit-lots.json"
terraform -chdir="$S3_REVIEWED_ROOT" state pull > "$S3_PRIVATE/acceptance-state.json"
terraform -chdir="$S3_REVIEWED_ROOT" plan -input=false -lock-timeout=30s \
  -detailed-exitcode -var-file="$S3_CURRENT_VARS" \
  -out="$S3_PRIVATE/acceptance-drift.tfplan" > "$S3_PRIVATE/acceptance-drift.log"
```

Compare state lineage, every managed resource ID, disk identity/attachment and native schedule targets with the accepted snapshot. Query `Microsoft.Authorization/permissions` at both exact VM scopes and outside the workload RG with `.acc1` to assess effective emergency rights without attempting forbidden mutations. Record subscription Reader separately from the deallocate-only custom role. Use independently authenticated `.acc1` instance views for terminal power-state confirmation; a successful submitted power command alone is insufficient.

If live evidence is missing, obtain one bounded owner approval for the exact pair, fresh startup grants, protected release context, cost allowance, off-time, cutoff and independent cleanup. Do not reuse the Task 2.3 exception. Check actual off-time and intervening Azure activity again at execution. Native-shutdown and controlled partial-cleanup drills must preserve normal policy and retained data; never interrupt an active migration or Terraform apply. Re-enable delivery only if explicitly authorized, require the real Environment approval, then restore both flags false. Keep tester admission closed at the final checkpoint. Do not lower budget thresholds or generate artificial spend to manufacture a notification; retain the delivery gap until actual supported evidence or an explicit owner decision exists.


### Authorized S2 member access

S2 normally operates only during an owner-approved session within **07:00–11:00 UTC (14:00–18:00 Vietnam)**; startup is manual. Before inviting a member, the operator records their approved public IPv4 privately, reviews an App-only HTTPS `/32` ingress plan, and verifies the current public egress if VPN/network changes. Do not open management ports or replace the allowlist with unrestricted ingress.

Issue each authorized member a dedicated client certificate under the existing staging tester CA. Keep its private key and any password-protected browser-import bundle outside Git, workflow artifacts, chat and logs; deliver them through the owner's approved private channel, with the import password sent separately. The member imports the client identity into their browser/OS certificate store, opens `https://staging.astracode.app` during the active session, and selects that identity if prompted. Browser trust must validate the server chain and hostname; do not bypass certificate errors. mTLS grants only access to the staging edge: the member must separately sign in with their own approved application account and normal role. Do not distribute moderator or infrastructure credentials.

For actual member acceptance, the designated member confirms browser HTTPS, signs in, opens the published synthetic problem, submits the deterministic fixture and observes the expected verdict. Record the session/run and outcome without account identifiers, passwords, certificate keys or submission secrets. An operator curl check or private smoke run does not substitute for that member observation. After acceptance, close admission, remove temporary member ingress through the reviewed plan, disable temporary flags and independently verify VM deallocation. Certificate or IP problems leave access closed until resolved.

## S1 continuous production preparation

Use the existing environment root in an isolated checkout. Resolve the approved
tenant and subscription from live account metadata. Never select S4 by CLI
default. Verify both storage accounts in the independent operations subscription.
Supply a private target with slot `S1`, prefix beginning with `astras1`, its own
tenant and subscription, and `state_container = "s1-tfstate"`. Supply the
independently checked four-slot `approved_subscription_ids` map. Bind the
AzureRM backend explicitly to S4, `astras4state/s1-tfstate/terraform.tfstate`,
the dedicated protected state OIDC federation and the default workspace.
Set backend `client_id` from `STATE_CLIENT`, `use_oidc=true`, `use_cli=false`
and `use_azuread_auth=true` as in the protected S1 state verification job.
Keep the AzureRM provider on a separate federated service principal signed
in to the isolated Azure CLI context for S1. Unset all `ARM_*` overrides.
The Reader is only for planning. An apply identity needs separate approval.
Keep native locking. Do not migrate,
copy, force-unlock or rebind an existing state.

Use `operations.approved = "s1-continuous"`, dedicated emergency identity and
budget contacts. The native schedules remain disabled. Leave deployment
federation and SMTP off. Use the separate 10.71.0.0/24 VNet, without tester
ranges. App ingress defaults closed. Public App TCP443 requires a separate
launch decision and reviewed network plan. The initial reviewed-apply guard
rejects changes to existing S1 resources and any drift. Until the exact S1 runtime
inventory is reviewed, the loader receives no secret grants. Never include an issuer.

Prepare the base with compute disabled. Register required resource providers
and verify real quota, SKU eligibility, credit expiry and S4 scoped access
before a live plan. Use `terraform plan -input=false -lock-timeout=5m
-var-file="$PRIVATE_INPUTS" -out="$PROTECTED_PLAN"` with private paths outside
the checkout. Review every resource, role, network boundary, retention setting
and cost before authorizing the exact SHA-256 of the binary plan. Protect the
plan and JSON as secrets. Prepare compute separately after base verification,
with an approved fresh disk UUID, pinned OS version, dedicated SSH public key
and a creation authorization for exactly the two S1 VM IDs. Preserve retained
storage across failures. Stop new compute through the existing emergency pair
procedure if necessary. Never destroy the data disk as rollback.

Application releases use GitOps independently of this provisioning procedure.

For S1 only, run the reviewed-plan entry point with Python packages
`protobuf==6.33.5` and `msgpack==1.1.2`. It compares the embedded Terraform
1.13.5 plan backend to the initialized Entra backend and checks the default
workspace. Include `s4_subscription_id` in the private approval and bind it
as the backend subscription. Pin `state_client_id`, `provider_client_id`,
`state_lineage` and integer `state_serial` from independently verified identity
and protected state readback in the approval. Compare the saved plan snapshot
and live state again in the protected context, including for `--check`.
Never print the full state. If either value changes, stop and replan. A different account, container, key or state store fails closed.

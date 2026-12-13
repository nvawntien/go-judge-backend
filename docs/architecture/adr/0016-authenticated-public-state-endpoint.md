# ADR-0016 — Authenticated public Terraform state endpoint

| Field | Value |
| --- | --- |
| Status | Accepted |
| Approval | Explicit Orchestrator decision on2026-12-11; implementation/evidence review remains separate |
| Date | 2026-12-11 |
| Change | allow-authenticated-state-access |
| Supersedes | ADR-0004 only for IP-based network restrictions on the existing astras4state endpoint |

## Context

Source-address discovery repeatedly disagreed between HTTPS reflectors, including direct TLS probes. Correct container-scoped Entra permissions could not initialize the S2 Terraform backend. Temporary firewall maintenance prevented preparation of the mandatory native shutdown plan. This small project needs a repeatable authenticated state path rather than dependence on an operator IP address.

## Decision

The Orchestrator explicitly authorizes permanent public network reachability for **astras4state**: publicNetworkAccess Enabled and network default action Allow, with no IP allowlist. Anonymous Blob access and Shared Key access remain Disabled. Keep Entra authentication, existing private containers and container-scoped RBAC, HTTPS/TLS policy, native Blob leases, state lineage, versioning/retention and resource identities. Do not grant additional permissions, change state contents or other storage accounts.

Normal state access must not discover an operator IP, add/remove temporary state firewall rules or restore default-deny. The old optional state_operator_ipv4 input is accepted but ignored for compatibility; operator_ipv4 still controls the separately protected backup account. Backup and receipt network/authentication policies are unchanged. Accepted ADR-0004 remains the immutable historical record; its other provisions remain in force.

## Trade-off and authority

The owner explicitly accepts increased exposure of the authenticated endpoint and removal of an IP-based defense layer to eliminate demonstrated network-dependent failures. Public reachability is not anonymous data access. Credentials/RBAC remain the authorization boundary. The decision neither exposes backup storage nor authorizes production changes, other containers, new infrastructure, state reset/lock breaking or protected deployment bypass. A future network-policy reversal requires another owner decision; never silently restore Deny.

## Acceptance evidence

Implementation must pass focused bootstrap isolation/authentication tests and prove exact account readback, Entra S2 access, retained lineage and native locking. Preserve the old denied-access results as historical evidence. Source tests, actual operating evidence, independent technical review and protected merges are separate. S2 startup still requires its own valid operating window, reviewed shutdown plan and emergency prerequisites.

# learning-staff-website Specification

## Purpose
Let authorized staff draft, validate, preview and publish roadmap definitions with explicit control over learner visibility.

## Requirements

### Requirement: Explicit staff authoring
Moderator/Admin website users SHALL create a local blank/template draft or open an exact definition ID. Templates/preview SHALL not persist. The editor SHALL support ordered nodes, prerequisites, Markdown preview, exact practice/resources, explicit draft/publication, immutable edit ID/track and existing design primitives.
#### Scenario: Publish a definition
- **WHEN** staff selects/edits a template and explicitly saves/publishes
- **THEN** exact owning DTOs are sent and authoritative GET must confirm state before a saved indication

### Requirement: Safe validation and recovery
The client SHALL validate bounded IDs, duplicate nodes/practice, unknown/self/cyclic prerequisites, required fields and safe URLs without inventing owner/progress. Staff operations SHALL use current Auth credentials, no automatic mutation replay and GET reconciliation after uncertain outcomes. Retired authority/401/403 SHALL remove privileged state and old replies SHALL not affect the current editor.
#### Scenario: Uncertain save
- **WHEN** a save outcome cannot be verified
- **THEN** editing/repeated mutation stops and explicit GET reconciliation is offered
#### Scenario: Authority retirement
- **WHEN** authority retires or the server denies access
- **THEN** loaded privileged content disappears and retired work cannot replay under a replacement account

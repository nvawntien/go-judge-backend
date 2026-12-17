## MODIFIED Requirements

### Requirement: Standard rating release binding
The standard runtime SHALL compose historical Auth evidence with the approved disciplinary policy and the F-22 policy bound to the contest at creation. The previously approved deferred F-22 declaration SHALL remain valid only for contests created under that declaration and within its immutable cutoff coverage. A contest created with tab-switch deterrence SHALL use the owning switch evidence and SHALL NOT fall back to the deferred declaration.

#### Scenario: Policy changed after creation
- **WHEN** either policy or coverage differs from the creation binding or the binding is absent
- **THEN** a nonempty application remains pending without changing standings, history or completion publications

#### Scenario: Prospective tab-switch coverage
- **WHEN** a covered participant records a third distinct qualifying switch and subsequently solves a problem
- **THEN** their solve remains in the standings and the participant is ineligible for a rating change
- **AND** historical rating applications and the separate disciplinary policy remain unchanged

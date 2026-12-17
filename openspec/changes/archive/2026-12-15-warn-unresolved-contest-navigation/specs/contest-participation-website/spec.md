## ADDED Requirements
### Requirement: Honest unresolved-operation lifetime
The website SHALL explain that unresolved official submission recovery is scoped to the mounted account/route workspace. It SHALL warn on reload/close and confirm ordinary same-window navigation links while the original operation has no confirmed receipt, without persisting or automatically replaying it.
#### Scenario: Cancel leaving an uncertain submission
- **WHEN** the learner cancels the leave confirmation
- **THEN** the workspace retains the exact original operation/source and offers explicit original retry without another mutation
#### Scenario: Confirmed receipt or retired workspace
- **WHEN** a receipt is confirmed or the account/route workspace retires
- **THEN** old leave warnings are removed and no original operation is automatically recreated or replayed after reload

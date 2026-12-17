## ADDED Requirements

### Requirement: Reconciling round visibility and credential-bound ranking preview in Contest catalog
The Contest catalog (`/contests`) SHALL display confirmed rounds in the `reconciling` state explicitly while official standings are finalizing, and SHALL label catalog counts according to their actual scope (current page finished rounds versus total confirmed rounds) without claiming global completion from a single page. Its Global Contest Ranking preview panel SHALL bind stored responses to the requesting credential token so switching accounts or signing out immediately suppresses the previous account's personalized `mine` standing during render.

#### Scenario: Confirmed round enters reconciling state
- **WHEN** a confirmed Contest has passed its end time and the owning service reports `status: "reconciling"`
- **THEN** the Contest catalog continues displaying the round with an explicit finalizing-standings indicator rather than dropping it between live and finished sections

#### Scenario: Account switches while Contest ranking preview refreshes
- **WHEN** user A views `/contests` with a personalized `mine` standing and the session switches to user B while user B's leaderboard response is still in flight
- **THEN** user A's standing is suppressed synchronously on render until user B's own response resolves

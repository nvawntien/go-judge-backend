# progress.md — expose-public-profile-identity

## Verified state
- Branch codex9/public-profile-identity from developb8c8d343. Baseline make test-quick PASS32/32strict.
- Explicit owner privacy amendment recorded in1297645648465 BEFORE code;owning MODIFIED user-profile delta/API contract written and strict-validated before implementation. Canonical specs not edited directly.
- Focused application/HTTP unit/race/vet PASS. Full make test PASS: Go unit/vet/race,859website/44files,typecheck/build,contracts/lifecycle,Compose,strict33/33. Log public-profile-full.log;host Node25 webstorage flag only,CI Node22 unchanged.

## Last session
- Added ONLY GetProfileResponse.id and owning mapper field;existing GetProfile eligibility runs first,then canonical/nonzero UUID validation. Nil/corrupt source returns existing sanitized internal error without partial profile. No route/lookup/discovery/session/JWT/Membership/frontend change.
- New actual HTTP+usecase regressions pass:eligible profile returns exact canonical source ID despite spoofed header/query ID;remaining public allowlist/private-marker exclusions;inactive/unverified/suspended/hidden/missing uniform404/no ID;nil/source failure/malformed/zero/noncanonical identity internal500/no data/raw private diagnostics. Existing profile test fixture adapted to valid UUID.
- Existing profile/search/statistics exposure unchanged except approved id on successful profile. Rating endpoints retain independent current Auth visibility every read;UUID is never a credential/grant. Existing profile.rating is not an unavailable-Contest-rating fallback.

## Broken or unverified
- Exact-head hosted CI/designated technical review and publication handoff pending. Policy approval is not fabricated source PASS or deployment success.
- No new env,secret,flag,service,migration,proto/event,gateway/native registration,private listener or platform edit. Other Auth/Email/history work stays in its own PRs.

## Next action
- Publish small develop PR with focused exact-head review and handoff data.id to Codex1/Codex3 through129. No new backend endpoint or rating-visibility relaxation.

Merged in #185 at 35438f7c. The public rating client now consumes profile.id. S2 verified the public rating and statistics after reload on release 431a67e9.

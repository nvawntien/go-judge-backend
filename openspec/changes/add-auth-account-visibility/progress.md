# progress.md — add-auth-account-visibility

## Verified state
- Isolated codex9/auth-contest-eligibility from developb294a1d8. Baseline make test-quick PASS (31/31 strict).
- New canonical-ID/current-state domain,CurrentAccountStateReader and user.NewAccountVisibility(reader).Visible(ctx,userID)(bool,error) implemented. Focused unit/race/vet PASS.
- Full make test PASS: Go unit/vet/race,764 website tests/typecheck/build,contracts/lifecycle,Compose,strict32/32. Log /home/vantien/.cache/astracode-codex9/logs/auth-visibility-full.log. Host Node25 uses documented --no-experimental-webstorage to expose actual jsdom storage,CI Node22 unchanged.

## Last session
- No cache; earlier caller/two-second bound; canonical nonzero UUID; active+explicitly unsuspended only. Missing/inactive/suspended all false,nil; source failure sanitized unavailable. Bool-only interface excludes role,email and private account evidence.
- Only NEW files. Existing User,Membeship,JWT,public resolver/router/container/config,migrations,native/event/platform files untouched. Constructor does no SQL or registration.
- Verified-username statement path with exact returned UserID correlation remains existing; this UUID seam supplies only current profile/history visibility,never historical cutoff eligibility.

## Broken or unverified
- No actual private registration or live SQL/native acceptance claimed. Codex1 owns dedicated pool/listener/native mapping.
- Existing Auth has no activation/suspension history; pre-enrollment cutoff remains unknown. Separate candidate history/schema/writer contract is being coordinated through Issue129.
- Exact-head hosted CI and independent review await publication. Tasks1.4/1.5 have source/test documentation but require constructor/PR handoff.

## Next action
- Publish small current-visibility PR and exact-head review request,then share concrete constructor via129. Implement history as separate additive candidate after source contract coordination; no active migration allocation or own F22/disqualification subsystem.

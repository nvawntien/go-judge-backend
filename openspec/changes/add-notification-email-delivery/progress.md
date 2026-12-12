# progress.md — add-notification-email-delivery

## Verified state
- Accepted SMTP102 and Email108 are merged (c1d7dba4/6ef99427);Auth185/165/179 and KPI160 also merged. Original exact-source SMTP/schema3 SQL/private Auth evidence remains scoped and preserved. No external activation inferred.
- Resumed at actual develop74fc5daa. make test-quick PASS before edits;no Harness-specific file/module AGENTS beyond root instructions present.
- Issue1077647466744 failure preserved: parent_SIGKILL read /proc/PID/status returned ESRCH after helper disappearance. Later successful publication did not repair that defect.

## Last session
- D03/D05 narrow regression correction: test-only process-status classifier accepts os.ErrNotExist/ENOENT and ESRCH via errors.Is. Permission/EPERM/EIO/closed-file/unknown text errors are rejected. Existing parent/child ownership,SIGSTOP/SIGKILL,exit status,socket EOF,orphan handling,one-second observation and PID/deadline assertions unchanged.
- Deterministic wrapped-ESRCH regression FAILED against old classification,log smtp-observation-reproduced.log. Correction then PASS: TestSMTPProcessStatusGone and real TestSMTPAdapter/parent_SIGKILL with -race -count=20;20 real parent-death tests verified,13.840s. Log smtp-observation-focused.log. No retries-until-green,sleeps,test skips or runtime transport change added.
- Actual make test PASS:Go unit/vet/race,915frontend tests/48files,typecheck/build,contracts/lifecycle,Compose,strict OpenSpec39/39. Log smtp-observation-full.log. Host Node25 webstorage flag only;CI Node22 unchanged. git diff --check PASS.
- Actual synthetic nonexistent public-profile request returned503/plain text20bytes,not owning JSON404. Initial JSON assertion failure preserved;bounded status-only follow-up recorded in profile-staging-observation.json and94/7650183717. Codex2 reports rollout recovery separately;no profile privacy/runtime PASS claimed.

## Broken or unverified
- This test successor needs focused exact-head review and required hosted CI before authorized merge. No unchanged accepted source review reopened.
- History enrollment/native binding remain Codex1-owned;dedicated snapshot writer must not reuse Email readonly reserve. Auth schema still2 at inspected source. Runtime adoption request129/7650145975.
- External Email DISABLED until owning durable persistence,secure native authorization,helper packaging,SMTP configuration and expressly authorized recipient are ready. No managed grants,mailbox receipt or full KPI coverage claim.

## Next action
- Publish narrow test correction through existing develop PR/review workflow,return exact reviewed source in107. Codex1 owns migration/native integration;Codex2 operational recovery/deployment;Codex3 coordinates actual profile/browser acceptance. Keep existing task receipts/checkboxes unchanged until their complete acceptance obligations pass.

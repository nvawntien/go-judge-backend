## 1. Shared access contract

- [x] 1.1 Implement ADR-0007 TrackAccess using the existing track/role identifiers, denied zero value, strict expiry and independent visibility semantics. Verify supported roles/tracks, Guest, invalid roles/tracks, absent/expired/exact/future expiry, staff precedence and deterministic explicit-clock behavior with Go table tests and race/vet.
- [x] 1.2 Publish the shared contract PR and coordinate Auth ownership/migration numbering with Codex9/Codex1 and content/Quiz consumption with Codex8/Codex7. Verify concrete handoff links and record actual unresolved dependencies; no invented acknowledgements.

## 2. Membership runtime

- [x] 2.1 Implement the owning versioned migration, account expiry persistence, atomic audit records, 30-day admin grant/revoke and mock checkout using existing ports within the narrow Auth boundary posted in issue124; prepare candidate SQL outside applied migrations while Codex1 allocates a version. Verify owning PostgreSQL migration/repository tests, authorization, renewal from max(now,current expiry), retry idempotency/concurrency and no real payment; add classified API/schema contracts before changing them. Do not mark migration delivery done before actual version allocation/promotion.
- [x] 2.2 Implement current entitlement in issued/refreshed credentials and sanitized gateway/context propagation with the coordinated Auth owner. Verify refresh-after-grant/revoke, checkout credentials, expiry, malformed/missing claims, spoofed identity, session invalidation and gateway parity; add classified contract before gateway changes.

## 3. Content and UI

- [ ] 3.1 Coordinate owning content delta specs and implement TrackAccess on full/secondary reads and Run/Submit with explicit safe teasers; remove temporary premium guards/CHECK only after all paths pass. Verify access matrix across roles/expiry/visibility/cache/history/derived results and zero side effects on denied admission, preserving official testcase secrecy and outbox/AttemptID handling.
- [ ] 3.2 Add membership status, mock checkout and admin grant/revoke UI, plus locked teasers and content action behavior using existing components. Verify website tests/typecheck/build and backend direct-request denials; no UI-only security.

## 4. Integration

- [ ] 4.1 Update affected codebase/contract documentation and deliver focused PRs to develop with peer review, smoke scenario, migrations/configuration/dependencies and actual CI status. Verify every delta scenario, GOTOOLCHAIN=go1.25.8 make test, applicable owning PostgreSQL suites, strict OpenSpec and git diff --check before feature completion. Do not mark the whole feature complete from the shared contract slice.

## 5. Simulated card checkout

- [x] 5.1 Offer the fixed 30-day plan with browser-only synthetic cards. Confirm the same transaction across retries and show private receipts after reload. Verify the PostgreSQL flow and a mobile browser purchase and renewal through Envoy.

## 6. Practice and content enforcement

- [x] 6.1 Carry verified expiry to Problem and enforce admission after lookup on both sides. Test mixed versions, warm caches, visibility, staff and expiry without denied side effects.
- [x] 6.2 Serve protected Problem and Quiz details and safe public projections. Verify direct API and browser behavior across roles.
- [ ] 6.3 Verify secondary access, immutable practice classification and credit before removing the owning DSA-only storage restrictions.
- [x] 6.4 NON-BREAKING Quiz draft track selection. Verify DSA compatibility, explicit Premium access at write time, immutable revision binding, claim and decision integrity, and authorized delivery of practice credit.
- [x] 6.5 NON-BREAKING staff authoring of Premium Problems. Validate locked mutation and package access, protect privileged fields and preserve prior DSA workflows.

## 7. Managed practice storage
- [x] 7.1 Package the NON-BREAKING v6 release with exact Problem 12 and Submission 4 inventories. Preserve historical v5 receipts, owners and reader checks.
- [ ] 7.2 Exercise the fenced upgrade from drained v5 with current Practice History mappings. Refuse unknown histories, incompatible profiles and legacy mappings.
- [ ] 7.3 Verify compatible published images, activation, authenticated practice and post-refresh denial on S2 before archival.

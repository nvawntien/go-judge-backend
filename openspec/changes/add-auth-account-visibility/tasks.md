## 1. Current visibility

- [x] 1.1 Add canonical identity validation and minimal current state model. Verify canonical/nonzero UUID tests.
- [x] 1.2 Implement current Visible application port with bounded call/error privacy. Verify active/inactive/suspended/missing,source failure,cancellation and earlier deadline tests.
- [x] 1.3 Implement Auth-owned current state reader without shared User/Membership changes. Verify SQL parameters,null-safe booleans,missing rows and sanitized source errors.
- [x] 1.4 Document verified statement UserID correlation and constructor/private-registration ownership. Verify Issue129 handoff and NON-BREAKING internal contract.
- [x] 1.5 Run module tests/race/vet,root quick/full and strict OpenSpec;publish small develop PR with exact review request and evidence. No live/native acceptance inferred.

## 2. Bound Community admission observation

- [x] 2.1 Implement existing ReviewAuthorityRequest/ReviewAccountObservation semantics using current owning eligibility and one authoritative database observation time. Verify exact binding,canonical identifiers,purpose,NULL-safe ineligibility,missing account,uncached reads,cancellation/deadlines and sanitized errors;no private fields.
- [ ] 2.2 Publish actual constructor/contract to Codex1 for Problem-only private authorization;verify module/root/OpenSpec and focused review/CI. Do not claim native activation or promote schemas.

## 3. Architecture correction at private transport boundary

- [x] 3.1 Resolve ARCH-04 by reusing shared gRPC request correlation/safe completion observability in Auth private server and Problem account client,inject configured logger/optional existing registry from composition,retain existing constructors and all security/lifecycle limits. Verify actual verified-mTLS correlation,invalid metadata regeneration,secret-safe logs/metrics,earlier deadlines and disabled credential isolation.
- [ ] 3.2 Run focused/race/vet and full verification on the final integrated current-develop tree,record ARCH-01–08 scope evidence,obtain exact-head independent review and requiredCI through existing204. No native/staging activation inferred.

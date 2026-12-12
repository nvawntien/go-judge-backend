## 1. Candidate Auth history

- [x] 1.1 Implement canonical frozen request,coverage selection and deterministic cutoff/revision rules. Verify domain cases for cutoff states,unknown coverage,ties,changed full set and no role exclusion.
- [ ] 1.2 Prepare additive candidate journal/enrollment SQL covering actual INSERT/state UPDATE/DELETE atomically;leave active versions unchanged. Verify transaction/trigger/grant review and controlled owning SQL only after coordination.
- [x] 1.3 Implement bounded immutable account snapshot storage/recovery using one owning observation and exact binding. Verify original replay,concurrent request/binding conflict,source privacy and no current-state fallback.
- [x] 1.4 Implement owning tests for concurrent state change,exact cutoff/revision,retry after changes,missing history,flag-evidence scope and private-data exclusion. Run focused tests/race/vet;actual SQL acceptance stays explicit until executed.
- [ ] 1.5 Publish concrete contract/schema/grant/version questions through Issue129 and separate reviewable PR. Codex1 owns promotion/private registration;non-Auth evidence remains its owners'. Verify handoff references.
- [ ] 1.6 Run root quick/full,strict OpenSpec and applicable CI;record actual results. Do not claim rated runtime or activate until source review/schema/grants/composition are accepted.

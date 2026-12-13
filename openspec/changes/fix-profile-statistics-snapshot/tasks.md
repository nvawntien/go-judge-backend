## 1. Consistent owning read
- [x] 1.1 Reuse all four existing aggregates inside one owning read-only repeatable-read transaction and refuse unverified nested transactions; verify explicit isolation/read-only and exact query semantics tests.
- [x] 1.2 Suppress partial aggregates on begin/query/commit/cancellation failures; verify focused failures/rollback and canceled-success tests.

## 2. Business correctness
- [x] 2.1 Verify real PostgreSQL concurrent rejudge and insert commits between reads preserve one observation, subsequent calls see changes, and zero/UTC semantics remain; execute the existing authorized owning fixture without new provisioning framework.
- [x] 2.2 Preserve own claims/public Auth-before-read and existing DTO/count/window behavior; run relevant existing user/HTTP tests and owning aggregate regression tests.

## 3. Handoff
- [x] 3.1 Update existing FLOWS documentation with snapshot/transaction boundary; verify linked affected documentation and strict OpenSpec.
- [x] 3.2 Run Submission tests/race/vet, full make test and strict OpenSpec; record real evidence/progress, focused peer review and small PR to develop; verify clean committed tree and official Issue145 handoff.

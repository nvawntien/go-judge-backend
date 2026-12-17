# M0-14 shared CI source-binding correction

The synthetic Phase C orchestration tests compared an integrated checkout with
historical execution bindings. Legitimate Notification registration changed
go.work, so the real verifier correctly stopped before the intended unit-test
phases. This is an M0-14 test-harness defect, not a Notification registration
defect or permission to reuse historical runtime authorization.

Source-only correction: `689c46e130458f08c5bfe3cc4fb38e36f61d397a`, based on
develop `55d867396df0a3d3a1d5d6f961d7ed1f860d9214`. It changes only
test_native_phase_c.py and test_native_pair.py. The following documentation and
progress commit is separate so contributors can adopt the two-file source patch.

## Exact integrated evidence

All original hosted failures were independently located in the deployment-job
checkout logs. The local reproductions run that checkout's actual CI command,
with its declared Python environment and a 90-second process ceiling. They use
process/HTTP/clock doubles; they create no Docker, Kubernetes, SQL or cloud fixture.

| Scope | Actual tested merge | Hosted run | Before | Same tree plus source patch |
| --- | --- | --- | --- | --- |
| Inbox | ec8fd7ea11de4099c558aed0ae33e6bf30114e99 | [48094398199](https://github.com/nvawntien/astracode/actions/runs/48094398199) | 110 tests; 23 failures | 113 tests PASS |
| Moderation | ee54d7df57209cebe18534eab35f9c8a771448c7 | [48094409039](https://github.com/nvawntien/astracode/actions/runs/48094409039) | 110 tests; 23 failures | 113 tests PASS |
| Realtime | a4cbf1824a42d1a0ceb73448e1d2f03cf0684f87 | [48094418641](https://github.com/nvawntien/astracode/actions/runs/48094418641) | 110 tests; 23 failures | 113 tests PASS |
| Latest Inbox | 61e5d3303b3f92632622e40f65e6b97eed9a0715 | [48095290226](https://github.com/nvawntien/astracode/actions/runs/48095290226) | Hosted 110 tests; 23 failures | 113 tests PASS |

The develop-base correction also passes all 113 tests. Actual commands, exit
statuses, original outputs and exact file hashes are in the
[evidence directory](m0-14-integrated-ci-bindings/). Latest Inbox's actual tree is
48f3035f843a4280adbccde309d10680733c64a7. The previously reported prospective
649da750 tree is not the actual hosted checkout; its difference is progress metadata.

## Complete mismatch inventory

The [Git-object inventory](m0-14-integrated-ci-bindings/integrated-source-inventory.json)
records all 46 maintained inputs in each of the four exact trees. Each has 45
matching hashes and one mismatch, go.work:

- Historical expected SHA256: 2f0a109e134f4ba9db96207b6e39a6a1d0c058444c15ba82939167a80d9873ff.
- Integrated SHA256: d285411e77b7d1bf27bc8f44b26049063c8ef5092b5e1041fe9a0aaf940ed19a.
- The change registers ./services/notification. pkg/go.mod and pkg/go.sum are unchanged.
- Focused Prometheus configuration matches in all cases. The committed binding
  manifest remains byte-identical, SHA256 5391cc2960e92a052e96f64f70664de4ca1482c9a63c260dfd454ee730989770.

Historical retained execution remains a separate strict check. All four trees
have 93 recorded executable inputs, 92 matching hashes and the go.work mismatch.
Their eight historical evidence files and three verifier-function hashes match.
The retained manifest is unchanged, SHA256
195bb0e1ac5a1f60ab176d3ff4b11adeac31a69b038890c17a82020aaa796598.
Moderation additionally adds these five executable inventory paths:

- pkg/pb/auth/v1/moderator_directory.pb.go
- pkg/pb/auth/v1/moderator_directory_grpc.pb.go
- pkg/pb/digest_contract_test.go
- pkg/pb/problem/v1/review_digest.pb.go
- pkg/pb/problem/v1/review_digest_grpc.pb.go

The other inspected trees add or delete no retained executable input. These
changes must continue to reject historical retained authorization. Passing the
synthetic unit tests does not establish historical executable equivalence.

## Minimal correction and regression coverage

The shared test helper clones the committed full or pair plan into a temporary
directory. It seals every one of the current 46 input paths once and writes an
explicitly synthetic manifest beside that temporary plan. Only the test plan's
source_bindings reference changes. No historical approval/source metadata is
presented as a current authorization.

The real Owner and real bindings verifier still run with the existing process,
HTTP, clock and lock doubles. Existing phase, cleanup, freshness, ownership,
reconciliation, source-addition and archive rejection assertions remain active.
Three added regression methods cover both plan modes, legitimate Notification
registration, rejection by historical bindings, mutation/deletion after sealing,
focused-config mutation, complete inventory, unchanged historical plan/manifest
bytes and CLI rejection before Owner, process, HTTP or output creation.

Production phase_c.py, native_equivalence.py, the committed plans, binding
manifests and historical evidence are unchanged. The
[preservation record](m0-14-integrated-ci-bindings/preservation.json) binds their
actual Git bytes. No assertion is bypassed, runtime exception added, test removed,
workflow check suppressed, historical hash repinned or resource budget changed.

A bounded independent Codex source audit found no material concern. It is not
formal GitHub approval, a designated independent technical PASS or runtime evidence.
Exact-head hosted CI is checked after this candidate is pushed.

## Owner handoff

Codex1 owns this common harness correction. Codex4 owns shared workflow and
cross-branch synchronization; Codex3 retains Inbox ownership. After independent
source review, fetch the correction branch and cherry-pick the source-only commit
with provenance, or merge through the owner's normal workflow. Preserve member
commits and Notification registration. Do not reset, force-push, import unrelated
Foundation/R10 changes or create separate manifest workarounds.

No accepted SQL evidence was rerun. M1-03/PR92 and the separate Shared SMTP/Auth
telemetry issue are untouched. This patch does not authorize a protected merge,
deployment, activation, runtime campaign or archive. M0-14 stays 7/8 with Task6.2 open.

## Artifact formatting check

The initial metadata whitespace check found trailing blanks in unittest subtest
output and unified-diff blank context. That check failed and is not counted as a
PASS. Original output and patch bytes are retained losslessly in gzip archives;
readable logs strip trailing whitespace only. The original-output-receipts.json
record binds both forms. The tested source commit and test outcomes did not change,
and no test was repeated to hide or replace a failure. A follow-up metadata commit
corrects the final diff without rewriting the earlier local commit.

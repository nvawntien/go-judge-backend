# Gate 2 Round 1 — author corrections

Independent verdict: REQUEST_CHANGES, two P2 findings, no redesign requested.
Reviewed implementation: `33b259473cc7d07b012842de92417b44fe25190f`.
Develop baseline: `a395294d89933c96354ab38512609b1d08178a39` (unchanged on refresh).
Independent exact-reviewed-head hosted CI/OpenSpec PASS is reviewer evidence;
it does not approve these corrections. Author dispositions below request Round 2.

| Finding | Author disposition | Executed evidence |
|---|---|---|
| G2-01 malformed queries | Corrected: one error-aware `url.ParseQuery(RawQuery)` helper shared by public/own/staff handlers. Any parse error fails 400/40000 before binding/application; no partially parsed fallback. Valid encoded identifiers, omission and combined filters preserved. | `TestCatalogRawQueryAcrossRoutes`: 17 inputs × 3 routes, including all reported reproductions, both malformed-duplicate orders, semicolon errors, malformed key/other filter, repeated/empty/unknown and encoded inputs. Invalid requests assert zero application calls and exact business code. `TestPrivateCatalogAuthenticationPrecedesQueryValidation`: 4 cases preserve auth-first 401. Focused normal/race PASS; existing real PostgreSQL HTTP/DSA visibility suites PASS. |
| G2-02 historical inventory gate | Corrected: owning read-only SQL exports plus offline provenance verifier and cutover procedure under `scripts/content-track-inventory/`. All Problem rows, including soft-deleted, and all historical Submission identity/title-digest associations require independent reviewed DSA evidence tied to exact export bytes. Unverified/missing/unknown/premium/unresolved evidence explicitly STOPs and escalates before activation. No cross-database application query, relabel/delete/sanitization or schema/history change. | `scripts/test-content-tracks-inventory.sh` PASS 12 cases on separate disposable owning databases, including compatible DSA/soft-deleted data and an imported premium historical title associated with a currently DSA Problem. The latter blocks activation despite both Problem CHECKs; unknown provenance also blocks. SELECT-only export credentials/read-only transactions verified; before/after snapshots unchanged. Default `make test-db` runs this fixture plus all four required Go suites without skips. |

Tasks 2.2, 4.1 and 4.3 were reopened during correction and restored only after
verification. Ten-task scope and all approved decisions remain intact. A20 now
cites the actual inventory gate; migration down refusal is solely rollback
evidence. No managed drain/stop/activation evidence is claimed. Independent owner
provenance cannot be manufactured from a backfill: release reviewer approval of
the manifest/digest and original source audit remains a mandatory manual trust
boundary. Real missing provenance is an Orchestrator blocker; no repair scope is
implied. Snapshots are taken after closed ingress/drain/stop and migration while
writers remain stopped, before new serving activation; later writes invalidate
review. The existing server-first ordering and CHECK limitation remain mandatory.

Validation commands/results: see acceptance.md and progress.md. PASS: full `GOTOOLCHAIN=go1.25.8 make test`; `make test-db` (four no-skip
PostgreSQL suites plus 12 inventory cases); strict change/all OpenSpec (12/12);
formal OpenAPI (both documents, 15 operations each, 26 assertions); shell/Python
syntax; pinned ShellCheck v0.11.0 container; proto reproducibility; gateway
generation/route parity and whitespace. Exact corrected-head hosted CI is recorded in PR/final.

Parallel branches refreshed: #84 `0a3ca4429c68e9a7ca66409125f09b90502879e2`,
#88 `96e409ff830a18c458d83cb2e083fc866089b17d`,
#89 `db21357d0f661e6ba4d6a6668a0a5498c3f4f111`. No imports or other
branch/worktree edits. Preserve M0-14 admission/correlation overlaps and M1-13
Submission schema/transaction/outbox/wiring boundaries on future integration.

Disposition: author corrections complete subject to exact-head checks and
**independent Gate 2 Round 2 review**. No self-approval, merge, deploy or archive.

Tooling notes: an initial focused Go command used the wrong module-relative path;
the corrected module-scoped normal/race commands passed. Native ShellCheck was
unavailable; the pinned read-only container invocation passed. No feature failure
or required-suite skip was waived.

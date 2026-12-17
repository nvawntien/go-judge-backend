# Task 2.2 focused correction — T2-02

Reviewed head `2b46d57a6224a213b404ed760b83425825aa4f26`, draft PR #84. The owner supplies independent acceptance of the prior foundation and T1-01/T2-01, with one remaining RPC classification correction. Actual hosted readback confirms 19 successful checks and three intentional skips, no pending/failures; PR base remains develop `8c377b0492ccf9b50d42ae322aea54d886661eaa`.

**Disposition: resolved.** Original core-level regressions reproduce Internal/Unavailable/DataLoss being downgraded to cancelled/INFO solely because context cancellation occurred. An active terminal receive also lost Internal/Unavailable/success to the cancellation watcher. Before/after command excerpts are in `docs/evidence/m0-14-t2-02/`.

Terminal status now controls classification. Canceled remains cancellation; caller DeadlineExceeded is informational only when the caller context actually expired. Independent timeout remains a platform failure. Internal/Unavailable and other platform statuses stay ERROR independently of `ctx.Err()`. Returned errors are unchanged.

The existing once-only stream completion remains. A small private active-call guard defers cancellation observation while SendMsg/Header/RecvMsg is returning its result; it does not serialize send with receive. An authoritative terminal return wins before a pending cancellation is recorded. With no active call/available result, only the observed cancellation is reported; no alternate terminal status is fabricated. Existing metadata, credentials, deadlines and context propagation remain intact.

Regressions: `TestAuthoritativeTerminalStatusSurvivesCancellation`, `TestStreamTerminalReadWinsConcurrentCancellation`, `TestCallerTerminalClassifications`; existing real unary/deadline/stream success/rejection/cancellation tests remain green. `GOTOOLCHAIN=go1.25.8 go -C pkg test -race ./grpc` PASS. Full `GOTOOLCHAIN=go1.25.8 make test` PASS. Strict OpenSpec and diff checks PASS. Task 2.2 completion is retained, progress 3/8.

The owner's consolidated request authorizes sequential offline Tasks 3.1, 4.1, 5.1 and 6.1 plus Task 6.2 runbook preparation. No live, protected-main, publication, merge or Gate 2 authority transfers. T1-01/T2-01 and prior evidence remain preserved.

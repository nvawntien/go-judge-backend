## Context

The official worker reads Problem metadata before opening a testcase package. The current result path can expose compiler text. A trusted driver must stay inside Judge.

## Goals / Non-Goals

Support one sequential FIFO interface. Keep existing complete-program practice, Contest and custom run contracts intact. No learner-supplied drivers, concurrency claims or changes to sandbox quotas.

## Decisions

- Problem stores an immutable mode and staff-authored starter at creation. Only staff may select the template. Apply the existing visibility and Premium checks before returning the starter. Standard records have no starter. Do not allow later mode switches to reinterpret queued work.
- NON-BREAKING optional fields on Problem creation and authorized detail, GetProblem and GetTestCase. An absent mode means standard. Reject unknown values. Submission checks the official language and source before admitting template work. Judge checks the authoritative mode independently. No changes to Kafka or published submission source.
- The first driver tests a bounded sequence of push and pop operations on an initially empty queue. Staff may forbid all library includes. Treat include handling as an exercise rule. Retain sandbox compilation and execution limits. Prepend the fixed driver before the component and withhold all compiler excerpts for templates. No driver or testcase bytes enter public responses, logs or events.
- Offer official submission on template pages. Do not silently run a component as a complete program. Keep the existing custom-run path for ordinary programs.

## Risks / Trade-offs

A same-process driver cannot prove that a learner implemented the intended algorithm. Keep hidden cases in the existing official package. Use no secrets inside the driver. Verify verdict, isolation, replay and failure behavior before allowing authoring.

## Migration Plan

Add forward-only Problem schema support after the interview release. Deploy readers before enabling template writes. Retain records and keep old queued jobs in standard mode. Disable new template authoring on recovery and drain accepted work before changing readers.

## Managed release

Release v11 retains the v10 inventory, private Judge identity and reference gateway. It selects Problem 15 only from 14 or an already verified 15, using the existing fenced practice hook. Authoring is enabled in the matched website and Problem builds. Retain historical reader support and the automatic staging selection hold. No additional grants or workloads.

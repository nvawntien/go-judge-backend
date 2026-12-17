## Context

M0-14 rebaseline preserves configured controls while deferring sustained characterization. See the baseline rebaseline record and historical design at commit 879fb9709239bc73878303628a3423593c9cca04.

## Goals / Non-Goals

Measure sustained capacity and selected reliability risks when triggered. Do not weaken baseline security or claim unobserved behavior.

## Decisions

Use the original 30-minute thresholds and safety bounds as starting criteria; review the exact workload and host coordination before execution. Additional overload and lifecycle campaigns depend on an actual need and separate authorization.

## Risks / Trade-offs

Until execution, sustained headroom, loss under overload and recovery behavior beyond existing evidence remain unverified.

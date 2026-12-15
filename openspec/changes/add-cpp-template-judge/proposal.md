## Why

F-05 lets a learner implement a C++ component against an instructor-defined interface. A complete stdin program cannot directly assess the same interface.

## What Changes

- Add a staff-only C++17 FIFO queue template with editable starter code and an include restriction. Preserve standard programs by default.
- Let Judge select the trusted queue driver from the canonical Problem mode. Preserve all existing attempt, outbox and sandbox boundaries.
- Keep concurrency exercises outside the initial driver until deterministic isolation is verified.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `judging` — support C++ component submissions and suppress hidden-driver diagnostics.
- `problem-catalog` — persist the template and restrict authoring to moderators and administrators.

## Impact

Problem migrations, Problem metadata, Submission admission, Judge execution, problem authoring and learner workspace. NON-BREAKING additive fields. Existing records remain standard. No new worker, queue or infrastructure.

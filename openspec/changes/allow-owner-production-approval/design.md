## Context

The production renderer runs from protected main. GitHub already permits owner review. The historic milestone validator remains separate.

## Goals / Non-Goals

Accept explicit repository owner approval for the current dispatch. Preserve independent review as an option. Do not grant content or infrastructure privileges.

## Decisions

Validate the GitHub run against this repository, workflow, branch, attempt and current SHA. Fetch native approval history from the exact run. Match the repository owner and reviewing account against the pinned GitHub user ID and login and the designated reviewer list. Reject absent, contradictory or wrong-environment decisions. Record the run, reviewer and approval mode with the existing release binding.

## Risks / Trade-offs

The same person can initiate and approve promotion. The separate native decision, immutable release verification, protected CI and manual Sync remain mandatory. Revert the policy through main and dispatch fresh if the binding is wrong.

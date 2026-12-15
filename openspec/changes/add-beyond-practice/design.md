## Context

Learning owns graph validation and progress. Problem owns Quiz and coding content. Submission supplies verified verdicts. Auth controls membership and contributor identity.

## Goals / Non-Goals

Deliver four short systems paths and repeatable, attributed imports. Keep existing grading isolation, entitlements and moderation. Bulk production writes remain outside this campaign.

## Decisions

Use integer simulations with one canonical answer. Provide independent boundary examples and run reference solutions against the actual Judge. Keep private packages out of website bundles. Resolve owner IDs at publication and verify exact track, publication status and links before exposing a roadmap. Reuse Quiz authoring, eligibility checks and immutable approval. Mark company metadata only from attributable input.

## Risks / Trade-offs

An interrupted import can leave drafts. Resume against verified identities and content digests. Reject collisions instead of overwriting. A mismatched revision, missing license or incompatible grader excludes the affected item. Restrict pilots to synthetic local and authorized staging environments.

## Interview taxonomy

NON-BREAKING reuse of the existing Problem tag IDs, active-tag query and slug filter. Reserve the company- prefix for staff-defined company labels with public attribution in the description. Keep identity stable across edits. Store no applicant, private employer or hidden exercise data in tags. Attribution is plain text. The same moderation and track checks apply regardless of tag selection.

## Coding submission gate
Problem owns the review cycle. Bind a trusted Judge result to the admitted review, frozen dataset and reference solution, and exact dispatch attempt. Validate the reference digest and the Judge dataset checksum, version and count before accepting the verdict. Only an exhaustive ordered Accepted run can reach Pending. A deterministic failure can end the run early. Infrastructure errors and inconsistent evidence leave the review unresolved. Never persist testcase or compiler text in the receipt. A learner practice submission cannot stand in for an admitted reference execution.

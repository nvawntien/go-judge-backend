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

The Problem-owned writer resolves an identical completed precheck before consulting the reference authority. The admitted immutable coding revision binds reference_attempt_id and dataset_version in metadata. Compare both, the dataset fingerprint and size, reference source SHA-256 and current reservation when committing. On success commit the receipt, Pending transition and ordered completed/Pending events together. On definitive failure release the slot and emit only completion. Preserve both events and the command identity on replay. NON-BREAKING reuse of existing review and outbox tables and event schemas. Do not enable admission without a trusted reference authority.

Use the existing admission ledger and the same locked author reservation ceiling for quizzes and coding problems. A coding command identifies the author's review content and immutable draft. Resolve the command on the primary before any eligibility lookup. Under the author and content locks, reload the hidden problem, verify its reference digest, attempt and frozen dataset, and recheck the original account, solve and track observations at the database clock. An invalid attempt or changed draft cannot reserve a slot or publish a submission. Preserve the original Quiz command encoding for retries across upgrades.

### Private reference execution

NON-BREAKING private addition following D06-A. Judge obtains one committed claim from Problem over mutually authenticated transport. The author cannot dispatch a job, supply a URL or set a verdict. The immutable binding includes the owner command, author, review, content, revision, dataset and reference IDs, independent attempt, numeric problem, source and dataset SHA-256, language, dataset version/count, policy, limits and UTC deadline. The canonical digest excludes short-lived download credentials. Use the official loader and executor within a shared normal-lane slot. Support the four existing standard languages with the existing limits and an additional reference ceiling of 2 seconds and 256 MiB per case, 256 KiB source and 30 seconds overall from admission. Reject unsupported inputs before admission. Limit the reference poller to one in flight. A claim is never reassigned. Only ordered verdict codes leave Judge. Infrastructure errors, expired claims and ambiguous execution retain the reservation. Lost completion responses permit only primary lookup of the original sealed result up to three times within the same deadline, at most two seconds per read. No practice or contest job, score, XP or submission event is created.

Problem schema 14 is forward-only and opt-in after graded practice. Admission writes one immutable dispatch with the digest-bound identity and deadline, never the source or URL. The first successful claim transaction inserts a unique claim and loads the immutable source. No caller may update or delete either row. Completion requires that exact claim. Use the existing review_prechecks receipt and review_commands ledger to resolve the result after a lost response. Existing schema prefixes and the disabled profile are unchanged.

NON-BREAKING private gRPC contract problem.v1.ReferenceExecution (Claim, Seal, Confirm) shares the Problem mTLS listener with practice history. Permit only the dedicated Judge SPIFFE URI on these three methods. Existing Learning principals have no access. Claim returns a canonical binding JSON and SHA-256, immutable source and ephemeral URL after the claim commits. Seal and Confirm accept only an attempt ID, binding digest, verdict and ordered case verdicts. No gateway route, standard job contract or Submission event change.

Use a frozen snapshot of the hidden Problem and its ordered active tag IDs. Lock the current problem, tags and package in the review transaction. For the first approved publication require equality with that snapshot, the private reference claim and successful receipt, and the existing object key, version and count. Fail if contested, reserved, deleted, superseded or already public. Publish the exact hidden Problem and set the public revision in the same transaction as the decision and outbox. Only the verified reference path enables staff moderation of paid coding drafts.

NON-BREAKING opt-in POST /api/v1/admin/problems/{problem_id}/reviews takes an authenticated current author, command_id, language and source. Reuse the existing author-managed hidden Problem and uploaded package, never trust an object key, policy, verdict or actor from the request. Only staff can manage paid packages. Require a staff-defined active company tag. Resolve the command before observations, including after publication. Use the primary to prepare a read-only candidate, hash the private package outside locks, obtain original owner observations and recheck the same snapshot under lock before any durable reservation. Commit the revision, dispatch, admission and outbox as a unit. Return only review_id. A successful submission does not imply an accepted verdict.

NON-BREAKING staff-only GET /api/v1/moderation/interview-reviews returns up to ten pending or claimed interview drafts after a successful authenticated reference check. An optional after cursor is the last review UUID, ordered by UUID. Exclude the caller's own drafts. Expose the frozen exercise, active company labels, and whether the caller can claim or decide. No source, testcase, claim identity or storage location. Reuse the existing content-reviews claim and decision operations. Require a different moderator from the author for coding reviews.

### Managed release compatibility

The v10 release keeps the v9 workload inventory and advances only Problem from Goose 13 to 14. Use the existing Problem, Submission and Learning migration scope with a ready practice mapping. Preserve v9 readers and reject selecting a v10 receipt on a v9-only reader. Retrying an already applied version must skip Goose. Automatic selection remains held. The S2 reference profile requires the dedicated Judge client certificate, an internal connection to Problem on TCP 9100 and the three reference methods above. Only the Judge worker mounts this identity. The execution sandbox receives no client credential. Existing capacity and time limits apply. Keep this profile disabled outside the selected release.

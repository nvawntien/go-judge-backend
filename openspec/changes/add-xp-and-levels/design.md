## Context

ADR-0007 assigns gamification to Learning. The existing Practice History receiver verifies owner records. Receipt identity and owner evidence are necessary even for independent activity projections.

## Goals / Non-Goals

Retain one auditable first success for each learner and item plus one activity day per UTC date. Avoid rating effects, account fan-out or write-time increments on profile reads.

## Decisions

Use the PRD difficulty table. The display policy starts level 1 at zero and adds one level every 100 XP. A streak ending yesterday remains current while today is still open. Contest participation creates an active day with no standalone award. Multiple successful attempts on distinct days count toward streaks. Earliest successful occurrence wins regardless of delivery order, with stable event identity breaking ties. Repeated event identity with changed evidence is a conflict.

## Risks / Trade-offs

Current practice events lack a verified difficulty snapshot. Do not infer one from titles or assign points on unverified Kafka delivery. Keep the new schema opt-in until both historical adoption and live evidence are supported.

## Contract

NON-BREAKING private learning.v1.Availability adds string difficulty at field 3. Only the existing authenticated Learning caller receives a published matching item's owner classification. Empty means unavailable for rewards. Old callers still use availability and track. No additional RPC, JWT input or Kafka contract change. The ledger freezes the classification when it first verifies each success. Later replays verify the receipt digest before requesting new catalog metadata.

NON-BREAKING authenticated GET /api/v1/me/learning/achievements uses the existing cookie or Bearer gateway plus verified private middleware. Return the standard success envelope with data.xp, data.level, data.current_streak and data.longest_streak as integers. The account comes exclusively from the verified actor. No user parameter, cache storage, score details or private content. Schema 3 is opt-in. Existing profiles continue serving their current contracts.

Problem schema 13 is opt-in with QUIZ_DIFFICULTY_ENABLED=true and the authenticated Premium practice profile. A trusted Problem owner classifies an approved, visible quiz once, recording its exact public revision. The classification follows the stable quiz identity across edits, matching the unit of the first-success award. The runtime has read-only access. The owner import is idempotent for the same revision and grade and rejects conflicting input. Existing unclassified quizzes remain playable. Require full historical classification coverage before enabling Learning schema 3.

NON-BREAKING private learning.v1.PracticeHistory.ReadContest is opt-in on Submission only. It uses the existing mutually authenticated Learning caller and returns the original judged payload for a committed Contest submission bound to its admitted attempt. No new topic, content or source code. Positions here are sparse attempt revisions, not the practice cursor. On restart scan from zero. On each live Contest notification seek the exact attempt revision independently, since transactions may commit out of order. Confirm the original digest and admission before credit. A judged submission establishes participation on the UTC admission date. Accepted solves also use the same first-problem award as practice. Registration alone grants no credit. Do not project Contest activity into practice progress or change rating.

NON-BREAKING Reference field 4 is an optional contest_id. Only the dedicated contest-problem request kind accepts it. The private Problem reader verifies a retained reservation for this exact DSA contest and exercise, returning only difficulty with available=false. This never changes practice eligibility or discloses statements, testcases, titles or author data. Old owners reject the new kind. Learning accepts this grade only while processing authenticated, admission-bound Submission history. Contest participation and the accepted problem award commit together.

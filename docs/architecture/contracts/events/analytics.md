# KPI coverage audit (G1-04)

PRD §2.4 definitions govern. D06 explicitly assigns all unresolved source, denominator, cohort, historical backfill, calendar and classification decisions to M3-04. All projections are M3-04 Analytics-owned, not implemented here.
Common duplicate rule: durable source+fact ID deduplication, retained across replay/version changes. Business
identities below additionally prevent different facts for one logical item from inflating counts.
UTC occurrence buckets are proposed for review; PRD does not specify calendar/timezone/cohort conventions.

| KPI | Authoritative producer/source; fields | Aggregation identity/time | Duplicate/correction behavior | Producer milestone; limitations |
|---|---|---|---|---|
| Practice volume per track | Submission judged: user_id, submission_id, track, submitted_at; Problem quiz answered: user_id, quiz_attempt_id, track, time | One logical submission or quiz attempt per user/day/track, divided by DAU | Higher attempt revision replaces verdict, never adds practice volume; track snapshot immutable for that receipt | M2-01/M1-08; terminal-only feed omits pending submissions; complete receipt denominator needs approved Submission receipt/backfill source in M3-04, no new event approved here |
| Acceptance rate | Submission judged verdict, revision, submission_id | Current accepted logical submissions / total logical submissions; receipt cohort | Replace contribution on higher revision, ignore lower replay | M2-01; terminal-only denominator incomplete while pending; authoritative Submission snapshot/API approval remains needed |
| Verified registrations/week | Auth user-verified user_id and time; user-registered supplies cohort start | Unique verified user, first verification time | Reverification cannot add a signup | Auth-owned D05 publication follow-up; historical backfill needs owner API |
| Active users DAU/MAU | Judged, quiz answered, node completed, contest registered (user_id + occurrence) | Distinct user/calendar day/month with meaningful action | Same user/day collapses; rejudges use original receipt time, not completion activity | M2-01/M1-08/M2-04; meaningful action set and timezone require M3-04 review; no sign-in event implied |
| D7 retention | Auth user-registered + meaningful activity above | Signup cohort/user and day-7 activity | Dedup users; no rejudge-generated return activity | Auth follow-up + M3-04; exact day/window and verified-vs-created cohort await product review |
| Contest participation | Contest registered user_id, contest_id, time + WAU activity | Unique contest/user registrants / WAU | Replay never adds registrants | M2-01; withdrawal/cancellation policy not defined; denominator meaningful-action review pending |
| Content review time | Problem review-pending time + moderation-decided decision/review/content identity, time | review_id; actual Pending transition → first final decision | Duplicate facts ignored; each new review cycle distinct; no timestamp from content submission/pre-check entry | M1-07/M1-08; content-submitted alone is NOT Pending; history backfill approval needed |
| Pre-check effectiveness | Problem pre-check-completed outcome/review_id + moderation-decided reason_category=broken | Broken cycles stopped automatically / all broken cycles | Join content+review, avoid counting same cycle twice | M1-07/M1-08; failed pre-check alone does not prove broken vs other failure; controlled failure classification or owner-approved read source is an explicit blocker, not all failures counted as broken |
| Premium conversion | Auth entitlement-changed user_id, change, time + activity population | Distinct MAU users first converting in month | Extension/revoke is not new conversion; replay dedup | M1-04; grant vs mock-checkout conversion inclusion/cohort remains M3-04 product review |
| Roadmap progress | Learning node-completed user_id/node_id/time + registration cohort | Distinct new user completing ≥1 node in first week | Repeated nodes count one user | M2-04 + Auth follow-up; cohort window review |
| AI usefulness/abstention | No approved source in this inventory | Future answer/feedback identity | Future correction/dedup contract | F-19 owning milestone; explicitly uncovered, no AI payload added |

Other inventory events: content-submitted and pre-check-completed anchor the review cycle; moderation-decided
supplies outcomes; standings-finalized and finished provide lifecycle completeness evidence, not a second count
of registrations; starting-soon is delivery work, not user activity. Entitlement revocation/extension is state
history, not conversion. No emails, review free text, content, testcases or diagnostic fields are needed.
Track is required on judged and quiz answered because per-track practice cannot be reconstructed reliably
from later mutable content classification. New Pending event carries no extra content. The blockers above
must be resolved with authoritative owner-controlled APIs or reviewed event additions before KPI completeness
is claimed. No cross-service SQL or unapproved Analytics synchronous dependency is authorized.


## D06 acceptance handoff

M3-04 must close every limitation above before claiming complete KPI coverage: select authoritative sources,
resolve pending-submission denominators and broken-precheck classification, define signup/activity/conversion
cohorts and calendar/timezone, and obtain owner-controlled historical backfill contracts. Record source lineage,
aggregation identity, event/revision replacement, duplicate behavior and reconciliation acceptance per KPI.
No missing source may be inferred as a zero count or a complete population. M1-06 is complete at the contract
boundary once its own review/tasks pass; it does not implement Analytics or add a synchronous dependency.

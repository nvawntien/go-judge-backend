# progress.md — add-notification-email-delivery

## Verified state

- Shared SMTP #102 and Email #108 are merged. The isolated sender is packaged by #203, and the accepted #196 ESRCH process-observation correction is on develop. The recorded schema3 candidate SQL and private Auth evidence stay tied to their historical sources.
- Codex13 reproduced the r2 compatibility defect with TestEmailR2DeferredDecisionsRemainAdvisory. The validator now accepts all five approved deferred categories, keeps them ineligible for launch, and rejects retry hints at or after the immutable contest start.
- Focused Email, PostgreSQL adapter, mail adapter and private gRPC race checks and Notification module vet passed. The initial quick run rejected a change to the frozen entity interface file. The additive categories moved into their own domain file, preserving the exact original interface bytes and contract pins. Full Go 1.25.8 make test then passed, including 915 frontend tests, the production build, Compose, and strict OpenSpec 40/40.

## Last session

- Reused the existing durable delivery controller, EmailDeliveryCandidate, authenticated recipient adapter, and pkg/mailtransport. Current develop still ends at Notification schema 00003. No Email worker is registered in the normal runtime.
- Independent staging composition and dependency handoff is in Issue #107 comment 7654685512. The Contest r2 client and ownership handoff are in Issue #109 comment 7654917079.
- Existing ESRCH evidence remains in the original program history and PR #196. No new process-observation or fixture changes are needed for the r2 validator correction.

## Broken or unverified

- Delivery 00005, owning startup/ACL and bound worker tests, authoritative Contest grants, and private Auth runtime activation remain open. Keep external Email disabled until recipient authorization and actual staged delivery prerequisites are met.
- Durable relay acceptance continues to be distinct from mailbox receipt. The r2 validation correction supplies no external send or physical fencing evidence.

## Operational completion candidate
- Based on develop 7f703c21. Adopted ca78cf02 as eb5ab44e. Continued in codex9/email-operational.
- Delivery 00005 adds the existing exact-evidence table with guarded transitions, immutable native start precision and a retained-data downgrade guard. Codex1 owns Coordination 00004 adoption, owner.sql, version/catalog and managed rollout. The standalone branch must not be released as a complete migration prefix.
- Schema-5 worker composition uses the existing bounded SMTP controller and recipient/Contest ports. The store selects due hints, claims through the existing CAS, restores the exact binding and only unlocks transient retry after the committed report acknowledgement. No addresses or message content enter persistence.
- Focused race tests passed for Email, PostgreSQL adapter, private recipient client, local SMTP fixture and container. Vet and strict Email OpenSpec passed. First SMTP test failed while building the helper due to /tmp quota. Disk-backed scratch resolved it. The new local attempt regressions cover durable accepted replay and unresolved intent fencing.
- Pending: authorized official-prefix SQL campaign, owning atomic intake and supervising runtime integration, durable restart selection, managed private Auth/Contest endpoints and controlled SMTP recipient/configuration. Delivery has not been enabled or deployed.

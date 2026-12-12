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

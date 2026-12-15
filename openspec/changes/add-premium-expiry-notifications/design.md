## Context
Auth owns membership writes and time. Notification owns channel eligibility and durable effects.

## Decisions
Use the audit ID as term identity, distinct from client request IDs. A changed expiration creates a new term. Serialize audit, term update and outbox writes under the account lock. Replays return the original audit without rescheduling. A bounded worker uses primary database time, records due work durably and never backfills superseded terms. Stale events must not authorize reminders after the deadline or a renewal. No contact data, card fields, checkout request identifiers or billing metadata in events.

## Risks
Delayed delivery and out-of-order replay require authoritative term validation and effect deduplication. Fail closed on unknown authority. Keep Email inactive without operational authorization. Preserve prior evidence across forward-only schema transitions.

## NON-BREAKING authority contract
Only the existing Notification mTLS principal may call auth.v1.PremiumAuthority.Check on the Auth private listener. Check the exact user, immutable term ID, notice kind and expected expiry against the writable primary. Return a boolean only. Missing evidence, stale terms and invalid claims cannot authorize an effect. Unknown outcomes remain retryable. The Kafka mapping uses the account-lifecycle cohort for entitlement changes and scheduled notices. Preserve user-follow lane and prior sequence numbers.

## HTTP compatibility
The community preferences response adds an optional premium boolean at schema 9. Older PATCH requests without this field retain the existing choice. The Inbox adds premium_granted, premium_expiring and premium_expired with an empty reference. Deploy compatible readers before enabling publication. The public representation excludes term identifiers.

## Release v12

Require the v12 reader before selection. Keep staging selection held. Use the existing migration fences. Drain Auth publications and stop Auth writers before switching the account mapping. Upgrade Notification from 8 to 9 before starting Auth 7 producers. Auth 6 remains an intermediate fenced schema, retaining the previously exercised Premium mapping without rewriting any publication. Keep Inbox and Realtime enabled and physical email disabled. Verify the Notification consumer after the Auth authority is ready. Forward recovery must retain both upgraded schemas and the new mapping.

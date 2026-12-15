## 1. Entitlement
- [x] 1.1 Persist grant, renewal and revocation atomically with the Auth outbox.
- [x] 1.2 Verify durable scheduling, supersession, deadline and restart.

## 2. Delivery
- [x] 2.1 Enforce current-term authority, preferences, privacy and deduplication.
- [ ] 2.2 Verify Inbox, browser, isolated Email, managed rollout and recovery.

Local PostgreSQL checked rollback, concurrent sweep, renewal, expiry and replay. A repeated synthetic checkout produced one publication. Notification resumed its uncommitted offset after missing local read grants were corrected. Chromium showed one Premium Inbox item and verified mute and restore. A local schema 10 fixture received exactly one SMTP message each for a grant and renewal through the Kafka consumer, current recipient RPC, authority RPC and supervised transport. Replaying checkout and restarting Notification preserved the first outcome. The loopback transport tests cover all four notice variants and deny uncertain replay. Managed Inbox verification remains pending. Managed and external Email remain disabled.

## 1. Publication
- [x] 1.1 Share review policy, enforce premium tags and immutable approvals.
- [x] 1.2 Own persistence, claim, decision, hide, history, search and visibility.
- [x] 1.3 Wire Gin, gateway and contracts, Markdown authoring and staff controls.

## 2. Interaction
- [x] 2.1 Implement likes, comments, replies, report and removal.
- [x] 2.2 Integrate public profiles, Auth follows and preference-aware Inbox with replay protection.
- [x] 2.3 Verify real browser journeys, PostgreSQL, CI and managed acceptance.

Local verification used real Auth, Discussion, Kafka, Notification and Chromium. Verified public and Premium visibility, review and revision, hide, one-level replies and removal, follow, all seven Discussion Inbox kinds and preference persistence. The PostgreSQL fixture checks replay after re-enabling a muted category. S2 at 3478b860 verified the seven Inbox kinds, preference persistence, moderation and removal. Chromium and direct requests verified Premium author access, guest and free teasers, redacted search and denied interaction. The moderator hid the synthetic Premium post after verification.

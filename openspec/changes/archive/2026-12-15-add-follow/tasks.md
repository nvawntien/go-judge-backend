## 1. Follow
- [x] 1.1 Add transactional Auth edges, owning migration, outbox and concurrency tests.
- [x] 1.2 Connect claims, Gin, Wire and gateway, enforce private and public visibility.
- [x] 1.3 Add interactive profile controls and paginated lists.
- [x] 1.4 Connect Auth publication and idempotent Inbox intake.
- [x] 1.6 Integrate social preferences with the shared Notification settings.
- [x] 1.5 Verify browser, CI, managed rollout, replay and acceptance.

S2 at 3478b860 verified a real follow, profile navigation, saved social preferences and Inbox delivery. TestFollowClaimReplayAndPrivacy verified duplicate intake without replaying staging events.

## 1. Rewards
- [x] 1.1 Implement the first-success XP table, display levels and UTC streak rules.
- [x] 1.2 Persist authoritative receipts, first awards and active dates atomically. Test replay, concurrency, restart and late delivery in PostgreSQL.
- [ ] 1.3 Integrate verified owner history and live facts for all three activity sources, including difficulty and historical coverage.

## 2. Profile and release
- [x] 2.1 Serve authorized aggregates and integrate the profile UI.
- [ ] 2.2 Verify browser behavior, event compatibility, CI, managed migration and acceptance.

## 3. Managed activity
- [ ] 3.1 Package v7 and verify exact historical compatibility, effective grants, protected selection hold and failure recovery.
- [ ] 3.2 Reconcile published classifications, roll out via controlled GitOps and verify retained activity.

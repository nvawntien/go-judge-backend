## 1. Sources
- [x] 1.1 Integrate the Auth report, administrator authorization and UTC month selection.
- [x] 1.2 Verify activity, practice, cohort, review, conversion and progress populations under owner contracts.

## 2. Dashboard
- [x] 2.1 Render aggregate indicators, coverage, unavailable states and denominators.
- [x] 2.2 Verify access denial, empty populations, browser, CI and managed acceptance.

## Acceptance on 2026-12-15

PR #306 passed required CI and protected publication 49562892238. The local browser exercised real signup, Quiz and simulated checkout, empty data and incomplete cohorts. The #311 rollout at 9904a79d verified all 11 runtime images and eight owner versions. Both applications returned to automated synchronization with pruning off.

Chromium verified that guests, learners and moderators were denied across all four reports. Admin reads returned 200 with no-store. The December staging snapshot matched an independent aggregate over Analytics storage with 136 receipts, 63 monthly active accounts, 63 summed daily actives, 8 DSA and 9 Beyond practice observations and 61 summed weekly registrants. These are retained synthetic staging observations. Earlier unavailable cohorts remain explicitly unavailable.

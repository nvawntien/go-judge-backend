## 1. Problem leaderboard
- [x] 1.1 Isolate compatible attempts and verify both orders, privacy, ties and percentiles in PostgreSQL.
- [x] 1.2 Expose the order selector and verify the connected workspace.

## 2. Global leaderboard
- [x] 2.1 Implement owner reads, authenticated visibility and deterministic rankings.
- [x] 2.2 Add gateway, contracts, profile links, paging and personal rank.
- [x] 2.3 Verify real journeys, required CI and deployment before archive.

#291 added owner reads and the workspace ordering selector. #292 published the tested release in run 49500935844. #294 selected it on S2 at 6c7d99ca. Local PostgreSQL exercised compatible measurements and repeated solvers. The board test covered ties crossing the page boundary. S2 Chromium verified an empty public ELO board with the 60 synthetic accounts retired and 45 applied ratings retained, guest and personal XP and solved ranks, empty second pages and profile navigation. The first authenticated ELO read returned 403 after Envoy rotation. Rebinding the single approved gateway peer and replacing the Contest pod restored the authenticated path. The authenticated problem workspace showed measured Go results in both orders and an empty Java table. Both Argo applications returned to normal synchronization.

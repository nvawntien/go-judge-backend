## Decisions

Use the existing owners. Submission compares only current accepted practice attempts with a positive testcase version and count, a matching SHA-256, language and track, and both measurements. Select the highest accepted version and newest submission ID within it by default. An own comparison selects the exact attempt dataset. These are recorded conditions, not a guarantee of identical hardware. Default runtime order retains the existing fastest-per-user and strict percentile definitions. Memory order chooses each solver's lowest memory. Break ties by the other metric then ascending submission ID. Equal measurements never count as percentile wins.

Contest reads applied rating rows. Learning sums first awards or counts unique problem awards. The global read joins only to current public identities via an authenticated bounded Auth batch, before ranking or pagination. Fail closed on dependency or capacity errors. Do not return internal identifiers or activity details. Equal scores share competition rank, ordered by public username then stable user ID. Refresh on page changes. Active accounts without qualifying activity have no place. A private request derives identity only from verified claims.

## Contracts

NON-BREAKING GET /api/v1/me/problem-leaderboard adds order=runtime|memory with runtime as default. Existing response shape and practice authorization remain. New guest and authenticated global routes use separate paths, with private no-store responses. Private Auth RPCs require exact workload identity. Roll out readers before enabling routes. Disable selectors to roll back.

NON-BREAKING auth.v1.RankingDirectory.ContestHandles and LearningHandles accept 1–10000 distinct canonical UUIDs on the existing private Auth rating listener, restricted respectively to the configured Contest and Learning certificate URIs. Return only currently public UUID/handle pairs. Each owner reads at most 10001 candidates to detect overflow, fails closed above 10000, then makes at most one lookup. NON-BREAKING GET /api/v1/leaderboards/{elo,xp,solved} and /api/v1/me/leaderboards/{elo,xp,solved} accept page (1–500, default 1), return 20 entries at most, total, page and optional mine. Subjects without activity or a visible handle have no rank.

## Deployment

Configure AUTH_RANKING_LEARNING_URI on the private rating listener, distinct from AUTH_RATING_CONTEST_URI. Contest selects CONTEST_GLOBAL_RANKING=true and reuses its existing Auth connection. Learning schema 3 selects LEARNING_RANKING_AUTH_ADDRESS and uses its current workload key. Both records are read-only. The Envoy selector --rankings requires --contest and --learning. Authorize the private Learning connection before activation. Do not change the SQL grants, Contest scoring, migrations, or historical results. Disable routes before reverting the owners.

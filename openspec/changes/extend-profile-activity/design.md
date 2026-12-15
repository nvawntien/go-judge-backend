## Decisions

Learning reads one consistent statement for first problem awards and 365 UTC days of distinct successful problems, correct quizzes and judged contests. Count difficulty at first award. Keep the established Submission heatmap for attempts. Do not expose another account's practice history. Problem groups distinct current visible solved problems by active tag, with entitlement checked before and after the call. Never send a user identifier or a statement to the catalog. No per-item network fan-out. Cap at 10000 distinct IDs and return unavailable on overflow rather than silently sample.

## Contracts

NON-BREAKING GET /api/v1/me/learning/profile-activity requires verified claims and returns difficulty counts, daily activity and tag counts sorted by descending solved count then slug. No client user identifier. Private, no-store.

NON-BREAKING learning.v1.PracticeCatalog.Check adds a mutually exclusive solved-tags mode. New request fields carry positive unique IDs and a verified Premium inclusion decision. Return only aggregate slug, label and count with explicit coverage. No availability or difficulty grant in this mode. Older peers without coverage fail closed. Use the existing Learning caller and Problem-owned read.

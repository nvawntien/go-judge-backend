## Decisions

Rank one fastest currently accepted practice solution per learner by runtime, then memory, then ascending submission ID. Percentiles compare the learner's selected solution against each other learner's ranked solution in the same cohort. Report the fraction strictly beaten for each metric. Ties do not count as wins. No peers means no percentile. Show unavailable for unmeasured results.

A single PostgreSQL statement binds the current attempt, practice track and both measurements. Exclude Contest operations, rejudged non-acceptances and unclassified legacy rows. Resolve at most 20 public usernames in one call. Hide names on suspension or changed identity. Require full practice access before the query and check expiration again after dependencies return.

## Contracts

NON-BREAKING GET /api/v1/me/problem-leaderboard accepts problem_id and language plus optional submission_id. The route requires existing verified claims and the Learning gateway profile. Return items with rank, optional username, execution_time_ms and memory_used_kb. A requested submission must belong to the caller and match the accepted cohort or return 404. Return comparison with peers, runtime_beaten and memory_beaten counts. Never return source, submission identifiers, private identity data or testcase details. Responses are private and non-cacheable.

NON-BREAKING auth.v1.PublicUserService.ResolvePublicUser adds repeated usernames at field 2 and visible identity pairs at response field 3. The original single mode stays unchanged. Mixed or oversized input fails. Use the existing caller ACL. An older server rejects batch requests and no names are disclosed.

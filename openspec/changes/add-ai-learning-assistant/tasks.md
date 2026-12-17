## 1. Assistant
- [x] 1.1 Add the AI service with `GET /health` on :8087, optional model configuration and tests for each outcome, error response and rate limit.
- [x] 1.2 Retrieve eligible lessons and problems through the gateway with the caller's credential, including linked practice problems; test inaccessible, solution and running contest cases.
- [x] 1.3 Add the default-off Envoy route and `--ai` profile; regenerate the inventory and check the default bootstraps are unchanged.
- [x] 1.4 Add the image build, repository verification entry and local Compose overlay.
- [x] 1.5 Add the website ask panel with tests for its states and link validation.
- [x] 1.6 Redact email addresses from every embedding and chat input, titles included, with handler regression tests.
- [ ] 1.7 Verify the journey locally with a real model endpoint, and with no key to confirm the keyword fallback.
- [ ] 1.8 Update `docs/codebase/SERVICES.md` when archiving.
- [x] 1.9 Add read-only native Go roadmap tools that resolve request-scoped evidence blocks (lesson, problem, quiz, prerequisite with progress, validated external resource) through Learning and Problem only; test eligibility, unpublished quizzes and invalid reference URLs.
- [x] 1.10 Require strict chat JSON `{answer, citations, recommendations}` of evidence IDs, resolve `citations` and `recommendations` in every response, and test no_match, malformed, truncated, unknown and forged IDs falling back to search.
- [x] 1.11 Screen bilingual request intent and verify cited drafts with Jev using the shared OpenRouter transport. Test decisions, provider failures and access gates with mocked HTTP.
- [x] 1.12 Present the ask panel as a floating chat launcher in the bottom-right corner of every Library page that opens a small conversation window. Keep the transcript in memory for the session only, send each question on its own, and test opening, closing, independent requests and credential resets.
- [x] 1.13 Suggest matching locked nodes by title in `locked_lessons` with incomplete prerequisites, keep them out of evidence, chat and Jev, and show them in the chat window; test locked-only, mixed, refused, teaser and prompt-exclusion cases.

## 2. Retrieval and evaluation
- [x] 2.1 Persist document vectors in a private pgvector database. Test reuse after restart, changed inputs, permission scope and outages.
- [x] 2.2 Expose private metrics and supply a Grafana dashboard for runtime outcomes, latency, provider costs and vector reuse.
- [x] 2.3 Version the bilingual dataset and verify offline evaluation, paid-run limits and a historical report.
- [x] 2.4 Document [manual evaluation and report history](evaluation.md#run-evaluations-manually), including the optional live budget.
- [x] 2.5 Version a public-v2 dataset generated from the repository content pack with locked titles, authored English and Vietnamese paraphrases, out-of-domain abstentions, extra Jev cases and disjoint dev and test splits; keep public-v1 frozen.
- [x] 2.6 Measure locked suggestion hits, locked false positives and the live fallback rate, rank within the expected kind, cache embeddings per run, and gate offline keyword floors for public-v2.
- [x] 2.7 Tune the locked suggestion floor and margin on the dev split only, then report dev and test results in evaluation.md.
- [ ] 2.8 Revise the chat prompt so answers name sources by title instead of evidence IDs and state only facts from the cited excerpts; measure fallback and citation hit on the public-v2 dev split, then confirm on test.

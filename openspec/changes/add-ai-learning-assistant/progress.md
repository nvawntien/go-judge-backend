# Optional handoff

- FEATURE: F-19 AI Learning Assistant (`add-ai-learning-assistant`).
- DONE: 1.12 floating chat launcher on every Library page; 1.13 locked lesson suggestions by title in `locked_lessons`; 2.5 public-v2 dataset; 2.6 locked, fallback and per-kind metrics with an embedding cache and offline floors; 2.7 locked floor 0.45 and margin 0.10 tuned on dev, dev and test results in evaluation.md.
- IMPLEMENTATION: `website/src/features/learning/LearningAssistant.tsx` (+ `.module.css`), `assistant.ts`, `LearningJourney.tsx`; `services/ai/internal/assistant` (`LessonCatalog`, `selectLocked`, `locked_lessons`), `services/ai/internal/gateway/lessons.go` (locked nodes from the same roadmap read, Full access only). Delta spec, design, contract (NON-BREAKING additive `locked_lessons`), proposal and tasks revised first; `openspec validate add-ai-learning-assistant --strict` passed.
- TESTS:
  - `cd services/ai && go vet ./... && go test -race ./...`: all packages ok, including `TestLockedLessonOnlyMatchIsNoMatchWithSuggestion`, `TestVietnameseQuestionFindsLockedLessonByEmbedding`, `TestLockedLessonBesideAnswerNeverReachesModel`, `TestLockedSuggestionsSkipEligibilityOddities`, `TestRefusalsCarryEmptyEvidenceArrays`.
  - `cd website && NODE_OPTIONS=--no-experimental-webstorage npx vitest run`: 68 files, 1141 tests passed, including `offers a launcher on every Library page to signed-in learners only`, `opens a chat window from the launcher and closes it with the close button or Escape`, `keeps the session transcript and sends each question on its own`, `lists matching locked lessons with the prerequisites to finish first`. `npm run typecheck` and eslint clean. (Node 25 needs the flag; Node 22 does not.)
  - Local stack with a live OpenRouter key and the 52-node `dsa-zero-to-advanced` roadmap: "How to use a hash map?" returned `no_match` with locked "Map symbols to frequencies" and its two incomplete prerequisites.
- EVAL EVIDENCE (2.5-2.7):
  - `cd services/ai && go vet ./... && go test -race -count=1 ./...`: all ok, including `TestOfflineEvaluationPublicV2`, `TestSplitSelectsDisjointCases`, `TestMeterAllowsLargeEmbeddingBatchesOnly`, `TestSelectLockedAppliesFloorAndMarginToBestEligible`.
  - `python3 -B services/ai/internal/eval/build_public_v2.py` regenerates public-v2.json byte for byte.
  - Live runs and the dev-only threshold sweep are recorded in evaluation.md ("Results on 2026-12-17"). Total live spend for this work about $0.03.
- PR / COMMIT: PR #310, branch `feat/ai-learning-assistant`.
- BLOCKER + PROPOSED SOLUTION: none blocking. 23-39% of answerable questions fall back because Jev rejects drafts that name evidence IDs ("P1") in the answer text and add facts beyond the cited excerpts; propose a prompt revision (no IDs in text, only cited facts) measured on public-v2 dev. Title-only locked matching misses topics whose titles avoid the usual name (test 5/10).
- NEXT: 1.7 live and no-key journey sign-off in a browser; 1.8 SERVICES.md at archive.

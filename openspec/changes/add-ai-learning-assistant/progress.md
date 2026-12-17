# Optional handoff

- FEATURE: F-19 AI Learning Assistant (`add-ai-learning-assistant`).
- DONE: 1.12 floating chat launcher on every Library page; 1.13 locked lesson suggestions by title in `locked_lessons`.
- IMPLEMENTATION: `website/src/features/learning/LearningAssistant.tsx` (+ `.module.css`), `assistant.ts`, `LearningJourney.tsx`; `services/ai/internal/assistant` (`LessonCatalog`, `selectLocked`, `locked_lessons`), `services/ai/internal/gateway/lessons.go` (locked nodes from the same roadmap read, Full access only). Delta spec, design, contract (NON-BREAKING additive `locked_lessons`), proposal and tasks revised first; `openspec validate add-ai-learning-assistant --strict` passed.
- TESTS:
  - `cd services/ai && go vet ./... && go test -race ./...`: all packages ok, including `TestLockedLessonOnlyMatchIsNoMatchWithSuggestion`, `TestVietnameseQuestionFindsLockedLessonByEmbedding`, `TestLockedLessonBesideAnswerNeverReachesModel`, `TestLockedSuggestionsSkipEligibilityOddities`, `TestRefusalsCarryEmptyEvidenceArrays`.
  - `cd website && NODE_OPTIONS=--no-experimental-webstorage npx vitest run`: 68 files, 1141 tests passed, including `offers a launcher on every Library page to signed-in learners only`, `opens a chat window from the launcher and closes it with the close button or Escape`, `keeps the session transcript and sends each question on its own`, `lists matching locked lessons with the prerequisites to finish first`. `npm run typecheck` and eslint clean. (Node 25 needs the flag; Node 22 does not.)
  - Local stack with a live OpenRouter key and the 52-node `dsa-zero-to-advanced` roadmap: "How to use a hash map?" returned `no_match` with locked "Map symbols to frequencies" and its two incomplete prerequisites.
- PR / COMMIT: PR #310, branch `feat/ai-learning-assistant`.
- BLOCKER + PROPOSED SOLUTION: none. Title-only ranking misses some Vietnamese phrasings ("Bảng băm là gì?") and can surface weak matches ("Big-O" -> "Addition").
- NEXT: 1.7 live and no-key journey sign-off in a browser; 1.8 SERVICES.md at archive.

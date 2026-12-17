Implements: F-19 | Follows: ADR-0007

## Why
Learners cannot ask a question and be pointed to the right lesson or problem. F-19 adds a signed-in, single-turn assistant that answers from approved learning content.

## What Changes
Add one authenticated question endpoint and a new AI service. It finds approved, accessible DSA lessons and problems for the signed-in user, answers in English from them and links to them, including the practice problems a lesson links. It abstains when content does not support an answer and falls back to search results when the model is unavailable or no model key is configured. Questions may be in Vietnamese or English. Answers also return resolved citation and recommendation blocks built by read-only roadmap tools in the service: the lessons and problems used, prerequisite progress, linked problems, published accessible quizzes and validated external reading references. It also suggests matching lessons the learner has not unlocked yet, by title only, with the prerequisites to study first.

## Capabilities
### New Capabilities
- `ai-learning-assistant` covers question handling, grounding, content eligibility, abstention and fallback.

### Modified Capabilities
None.

## Non-Goals
Multi-turn chat, stored conversations, solutions or hints for unsolved problems, running or inaccessible contest content, premium content for non-entitled users, content authoring, storing learner queries, redesigning the roadmap UI, fetching external pages, direct access to other services’ databases, an MCP server and any deployment or production activation.

## Impact
New `services/ai` module, image and local Compose overlay. Additive default-off Envoy route and gateway `--ai` profile. NON-BREAKING public contract `POST /api/v1/assistant/ask`; `citations` and `recommendations` are additive response arrays and `status`, `answer`, `lessons` and `problems` are unchanged. The AI service owns a private pgvector store of document embeddings. It obtains eligible content from Learning and Problem through the gateway with the caller's credential on every request. Private operational metrics and a versioned bilingual evaluation track quality and cost without storing learner conversations. Model settings are optional runtime configuration; no key is committed. Redis is used only for logout-all revocation checks, and the per-user rate limit is in memory per replica.

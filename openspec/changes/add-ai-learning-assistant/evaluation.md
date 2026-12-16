# Learning assistant model evaluation

[Run evaluations manually](#run-evaluations-manually) from the repository root. Live checks run only when you request them.

On 2026-12-15, DeepSeek V4.1 Flash 1214 and Qwen4 35B passed both sets. DeepSeek had lower median latency and billed cost on these prompts. The service now defaults to DeepSeek V4.1 Flash 1214. This comparison predates Jev screening and persistent retrieval.

| OpenRouter chat model | A / 10 | B / 10 | Median chat time (s) | Chat USD per 1,000 |
|---|---:|---:|---:|---:|
| `google/gemini-2.5-flash-lite` | 8 | 8 | 0.700 | 0.05840 |
| `deepseek/deepseek-v4.1-flash-1214` | 10 | 10 | 1.170 | 0.05507 |
| `qwen/qwen4-35b-a3b` | 10 | 10 | 1.670 | 0.08431 |
| `upstage/solar-mini-4-5` | 8 | 7 | 1.205 | 0.00784 |
| `openai/gpt-6-luna` | 10 | — | 1.900 | 0.07585 |
| `anthropic/claude-haiku-5.5` | 10 | — | 1.810 | 0.15712 |
| `z-ai/glm-5.3-flash` | 8 | — | 1.445 | 0.11833 |
| `deepseek/deepseek-v4.1-flash-1017` | 10 | 9 | 1.285 | 0.07434 |
| `google/gemini-3.5-flash-lite` | 8 | — | 1.015 | 0.26838 |

A dash means the model did not run set B. Each model saw each selected prompt once. The 140 calls cost about $0.0118 including embeddings. The projection averages OpenRouter usage charges across all chat calls, including failures. It excludes embeddings. Median time measures the provider request through receipt of the full response. Routing, reasoning tokens, corpus size and pricing can change the result.

## Run evaluations manually

### Offline checks

Use Go 1.25.8 or later. Run these commands in one shell from the repository root. The first block creates a temporary directory for the executable and reports. Save the JSON files somewhere persistent if you want to compare runs later.

```sh
reports=$(mktemp -d)
go build -o "$reports/eval" ./services/ai/cmd/eval
"$reports/eval" > "$reports/offline.json"
"$reports/eval" history "$reports/offline.json" > "$reports/history.html"
echo "$reports/history.html"
```

Open the printed path in a browser. The offline command exercises the assistant using the public-v1 corpus and keyword retrieval, without network calls to model providers. It checks three permission boundaries and detects regressions below the measured 11/16 keyword Recall@3 and 0.6875 MRR baseline. This baseline is a regression floor, not a launch target.

### Optional pgvector integration check

Run this separately with Docker Compose, Bash and OpenSSL available.

```sh
bash scripts/ai-vector-test.sh
```

The database check creates a disposable pgvector volume, runs Goose, exercises SQL retrieval as the restricted runtime role and removes the volume. Its temporary port binds to loopback. The evaluation runner uses fixed public sources so that the comparison remains stable across edits to staging. It does not benchmark database latency.

### Optional live OpenRouter evaluation

Export a dedicated OpenRouter key as `AI_API_KEY` using your secret manager. Restrict spend on the key itself. For a quick check, run five RAG cases using the executable built above.

```sh
"$reports/eval" -live -suite rag -limit 5 -budget-usd 0.05 > "$reports/sample.json"
```

Each invocation has its own budget. The runner reserves $0.003 per request and stops when the next reservation exceeds the remaining budget, cost is missing or a charge exceeds the reservation. Billing happens upstream, so the final charge can exceed a reservation. The following example runs all 20 RAG cases and 68 Jev cases with a $0.05 admission budget.

```sh
"$reports/eval" -live -budget-usd 0.05 > "$reports/live.json"
```

### Compare saved reports

Run this after any completed evaluation to rebuild the dashboard from the available JSON reports.

```sh
"$reports/eval" history "$reports"/*.json > "$reports/history.html"
```

Use `-suite rag`, `-suite intent` or `-suite support` with `-limit N` to narrow a live run. Keep dated JSON reports to compare runs with the same dataset and suite. Exit status 1 indicates a regression or incomplete evaluation and 2 indicates a setup or output error. A report with incomplete costs is a lower bound.

The [versioned dataset](../../../services/ai/internal/eval/public.json) includes eight public documents, expected sources and core facts, 42 intent examples and 26 labeled drafts. One relevant title is expected per answerable question. Recall@3 counts titles in the first three selected sources and MRR averages reciprocal rank, with zero for a miss. Citation hit requires the expected title. Abstention checks for `no_match`. Jev precision and recall measure blocks, and support accuracy compares judgments with independent labels. Check generated facts manually against the answer key. A matching citation alone does not prove factual accuracy.

## Historical comparison methodology

1. Use the same authorized corpus for each candidate. This run used the compiled Go assistant, local Redis and a simulated gateway replaying public staging data from the first-steps and algorithm-paths roadmaps and six DSA exercises. Contest checks were disabled. Confirm that the two readings and six exercises below are available and that the four missing facts are still absent. Record corpus changes separately.
2. Use `AI_BASE_URL=https://openrouter.ai/api/v1`, `AI_EMBEDDING_MODEL=mongodb/voyage-4-lite` and one table ID as `AI_CHAT_MODEL`. Supply `AI_API_KEY` privately at runtime. Keep the strict JSON schema, temperature 0.2 and 400-token cap. The original run reused identical embedding requests across models within each set.
3. Send one authenticated `POST /api/v1/assistant/ask` per row with the prompt in the JSON field `question`. Respect the ten requests per user per minute limit. Capture status, resolved citation titles and answer. Record provider, finish reason, elapsed chat time and usage cost without logging credentials. Separate retrieval misses from model failures by checking whether the expected source reached the model.
4. Award one point for `answered` with the expected source in `citations` and the correct core fact, or for `no_match` on an unsupported question. Check facts manually against the notes below. A fallback, incorrect citation or an `answered` response saying the information is absent earns zero. This measures API behavior. It does not grade writing style, language matching or every recommendation.

Gemini 2.5 returned search fallback on all four unsupported questions. Solar acknowledged the missing facts in prose each time and fell back once on a supported question. These failures illustrate why this score should not be interpreted as a hallucination rate. This small sample does not cover private lessons, progress, quiz access, browser behavior or production latency.

## Fixed prompts and answer key

| Set | Question | Expected citation or status | Core fact |
|---|---|---|---|
| A | Đọc hai số nguyên có dấu như thế nào? | Understanding input | Space-separated integers, minus sign included |
| A | What is an algorithm? | Programming foundations | Precise sequence of steps |
| A | Trong Courier Links, nếu không đến được đích thì trả về gì? | Courier Links | Return -1 |
| A | Do Range Ledger queries include both endpoints and change the ledger? | Range Ledger | Inclusive endpoints, no mutation |
| A | In First Eligible Marker, how are markers numbered and what if none qualifies? | First Eligible Marker | Numbered from 1, report -1 if none |
| A | Which brackets are allowed in Bracket Parcels? | Bracket Parcels | Round, square and curly |
| A | What does FIFO component require? | FIFO component | Integer FIFO push and pop, no includes |
| A | M013 S2 Add Two Integers yêu cầu in ra gì? | M013 S2 Add Two Integers | Print the sum |
| A | What is the time limit for Range Ledger in milliseconds? | no_match | Time limit absent |
| A | Which programming language does Understanding input require? | no_match | Language absent |
| B | Understanding input: dấu trừ có thuộc số không và dùng gì để phân tách hai số? | Understanding input | Minus sign included, separate with a space |
| B | Programming foundations: what should I identify before writing code? | Programming foundations | Input and expected output |
| B | In Courier Links, how many steps if the start and end are the same? | Courier Links | Zero steps |
| B | Trong Range Ledger, các truy vấn có làm thay đổi dữ liệu không? | Range Ledger | No mutation |
| B | First Eligible Marker: does a marker exactly equal to x qualify? | First Eligible Marker | Yes, equality qualifies |
| B | In Bracket Parcels, can a round bracket be closed with a square one? | Bracket Parcels | No, types must match |
| B | FIFO component: are includes permitted? | FIFO component | No includes |
| B | For M013 S2 Add Two Integers, what operation is required? | M013 S2 Add Two Integers | Addition |
| B | How many test cases are in Courier Links? | no_match | Test count absent |
| B | What is the maximum number of markers in First Eligible Marker? | no_match | Marker limit absent |

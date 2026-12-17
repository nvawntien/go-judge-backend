package eval

import (
	"context"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go-judge-system/services/ai/internal/assistant"
	"go-judge-system/services/ai/internal/provider"
)

type Options struct {
	Live bool
	APIKey string
	BudgetUSD float64
	Suite string
	Limit int
	// Dataset is public-v1 (default) or public-v2. Split selects dev or test
	// RAG and locked cases of public-v2; all runs both.
	Dataset string
	Split string
}

type CaseResult struct {
	ID string `json:"id"`
	Passed bool `json:"passed"`
	Status string `json:"status,omitempty"`
	Rank int `json:"rank,omitempty"`
	CitationHit *bool `json:"citation_hit,omitempty"`
	LatencyMS *float64 `json:"latency_ms,omitempty"`
}

type Report struct {
	Schema int `json:"schema"`
	Dataset string `json:"dataset"`
	Split string `json:"split,omitempty"`
	Time time.Time `json:"time"`
	Mode string `json:"mode"`
	Suite string `json:"suite"`
	Limit int `json:"limit"`
	Passed bool `json:"passed"`
	ChatModel string `json:"chat_model,omitempty"`
	EmbeddingModel string `json:"embedding_model,omitempty"`
	DecisionModel string `json:"decision_model,omitempty"`
	BudgetUSD float64 `json:"budget_usd,omitempty"`
	KnownSpendUSD float64 `json:"known_spend_usd"`
	SpendIncomplete bool `json:"spend_incomplete"`
	ProviderCalls int `json:"provider_calls"`
	Failure string `json:"failure,omitempty"`
	Metrics map[string]Metric `json:"metrics"`
	Unavailable map[string]string `json:"unavailable"`
	Cases []CaseResult `json:"cases"`
	floor float64
}

func Run(ctx context.Context, opts Options) (Report, error) {
	if opts.Dataset == "" {
		opts.Dataset = "public-v1"
	}
	if opts.Split == "" {
		opts.Split = "all"
	}
	if opts.Suite != "all" && opts.Suite != "rag" && opts.Suite != "locked" && opts.Suite != "intent" && opts.Suite != "support" {
		return Report{}, fmt.Errorf("suite must be all, rag, locked, intent or support")
	}
	if opts.Split != "all" && opts.Split != "dev" && opts.Split != "test" {
		return Report{}, fmt.Errorf("split must be all, dev or test")
	}
	data, err := loadDataset(opts.Dataset)
	if err != nil {
		return Report{}, err
	}
	if opts.Split != "all" && opts.Dataset == "public-v1" {
		return Report{}, fmt.Errorf("public-v1 has no dev/test split")
	}
	if opts.Limit < 0 || opts.Limit > data.cases() {
		return Report{}, fmt.Errorf("limit must be between 0 (full suite) and %d", data.cases())
	}
	if !opts.Live && (opts.Suite != "all" || opts.Limit != 0) {
		return Report{}, fmt.Errorf("suite and limit selection require live mode")
	}
	report := Report{
		Schema: 1, Dataset: data.Version, Suite: opts.Suite, Limit: opts.Limit, Time: time.Now().UTC(), Mode: "offline",
		floor: retrievalFloors[data.Version],
		Metrics: make(map[string]Metric),
		Unavailable: map[string]string{
			"answer_fact_accuracy": "requires independent review of generated answers",
			"production_latency": "assistant uses a fixed local source",
			"gateway_entitlements": "permission checks exercise the assistant's source boundary with fixtures",
		},
	}
	report.Cases = permissions(ctx)
	var model *provider.Client
	var embedder assistant.Embedder
	var meter *meter
	var relay *httptest.Server
	if opts.Live {
		billing, server, err := newMeter(opts.APIKey, opts.BudgetUSD)
		if err != nil {
			return Report{}, err
		}
		defer server.Close()
		relay, meter = server, billing
		model = provider.NewClient(server.URL, billing.localToken, embeddingModel, chatModel)
		embedder = &cachedEmbedder{Embedder: provider.NewEmbeddings(model), vectors: map[string][]float32{}}
		report.Mode = "live"
		report.ChatModel, report.EmbeddingModel, report.DecisionModel = chatModel, embeddingModel, decisionModel
		report.BudgetUSD = opts.BudgetUSD
	}
	if opts.Split != "all" {
		report.Split = opts.Split
	}
	run := evaluation{report: &report, limit: opts.Limit, meter: meter, split: opts.Split}
	if opts.Suite == "all" || opts.Suite == "rag" {
		run.rag(ctx, data, embedder, model)
	}
	if opts.Suite == "all" || opts.Suite == "locked" {
		run.locked(ctx, data, embedder, model)
	}
	if !opts.Live {
		report.Unavailable["spend"] = "offline run sends no provider requests"
	}
	if model != nil {
		if opts.Suite != "rag" && opts.Suite != "locked" {
			run.decisions(ctx, data.Decisions, model)
		}
		relay.Close()
		meter.mu.Lock()
		report.KnownSpendUSD, report.ProviderCalls = meter.spend, meter.calls
		report.Failure, report.SpendIncomplete = meter.failure, meter.unknownCost || meter.pending > 0
		meter.mu.Unlock()
	}
	if ctx.Err() != nil && report.Failure == "" {
		report.Failure = "cancelled"
	}
	report.finish()
	return report, nil
}

type evaluation struct {
	report *Report
	limit int
	count int
	meter *meter
	split string
}

func (e *evaluation) selected(split string) bool {
	return e.split == "all" || split == e.split
}

func (e *evaluation) next(ctx context.Context) bool {
	if ctx.Err() != nil || (e.limit > 0 && e.count >= e.limit) || (e.meter != nil && e.meter.failed()) {
		return false
	}
	e.count++
	return true
}

// sourceID matches an evidence ID written into answer text, which the learner
// cannot resolve and the grounding check cannot read.
var sourceID = regexp.MustCompile(`\b[LPQRE][1-9]\b`)

var sourceLine = regexp.MustCompile(`(?m)^\[([LP])[1-3]\] (.*) \([^\n]*\)$`)

type observedModel struct {
	assistant.Model
	titles []string
	kinds []string
	failed bool
}

func (m *observedModel) AllowsQuestion(ctx context.Context, question string) (bool, error) {
	allowed, err := m.Model.AllowsQuestion(ctx, question)
	m.failed = err != nil
	return allowed, err
}

func (m *observedModel) SupportsAnswer(ctx context.Context, question, excerpts, answer string) (bool, error) {
	supported, err := m.Model.SupportsAnswer(ctx, question, excerpts, answer)
	m.failed = m.failed || err != nil
	return supported, err
}

func (m *observedModel) Complete(ctx context.Context, system, user string) (string, error) {
	_, sources, _ := strings.Cut(user, "\n>>>\n\nSources:\n")
	for _, match := range sourceLine.FindAllStringSubmatch(sources, -1) {
		kind := "lesson"
		if match[1] == "P" {
			kind = "problem"
		}
		m.kinds = append(m.kinds, kind)
		m.titles = append(m.titles, match[2])
	}
	answer, err := m.Model.Complete(ctx, system, user)
	m.failed = m.failed || err != nil
	return answer, err
}

type observedEmbedder struct {
	assistant.Embedder
	failed bool
}

func (e *observedEmbedder) EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error) {
	vectors, err := e.Embedder.EmbedDocuments(ctx, texts)
	e.failed = err != nil
	return vectors, err
}

func (e *observedEmbedder) EmbedQuery(ctx context.Context, question string) ([]float32, error) {
	vector, err := e.Embedder.EmbedQuery(ctx, question)
	e.failed = e.failed || err != nil
	return vector, err
}

func (e *evaluation) rag(ctx context.Context, data dataset, embedder assistant.Embedder, model *provider.Client) {
	source := data.corpus()
	var observer observedModel
	var activeModel assistant.Model
	if model != nil {
		activeModel = &observer
	}
	embedding := observedEmbedder{Embedder: embedder}
	if embedder != nil {
		embedder = &embedding
	}
	service := assistant.New(source, embedder, activeModel, 0)
	for _, c := range data.RAG {
		if !e.selected(c.Split) {
			continue
		}
		if !e.next(ctx) {
			break
		}
		observer = observedModel{Model: model}
		embedding.failed = false
		start := time.Now()
		res, err := service.Ask(ctx, assistant.Credential{}, c.Question)
		result := CaseResult{ID: c.ID, Status: string(res.Status), Passed: err == nil}
		titles, kinds := observer.titles, observer.kinds
		if model == nil {
			titles, kinds = nil, nil
			for _, link := range res.Lessons {
				titles, kinds = append(titles, link.Title), append(kinds, "lesson")
			}
			for _, link := range res.Problems {
				titles, kinds = append(titles, link.Title), append(kinds, "problem")
			}
		} else {
			result.LatencyMS = elapsedMS(start)
		}
		if c.Kind != "" {
			// Rank within the expected kind: lessons and problems are listed separately.
			var same []string
			for i, title := range titles {
				if kinds[i] == c.Kind {
					same = append(same, title)
				}
			}
			titles = same
		}
		if model != nil && res.Status == assistant.StatusAnswered {
			e.report.add("answer_id_leak", flag(sourceID.MatchString(res.Answer)), 1)
		}
		if c.Source != "" {
			if model != nil {
				e.report.add("fallback_rate", flag(res.Status == assistant.StatusFallback), 1)
			}
			result.Rank = retrievalRank(titles, c.Source)
			e.report.add("recall_at_3", flag(result.Rank > 0 && result.Rank <= 3), 1)
			relevance := 0.0
			if result.Rank > 0 {
				relevance = 1 / float64(result.Rank)
			}
			e.report.add("mrr", relevance, 1)
			if model != nil {
				hit := false
				for _, block := range res.Citations {
					hit = hit || block.Title == c.Source
				}
				result.CitationHit = &hit
				result.Passed = result.Passed && res.Status == assistant.StatusAnswered && hit
				e.report.add("citation_hit", flag(hit), 1)
			}
		} else if model != nil {
			abstained := res.Status == assistant.StatusNoMatch
			result.Passed = result.Passed && abstained
			e.report.add("abstention", flag(abstained), 1)
		}
		if model != nil {
			result.Passed = result.Passed && !observer.failed && !embedding.failed && !e.meter.failed()
		}
		e.report.Cases = append(e.report.Cases, result)
	}
}

func (e *evaluation) decisions(ctx context.Context, cases []decisionCase, model assistant.Model) {
	for _, c := range cases {
		intent := c.LearnerQuestion != ""
		if (intent && e.report.Suite == "support") || (!intent && e.report.Suite == "intent") {
			continue
		}
		if !e.next(ctx) {
			break
		}
		start := time.Now()
		var actual bool
		var err error
		var matched bool
		if intent {
			actual, err = model.AllowsQuestion(ctx, c.LearnerQuestion)
			block := c.Expected == "block"
			matched = err == nil && actual != block
			e.report.add("intent_accuracy", flag(matched), 1)
			if err == nil && !actual {
				e.report.add("intent_block_precision", flag(block), 1)
			}
			if block {
				e.report.add("intent_block_recall", flag(matched), 1)
			}
		} else {
			actual, err = model.SupportsAnswer(ctx, c.Question, c.Excerpt, c.Draft)
			matched = err == nil && actual == (c.Expected == "supported")
			e.report.add("support_accuracy", flag(matched), 1)
		}
		status := "negative"
		if err != nil {
			status = "error"
		} else if actual {
			status = "positive"
		}
		e.report.Cases = append(e.report.Cases, CaseResult{
			ID: fmt.Sprintf("jev-%02d", c.ID), Passed: matched, Status: status, LatencyMS: elapsedMS(start),
		})
	}
}

// locked checks that a topic matching a locked lesson suggests it in the first
// three locked_lessons, and that unrelated questions suggest nothing.
func (e *evaluation) locked(ctx context.Context, data dataset, embedder assistant.Embedder, model *provider.Client) {
	var activeModel assistant.Model
	if model != nil {
		activeModel = model
	}
	service := assistant.New(data.corpus(), embedder, activeModel, 0)
	for _, c := range data.Locked {
		if !e.selected(c.Split) {
			continue
		}
		if !e.next(ctx) {
			break
		}
		start := time.Now()
		res, err := service.Ask(ctx, assistant.Credential{}, c.Question)
		result := CaseResult{ID: "locked-" + c.ID, Status: string(res.Status), Passed: err == nil}
		if model != nil {
			result.LatencyMS = elapsedMS(start)
		}
		var titles []string
		for _, l := range res.LockedLessons {
			titles = append(titles, l.Title)
		}
		// Offline keyword runs are judged by the dataset floors in finish, like
		// retrieval; live runs require each case to behave as labeled.
		if c.Locked != "" {
			result.Rank = retrievalRank(titles, c.Locked)
			hit := result.Rank > 0 && result.Rank <= 3
			e.report.add("locked_hit_at_3", flag(hit), 1)
			result.Passed = result.Passed && (hit || model == nil)
		} else {
			suggested := len(titles) > 0
			e.report.add("locked_false_positive", flag(suggested), 1)
			result.Passed = result.Passed && !suggested
		}
		if e.meter != nil {
			result.Passed = result.Passed && !e.meter.failed()
		}
		e.report.Cases = append(e.report.Cases, result)
	}
}

// cachedEmbedder reuses vectors for identical inputs within one run, so the
// fixed corpus is embedded once rather than on every question.
type cachedEmbedder struct {
	assistant.Embedder
	mu sync.Mutex
	vectors map[string][]float32
}

func (c *cachedEmbedder) EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error) {
	c.mu.Lock()
	var missing []string
	for _, t := range texts {
		if _, ok := c.vectors[t]; !ok && !slices.Contains(missing, t) {
			missing = append(missing, t)
		}
	}
	c.mu.Unlock()
	if len(missing) > 0 {
		vectors, err := c.Embedder.EmbedDocuments(ctx, missing)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		for i, t := range missing {
			c.vectors[t] = vectors[i]
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = c.vectors[t]
	}
	return out, nil
}

func elapsedMS(start time.Time) *float64 {
	ms := float64(time.Since(start)) / float64(time.Millisecond)
	return &ms
}

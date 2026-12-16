package eval

import (
	"context"
	"fmt"
	"net/http/httptest"
	"regexp"
	"strings"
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
}

func Run(ctx context.Context, opts Options) (Report, error) {
	if opts.Suite != "all" && opts.Suite != "rag" && opts.Suite != "intent" && opts.Suite != "support" {
		return Report{}, fmt.Errorf("suite must be all, rag, intent or support")
	}
	if opts.Limit < 0 || opts.Limit > 88 {
		return Report{}, fmt.Errorf("limit must be between 0 (full suite) and 88")
	}
	if !opts.Live && (opts.Suite != "all" || opts.Limit != 0) {
		return Report{}, fmt.Errorf("suite and limit selection require live mode")
	}
	data, err := publicDataset()
	if err != nil {
		return Report{}, err
	}
	report := Report{
		Schema: 1, Dataset: data.Version, Suite: opts.Suite, Limit: opts.Limit, Time: time.Now().UTC(), Mode: "offline",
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
		embedder = provider.NewEmbeddings(model)
		report.Mode = "live"
		report.ChatModel, report.EmbeddingModel, report.DecisionModel = chatModel, embeddingModel, decisionModel
		report.BudgetUSD = opts.BudgetUSD
	}
	run := evaluation{report: &report, limit: opts.Limit, meter: meter}
	if opts.Suite == "all" || opts.Suite == "rag" {
		run.rag(ctx, data, embedder, model)
	}
	if !opts.Live {
		report.Unavailable["spend"] = "offline run sends no provider requests"
	}
	if model != nil {
		run.decisions(ctx, data.Decisions, model)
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
}

func (e *evaluation) next(ctx context.Context) bool {
	if ctx.Err() != nil || (e.limit > 0 && e.count >= e.limit) || (e.meter != nil && e.meter.failed()) {
		return false
	}
	e.count++
	return true
}

var sourceLine = regexp.MustCompile(`(?m)^\[[LP][1-3]\] (.*) \([^\n]*\)$`)

type observedModel struct {
	assistant.Model
	titles []string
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
		m.titles = append(m.titles, match[1])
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
		if !e.next(ctx) {
			break
		}
		observer = observedModel{Model: model}
		embedding.failed = false
		start := time.Now()
		res, err := service.Ask(ctx, assistant.Credential{}, c.Question)
		result := CaseResult{ID: c.ID, Status: string(res.Status), Passed: err == nil}
		titles := observer.titles
		if model == nil {
			for _, link := range append(res.Lessons, res.Problems...) {
				titles = append(titles, link.Title)
			}
		} else {
			result.LatencyMS = elapsedMS(start)
		}
		if c.Source != "" {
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

func elapsedMS(start time.Time) *float64 {
	ms := float64(time.Since(start)) / float64(time.Millisecond)
	return &ms
}

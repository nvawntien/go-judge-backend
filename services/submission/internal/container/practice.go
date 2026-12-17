package container

import (
	"fmt"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	resultconsumer "go-judge-system/services/submission/internal/adapter/inbound/kafka"
	attemptid "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgepublisher "go-judge-system/services/submission/internal/adapter/outbound/judge"
	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
	resultinbound "go-judge-system/services/submission/internal/application/port/inbound/result"
	userinbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	resultusecase "go-judge-system/services/submission/internal/application/usecase/result"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// PracticeCreditDependencies uses authenticated owning Problem metadata and the
// existing cooldown and SSE hub. No live Contest authority or priority lane is
// required. The owning operation table is still required as negative Contest
// evidence by the existing judged publisher; missing schema must fail closed.
type PracticeCreditDependencies struct {
	Problems outbound.ProblemReader
	Cooldown outbound.SubmissionCooldown
	EventHub outbound.SubmissionEventHub
	Metrics  *metrics.Registry
}

type PracticeCredit struct {
	Submit           userinbound.CreateSubmissionUseCase
	ApplyJudgeResult resultinbound.ApplyJudgeResultUseCase
	History          *postgres.PracticeHistory
	JudgedRegistry   *outbox.Registry
	JudgedStore      *shared.Store
}

// NewPracticeCredit composes accepted owning implementations, without dialing,
// installing schemas, starting workers or registering an unauthenticated reader.
// Promote the owning schemas and drain/advance the old registry before use.
func NewPracticeCredit(primary *gorm.DB, kafka config.KafkaConfig, deps PracticeCreditDependencies, log *zap.Logger) (*PracticeCredit, error) {
	if primary == nil || missingContestPort(deps.Problems) || missingContestPort(deps.Cooldown) || missingContestPort(deps.EventHub) {
		return nil, fmt.Errorf("practice credit requires primary, authenticated Problem metadata, cooldown and existing event hub")
	}
	db, err := primary.DB()
	if err != nil {
		return nil, fmt.Errorf("practice credit primary: %w", err)
	}
	registry, err := outbox.NewRegistry(postgres.PracticeJudgedVersion, []outbox.Mapping{postgres.PracticeJudgedMapping()})
	if err != nil {
		return nil, err
	}
	store, err := shared.New(db, registry)
	if err != nil {
		return nil, err
	}
	submissions := postgres.NewSubmissionRepositoryWithPracticeTrack(primary)
	attempts := postgres.NewSubmissionAttemptRepository(primary)
	tx := postgres.NewTransactionManager(primary)
	jobs := judgepublisher.NewOutboxJudgePublisher(postgres.NewOutboxRepository(primary), kafka)
	return &PracticeCredit{
		Submit: ProvideCreateSubmissionUseCase(submissions, tx, jobs, attemptid.NewUUIDAttemptIDGenerator(), deps.Problems, deps.Cooldown, log, attempts),
		ApplyJudgeResult: resultusecase.NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions,
			postgres.NewSubmissionResultRepository(primary), tx, deps.EventHub, log, deps.Metrics,
			postgres.NewPracticeAwareJudgedPublisher(store, registry), attempts),
		History:        postgres.NewPracticeHistory(primary),
		JudgedRegistry: registry,
		JudgedStore:    store,
	}, nil
}

// ConfigurePracticeCredit is a boot-only alternative to Contest composition.
// It replaces the existing result consumer and submission handler, retaining the
// normal job relay. The returned registry/store use the shared relay separately.
func (a *App) ConfigurePracticeCredit(deps PracticeCreditDependencies) (*PracticeCredit, error) {
	if a == nil {
		return nil, fmt.Errorf("practice credit requires an app")
	}
	a.bootMu.Lock()
	defer a.bootMu.Unlock()
	if a.started || a.contestConfigured {
		return nil, fmt.Errorf("practice credit can only be configured once before startup, independently of Contest composition")
	}
	if a.Config == nil || a.Router == nil || a.OutboxRelay == nil || missingContestPort(a.KafkaProducer) || missingContestPort(a.KafkaConsumer) {
		return nil, fmt.Errorf("practice credit requires existing app router, job relay, configuration and Kafka clients")
	}
	graph, err := NewPracticeCredit(a.Database, a.Config.Kafka, deps, a.Logger)
	if err != nil {
		return nil, err
	}
	consumer := resultconsumer.NewJudgeResultConsumer(a.KafkaConsumer, a.Config.Kafka, graph.ApplyJudgeResult,
		resultconsumer.NewDLTPublisher(a.KafkaProducer, a.Config.Kafka, a.Logger), a.Logger)
	if err := a.Router.ConfigureCreateSubmission(userhandler.NewCreateSubmissionHandler(graph.Submit)); err != nil {
		return nil, err
	}
	a.ResultConsumer = consumer
	a.contestConfigured = true
	return graph, nil
}

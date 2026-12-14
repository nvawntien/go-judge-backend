package container

import (
	"fmt"
	"reflect"

	"go-judge-system/pkg/metrics"
	sharedoutbox "go-judge-system/pkg/outbox"
	sharedstore "go-judge-system/pkg/outbox/postgres"
	userhandler "go-judge-system/services/submission/internal/adapter/inbound/http/handler/user"
	resultconsumer "go-judge-system/services/submission/internal/adapter/inbound/kafka"
	attemptid "go-judge-system/services/submission/internal/adapter/outbound/id"
	judgepublisher "go-judge-system/services/submission/internal/adapter/outbound/judge"
	jobrelay "go-judge-system/services/submission/internal/adapter/outbound/outbox"
	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
	resultinbound "go-judge-system/services/submission/internal/application/port/inbound/result"
	userinbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	contestusecase "go-judge-system/services/submission/internal/application/usecase/contest"
	resultusecase "go-judge-system/services/submission/internal/application/usecase/result"
	userusecase "go-judge-system/services/submission/internal/application/usecase/user"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// PracticeEvidence is supplied only after the owning schema and v2 registry
// cutover. Reuse the existing cooldown and authenticated Problem metadata.
type PracticeEvidence struct {
	Problems outbound.ProblemReader
	Cooldown outbound.SubmissionCooldown
}

// ContestParticipationDependencies is an explicit boot opt-in. Admission and
// Problems must be authenticated owning-authority adapters. This package provides
// no native transport, permissive substitute, schema installation or topic setup.
// Practice is the existing use case and retains its original publisher/read path.
type ContestParticipationDependencies struct {
	Evidence  *PracticeEvidence
	Practice  userinbound.CreateSubmissionUseCase
	Admission outbound.ContestAdmissionClient
	Problems  outbound.ContestProblemReader
	// Supplied only after the topic, consumers and owning candidate schemas are ready.
	// Kept outside shared configuration until its owner integrates the new field.
	ContestJobTopic string
	Metrics         *metrics.Registry
	// Must be the same hub used by the existing HTTP/SSE graph.
	EventHub outbound.SubmissionEventHub
}

// ContestParticipation exposes private application seams only. Native adapters
// must still authenticate the exact workload/method before invoking them.
type ContestParticipation struct {
	History          *postgres.PracticeHistory
	Operations       *contestusecase.Operations
	Finalization     *contestusecase.FinalizationSnapshots
	Submit           userinbound.CreateSubmissionUseCase
	ApplyJudgeResult resultinbound.ApplyJudgeResultUseCase
	JudgedRegistry   *sharedoutbox.Registry
	JudgedStore      *sharedstore.Store
	jobOutbox        outbound.OutboxRepository
}

// NewContestParticipation composes only existing owning implementations over one
// write-primary and transaction manager. Construction executes no SQL or DDL.
// Participation requires the promoted Contest and shared-outbox schema;
// the default graph never queries either schema for practice/result processing.
func NewContestParticipation(primary *gorm.DB, normalTopic string, deps ContestParticipationDependencies, log *zap.Logger) (*ContestParticipation, error) {
	if primary == nil || (deps.Evidence == nil && missingContestPort(deps.Practice)) || missingContestPort(deps.Admission) || missingContestPort(deps.Problems) || deps.ContestJobTopic == "" {
		return nil, fmt.Errorf("contest participation requires primary, practice, authority ports and Contest job topic")
	}
	if missingContestPort(deps.EventHub) {
		return nil, fmt.Errorf("contest judged publication requires the existing event hub")
	}
	// Resolve the owning SQL handle without dialing or checking/installing schemas.
	sqlDB, err := primary.DB()
	if err != nil {
		return nil, fmt.Errorf("contest participation primary: %w", err)
	}
	jobs := postgres.NewPriorityOutboxRepository(primary, deps.ContestJobTopic)
	publisher, err := judgepublisher.NewPriorityOutboxJudgePublisher(jobs, postgres.NewJudgeJobClassifier(primary), normalTopic, deps.ContestJobTopic)
	if err != nil {
		return nil, err
	}
	submissions := postgres.NewSubmissionRepository(primary)
	mapping := postgres.ContestJudgedMapping()
	version := postgres.ContestJudgedVersion
	newPublisher := postgres.NewContestJudgedPublisher
	if deps.Evidence != nil {
		if missingContestPort(deps.Evidence.Problems) || missingContestPort(deps.Evidence.Cooldown) {
			return nil, fmt.Errorf("practice evidence requires authenticated metadata and the submission cooldown")
		}
		submissions = postgres.NewSubmissionRepositoryWithPracticeTrack(primary)
		mapping = postgres.PracticeJudgedMapping()
		version = postgres.PracticeJudgedVersion
		newPublisher = postgres.NewPracticeAwareJudgedPublisher
	}
	attempts := postgres.NewSubmissionAttemptRepository(primary)
	tx := postgres.NewTransactionManager(primary)
	if deps.Evidence != nil {
		deps.Practice = ProvideCreateSubmissionUseCase(submissions, tx, publisher, attemptid.NewUUIDAttemptIDGenerator(), deps.Evidence.Problems, deps.Evidence.Cooldown, log, attempts)
	}
	operations := contestusecase.NewOperations(postgres.NewContestOperationRepository(primary), tx, submissions, attempts, publisher, attemptid.NewUUIDAttemptIDGenerator(), deps.Problems, deps.Admission)
	graph := &ContestParticipation{
		Operations:   operations,
		Finalization: contestusecase.NewFinalizationSnapshots(postgres.NewContestFinalizationRepository(primary)),
		Submit:       userusecase.NewCreateSubmissionWithContestUseCase(deps.Practice, operations),
		jobOutbox:    jobs,
	}
	if deps.Evidence != nil {
		graph.History = postgres.NewPracticeHistory(primary)
	}
	graph.JudgedRegistry, err = sharedoutbox.NewRegistry(version, []sharedoutbox.Mapping{mapping})
	if err != nil {
		return nil, err
	}
	graph.JudgedStore, err = sharedstore.New(sqlDB, graph.JudgedRegistry)
	if err != nil {
		return nil, err
	}
	judged := newPublisher(graph.JudgedStore, graph.JudgedRegistry)
	graph.ApplyJudgeResult = resultusecase.NewApplyJudgeResultUseCaseWithJudgedPublisher(submissions, postgres.NewSubmissionResultRepository(primary), tx, deps.EventHub, log, deps.Metrics, judged, attempts)
	return graph, nil
}

// ConfigureContestParticipation is boot-only: call after Wire initialization and
// before Run/Router.SetupRoutes. Errors leave existing components unchanged.
// It reuses the current Kafka clients and replaces the existing job relay/consumer,
// never starts a second writer, relay or listener. Shared verdict delivery remains
// the shared Outbox owner's separate activation; JudgedStore/Registry are exposed
// for that integration rather than creating a service-local sender.
func (a *App) ConfigureContestParticipation(deps ContestParticipationDependencies) (*ContestParticipation, error) {
	if a == nil {
		return nil, fmt.Errorf("contest participation requires an app")
	}
	a.bootMu.Lock()
	defer a.bootMu.Unlock()
	if a.started || a.contestConfigured {
		return nil, fmt.Errorf("contest participation can only be configured once before startup")
	}
	if a.Config == nil || a.Router == nil || missingContestPort(a.KafkaProducer) || missingContestPort(a.KafkaConsumer) {
		return nil, fmt.Errorf("contest participation requires the existing app router, configuration and Kafka clients")
	}
	graph, err := NewContestParticipation(a.Database, a.Config.Kafka.JobTopic, deps, a.Logger)
	if err != nil {
		return nil, err
	}
	relay := jobrelay.NewOutboxRelayWithMetrics(graph.jobOutbox, a.KafkaProducer, a.Logger, deps.Metrics)
	consumer := resultconsumer.NewJudgeResultConsumer(a.KafkaConsumer, a.Config.Kafka, graph.ApplyJudgeResult, resultconsumer.NewDLTPublisher(a.KafkaProducer, a.Config.Kafka, a.Logger), a.Logger)
	if err := a.Router.ConfigureCreateSubmission(userhandler.NewCreateSubmissionHandler(graph.Submit)); err != nil {
		return nil, err
	}
	a.OutboxRelay, a.ResultConsumer = relay, consumer
	a.contestConfigured = true
	return graph, nil
}

func missingContestPort(port any) bool {
	if port == nil {
		return true
	}
	value := reflect.ValueOf(port)
	switch value.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return value.IsNil()
	}
	return false
}

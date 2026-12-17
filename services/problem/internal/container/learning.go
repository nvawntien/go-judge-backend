package container

import (
	"errors"
	privatein "go-judge-system/services/problem/internal/adapter/inbound/grpc"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"os"
	"time"

	"go-judge-system/pkg/outbox/kafkasender"
	"go-judge-system/pkg/practicehistory"
	"go-judge-system/pkg/schema"
	quizhttp "go-judge-system/services/problem/internal/adapter/inbound/http/handler/quiz"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/usecase/quiz"
	"gorm.io/gorm"
)

// ConfigureLearning is called once before the HTTP and relay loops start.
func (a *App) ConfigureLearning(primary *gorm.DB, storage outbound.TestCaseStorage) (func(), error) {
	dir := os.Getenv("LEARNING_PRACTICE_TLS_DIR")
	if dir == "" {
		return func() {}, nil
	}
	if a.quizRelay != nil {
		return nil, errors.New("duplicate quiz relay")
	}
	db, err := primary.DB()
	if err != nil {
		return nil, err
	}
	q, err := postgres.NewQuizEvaluationWithRecovery(db)
	if err != nil {
		return nil, err
	}
	if err = a.Router.RegisterQuizRoutes(quizhttp.New(quiz.New(q, q, time.Now))); err != nil {
		return nil, err
	}
	runner, closeSender, err := kafkasender.ProcessRunner(q.Publications(), a.Config.Kafka, "--quiz-sender")
	if err != nil {
		return nil, err
	}
	var catalog quiz.Reader = q
	var grades quiz.ReservationGrades
	if schema.ProblemRuntimeVersion() >= 13 {
		catalog = postgres.NewGradedQuizReader(q)
		grades = postgres.NewReservationGrades(db)
	}
	serve := practicehistory.ServeProblem
	if schema.ProblemRuntimeVersion() >= 14 {
		store, err := postgres.NewCodingCompletions(db)
		if err != nil || storage == nil {
			closeSender()
			return nil, errors.New("reference storage unavailable")
		}
		handler := privatein.ReferenceServer{UseCase: community.ReferenceExecution{Store: store, Downloads: storage}}
		serve = func(addr, dir, identity string, read practicehistory.ReadPage, check practicehistory.Check, tags practicehistory.ReadTags) (func(), error) {
			return practicehistory.ServeReferences(addr, dir, identity, read, check, tags, os.Getenv("REFERENCE_JUDGE_URI"), handler)
		}
	}
	stop, err := serve(os.Getenv("LEARNING_HISTORY_LISTEN"), dir, os.Getenv("LEARNING_HISTORY_CALLER_URI"), q.ReadQualifiedQuizFacts, quiz.PracticeCatalog(postgres.NewSubmissionProblemRepository(primary), catalog, grades), quiz.SolvedTags(postgres.NewSolvedTags(primary)))
	if err != nil {
		closeSender()
		return nil, err
	}
	a.quizRelay = runner.Run
	return func() { stop(); closeSender() }, nil
}

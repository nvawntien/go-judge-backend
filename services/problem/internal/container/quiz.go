package container

import (
	"time"

	quizhttp "go-judge-system/services/problem/internal/adapter/inbound/http/handler/quiz"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/usecase/quiz"
	"gorm.io/gorm"
)

// ProvideQuizHandler uses only the owning Problem primary. It installs no schema,
// listener or route. The default Wire provider intentionally does not select it
// until owning schema/publication and gateway prerequisites are accepted.
func ProvideQuizHandler(db *gorm.DB) (*quizhttp.Handler, error) {
	if db == nil {
		return nil, quiz.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, quiz.ErrUnavailable
	}
	store, err := postgres.NewQuizEvaluation(primary)
	if err != nil {
		return nil, quiz.ErrUnavailable
	}
	return quizhttp.New(quiz.New(store, store, time.Now)), nil
}

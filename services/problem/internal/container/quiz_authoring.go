package container

import (
	"time"

	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

// ProvideQuizAuthoringHandler requires explicit accepted policy and actual
// authority ports. It performs no RPC/DDL and installs no route or relay.
func ProvideQuizAuthoringHandler(db *gorm.DB, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority, policy string, lifetime time.Duration) (*review.QuizAuthoringHandler, error) {
	if db == nil || accounts == nil || solves == nil || policy != "community-eligibility-v1" || lifetime != 5*time.Second {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	drafts, err := postgres.NewQuizDraftStore(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	admissions, err := postgres.NewCommunityQuizAdmissions(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	submission := community.NewQuizSubmission(admissions, accounts, solves, policy, lifetime, time.Now)
	return review.NewQuizAuthoringHandler(community.NewQuizAuthoring(drafts, submission, admissions, postgres.NewCommunityReviewLookup(primary))), nil
}

func ProvideCodingHandler(db *gorm.DB, storage outbound.TestCaseStorage, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority) (*review.CodingHandler, error) {
	hasher, ok := storage.(community.PackageDigest)
	if db == nil || !ok || accounts == nil || solves == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	store, err := postgres.NewCodingAdmissions(primary)
	if err != nil {
		return nil, err
	}
	return &review.CodingHandler{Reader: store, Service: community.CodingAuthoring{Drafts: store, Packages: hasher, Accounts: accounts, Solves: solves, Now: time.Now}}, nil
}

package container

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

type authoringAuthorities struct{ calls int }

func (a *authoringAuthorities) ObserveAccount(context.Context, outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
	a.calls++
	return outbound.ReviewAccountObservation{}, reviewlifecycle.ErrUnavailable
}

func (a *authoringAuthorities) ObserveSolves(context.Context, outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
	a.calls++
	return outbound.ReviewSolveObservation{}, reviewlifecycle.ErrUnavailable
}

func TestProvideQuizAuthoringHandlerRequiresActualPortsAndExplicitPolicy(t *testing.T) {
	primary, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = primary.Close() })
	db := &gorm.DB{Config: &gorm.Config{ConnPool: primary}}
	authorities := &authoringAuthorities{}
	if handler, err := ProvideQuizAuthoringHandler(db, authorities, authorities, "community-eligibility-v1", 5*time.Second); err != nil || handler == nil || authorities.calls != 0 {
		t.Fatal("constructor performed authority work or failed", err)
	}
	if handler, err := ProvideQuizAuthoringHandler(db, nil, authorities, "community-eligibility-v1", 5*time.Second); err == nil || handler != nil {
		t.Fatal("missing account authority accepted")
	}
	if handler, err := ProvideQuizAuthoringHandler(db, authorities, nil, "community-eligibility-v1", 5*time.Second); err == nil || handler != nil {
		t.Fatal("missing solve authority accepted")
	}
	for _, lifetime := range []time.Duration{0, 6 * time.Second} {
		if handler, err := ProvideQuizAuthoringHandler(db, authorities, authorities, "community-eligibility-v1", lifetime); err == nil || handler != nil {
			t.Fatal("unaccepted lifetime accepted")
		}
	}
	if handler, err := ProvideQuizAuthoringHandler(db, authorities, authorities, "", 5*time.Second); err == nil || handler != nil {
		t.Fatal("implicit policy accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

package learning

import (
	"context"
	"errors"
	"testing"

	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type projectionStoreProbe struct {
	outbound.LearningRepository
	calls int
}

func (s *projectionStoreProbe) Transact(ctx context.Context, f func(outbound.LearningTx) error) error {
	s.calls++
	return s.LearningRepository.Transact(ctx, f)
}

func TestSolvedHelperSharesCallerTransactionAndRollback(t *testing.T) {
	store := newStore()
	probe := &projectionStoreProbe{LearningRepository: store}
	problem := domain.Item{Kind: domain.Problem, ID: "17"}
	quiz := domain.Item{Kind: domain.Quiz, ID: "17"}
	abort := errors.New("later owning transaction operation failed")
	err := probe.Transact(ctx, func(tx outbound.LearningTx) error {
		must(t, ApplySolvedInTx(tx, "alice", problem))
		must(t, ApplySolvedInTx(tx, "alice", quiz))
		must(t, tx.PutProgress("alice", "roadmap", domain.Progress{Followed: true}))
		facts, err := tx.Solved("alice")
		must(t, err)
		if len(facts) != 2 {
			t.Fatal("kind-sensitive facts not visible in caller transaction")
		}
		return abort
	})
	wantErr(t, err, abort)
	if probe.calls != 1 || len(store.state.solved) != 0 || len(store.state.progress) != 0 {
		t.Fatal("helper opened another transaction or escaped rollback")
	}
	must(t, probe.Transact(ctx, func(tx outbound.LearningTx) error {
		for range 2 {
			must(t, ApplySolvedInTx(tx, "alice", problem))
			must(t, ApplySolvedInTx(tx, "alice", quiz))
		}
		must(t, ApplySolvedInTx(tx, "bob", problem))
		return tx.PutProgress("alice", "roadmap", domain.Progress{Followed: true})
	}))
	if probe.calls != 2 || len(store.state.solved["alice"]) != 2 || len(store.state.solved["bob"]) != 1 || !store.state.progress[progressKey{"alice", "roadmap"}].Followed {
		t.Fatal("commit, idempotence or account isolation changed")
	}
}

func TestSolvedHelperFailureAndInvalidInputCannotCommit(t *testing.T) {
	store := newStore()
	problem := domain.Item{Kind: domain.Problem, ID: "17"}
	for _, c := range []struct {
		user string
		item domain.Item
	}{
		{"", problem}, {" ", problem}, {"alice", domain.Item{}}, {"alice", domain.Item{Kind: "reading", ID: "17"}},
	} {
		must(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			wantErr(t, ApplySolvedInTx(tx, c.user, c.item), domain.ErrInvalid)
			facts, err := tx.Solved("alice")
			must(t, err)
			if len(facts) != 0 {
				t.Fatal("invalid input wrote a fact")
			}
			return nil
		}))
	}
	wantErr(t, ApplySolvedInTx(nil, "alice", problem), domain.ErrInvalid)
	for _, fail := range []string{"mark-solved", "commit"} {
		store.state.fail = fail
		wantErr(t, store.Transact(ctx, func(tx outbound.LearningTx) error {
			return ApplySolvedInTx(tx, "alice", problem)
		}), errStorage)
		if len(store.state.solved) != 0 {
			t.Fatal("failed transaction retained fact")
		}
	}
}

func TestSolvedWrapperRetainsSingleTransactionAndPrevalidation(t *testing.T) {
	store := &projectionStoreProbe{LearningRepository: newStore()}
	p := NewPracticeProjection(store)
	problem := domain.Item{Kind: domain.Problem, ID: "17"}
	wantErr(t, p.ApplySolved(ctx, "", problem), domain.ErrInvalid)
	if store.calls != 0 {
		t.Fatal("invalid wrapper input opened transaction")
	}
	must(t, p.ApplySolved(ctx, "alice", problem))
	if store.calls != 1 {
		t.Fatal("wrapper did not use exactly one transaction")
	}
}

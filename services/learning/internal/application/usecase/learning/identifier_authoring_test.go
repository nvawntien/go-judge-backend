package learning

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

// Count attempted writes too: rollback alone must not mask validation after a write.
type identifierWriteStore struct {
	*memoryStore
	writes int
}

type identifierWriteTx struct {
	outbound.LearningTx
	writes *int
}

func (s *identifierWriteStore) Transact(ctx context.Context, f func(outbound.LearningTx) error) error {
	return s.memoryStore.Transact(ctx, func(tx outbound.LearningTx) error {
		return f(identifierWriteTx{LearningTx: tx, writes: &s.writes})
	})
}

func (tx identifierWriteTx) PutRoadmap(r domain.Roadmap) error {
	(*tx.writes)++
	return tx.LearningTx.PutRoadmap(r)
}

func TestAuthoringRejectsInvalidIdentifiersBeforeWrites(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, field := range []string{"roadmap", "node"} {
			for _, id := range []string{"", "a/b", "..", "%2F", "a b", " a", "a ", "a\tb", "a\nb", "é", strings.Repeat("a", 65), "-a", "_a"} {
				t.Run(operation+"/"+field+"/"+id, func(t *testing.T) {
					store := &identifierWriteStore{memoryStore: newStore()}
					s := NewService(store)
					d := definition()
					if field == "roadmap" {
						d.ID = id
					} else {
						d.Nodes[0].ID = id
						d.Nodes[1].Prerequisites = []string{id}
					}
					if operation == "update" {
						// Seed a legacy identifier directly so Update reaches candidate
						// validation even for an invalid roadmap lookup key.
						stored := definition()
						stored.ID = d.ID
						store.state.roadmaps[d.ID] = roadmapFromDefinition(stored, staff.UserID)
					}
					before := store.state
					d.Title = "must not persist"
					var err error
					if operation == "create" {
						err = s.Create(ctx, staff, d)
					} else {
						err = s.Update(ctx, staff, d)
					}
					wantErr(t, err, domain.ErrInvalid)
					if store.writes != 0 || !reflect.DeepEqual(before, store.state) {
						t.Fatal("invalid identifier reached a write or changed persisted state")
					}
				})
			}
		}
	}
}

func TestAuthoringAcceptsBoundedURLSafeIdentifiers(t *testing.T) {
	for _, id := range []string{"A", "0", "Roadmap_01-Test", strings.Repeat("Z", 64)} {
		t.Run(id, func(t *testing.T) {
			d := definition()
			d.ID = id
			d.Nodes[0].ID = id
			d.Nodes[1].Prerequisites = []string{id}
			s, store := setup(t, d)
			d.Title = "updated"
			must(t, s.Update(ctx, staff, d))
			if !reflect.DeepEqual(roadmapFromDefinition(d, staff.UserID), store.state.roadmaps[id]) {
				t.Fatal("valid definition did not persist intact")
			}
		})
	}
}

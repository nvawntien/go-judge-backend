package application

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"go-judge-system/services/learning/internal/domain"
)

// Count attempted writes too: rollback alone must not mask validation after a write.
type identifierWriteStore struct {
	*memoryStore
	writes int
}

type identifierWriteTx struct {
	Tx
	writes *int
}

func (s *identifierWriteStore) Transact(ctx context.Context, f func(Tx) error) error {
	return s.memoryStore.Transact(ctx, func(tx Tx) error {
		return f(identifierWriteTx{Tx: tx, writes: &s.writes})
	})
}

func (tx identifierWriteTx) PutRoadmap(r domain.Roadmap) error {
	(*tx.writes)++
	return tx.Tx.PutRoadmap(r)
}

func TestAuthoringRejectsInvalidIdentifiersBeforeWrites(t *testing.T) {
	for _, operation := range []string{"create", "update"} {
		for _, field := range []string{"roadmap", "node"} {
			for _, id := range []string{"", "a/b", "..", "%2F", "a b", " a", "a ", "a\tb", "a\nb", "é", strings.Repeat("a", 65), "-a", "_a"} {
				t.Run(operation+"/"+field+"/"+id, func(t *testing.T) {
					store := &identifierWriteStore{memoryStore: newStore()}
					s := New(store)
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
						store.state.roadmaps[d.ID] = stored.roadmap(staff.UserID)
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
			if !reflect.DeepEqual(d.roadmap(staff.UserID), store.state.roadmaps[id]) {
				t.Fatal("valid definition did not persist intact")
			}
		})
	}
}

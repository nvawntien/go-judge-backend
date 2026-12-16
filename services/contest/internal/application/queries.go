package application

import (
	"context"
	"slices"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

type ContestView struct {
	SubmissionAvailable bool
	ID                  string
	Metadata            domain.Metadata
	Schedule            domain.Schedule
	Confirmed           bool
	Pending             bool
	Now                 time.Time
	Results             domain.ResultState
}

// VisibleProblemIDs applies the existing disclosure policy at owning read time.
// HTTP maps these identities to its string representation; it does not decide
// whether a pending/future selection may be disclosed.
func (v ContestView) VisibleProblemIDs(admin bool) []int64 {
	if !admin && (!v.Confirmed || v.Now.Before(v.Schedule.StartsAt)) {
		return nil
	}
	return slices.Clone(v.Schedule.ProblemIDs)
}

// RegistrationOpen is the business-derived availability. Transport authentication
// readiness is applied separately by its adapter; it never changes the window.
func (v ContestView) RegistrationOpen() bool {
	return v.Confirmed && !v.Results.Finalized && v.Now.Before(v.Schedule.EndsAt)
}

func (v ContestView) State() string {
	if !v.Confirmed {
		if v.Pending {
			return "scheduling"
		}
		return "draft"
	}
	if v.Results.Finalized {
		return "finished"
	}
	if v.Now.Before(v.Schedule.StartsAt) {
		return "upcoming"
	}
	if v.Now.Before(v.Schedule.EndsAt) {
		return "running"
	}
	return "reconciling"
}

type ReadStore interface {
	List(context.Context, int, int) ([]ContestView, int64, error)
	ListAdmin(context.Context, int, int) ([]ContestView, int64, error)
	Detail(context.Context, string, bool) (ContestView, error)
}

type Queries struct {
	submissions bool
	store       Store
	read        ReadStore
}

func NewQueries(store Store, read ReadStore) *Queries { return &Queries{store: store, read: read} }
func (q *Queries) WithSubmissionAvailability(available bool) *Queries {
	q.submissions = available
	return q
}
func (q *Queries) available(v ContestView) bool { return q.submissions && v.State() == "running" }
func (q *Queries) List(ctx context.Context, page, size int) ([]ContestView, int64, error) {
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, 0, ErrInvalid
	}
	rows, total, err := q.read.List(ctx, page, size)
	for i := range rows {
		rows[i].SubmissionAvailable = q.available(rows[i])
	}
	return rows, total, err
}
func (q *Queries) ListAdmin(ctx context.Context, page, size int) ([]ContestView, int64, error) {
	if page < 1 || page > 1000000 || size < 1 || size > 100 {
		return nil, 0, ErrInvalid
	}
	rows, total, err := q.read.ListAdmin(ctx, page, size)
	for i := range rows {
		rows[i].SubmissionAvailable = q.available(rows[i])
	}
	return rows, total, err
}
func (q *Queries) Detail(ctx context.Context, id string, admin bool) (ContestView, error) {
	if !domain.IsCanonicalUUID(id) {
		return ContestView{}, ErrInvalid
	}
	v, err := q.read.Detail(ctx, id, admin)
	v.SubmissionAvailable = q.available(v)
	return v, err
}
func (q *Queries) Registration(ctx context.Context, id, user string) (*domain.Registration, error) {
	if !domain.IsCanonicalUUID(id) || !domain.IsCanonicalUUID(user) {
		return nil, ErrInvalid
	}
	var result *domain.Registration
	err := q.store.Transact(ctx, id, func(tx Tx) error {
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision == 0 {
			return ErrNotFound
		}
		result, err = tx.Registration(user)
		return err
	})
	if err != nil {
		return nil, publicError(err)
	}
	return result, nil
}

func (r *Results) Read(ctx context.Context, id string) (domain.ResultState, error) {
	if !domain.IsCanonicalUUID(id) {
		return domain.ResultState{}, ErrInvalid
	}
	var result domain.ResultState
	err := r.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(ResultsTx)
		if !ok {
			return ErrUnavailable
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		result = state
		if state.Finalized {
			return nil
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision == 0 {
			return ErrNotFound
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if now.Before(schedule.StartsAt) {
			result.Rows = []domain.Standing{}
			return nil
		}
		participants, err := tx.Participants()
		if err != nil {
			return err
		}
		submissions, err := tx.Projections()
		if err != nil {
			return err
		}
		result.Rows, err = domain.CalculateStandings(domain.StandingsInput{StartsAt: schedule.StartsAt, EndsAt: schedule.EndsAt, ProblemIDs: schedule.ProblemIDs, Participants: participants, Submissions: submissions})
		return err
	})
	if err != nil {
		return domain.ResultState{}, publicError(err)
	}
	return result, nil
}

package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"gorm.io/gorm"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func profileStatsRows(columns []string, values ...[]driver.Value) driver.Rows {
	return &repositoryReadRows{columns: columns, values: values}
}

type profileStatsReadTx struct {
	commits    atomic.Int32
	rollbacks  atomic.Int32
	active     atomic.Bool
	commit     func() error
	rolledBack chan struct{}
}

func (tx *profileStatsReadTx) Commit() error {
	tx.commits.Add(1)
	tx.active.Store(false)
	if tx.commit != nil {
		return tx.commit()
	}
	return nil
}
func (tx *profileStatsReadTx) Rollback() error {
	tx.rollbacks.Add(1)
	tx.active.Store(false)
	if tx.rolledBack != nil {
		close(tx.rolledBack)
	}
	return nil
}
func (tx *profileStatsReadTx) begin(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx.active.Store(true)
	return tx, nil
}

func TestSubmissionRepositoryGetUserProfileStatsUsesBoundedAggregates(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "request-context")
	activitySince := time.Date(2025, 8, 13, 0, 0, 0, 0, time.UTC)
	readTx := &profileStatsReadTx{}
	var beginCalls int
	var primary *sql.DB
	var queries []string
	var contextValues []any
	var queryArgs [][]driver.NamedValue
	db := newRepositoryReadGormDB(t, func(queryCtx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
		if !readTx.active.Load() || primary.Stats().InUse != 1 {
			t.Fatal("aggregate escaped snapshot transaction")
		}
		queries = append(queries, query)
		contextValues = append(contextValues, queryCtx.Value(contextKey{}))
		queryArgs = append(queryArgs, args)
		switch len(queries) {
		case 1:
			return profileStatsRows(
				[]string{"total_submissions", "attempted_problems", "accepted_submissions", "solved_problems"},
				[]driver.Value{int64(4), int64(3), int64(2), int64(2)},
			), nil
		case 2:
			return profileStatsRows([]string{"verdict", "count"},
				[]driver.Value{"ACCEPTED", int64(2)},
				[]driver.Value{"WRONG_ANSWER", int64(1)},
			), nil
		case 3:
			return profileStatsRows([]string{"language", "count"},
				[]driver.Value{"GO", int64(3)},
				[]driver.Value{"CPP", int64(1)},
			), nil
		default:
			return profileStatsRows([]string{"date", "count"}, []driver.Value{"2026-08-12", int64(3)}), nil
		}
	}, func(beginCtx context.Context, opts driver.TxOptions) (driver.Tx, error) {
		beginCalls++
		if beginCtx.Value(contextKey{}) != "request-context" || !opts.ReadOnly || opts.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
			t.Fatalf("invalid snapshot options/context: %+v", opts)
		}
		return readTx.begin(beginCtx, opts)
	})

	primary, _ = db.DB()
	got, err := (&submissionRepository{db: db}).GetUserProfileStats(ctx, "actor", activitySince)
	if err != nil {
		t.Fatalf("GetUserProfileStats() error = %v", err)
	}
	if got.TotalSubmissions != 4 || got.AttemptedProblems != 3 || got.AcceptedSubmissions != 2 || got.SolvedProblems != 2 ||
		len(got.Verdicts) != 2 || len(got.Languages) != 2 || len(got.Activity) != 1 {
		t.Fatalf("stats = %+v", got)
	}
	if beginCalls != 1 || readTx.commits.Load() != 1 || readTx.rollbacks.Load() != 0 {
		t.Fatal("snapshot did not commit exactly once")
	}
	if len(queries) != 4 {
		t.Fatalf("query count = %d, want 4", len(queries))
	}
	for index, value := range contextValues {
		if value != "request-context" {
			t.Fatalf("query %d context value = %v", index, value)
		}
	}

	summary := strings.ToUpper(queries[0])
	for _, clause := range []string{"COUNT(*)", "COUNT(DISTINCT PROBLEM_ID) AS ATTEMPTED_PROBLEMS", "FILTER (WHERE STATUS", "USER_ID ="} {
		if !strings.Contains(summary, clause) {
			t.Fatalf("summary query missing %q: %s", clause, queries[0])
		}
	}
	if strings.Contains(summary, "SUBMISSION_RESULTS") || strings.Contains(summary, "SUBMISSION_ATTEMPTS") {
		t.Fatalf("summary must aggregate current submission rows only: %s", queries[0])
	}
	for index, args := range queryArgs {
		if !containsDriverValue(args, "actor") {
			t.Fatalf("query %d does not contain authenticated user ID: %+v", index, args)
		}
	}

	verdicts := strings.ToUpper(queries[1])
	if !strings.Contains(verdicts, "STATUS IN") || !strings.Contains(verdicts, "ORDER BY COUNT DESC, STATUS ASC") {
		t.Fatalf("verdict query = %s", queries[1])
	}
	if containsDriverValue(queryArgs[1], "PENDING") || containsDriverValue(queryArgs[1], "JUDGING") {
		t.Fatalf("terminal verdict query includes an unfinished state: %+v", queryArgs[1])
	}
	languages := strings.ToUpper(queries[2])
	if !strings.Contains(languages, "GROUP BY LANGUAGE") || !strings.Contains(languages, "ORDER BY COUNT DESC, LANGUAGE ASC") {
		t.Fatalf("language query = %s", queries[2])
	}
	if !containsDriverValue(queryArgs[3], activitySince) {
		t.Fatal("activity window parameter changed")
	}
	activity := strings.ToUpper(queries[3])
	if !strings.Contains(activity, "CREATED_AT >=") || !strings.Contains(activity, "AT TIME ZONE 'UTC'") || !strings.Contains(activity, "ORDER BY") {
		t.Fatalf("activity query = %s", queries[3])
	}
}

func TestSubmissionRepositoryGetUserProfileStatsWrapsQueryError(t *testing.T) {
	sentinel := errors.New("aggregate unavailable")
	readTx := &profileStatsReadTx{}
	db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) { return nil, sentinel }, readTx.begin)
	_, err := (&submissionRepository{db: db}).GetUserProfileStats(context.Background(), "actor", time.Now().UTC())
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "get user profile stats summary") || readTx.rollbacks.Load() != 1 || readTx.commits.Load() != 0 {
		t.Fatalf("error/rollback = %v", err)
	}
}

func successfulProfileStatsRows(query int) driver.Rows {
	switch query {
	case 1:
		return profileStatsRows([]string{"total_submissions", "attempted_problems", "accepted_submissions", "solved_problems"}, []driver.Value{int64(4), int64(3), int64(2), int64(2)})
	case 2:
		return profileStatsRows([]string{"verdict", "count"}, []driver.Value{"ACCEPTED", int64(2)})
	case 3:
		return profileStatsRows([]string{"language", "count"}, []driver.Value{"GO", int64(4)})
	default:
		return profileStatsRows([]string{"date", "count"}, []driver.Value{"2026-08-12", int64(4)})
	}
}

func TestSubmissionRepositoryGetUserProfileStatsSuppressesFailedSnapshots(t *testing.T) {
	for _, stage := range []string{"begin", "summary", "verdict distribution", "language distribution", "activity", "commit", "scan"} {
		t.Run(stage, func(t *testing.T) {
			sentinel := errors.New("snapshot failure")
			readTx := &profileStatsReadTx{}
			queryCalls := 0
			db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
				queryCalls++
				if map[int]string{1: "summary", 2: "verdict distribution", 3: "language distribution", 4: "activity"}[queryCalls] == stage {
					return nil, sentinel
				}
				if stage == "scan" && queryCalls == 3 {
					return profileStatsRows([]string{"language", "count"}, []driver.Value{"GO", "invalid integer"}), nil
				}
				return successfulProfileStatsRows(queryCalls), nil
			}, func(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
				if stage == "begin" {
					return nil, sentinel
				}
				if stage == "commit" {
					readTx.commit = func() error { return sentinel }
				}
				return readTx.begin(ctx, opts)
			})
			got, err := (&submissionRepository{db: db}).GetUserProfileStats(context.Background(), "actor", time.Now().UTC())
			if err == nil || !reflect.DeepEqual(got, outbound.UserProfileStats{}) {
				t.Fatalf("failed observation returned partial stats: %+v, %v", got, err)
			}
			if stage != "scan" && !errors.Is(err, sentinel) {
				t.Fatalf("lost error cause: %v", err)
			}
			switch stage {
			case "begin":
				if queryCalls != 0 || readTx.commits.Load() != 0 || readTx.rollbacks.Load() != 0 {
					t.Fatal("begin failure performed observation work")
				}
			case "commit":
				if queryCalls != 4 || readTx.commits.Load() != 1 {
					t.Fatal("commit failure did not follow complete observation")
				}
			default:
				if readTx.rollbacks.Load() != 1 || readTx.commits.Load() != 0 {
					t.Fatal("query failure did not roll back")
				}
			}
		})
	}
}

func TestSubmissionRepositoryGetUserProfileStatsRejectsCanceledAndEnclosingContexts(t *testing.T) {
	db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
		t.Fatal("invalid context reached query")
		return nil, nil
	}, func(context.Context, driver.TxOptions) (driver.Tx, error) {
		t.Fatal("invalid context began snapshot")
		return nil, nil
	})
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, ctx := range []context.Context{canceled, context.WithValue(context.Background(), txKey{}, db), context.WithValue(context.Background(), txKey{}, (*gorm.DB)(nil))} {
		got, err := (&submissionRepository{db: db}).GetUserProfileStats(ctx, "actor", time.Now().UTC())
		if err == nil || !reflect.DeepEqual(got, outbound.UserProfileStats{}) {
			t.Fatal("invalid context returned stats")
		}
		if ctx == canceled && !errors.Is(err, context.Canceled) {
			t.Fatalf("lost cancellation: %v", err)
		}
	}
}

type profileStatsCloseRows struct {
	driver.Rows
	onClose func()
}

func (r *profileStatsCloseRows) Close() error { err := r.Rows.Close(); r.onClose(); return err }

func TestSubmissionRepositoryGetUserProfileStatsSuppressesCanceledSuccess(t *testing.T) {
	for _, stage := range []string{"after final read", "after successful commit"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			readTx := &profileStatsReadTx{rolledBack: make(chan struct{})}
			if stage == "after successful commit" {
				readTx.commit = func() error { cancel(); return nil }
			}
			queries := 0
			db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
				queries++
				rows := successfulProfileStatsRows(queries)
				if queries == 4 && stage == "after final read" {
					return &profileStatsCloseRows{Rows: rows, onClose: cancel}, nil
				}
				return rows, nil
			}, readTx.begin)
			got, err := (&submissionRepository{db: db}).GetUserProfileStats(ctx, "actor", time.Now().UTC())
			if err == nil || !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, outbound.UserProfileStats{}) || queries != 4 {
				t.Fatalf("canceled success returned aggregates: %+v %v", got, err)
			}
			if stage == "after successful commit" {
				if readTx.commits.Load() != 1 {
					t.Fatal("fixture did not successfully commit before cancellation guard")
				}
			} else {
				if readTx.commits.Load() != 0 {
					t.Fatal("canceled read was committed")
				}
				select {
				case <-readTx.rolledBack:
				case <-time.After(2 * time.Second):
					t.Fatal("canceled observation not rolled back")
				}
			}
		})
	}
}

func TestSubmissionRepositoryGetUserProfileStatsEmptySnapshot(t *testing.T) {
	readTx := &profileStatsReadTx{}
	queries := 0
	db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
		queries++
		if queries == 1 {
			return profileStatsRows([]string{"total_submissions", "attempted_problems", "accepted_submissions", "solved_problems"}, []driver.Value{int64(0), int64(0), int64(0), int64(0)}), nil
		}
		switch queries {
		case 2:
			return profileStatsRows([]string{"verdict", "count"}), nil
		case 3:
			return profileStatsRows([]string{"language", "count"}), nil
		default:
			return profileStatsRows([]string{"date", "count"}), nil
		}
	}, readTx.begin)
	got, err := (&submissionRepository{db: db}).GetUserProfileStats(context.Background(), "actor", time.Now().UTC())
	want := outbound.UserProfileStats{Verdicts: []outbound.ProfileStatsVerdict{}, Languages: []outbound.ProfileStatsLanguage{}, Activity: []outbound.ProfileStatsActivity{}}
	if err != nil || !reflect.DeepEqual(got, want) || queries != 4 || readTx.commits.Load() != 1 {
		t.Fatalf("empty snapshot changed DTO shape: %+v %v", got, err)
	}
}

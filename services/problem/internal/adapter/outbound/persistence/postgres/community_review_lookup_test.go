package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const lookupReviewID = "10000000-0000-0000-0000-000000000001"
const lookupContentID = "10000000-0000-0000-0000-000000000002"
const lookupRevisionID = "10000000-0000-0000-0000-000000000003"
const lookupAuthorID = "10000000-0000-0000-0000-000000000004"
const lookupDatasetID = "10000000-0000-0000-0000-000000000005"
const lookupReferenceID = "10000000-0000-0000-0000-000000000006"
const lookupQuizID = "10000000-0000-0000-0000-000000000007"

var lookupColumns = []string{"review", "content", "revision", "kind", "dataset", "reference", "validator", "author", "track", "subject", "deleted", "current", "state", "consistent"}

func lookupProblemValues() []driver.Value {
	return []driver.Value{lookupReviewID, lookupContentID, lookupRevisionID, "problem", lookupDatasetID, lookupReferenceID, nil, lookupAuthorID, "dsa", "9223372036854775807", false, lookupReviewID, "pending", true}
}
func lookupQuizValues() []driver.Value {
	v := lookupProblemValues()
	v[3] = "quiz"
	v[4] = nil
	v[5] = nil
	v[6] = reviewlifecycle.QuizValidatorRevision
	v[9] = lookupQuizID
	return v
}
func lookupMock(t *testing.T) (*CommunityReviewLookup, sqlmock.Sqlmock) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Close()
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return NewCommunityReviewLookup(db), m
}
func TestCommunityReviewLookupCanonicalInputAndMissingRows(t *testing.T) {
	for _, id := range []string{"", " " + lookupReviewID, "00000000-0000-0000-0000-000000000000", "10000000-0000-0000-0000-00000000000A", strings.ReplaceAll(lookupReviewID, "-", "")} {
		repo, _ := lookupMock(t)
		if got, err := repo.Get(context.Background(), id); !errors.Is(err, reviewlifecycle.ErrInvalid) || got != (community.Review{}) {
			t.Fatalf("invalid input %q: %+v %v", id, got, err)
		}
	}
	repo, m := lookupMock(t)
	m.ExpectQuery(regexp.QuoteMeta(communityReviewLookupSQL)).WithArgs(lookupReviewID).WillReturnRows(sqlmock.NewRows(lookupColumns))
	if got, err := repo.Get(context.Background(), lookupReviewID); !errors.Is(err, domain.ErrProblemNotFound) || got != (community.Review{}) {
		t.Fatalf("missing row: %+v %v", got, err)
	}
	for _, nilRepo := range []*CommunityReviewLookup{nil, NewCommunityReviewLookup(nil)} {
		if _, err := nilRepo.Get(context.Background(), lookupReviewID); !errors.Is(err, reviewlifecycle.ErrUnavailable) {
			t.Fatal(err)
		}
	}
}
func TestCommunityReviewLookupTypedBindingAndPublicSubject(t *testing.T) {
	for _, kind := range []string{"problem", "quiz"} {
		t.Run(kind, func(t *testing.T) {
			repo, m := lookupMock(t)
			v := lookupProblemValues()
			if kind == "quiz" {
				v = lookupQuizValues()
			}
			m.ExpectQuery(regexp.QuoteMeta(communityReviewLookupSQL)).WithArgs(lookupReviewID).WillReturnRows(sqlmock.NewRows(lookupColumns).AddRow(v...))
			got, err := repo.Get(context.Background(), lookupReviewID)
			if err != nil || got.Binding.Validate() != nil || got.Binding.ReviewID != lookupReviewID || got.Binding.ContentID != lookupContentID || got.Subject != v[9] || got.AuthorID != lookupAuthorID || got.Deleted {
				t.Fatalf("%+v %v", got, err)
			}
			if kind == "quiz" && got.Subject == got.Binding.ContentID {
				t.Fatal("public Quiz ID replaced with ContentID")
			}
		})
	}
}
func TestCommunityReviewLookupRejectsCorruptTypedAndFrozenBindings(t *testing.T) {
	cases := []struct {
		name  string
		quiz  bool
		index int
		value driver.Value
	}{
		{"review mismatch", false, 0, lookupQuizID}, {"content null", false, 1, nil}, {"revision nil UUID", false, 2, "00000000-0000-0000-0000-000000000000"}, {"unknown kind", false, 3, "unknown"},
		{"dataset null", false, 4, nil}, {"dataset empty", false, 4, ""}, {"reference null", false, 5, nil}, {"problem validator empty nonnull", false, 6, ""},
		{"malformed author", false, 7, "private@example.invalid"}, {"unsupported track", false, 8, "unknown"},
		{"problem negative", false, 9, "-1"}, {"problem zero", false, 9, "0"}, {"problem noncanonical", false, 9, "01"}, {"problem UUID", false, 9, lookupQuizID}, {"problem overflow", false, 9, "9223372036854775808"},
		{"null canonical deletion", false, 10, nil}, {"malformed current", false, 11, "invalid"}, {"unknown state", false, 12, "unknown"},
		{"mismatched canonical anchor or frozen witness", false, 13, false}, {"missing canonical or typed witness", false, 13, nil},
		{"quiz numeric subject", true, 9, "42"}, {"quiz null subject", true, 9, nil}, {"quiz dataset nonnull empty", true, 4, ""}, {"quiz solution nonnull", true, 5, lookupReferenceID},
		{"quiz validator null", true, 6, nil}, {"quiz validator obsolete", true, 6, "quiz-v0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, m := lookupMock(t)
			v := lookupProblemValues()
			if c.quiz {
				v = lookupQuizValues()
			}
			v[c.index] = c.value
			m.ExpectQuery(regexp.QuoteMeta(communityReviewLookupSQL)).WithArgs(lookupReviewID).WillReturnRows(sqlmock.NewRows(lookupColumns).AddRow(v...))
			if got, err := repo.Get(context.Background(), lookupReviewID); err != reviewlifecycle.ErrUnavailable || got != (community.Review{}) {
				t.Fatalf("corrupt binding disclosed: %+v %v", got, err)
			}
		})
	}
}
func TestCommunityReviewLookupRefusesStaleAndDeleted(t *testing.T) {
	for _, c := range []struct {
		name  string
		index int
		value driver.Value
	}{{"other current", 11, lookupQuizID}, {"no current", 11, nil}, {"superseded", 12, "superseded"}, {"deleted", 10, true}} {
		t.Run(c.name, func(t *testing.T) {
			repo, m := lookupMock(t)
			v := lookupProblemValues()
			v[c.index] = c.value
			m.ExpectQuery(regexp.QuoteMeta(communityReviewLookupSQL)).WithArgs(lookupReviewID).WillReturnRows(sqlmock.NewRows(lookupColumns).AddRow(v...))
			if got, err := repo.Get(context.Background(), lookupReviewID); err != domain.ErrProblemNotFound || got != (community.Review{}) {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
func TestCommunityReviewLookupPrivacyAndSanitizedFailure(t *testing.T) {
	// Only identifiers/authority metadata may cross the database/application seam.
	projection := strings.Split(communityReviewLookupSQL, " FROM public.content_reviews")[0]
	for _, private := range []string{"statement", "source", "object_key", "checksum", "question", "options", "correct_option", "explanation", "reason", "comment", "receipt", "count("} {
		if strings.Contains(strings.ToLower(projection), private) {
			t.Fatalf("private content/count selected: %s", private)
		}
	}
	repo, m := lookupMock(t)
	m.ExpectQuery(regexp.QuoteMeta(communityReviewLookupSQL)).WithArgs(lookupReviewID).WillReturnError(errors.New("sensitive SQL diagnostic"))
	if got, err := repo.Get(context.Background(), lookupReviewID); err != reviewlifecycle.ErrUnavailable || got != (community.Review{}) {
		t.Fatalf("unsanitized result: %+v %v", got, err)
	}
}

// A real database/sql driver cancels only when Row.Scan closes a successful row.
// This tests the final cancellation guard without sleeps or racing timers.
type lookupCancelConnector struct {
	cancel   context.CancelFunc
	deadline time.Time
	closed   bool
}
type lookupCancelDriver struct{}
type lookupCancelConn struct{ owner *lookupCancelConnector }
type lookupCancelRows struct {
	owner *lookupCancelConnector
	read  bool
}

func (c *lookupCancelConnector) Connect(context.Context) (driver.Conn, error) {
	return &lookupCancelConn{owner: c}, nil
}
func (*lookupCancelConnector) Driver() driver.Driver        { return lookupCancelDriver{} }
func (lookupCancelDriver) Open(string) (driver.Conn, error) { return nil, errors.New("connector only") }
func (*lookupCancelConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*lookupCancelConn) Close() error              { return nil }
func (*lookupCancelConn) Begin() (driver.Tx, error) { return nil, errors.New("unexpected transaction") }
func (c *lookupCancelConn) QueryContext(ctx context.Context, _ string, _ []driver.NamedValue) (driver.Rows, error) {
	c.owner.deadline, _ = ctx.Deadline()
	return &lookupCancelRows{owner: c.owner}, nil
}
func (*lookupCancelRows) Columns() []string { return lookupColumns }
func (r *lookupCancelRows) Close() error    { r.owner.closed = true; r.owner.cancel(); return nil }
func (r *lookupCancelRows) Next(values []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	copy(values, lookupProblemValues())
	return nil
}
func TestCommunityReviewLookupCancellationAfterSuccessfulReadAndBudget(t *testing.T) {
	for _, callerBudget := range []time.Duration{time.Minute, time.Second} {
		ctx, cancel := context.WithTimeout(context.Background(), callerBudget)
		defer cancel()
		callerDeadline, _ := ctx.Deadline()
		driver := &lookupCancelConnector{cancel: cancel}
		db := sql.OpenDB(driver)
		defer db.Close()
		before := time.Now()
		got, err := NewCommunityReviewLookup(db).Get(ctx, lookupReviewID)
		if !errors.Is(err, context.Canceled) || got != (community.Review{}) || !driver.closed {
			t.Fatalf("result=%+v err=%v closed=%t", got, err, driver.closed)
		}
		if driver.deadline.Before(before) || driver.deadline.After(time.Now().Add(2*time.Second)) || driver.deadline.After(callerDeadline) {
			t.Fatal("two-second or caller deadline extended")
		}
		if callerBudget == time.Second && !driver.deadline.Equal(callerDeadline) {
			t.Fatal("earlier caller deadline changed")
		}
	}
	repo, _ := lookupMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := repo.Get(ctx, lookupReviewID); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

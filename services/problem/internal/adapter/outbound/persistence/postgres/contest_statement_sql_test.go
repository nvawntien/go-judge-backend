package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/usecase"
	practice "go-judge-system/services/problem/internal/application/usecase/user/problem"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

// The parent installs released schema 1/2 and problem-reservations.sql externally.
// Requires the nonowner PG15.6 problem_fixture role, empty problem_mutation_test,
// and database comment 'AstraCode disposable integration fixture', guarded by
// schema.VerifyFixture. No DDL or container management belongs in this harness.
func TestContestStatementPostgres(t *testing.T) {
	portText := os.Getenv("ASTRACODE_CONTEST_STATEMENT_TEST_PGPORT")
	if portText == "" {
		t.Skip("requires explicitly enrolled disposable Problem fixture")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("invalid disposable fixture port")
	}
	db, err := database.ConnectDatabase(config.DatabaseConfig{Host: "127.0.0.1", Port: port, User: "problem_fixture", Password: "problem_fixture", DBName: "problem_mutation_test", SSLMode: "disable", MaxOpenConns: 6, MaxIdleConns: 6})
	if err != nil {
		t.Fatal("fixture connection failed")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := schema.VerifyFixture(ctx, pool, "problem"); err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Unlike admin scheduling acceptance, these are controlled synthetic current
	// reservation rows, including deliberately broken membership/claim fixtures.
	seed := func(start time.Time) (reservation.StatementAccess, string) {
		t.Helper()
		tx, err := pool.BeginTx(ctx, nil)
		check(err)
		defer tx.Rollback()
		c := reservation.Command{Kind: reservation.Reserve, OperationID: uuid.NewString(), ContestID: uuid.NewString(), StartsAt: start.UTC().Truncate(time.Microsecond)}
		c.EndsAt = c.StartsAt.Add(90 * time.Minute)
		slug := ""
		for range 4 {
			s := "statement-" + uuid.NewString()
			if slug == "" {
				slug = s
			}
			var id int64
			check(tx.QueryRowContext(ctx, `INSERT INTO problems(title_slug,title,description,input_format,output_format,difficulty,time_limit,memory_limit,author_id,is_hidden,examples,constraints,hints,created_at,updated_at) VALUES ($1,'Fixture','Public statement','Input','Output','easy',1.5,128,'PRIVATE_AUTHOR_SENTINEL',true,'[{"input":"public sample","output":"public sample output","explanation":"sample"}]','["constraint"]','["hint"]',clock_timestamp(),clock_timestamp()) RETURNING id`, s).Scan(&id))
			c.ProblemIDs = append(c.ProblemIDs, id)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservations(contest_id) VALUES ($1)`, c.ContestID)
		check(err)
		_, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_operation_keys(operation_id) VALUES ($1)`, c.OperationID)
		check(err)
		binding, err := json.Marshal(c)
		check(err)
		evidence, err := json.Marshal(c.Evidence())
		check(err)
		_, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_operations(operation_id,contest_id,revision,binding,evidence) VALUES ($1,$2,1,$3::jsonb,$4::jsonb)`, c.OperationID, c.ContestID, string(binding), string(evidence))
		check(err)
		_, err = tx.ExecContext(ctx, `UPDATE problem_contest_reservations SET revision=1,current_operation_id=$2 WHERE contest_id=$1`, c.ContestID, c.OperationID)
		check(err)
		for _, id := range c.ProblemIDs {
			_, err = tx.ExecContext(ctx, `INSERT INTO problem_contest_reservation_claims(problem_id,contest_id) VALUES ($1,$2)`, id, c.ContestID)
			check(err)
		}
		// Official storage metadata must never enter the public projection.
		_, err = tx.ExecContext(ctx, `INSERT INTO test_cases(problem_id,zip_object_key,test_count,version) VALUES ($1,'OFFICIAL_STORAGE_SENTINEL',7,1)`, c.ProblemIDs[0])
		check(err)
		for i, name := range []string{"Alpha", "Beta", "Deleted"} {
			var id int64
			check(tx.QueryRowContext(ctx, `INSERT INTO tags(name,slug,is_active,created_at,updated_at,deleted_at) VALUES ($1,$2,$3,clock_timestamp(),clock_timestamp(),$4) RETURNING id`, name, uuid.NewString(), i != 0, func() any {
				if i == 2 {
					return start
				}
				return nil
			}()).Scan(&id))
			_, err = tx.ExecContext(ctx, `INSERT INTO problem_tags(problem_id,tag_id) VALUES ($1,$2)`, c.ProblemIDs[0], id)
			check(err)
		}
		check(tx.Commit())
		a := statementAccess(c)
		a.ProblemID = c.ProblemIDs[0]
		return a, slug
	}
	var now time.Time
	check(pool.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now))
	repo := NewContestReservationRepository(pool)
	for _, mode := range []string{"registered during", "registered postend", "before start", "future evaluation", "stale revision", "foreign membership", "missing claim", "foreign claim", "start drift", "end drift", "deleted", "storage track guard"} {
		t.Run(mode, func(t *testing.T) {
			start := now.Add(-time.Hour)
			if mode == "registered postend" {
				start = now.Add(-365 * 24 * time.Hour)
			}
			if mode == "before start" {
				start = now.Add(time.Hour)
			}
			a, slug := seed(start)
			want := error(reservation.ErrConflict)
			switch mode {
			case "registered during", "registered postend":
				a.EvaluatedAt = now
				want = nil
			case "future evaluation":
				a.EvaluatedAt = now.Add(time.Hour)
			case "stale revision":
				a.ScheduleRevision++
			case "foreign membership":
				other, _ := seed(start)
				a.ProblemID = other.ProblemID
			case "missing claim":
				_, err = pool.ExecContext(ctx, `DELETE FROM problem_contest_reservation_claims WHERE problem_id=$1`, a.ProblemID)
				check(err)
			case "foreign claim":
				other, _ := seed(start)
				_, err = pool.ExecContext(ctx, `UPDATE problem_contest_reservation_claims SET contest_id=$2 WHERE problem_id=$1`, a.ProblemID, other.ContestID)
				check(err)
			case "start drift":
				a.StartsAt = a.StartsAt.Add(-time.Second)
			case "end drift":
				a.EndsAt = a.EndsAt.Add(time.Second)
			case "deleted":
				_, err = pool.ExecContext(ctx, `UPDATE problems SET deleted_at=clock_timestamp() WHERE id=$1`, a.ProblemID)
				check(err)
				want = domain.ErrProblemNotFound
			case "storage track guard":
				_, err = pool.ExecContext(ctx, `UPDATE problems SET track='beyond-leetcode' WHERE id=$1`, a.ProblemID)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "problems_track_dsa_only" {
					t.Fatalf("owning storage containment failed: %v", err)
				}
				want = nil
			}
			p, err := repo.GetContestStatement(ctx, a)
			if !errors.Is(err, want) {
				t.Fatalf("read error %v, want %v", err, want)
			}
			if want != nil {
				if p != nil {
					t.Fatal("denied read returned statement")
				}
				return
			}
			if p == nil || !p.IsHidden || p.AuthorID != "" || len(p.Examples) != 1 || p.Examples[0].Output != "public sample output" || len(p.Tags) != 2 || p.Tags[0].Name != "Alpha" || p.Tags[0].IsActive || p.Tags[1].Name != "Beta" {
				t.Fatalf("public projection mismatch: %+v", p)
			}
			body, err := json.Marshal(usecase.MapProblemToResponse(p, false))
			check(err)
			for _, sentinel := range []string{"PRIVATE_AUTHOR_SENTINEL", "OFFICIAL_STORAGE_SENTINEL", "zip_object_key", "reference_solution", "author_id", "is_hidden"} {
				if strings.Contains(string(body), sentinel) {
					t.Fatalf("private data in public payload: %s", sentinel)
				}
			}
			if !strings.Contains(string(body), `"expected_output":"public sample output"`) {
				t.Fatal("public example output lost")
			}
			var hidden bool
			check(pool.QueryRowContext(ctx, `SELECT is_hidden FROM problems WHERE id=$1`, a.ProblemID).Scan(&hidden))
			if !hidden {
				t.Fatal("statement published problem")
			}
			_, err = practice.NewGetProblemUseCase(NewProblemRepository(db)).Execute(ctx, dto.ProblemSlugRequest{Slug: slug})
			if !errors.Is(err, domain.ErrProblemNotFound) {
				t.Fatalf("practice containment: %v", err)
			}
		})
	}
	t.Run("waiting canonical mutation is rechecked", func(t *testing.T) {
		a, _ := seed(now.Add(-time.Hour))
		writer, err := pool.BeginTx(ctx, nil)
		check(err)
		defer writer.Rollback()
		// A canonical Problem mutation holds its normal exclusive row lock. The
		// statement must wait and then observe the committed deletion.
		_, err = writer.ExecContext(ctx, `UPDATE problems SET deleted_at=clock_timestamp() WHERE id=$1`, a.ProblemID)
		check(err)
		result := make(chan error, 1)
		go func() {
			p, err := repo.GetContestStatement(ctx, a)
			if p != nil {
				err = errors.New("waiting read exposed deleted statement")
			}
			result <- err
		}()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			var blocked bool
			check(pool.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query=$1 AND cardinality(pg_blocking_pids(pid))>0)`, contestStatementProblem).Scan(&blocked))
			if blocked {
				break
			}
			select {
			case err := <-result:
				t.Fatalf("read escaped canonical lock: %v", err)
			case <-ctx.Done():
				t.Fatal("statement did not reach canonical lock")
			case <-ticker.C:
			}
		}
		check(writer.Commit())
		if err := <-result; !errors.Is(err, domain.ErrProblemNotFound) {
			t.Fatalf("committed deletion not rechecked: %v", err)
		}
	})

}

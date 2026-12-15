package postgres

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCommunityPracticeVersionAndGrants(t *testing.T) {
	for _, tc := range []struct {
		practice   string
		version    int
		grants, ok bool
	}{
		{"", 9, true, true}, {"", 10, true, false}, {"tls", 9, true, false}, {"tls", 10, true, true}, {"tls", 10, false, false}, {"tls", 11, true, false},
	} {
		t.Setenv("LEARNING_PRACTICE_TLS_DIR", tc.practice)
		db, m, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		m.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"db", "version", "applied"}).AddRow("problem_db", tc.version, true))
		if tc.practice == "" && tc.version == 9 || tc.practice != "" && tc.version == 10 {
			m.ExpectQuery("WITH required_trigger").WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(tc.grants))
		}
		err = VerifyCommunityRuntimeSchema(context.Background(), db)
		if (err == nil) != tc.ok || m.ExpectationsWereMet() != nil {
			t.Fatalf("profile %+v: %v, %v", tc, err, m.ExpectationsWereMet())
		}
		db.Close()
	}
}

func TestReferenceGrantGate(t *testing.T) {
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "tls")
	for _, flag := range []string{"PREMIUM_PRACTICE_ENABLED", "QUIZ_DIFFICULTY_ENABLED", "CODING_REFERENCE_ENABLED"} {
		t.Setenv(flag, "true")
	}
	for _, valid := range []bool{true, false} {
		db, m, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		m.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"db", "version", "applied"}).AddRow("problem_db", 14, true))
		m.ExpectQuery("WITH required_trigger").WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(true))
		m.ExpectQuery("WITH evidence").WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(valid))
		err = VerifyCommunityRuntimeSchema(t.Context(), db)
		if (err == nil) != valid || m.ExpectationsWereMet() != nil {
			t.Fatalf("reference catalog %t: %v", valid, err)
		}
		db.Close()
	}
}

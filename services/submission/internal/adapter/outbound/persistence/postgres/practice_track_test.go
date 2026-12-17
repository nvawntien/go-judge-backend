package postgres

import (
	"context"
	"database/sql/driver"
	"strings"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPracticeTrackInsert(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost"), &gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	var query string
	if err := db.Callback().Create().After("gorm:create").Register("capture_insert", func(tx *gorm.DB) {
		query = tx.Statement.SQL.String()
	}); err != nil {
		t.Fatal(err)
	}
	dsa := contenttrack.DSA
	invalid := contenttrack.Track("")
	for _, tc := range []struct {
		name                string
		enabled             bool
		track               *contenttrack.Track
		wantColumn, wantErr bool
	}{
		{"legacy schema", false, &dsa, false, false},
		{"verified practice", true, &dsa, true, false},
		{"contest", true, nil, false, false},
		{"empty evidence", true, &invalid, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query = ""
			repo := NewSubmissionRepository(db)
			if tc.enabled {
				repo = NewSubmissionRepositoryWithPracticeTrack(db)
			}
			s := &entity.Submission{PracticeTrack: tc.track}
			err := repo.Create(context.Background(), s)
			if tc.wantErr {
				if err == nil || query != "" {
					t.Fatalf("invalid evidence reached insert: %q, %v", query, err)
				}
				return
			}
			if err != nil || !strings.HasPrefix(query, "INSERT") || strings.Contains(query, "practice_track") != tc.wantColumn {
				t.Fatalf("insert = %q, error = %v", query, err)
			}
		})
	}
}

func TestPracticeTrackRead(t *testing.T) {
	for _, value := range []driver.Value{nil, "dsa"} {
		db := newRepositoryReadGormDB(t, func(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
			return &repositoryReadRows{columns: []string{"id", "practice_track"}, values: [][]driver.Value{{int64(7), value}}}, nil
		})
		got, err := NewSubmissionRepository(db).GetByID(context.Background(), 7)
		if err != nil {
			t.Fatal(err)
		}
		if value == nil && got.PracticeTrack != nil || value != nil && (got.PracticeTrack == nil || *got.PracticeTrack != contenttrack.DSA) {
			t.Fatalf("unexpected evidence for %v", value)
		}
	}
}

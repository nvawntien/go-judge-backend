package container

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"strings"
	"testing"
)

type solveProfileConnector struct {
	contestBootConnector
	version int64
	grants  bool
}

func (c solveProfileConnector) Connect(context.Context) (driver.Conn, error) {
	return solveProfileConnection{&contestBootConn{c.state}, c.version, c.grants}, nil
}

type solveProfileConnection struct {
	*contestBootConn
	version int64
	grants  bool
}

func (c solveProfileConnection) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.state.queries.Add(1)
	switch {
	case strings.Contains(query, "SELECT current_database()"):
		return &contestBootRows{columns: []string{"db", "version", "applied"}, values: []driver.Value{"submission_db", c.version, true}}, nil
	case query == reviewSolveRoleQuery, query == reviewSolveGrantsQuery:
		return &contestBootRows{columns: []string{"safe"}, values: []driver.Value{query == reviewSolveRoleQuery || c.grants}}, nil
	}
	return nil, driver.ErrSkip
}
func TestReviewSolvePracticeVersionAndGrants(t *testing.T) {
	for _, tc := range []struct {
		dir              string
		version, queries int64
		grants, ok       bool
	}{
		{"", 2, 3, true, true}, {"", 3, 1, true, false}, {"tls", 2, 1, true, false}, {"tls", 3, 3, true, true}, {"tls", 3, 3, false, false}, {"tls", 4, 1, true, false},
	} {
		t.Setenv("LEARNING_PRACTICE_TLS_DIR", tc.dir)
		state := &contestBootSQL{}
		db := sql.OpenDB(solveProfileConnector{contestBootConnector{state}, tc.version, tc.grants})
		err := verifyReviewSolveDatabase(context.Background(), db, "public_service")
		db.Close()
		if (err == nil) != tc.ok || state.queries.Load() != tc.queries {
			t.Fatalf("profile %+v: %v", tc, err)
		}
	}
}

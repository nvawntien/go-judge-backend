//go:build learninglocal

package postgres

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// Compiled only for the isolated Compose project. Only content admission is
// synthetic. No answers, solved items or learner progress are written here.
func TestLocalLearningQuiz(t *testing.T) {
	db, err := sql.Open("pgx", "host=postgres user=problem_app dbname=problem_db sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var local bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname='learning_db') AND current_user='problem_app'").Scan(&local); err != nil || !local {
		t.Fatal("local learning fixture required")
	}
	if os.Getenv("PREMIUM_QUIZ_FIXTURE") == "pilot" {
		var question pilotQuestion
		if err := json.NewDecoder(os.Stdin).Decode(&question); err != nil {
			t.Fatal("invalid local pilot question")
		}
		fmt.Println("QUIZ", publishPilotQuestion(t, db, question).quiz)
		return
	}
	if os.Getenv("PREMIUM_QUIZ_FIXTURE") == "1" {
		fmt.Println("QUIZ", publishPremiumQuiz(t, db).quiz)
		return
	}
	draft := publicationDraft(t, db, "How many additions are needed to sum two numbers?", "A single addition combines both values.")
	f, staff := claimQuizDraft(t, draft)
	approveQuizFixture(t, db, f, staff)
	fmt.Println("QUIZ", f.quiz)
}

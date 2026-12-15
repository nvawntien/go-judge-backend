package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"go-judge-system/pkg/rbac"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/judge"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type codingResult d.ReferenceResult

func (r codingResult) ReadReferenceResult(_ context.Context, id string) (d.ReferenceResult, error) {
	if id != r.Attempt.AttemptID {
		return d.ReferenceResult{}, d.ErrConflict
	}
	return d.ReferenceResult(r), nil
}
func TestCodingPrecheckPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	store, err := NewCodingCompletions(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, status := range []string{"ACCEPTED", "WRONG_ANSWER"} {
		t.Run(status, func(t *testing.T) {
			attemptID := uuid.NewString()
			f := seedLookupWithAttempt(t, db, "problem", attemptID)
			b := d.FrozenBinding{Kind: d.Problem, ReviewID: f.review, ContentID: f.content, RevisionID: f.revision, DatasetID: f.dataset, ReferenceSolutionRevisionID: f.reference}
			source := sha256.Sum256([]byte("Synthetic private source"))
			a := d.ReferenceAttempt{Binding: b, AttemptID: attemptID, SourceSHA256: hex.EncodeToString(source[:]), DatasetSHA256: strings.Repeat("a", 64), TestCount: 1, DatasetVersion: 1}
			in := community.CodingCheck{Attempt: a, CommandID: uuid.NewString(), PrecheckID: uuid.NewString(), AuthorID: f.author}
			admissions, err := NewCodingAdmissions(db)
			if err != nil {
				t.Fatal(err)
			}
			var now time.Time
			if err = db.QueryRow("SELECT clock_timestamp()").Scan(&now); err != nil {
				t.Fatal(err)
			}
			obs := quizObservationFixture{at: now.Add(-time.Second)}
			actor := community.Actor{ID: f.author, Role: rbac.RoleUser}
			cmd := community.CodingSubmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: uuid.NewString(), ReviewID: f.review, ContentID: f.content, RevisionID: f.revision}
			submit := community.NewCodingSubmission(admissions, obs, obs, quizAdmissionPolicy, 5*time.Second, func() time.Time { return now })
			other := actor
			other.ID = uuid.NewString()
			if _, err := submit.Submit(ctx, other, cmd); err == nil {
				t.Fatal("foreign draft")
			}
			if out, err := submit.Submit(ctx, actor, cmd); err != nil || out.ID != f.review {
				t.Fatal("submit", err)
			}
			type claimResult struct {
				ok  bool
				err error
			}
			responses := make(chan claimResult, 6)
			for range 6 {
				go func() {
					work, err := store.ClaimReference(ctx)
					if work != nil && (work.Binding.AttemptID != attemptID || work.Binding.ReviewID != f.review || work.ObjectKey != "private/"+f.dataset || !work.Binding.MatchesSource(work.Source)) {
						err = errors.New("claim did not match admission")
					}
					responses <- claimResult{work != nil, err}
				}()
			}
			claims := 0
			for range 6 {
				r := <-responses
				if r.err != nil {
					t.Fatal("reference claim", r.err)
				}
				if r.ok {
					claims++
				}
			}
			if claims != 1 {
				t.Fatal("execution claim count", claims)
			}
			retry := community.NewCodingSubmission(admissions, nil, nil, quizAdmissionPolicy, 5*time.Second, nil)
			if out, err := retry.Submit(ctx, actor, cmd); err != nil || out.ID != f.review {
				t.Fatal("retry without new observations", err)
			}
			different := cmd
			different.RequestID = uuid.NewString()
			if _, err := retry.Submit(ctx, actor, different); err == nil {
				t.Fatal("conflicting replay")
			}
			if _, err = store.CommitCodingCompletion(ctx, in, community.CodingPrecheckEvidence{}); !errors.Is(err, d.ErrInvalid) {
				t.Fatal("untrusted evidence", err)
			}
			fake := in
			fake.Attempt.DatasetVersion++
			result := codingResult{Attempt: fake.Attempt, Status: status, Cases: []d.ReferenceCase{{Index: 1, Status: status}}}
			if _, err = community.CompleteCodingPrecheck(ctx, store, result, fake); !errors.Is(err, d.ErrConflict) {
				t.Fatal("drift", err)
			}
			result.Attempt = a
			broken := *store
			broken.writer = nil
			if _, failure := community.CompleteCodingPrecheck(ctx, &broken, result, in); failure == nil {
				t.Fatal("missing publication writer accepted")
			}
			var intact bool
			if err := db.QueryRowContext(ctx, `SELECT r.state='precheck'
            AND EXISTS (SELECT FROM review_reservations WHERE review_id=r.id)
            AND NOT EXISTS (SELECT FROM review_prechecks WHERE review_id=r.id)
            AND NOT EXISTS (SELECT FROM review_commands WHERE command_id=$2)
            FROM content_reviews r WHERE id=$1`, f.review, in.CommandID).Scan(&intact); err != nil || !intact {
				t.Fatal("publication failure left a partial transition", err)
			}
			done := make(chan error, 6)
			for range 6 {
				go func() {
					out, err := community.CompleteCodingPrecheck(ctx, store, result, in)
					if err == nil && out.ID != in.PrecheckID {
						err = errors.New("incorrect replay identity")
					}
					done <- err
				}()
			}
			for range 6 {
				if err := <-done; err != nil {
					t.Fatal("concurrent completion", err)
				}
			}
			out, err := community.CompleteCodingPrecheck(ctx, store, result, in)
			if err != nil || out.ID != in.PrecheckID {
				t.Fatal("complete", err)
			}
			if replay, err := community.CompleteCodingPrecheck(ctx, store, nil, in); err != nil || replay != out {
				t.Fatal("replay", err)
			}
			if _, err = community.CompleteCodingPrecheck(ctx, store, result, fake); !errors.Is(err, d.ErrConflict) {
				t.Fatal("command collision", err)
			}
			var state string
			var held, checks, facts int
			err = db.QueryRowContext(ctx, `SELECT state,(SELECT count(*) FROM review_reservations WHERE review_id=r.id),
 (SELECT count(*) FROM review_prechecks WHERE review_id=r.id AND position('private source' in convert_from(authority_receipt,'UTF8'))=0),
 (SELECT count(*) FROM review_publication_facts WHERE review_id=r.id) FROM content_reviews r WHERE id=$1`, f.review).Scan(&state, &held, &checks, &facts)
			if err != nil || checks != 1 || status == "ACCEPTED" && (state != "pending" || held != 1 || facts != 3) || status == "WRONG_ANSWER" && (state != "precheck_failed" || held != 0 || facts != 2) {
				t.Fatal(err, state, held, checks, facts)
			}
		})
	}
}

func TestCodingAdmissionRejectsStalePostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	s, err := NewCodingAdmissions(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, attempt := range []string{uuid.Nil.String(), uuid.NewString()} {
		f := seedLookupWithAttempt(t, db, "problem", attempt)
		actor := community.Actor{ID: f.author, Role: rbac.RoleUser}
		cmd := community.CodingSubmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: uuid.NewString(), ReviewID: f.review, ContentID: f.content, RevisionID: f.revision}
		var now time.Time
		if err = db.QueryRow("SELECT clock_timestamp()").Scan(&now); err != nil {
			t.Fatal(err)
		}
		obs := quizObservationFixture{at: now.Add(-time.Second)}
		authorities := community.NewEligibilityAuthorities(s.DraftLookup(actor.ID, cmd), obs, obs, 5*time.Second, func() time.Time { return now })
		e, err := authorities.ObserveAdmission(ctx, actor, cmd.RequestID, cmd.ReviewID, quizAdmissionPolicy)
		if attempt == uuid.Nil.String() {
			if !errors.Is(err, d.ErrConflict) {
				t.Fatal("nil attempt", err)
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec("UPDATE review_contents SET draft_revision_id=NULL WHERE id=$1", f.content); err != nil {
				t.Fatal(err)
			}
			if _, err = s.Admit(ctx, actor, cmd, e); !errors.Is(err, d.ErrConflict) {
				t.Fatal("stale admission", err)
			}
		}
		var clean bool
		if err = db.QueryRow(`SELECT NOT EXISTS (SELECT FROM content_reviews WHERE id=$1)
    AND NOT EXISTS (SELECT FROM review_reservations WHERE review_id=$1)
    AND NOT EXISTS (SELECT FROM review_commands WHERE command_id=$2)
    AND NOT EXISTS (SELECT FROM review_publication_facts WHERE review_id=$1)`, f.review, cmd.CommandID).Scan(&clean); err != nil || !clean {
			t.Fatal("invalid draft left a write", err)
		}
	}
}

func TestReferenceSealPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	s, err := NewCodingAdmissions(db)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewCodingCompletions(db)
	if err != nil {
		t.Fatal(err)
	}
	api := community.ReferenceExecution{Store: store}
	attempt := uuid.NewString()
	f := seedTrackFixture(t, db, "problem", attempt, "beyond-leetcode")
	actor := community.Actor{ID: f.author, Role: rbac.RoleUser}
	cmd := community.CodingSubmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: uuid.NewString(), ReviewID: f.review, ContentID: f.content, RevisionID: f.revision}
	var now time.Time
	if err = db.QueryRow("SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	obs := quizObservationFixture{at: now.Add(-time.Second)}
	u := community.NewCodingSubmission(s, obs, obs, quizAdmissionPolicy, 5*time.Second, func() time.Time { return now })
	if _, err = u.Submit(ctx, actor, cmd); err == nil {
		t.Fatal("free submission accepted")
	}
	actor.PremiumUntil = now.Add(time.Hour)
	if _, err = u.Submit(ctx, actor, cmd); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ClaimedReference(ctx, attempt); !errors.Is(err, d.ErrConflict) {
		t.Fatal("unclaimed", err)
	}
	ref, err := store.ClaimReference(ctx)
	if err != nil || ref == nil {
		t.Fatal("claim", err)
	}
	if duplicate, err := store.ClaimReference(ctx); err != nil || duplicate != nil {
		t.Fatal("second claim", err)
	}
	result := judge.ReferenceOutcome{AttemptID: attempt, BindingSHA256: ref.Digest, Status: "ACCEPTED", Cases: []string{"ACCEPTED"}}
	if confirmed, err := api.Confirm(ctx, result); err != nil || confirmed {
		t.Fatal("phantom seal", err)
	}
	stale := result
	stale.BindingSHA256 = strings.Repeat("c", 64)
	if err = api.Seal(ctx, stale); !errors.Is(err, d.ErrConflict) {
		t.Fatal("foreign binding", err)
	}
	for range 2 {
		if err = api.Seal(ctx, result); err != nil {
			t.Fatal("seal", err)
		}
		if ok, err := api.Confirm(ctx, result); err != nil || !ok {
			t.Fatal("resolve", err)
		}
	}
	conflict := result
	conflict.Status = "COMPILATION_ERROR"
	conflict.Cases = nil
	if err = api.Seal(ctx, conflict); !errors.Is(err, d.ErrConflict) {
		t.Fatal("changed verdict", err)
	}
	if ok, err := api.Confirm(ctx, conflict); ok || !errors.Is(err, d.ErrConflict) {
		t.Fatal("conflicting replay", err)
	}
	svc := community.NewReferenceModeration(NewCommunityReviewLookup(db), store.unit, store.writer, time.Now, store)
	staff := community.Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	if _, _, err := community.Interviews(ctx, s, actor, ""); err == nil {
		t.Fatal("learner could read queue")
	}
	self := actor
	self.Role = rbac.RoleModerator
	if _, err := svc.Claim(ctx, self, uuid.NewString(), f.review); err == nil {
		t.Fatal("author claimed own review")
	}
	queue, _, err := community.Interviews(ctx, s, staff, "")
	if err != nil {
		t.Fatal("queue", err)
	}
	found := false
	for _, row := range queue {
		if row.ReviewID == f.review && row.CanClaim && !row.CanDecide && row.Statement == "Private statement" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing interview")
	}
	if _, err = svc.Claim(ctx, staff, uuid.NewString(), f.review); err != nil {
		t.Fatal("claim review", err)
	}
	if _, err = db.Exec("UPDATE problems SET is_hidden=false WHERE id=$1", f.problem); err == nil {
		t.Fatal("visibility bypass")
	}
	if _, err = db.Exec("UPDATE problems SET title='changed' WHERE id=$1", f.problem); err != nil {
		t.Fatal(err)
	}
	decision := d.Decision{ID: uuid.NewString(), Type: "approved"}
	command := uuid.NewString()
	if _, err = svc.Decide(ctx, staff, command, f.review, decision); !errors.Is(err, d.ErrConflict) {
		t.Fatal("approved changed draft", err)
	}
	var intact bool
	if err = db.QueryRow(`SELECT state='claimed' AND EXISTS(SELECT FROM review_reservations WHERE review_id=$1) AND NOT EXISTS(SELECT FROM review_decisions WHERE review_id=$1) FROM content_reviews WHERE id=$1`, f.review).Scan(&intact); err != nil || !intact {
		t.Fatal("partial decision", err)
	}
	if _, err = db.Exec("UPDATE problems SET title='Synthetic' WHERE id=$1", f.problem); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Decide(ctx, staff, command, f.review, decision); err != nil {
		t.Fatal("approval", err)
	}
	if err = db.QueryRow(`SELECT NOT p.is_hidden AND c.public_revision_id=$2 AND c.draft_revision_id IS NULL
AND NOT EXISTS(SELECT FROM review_reservations WHERE review_id=$3)
AND (SELECT count(*) FROM review_publication_facts WHERE review_id=$3)=4
FROM problems p JOIN review_contents c ON c.problem_id=p.id WHERE p.id=$1`, f.problem, f.revision, f.review).Scan(&intact); err != nil || !intact {
		t.Fatal("missing public approval", err)
	}
}

type packageFixture struct{ calls int }

func (f *packageFixture) PackageSHA256(_ context.Context, key string) (string, error) {
	f.calls++
	if !strings.HasPrefix(key, "problems/") {
		return "", errors.New("unexpected object")
	}
	return strings.Repeat("c", 64), nil
}

func TestInterviewAdmissionPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	actor := community.Actor{ID: uuid.NewString(), Role: rbac.RoleUser}
	content := uuid.NewString()
	var id, tag int64
	var now time.Time
	if err := db.QueryRow(`INSERT INTO problems(title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden)
 VALUES($1,'Interview','Private statement','easy',1,128,$2,true) RETURNING id,clock_timestamp()`, "candidate-"+content, actor.ID).Scan(&id, &now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO review_contents(id,kind,problem_id,author_id,track) VALUES($1,'problem',$2,$3,'dsa')`, content, id, actor.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO test_cases(problem_id,zip_object_key,test_count,version) VALUES($1,$2,1,1)`, id, "problems/"+content); err != nil {
		t.Fatal(err)
	}
	store, err := NewCodingAdmissions(db)
	if err != nil {
		t.Fatal(err)
	}
	obs := quizObservationFixture{at: now.Add(-time.Second)}
	hashes := &packageFixture{}
	use := community.CodingAuthoring{Drafts: store, Packages: hashes, Accounts: obs, Solves: obs, Now: func() time.Time { return now }}
	request := community.CodingRequest{ProblemID: id, CommandID: uuid.NewString(), Language: "GO", Source: "package main"}
	if _, err := use.Submit(ctx, actor, request); !errors.Is(err, d.ErrConflict) {
		t.Fatal("untagged", err)
	}
	if err = db.QueryRow(`INSERT INTO tags(name,slug,description) VALUES($1,$2,'Synthetic attribution') RETURNING id`, content, "company-"+content).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO problem_tags(problem_id,tag_id) VALUES($1,$2)", id, tag); err != nil {
		t.Fatal(err)
	}
	other := actor
	other.ID = uuid.NewString()
	if _, err := use.Submit(ctx, other, request); err == nil || hashes.calls != 0 {
		t.Fatal("foreign package access", err)
	}
	out, err := use.Submit(ctx, actor, request)
	if err != nil {
		t.Fatal("admit", err)
	}
	use.Accounts = nil
	if again, err := use.Submit(ctx, actor, request); err != nil || again != out || hashes.calls != 1 {
		t.Fatal("replay", err)
	}
	request.Source += " "
	if _, err := use.Submit(ctx, actor, request); !errors.Is(err, d.ErrConflict) {
		t.Fatal("changed payload", err)
	}
	if hashes.calls != 1 {
		t.Fatal("re-read after conflict")
	}
	checks, err := NewCodingCompletions(db)
	if err != nil {
		t.Fatal(err)
	}
	work, err := checks.ClaimReference(ctx)
	if err != nil || work == nil || work.Binding.ReviewID != out.ID || work.Source != "package main" {
		t.Fatal("dispatch", err)
	}
}

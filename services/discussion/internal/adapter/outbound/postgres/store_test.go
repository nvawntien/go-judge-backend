package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/moderation"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/discussion/internal/adapter/outbound/postgres"
	"go-judge-system/services/discussion/internal/application"
	"go-judge-system/services/discussion/internal/application/port"
	"go-judge-system/services/discussion/internal/domain"
)

type visible struct{}

func (visible) Visible(_ context.Context, ids []string) (map[string]string, error) {
	names := map[string]string{}
	for _, id := range ids {
		names[id] = "viewer"
	}
	return names, nil
}
func TestDiscussionPostgres(t *testing.T) {
	if os.Getenv("ASTRA_DISCUSSION_FIXTURE") != "1" {
		t.Skip("isolated Discussion fixture only")
	}
	db, err := sql.Open("pgx", "postgres://discussion_runtime@127.0.0.1:5432/discussion_test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, err := sql.Open("pgx", "postgres://discussion_test@127.0.0.1:5432/discussion_test?sslmode=disable")
	check(err)
	defer owner.Close()
	store, err := postgres.New(db)
	check(err)
	app := application.Commands{Store: store, Now: time.Now}
	author := domain.Actor{ID: uuid.NewString(), Role: rbac.RoleUser, PremiumUntil: time.Now().Add(time.Hour)}
	reviewer := domain.Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	reader := domain.Actor{ID: uuid.NewString(), Role: rbac.RoleUser}
	run := func(a domain.Actor, c application.Command) port.Receipt {
		t.Helper()
		if c.ID == "" {
			c.ID = uuid.NewString()
		}
		r, err := app.Execute(context.Background(), a, c)
		check(err)
		return r
	}
	deny := func(a domain.Actor, c application.Command, want error) {
		t.Helper()
		if c.ID == "" {
			c.ID = uuid.NewString()
		}
		_, err := app.Execute(context.Background(), a, c)
		if !errors.Is(err, want) {
			t.Fatalf("wanted %v got %v", want, err)
		}
	}
	submit := application.Command{Action: "submit", ID: uuid.NewString(), Draft: domain.Draft{Title: "Test", Teaser: "Preview", Body: "Private content", Tags: []string{"company-demo"}}}
	deny(reader, submit, domain.ErrDenied)
	post := run(author, submit).PostID
	if run(author, submit).PostID != post {
		t.Fatal("new revision on retry")
	}
	submit.Draft.Title = "Modified"
	deny(author, submit, domain.ErrConflict)
	like := application.Command{Action: "like", ID: uuid.NewString(), PostID: post}
	deny(reader, like, domain.ErrMissing)
	reads := application.Reads{Posts: store, Directory: visible{}, Now: time.Now}
	read := func(a domain.Actor, q port.Query) port.Page {
		t.Helper()
		q.Page = 1
		if q.Sort == "" {
			q.Sort = "latest"
		}
		out, e := reads.Read(context.Background(), a, q)
		check(e)
		return out
	}
	if len(read(reader, port.Query{Scope: "public"}).Items) != 0 {
		t.Fatal("pending exposed")
	}
	queue := read(reviewer, port.Query{Scope: "queue"})
	if len(queue.Items) != 1 || !queue.Items[0].CanClaim || queue.Items[0].Body != "Private content" {
		t.Fatal("staff queue")
	}
	run(reviewer, application.Command{Action: "claim", PostID: post})
	cmd := application.Command{Action: "decide", ID: uuid.NewString(), PostID: post, Decision: moderation.Decision{ID: uuid.NewString(), Type: "approved"}}
	// Inject failure on the second publication and ensure that the decision and the first publication roll back.
	_, err = owner.Exec("ALTER TABLE outbox_publications ADD CONSTRAINT fail_publication CHECK(full_type<>'astracode.discussion.published.v1')")
	check(err)
	deny(reviewer, cmd, domain.ErrUnavailable)
	_, err = owner.Exec("ALTER TABLE outbox_publications DROP CONSTRAINT fail_publication")
	check(err)
	run(reviewer, cmd)
	run(reviewer, cmd)
	deny(reader, like, domain.ErrMissing)
	reader.PremiumUntil = author.PremiumUntil
	detail := port.Query{Scope: "public", PostID: post}
	locked := read(domain.Actor{}, detail).Items[0]
	if !locked.Locked || locked.Body != "" || len(locked.Tags) != 0 || locked.Likes != nil || locked.Author != "" || locked.Teaser != "Preview" {
		t.Fatal("teaser leak")
	}
	for _, q := range []port.Query{{Scope: "public", Text: "Private"}, {Scope: "public", Tag: "company-demo"}} {
		if len(read(domain.Actor{}, q).Items) != 0 {
			t.Fatal("protected search disclosed match")
		}
		if len(read(reader, q).Items) != 1 {
			t.Fatal("missing premium match")
		}
	}
	if read(reader, detail).Items[0].Body != "Private content" {
		t.Fatal("detail")
	}
	if read(author, port.Query{Scope: "history"}).Items[0].Status != "approved" {
		t.Fatal("history")
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := app.Execute(context.Background(), reader, like)
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	like.ID = uuid.NewString()
	run(reader, like)
	comment := application.Command{Action: "comment", PostID: post, Body: "Private comment"}
	root := run(reader, comment)
	comment.CommentID = root.TargetID
	reply := run(author, comment)
	comment.CommentID = reply.TargetID
	deny(reader, comment, domain.ErrConflict)
	remove := application.Command{Action: "remove", PostID: post, CommentID: root.TargetID}
	deny(reviewer, remove, domain.ErrConflict)
	run(reader, application.Command{Action: "report", PostID: post, CommentID: root.TargetID})
	if len(read(reviewer, port.Query{Scope: "reports"}).Comments) != 1 {
		t.Fatal("report missing")
	}
	run(reviewer, remove)
	thread := read(reader, detail)
	if len(thread.Comments) != 2 || !thread.Comments[0].Removed || thread.Comments[0].Body != "" || thread.Comments[1].Parent != root.TargetID {
		t.Fatal("thread")
	}
	if len(read(domain.Actor{}, detail).Comments) != 0 {
		t.Fatal("premium comment leak")
	}
	popular := read(reader, port.Query{Scope: "public", Sort: "popular"})
	if len(popular.Items) != 1 || *popular.Items[0].Likes != 1 {
		t.Fatal("like replay")
	}
	run(reviewer, application.Command{Action: "hide", PostID: post})
	deny(reader, like, domain.ErrMissing)
	var count, leaks int
	check(db.QueryRow("SELECT count(*),count(*) filter(where convert_from(payload,'UTF8') LIKE '%Private%') FROM outbox_publications").Scan(&count, &leaks))
	if count != 5 || leaks != 0 {
		t.Fatalf("publications %d leaks %d", count, leaks)
	}

	submit.ID = uuid.NewString()
	original := run(author, submit).PostID
	run(reviewer, application.Command{Action: "claim", PostID: original})
	feedback := "Include complexity"
	run(reviewer, application.Command{Action: "decide", PostID: original, Decision: moderation.Decision{ID: uuid.NewString(), Type: "changes_requested", Comment: &feedback}})
	history := port.Query{Scope: "history"}
	previous := read(author, history).Items[0]
	if previous.ID != original || !previous.CanRevise || previous.Feedback != feedback {
		t.Fatal("missing revision option")
	}
	submit.PostID = original
	submit.ID = uuid.NewString()
	submit.Draft.Body += " O(1)"
	revised := run(author, submit).PostID
	if revised == original {
		t.Fatal("overwrote prior revision")
	}
	for _, item := range read(author, history).Items {
		if item.CanRevise {
			t.Fatal("revision option retained after resubmission")
		}
	}
}

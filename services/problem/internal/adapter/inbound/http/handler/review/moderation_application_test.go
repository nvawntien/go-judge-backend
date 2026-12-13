package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// These tests integrate HTTP with the actual Moderation application. The lookup,
// transaction journal and publications below are protocol doubles, not SQL,
// runtime readiness, admission or public Quiz cutover evidence.
const (
	protocolClaimID      = "ac000000-0000-4000-8000-000000000010"
	protocolAuthorID     = "ac000000-0000-4000-8000-000000000011"
	protocolContentID    = "ac000000-0000-4000-8000-000000000012"
	protocolRevisionID   = "ac000000-0000-4000-8000-000000000013"
	protocolQuizID       = "ac000000-0000-4000-8000-000000000014"
	protocolOtherStaffID = "ac000000-0000-4000-8000-000000000015"
)

type moderationProtocolLookup struct{ review community.Review }

func (l moderationProtocolLookup) Get(_ context.Context, id string) (community.Review, error) {
	if id != l.review.Binding.ReviewID {
		return community.Review{}, reviewlifecycle.ErrUnavailable
	}
	return l.review, nil
}

type moderationProtocolState struct {
	claimant     string
	decision     reviewlifecycle.Decision
	publications []outbound.ReviewPublication
}
type moderationProtocolSaved struct {
	command reviewlifecycle.Command
	outcome reviewlifecycle.Outcome
}
type moderationProtocolUnit struct {
	binding       reviewlifecycle.FrozenBinding
	now           time.Time
	commands      map[string]moderationProtocolSaved
	committed     moderationProtocolState
	uncertainNext bool
	decisionCalls int
}
type moderationProtocolTx struct {
	unit    *moderationProtocolUnit
	command reviewlifecycle.Command
	staged  moderationProtocolState
}
type moderationProtocolTxKey struct{}

func (u *moderationProtocolUnit) Execute(ctx context.Context, c reviewlifecycle.Command, work func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error)) (reviewlifecycle.Outcome, error) {
	if _, ok := u.commands[c.ID]; ok {
		return u.Recover(ctx, c)
	}
	tx := &moderationProtocolTx{unit: u, command: c, staged: u.committed}
	// A separate slice prevents staged publication writes from mutating commits.
	tx.staged.publications = append([]outbound.ReviewPublication(nil), u.committed.publications...)
	out, err := work(context.WithValue(ctx, moderationProtocolTxKey{}, tx), tx)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if err := ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	u.committed = tx.staged
	u.commands[c.ID] = moderationProtocolSaved{c, out}
	if u.uncertainNext {
		u.uncertainNext = false
		// Fake confirmed commit with a lost response, never a rollback assertion.
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	return out, nil
}
func (u *moderationProtocolUnit) Recover(_ context.Context, c reviewlifecycle.Command) (reviewlifecycle.Outcome, error) {
	prior, ok := u.commands[c.ID]
	if !ok {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if prior.command != c {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	return prior.outcome, nil
}
func (*moderationProtocolTx) Reserve(context.Context, reviewlifecycle.FrozenBinding) error {
	return reviewlifecycle.ErrUnavailable
}
func (*moderationProtocolTx) Supersede(context.Context, reviewlifecycle.FrozenBinding) error {
	return reviewlifecycle.ErrUnavailable
}
func (tx *moderationProtocolTx) Claim(_ context.Context, b reviewlifecycle.FrozenBinding) error {
	if b != tx.unit.binding || tx.command.Purpose != "claim" || tx.staged.claimant != "" {
		return reviewlifecycle.ErrConflict
	}
	tx.staged.claimant = tx.command.ActorID
	return nil
}
func (tx *moderationProtocolTx) Decide(_ context.Context, b reviewlifecycle.FrozenBinding, d reviewlifecycle.Decision) (reviewlifecycle.DecisionReceipt, error) {
	tx.unit.decisionCalls++
	// Mirror the owner's unavailable approval boundary; no synthetic cutover.
	if d.Type == "approved" {
		return reviewlifecycle.DecisionReceipt{}, reviewlifecycle.ErrUnavailable
	}
	if b != tx.unit.binding || tx.command.Purpose != "decide" || tx.staged.claimant != tx.command.ActorID || tx.staged.decision.ID != "" {
		return reviewlifecycle.DecisionReceipt{}, reviewlifecycle.ErrConflict
	}
	tx.staged.decision = d
	return reviewlifecycle.DecisionReceipt{ID: d.ID, DecidedAt: tx.unit.now}, nil
}

type moderationProtocolPublications struct {
	unit *moderationProtocolUnit
	err  error
}

func (p *moderationProtocolPublications) Publish(ctx context.Context, items []outbound.ReviewPublication) error {
	tx, ok := ctx.Value(moderationProtocolTxKey{}).(*moderationProtocolTx)
	if !ok || tx.unit != p.unit || tx.staged.decision.ID == "" {
		return errors.New("publication outside staged decision transaction")
	}
	// Stage before injecting failure so rollback covers both decision and event.
	tx.staged.publications = append(tx.staged.publications, items...)
	return p.err
}

func newModerationProtocol(t *testing.T) (*community.Moderation, *moderationProtocolUnit, *moderationProtocolPublications) {
	t.Helper()
	lookup := moderationProtocolLookup{community.Review{
		Binding: reviewlifecycle.FrozenBinding{ReviewID: reviewHTTPID, ContentID: protocolContentID,
			RevisionID: protocolRevisionID, Kind: reviewlifecycle.Quiz, ValidatorRevision: reviewlifecycle.QuizValidatorRevision},
		AuthorID: protocolAuthorID, Subject: protocolQuizID, Track: contenttrack.DSA,
	}}
	unit := &moderationProtocolUnit{binding: lookup.review.Binding,
		now: time.Date(2026, 12, 12, 1, 2, 3, 0, time.UTC), commands: make(map[string]moderationProtocolSaved)}
	pub := &moderationProtocolPublications{unit: unit}
	app := community.NewModeration(lookup, unit, pub, func() time.Time { return unit.now })
	body := fmt.Sprintf(`{"command_id":%q}`, protocolClaimID)
	checkModeration(t, serveModeration(app, staffClaims(), false, strings.NewReader(body), context.Background()), 200)
	if unit.committed.claimant != staffHTTPID || len(unit.commands) != 1 || len(unit.committed.publications) != 0 {
		t.Fatal("claim did not commit independently without publication")
	}
	return app, unit, pub
}

func checkModerationProtocolDecision(t *testing.T, app *community.Moderation, body string, status int) {
	t.Helper()
	e := checkModeration(t, serveModeration(app, staffClaims(), true, strings.NewReader(body), context.Background()), status)
	if status == 200 {
		var refs map[string]string
		if err := json.Unmarshal(e["data"], &refs); err != nil {
			t.Fatal(err)
		}
		if len(refs) != 2 || refs["review_id"] != reviewHTTPID || refs["decision_id"] != decisionHTTPID {
			t.Fatalf("expected only canonical response references: %s", e["data"])
		}
	}
}

func TestModerationHTTPApplicationProtocolRejectionReplayAndPrivacy(t *testing.T) {
	app, unit, _ := newModerationProtocol(t)
	for range 2 {
		checkModerationProtocolDecision(t, app, decisionBody(), 200)
	}
	if unit.decisionCalls != 1 || len(unit.commands) != 2 || len(unit.committed.publications) != 1 {
		t.Fatal("exact replay repeated decision work or publication")
	}
	d := unit.committed.decision
	if d.ID != decisionHTTPID || d.Reason == nil || *d.Reason != "PRIVATE REASON" || d.Comment == nil || *d.Comment != "PRIVATE COMMENT" {
		t.Fatal("private decision input was not retained by owning transaction")
	}
	want := outbound.ReviewPublication{OccurrenceID: decisionHTTPID, ReviewID: reviewHTTPID,
		ContentID: protocolContentID, Kind: string(reviewlifecycle.Quiz), Subject: protocolQuizID,
		UserID: protocolAuthorID, Type: "astracode.problem.moderation-decided.v1", OccurredAt: unit.now,
		Origin: "request", DecisionID: decisionHTTPID, Decision: "rejected", ReasonCategory: "quality"}
	if got := unit.committed.publications[0]; got != want {
		t.Fatalf("publication got %+v, want %+v", got, want)
	}
	raw, err := json.Marshal(unit.committed.publications[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), `"Reason":`) || strings.Contains(string(raw), `"Comment":`) {
		t.Fatal("private decision text projected to publication")
	}
	c := unit.commands[commandHTTPID].command
	if c.AuthorID != protocolAuthorID || c.ActorID != staffHTTPID || c.ContentID != protocolContentID || c.RevisionID != protocolRevisionID || c.Purpose != "decide" {
		t.Fatalf("command lost canonical binding: %+v", c)
	}
	for _, private := range []string{"REASON", "COMMENT"} {
		checkModerationProtocolDecision(t, app, strings.Replace(decisionBody(), "PRIVATE "+private, "PRIVATE CHANGED "+private, 1), 409)
	}
	other := staffClaims()
	other.UserID = protocolOtherStaffID
	checkModeration(t, serveModeration(app, other, true, strings.NewReader(decisionBody()), context.Background()), 409)
	if unit.decisionCalls != 1 || len(unit.commands) != 2 || len(unit.committed.publications) != 1 {
		t.Fatal("changed command reached transaction work")
	}
}

func TestModerationHTTPApplicationProtocolPublicationRollback(t *testing.T) {
	app, unit, pub := newModerationProtocol(t)
	pub.err = errors.New("PRIVATE driver publication failure")
	checkModerationProtocolDecision(t, app, decisionBody(), 503)
	if unit.decisionCalls != 1 || unit.committed.decision.ID != "" || len(unit.committed.publications) != 0 || len(unit.commands) != 1 || unit.committed.claimant != staffHTTPID {
		t.Fatal("publication failure did not roll back staged decision/event/command and preserve claim")
	}
	pub.err = nil
	checkModerationProtocolDecision(t, app, decisionBody(), 200)
	if unit.decisionCalls != 2 || unit.committed.decision.ID != decisionHTTPID || len(unit.committed.publications) != 1 || len(unit.commands) != 2 {
		t.Fatal("same command could not retry after rollback")
	}
}

func TestModerationHTTPApplicationProtocolConfirmedCommitLostResponse(t *testing.T) {
	app, unit, _ := newModerationProtocol(t)
	unit.uncertainNext = true
	checkModerationProtocolDecision(t, app, decisionBody(), 503)
	if unit.committed.decision.ID != decisionHTTPID || len(unit.committed.publications) != 1 || len(unit.commands) != 2 {
		t.Fatal("fake confirmed commit was not retained before uncertain response")
	}
	checkModerationProtocolDecision(t, app, decisionBody(), 200)
	if unit.decisionCalls != 1 || len(unit.committed.publications) != 1 || len(unit.commands) != 2 {
		t.Fatal("uncertain-response retry repeated committed work")
	}
}

func TestModerationHTTPApplicationProtocolApprovalUnavailable(t *testing.T) {
	app, unit, _ := newModerationProtocol(t)
	body := fmt.Sprintf(`{"command_id":%q,"decision_id":%q,"decision":"approved"}`, commandHTTPID, decisionHTTPID)
	checkModerationProtocolDecision(t, app, body, 503)
	if unit.decisionCalls != 1 || unit.committed.decision.ID != "" || len(unit.committed.publications) != 0 || len(unit.commands) != 1 {
		t.Fatal("owning protocol guard allowed unavailable approval")
	}
}

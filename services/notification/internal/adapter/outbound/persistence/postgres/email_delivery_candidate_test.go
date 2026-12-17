package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	emailcase "go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// These script-level adapter regressions are deterministic SQL-boundary evidence,
// not PostgreSQL acceptance. The candidate is not migrated or active in these tests.
type emailStep struct {
	contains     string
	values       []any
	tag          string
	err          error
	postLockTime *time.Time
}
type emailScript struct {
	t          *testing.T
	steps      []emailStep
	committed  bool
	commitErr  error
	rolledBack bool
}

func (s *emailScript) take(sql string) emailStep {
	s.t.Helper()
	if len(s.steps) == 0 {
		s.t.Fatalf("unexpected SQL: %s", sql)
	}
	step := s.steps[0]
	s.steps = s.steps[1:]
	if step.postLockTime != nil {
		if strings.Contains(sql, "clock_timestamp()") {
			s.t.Fatal("database clock was sampled in the locking query")
		}
		// Require an actual subsequent query before any mutation or admission.
		s.steps = append([]emailStep{{contains: "SELECT clock_timestamp()", values: []any{*step.postLockTime}}}, s.steps...)
	}
	if !strings.Contains(sql, step.contains) {
		s.t.Fatalf("SQL lacks %q: %s", step.contains, sql)
	}
	return step
}

type emailRow struct{ step emailStep }

func (r emailRow) Scan(dest ...any) error {
	if r.step.err != nil {
		return r.step.err
	}
	if len(dest) != len(r.step.values) {
		return errors.New("invalid scripted scan arity")
	}
	for i, value := range r.step.values {
		target := reflect.ValueOf(dest[i]).Elem()
		if value == nil {
			target.Set(reflect.Zero(target.Type()))
		} else {
			target.Set(reflect.ValueOf(value))
		}
	}
	return nil
}
func (s *emailScript) QueryRow(_ context.Context, query string, _ ...any) pgx.Row {
	return emailRow{s.take(query)}
}
func (s *emailScript) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	step := s.take(query)
	return pgconn.NewCommandTag(step.tag), step.err
}
func (s *emailScript) Commit(context.Context) error                    { s.committed = true; return s.commitErr }
func (s *emailScript) Rollback(context.Context) error                  { s.rolledBack = true; return nil }
func (s *emailScript) begin(context.Context) (emailCandidateTx, error) { return s, nil }
func (s *emailScript) done() {
	s.t.Helper()
	if len(s.steps) != 0 {
		s.t.Fatalf("%d SQL steps unused", len(s.steps))
	}
}

func candidateDecision() entity.ReminderDecision {
	now := time.Date(2030, 1, 1, 0, 0, 0, 123000000, time.UTC)
	b := entity.ReminderBinding{Fence: entity.Fence{DeliveryID: uuid.New(), AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 7}, ContestID: uuid.New(), RecipientID: uuid.New(), ReminderID: uuid.New(), Channel: entity.Email, Kind: entity.ThirtyMinute, ScheduleRevision: 9223372036854775806, StartsAt: now.Add(time.Minute)}
	return entity.ReminderDecision{Decision: entity.DecisionGranted, Category: entity.Eligible, Binding: b, Revision: 9223372036854775805, ObservedAt: now.Add(time.Nanosecond), Grant: &entity.Grant{ID: uuid.New(), AuthorizedAt: now.Add(time.Nanosecond), StartsAt: b.StartsAt, NotAfter: now.Add(30*time.Second + time.Nanosecond)}}
}
func candidateEvidence(d entity.ReminderDecision, o entity.Outcome) entity.OutcomeEvidence {
	return entity.OutcomeEvidence{ID: uuid.New(), Binding: d.Binding, GrantID: d.Grant.ID, Outcome: o, RecordedAt: d.ObservedAt.Add(2 * time.Nanosecond)}
}
func lockStep(t *testing.T, d entity.ReminderDecision, outcome *entity.OutcomeEvidence, launch *time.Time, state string) emailStep {
	t.Helper()
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var outcomeRaw []byte
	if outcome != nil {
		outcomeRaw, err = json.Marshal(outcome)
		if err != nil {
			t.Fatal(err)
		}
	}
	return emailStep{contains: "FOR UPDATE OF d,a,c", values: []any{state, d.Binding.StartsAt, d.Binding.StartsAt, d.Binding.ContestID, d.Binding.ScheduleRevision, d.Binding.ReminderID, d.Binding.RecipientID, (*uuid.UUID)(nil), raw, outcomeRaw, launch}, postLockTime: &d.Grant.AuthorizedAt}
}
func TestEmailCandidateClaimUsesSingleLockedAllocation(t *testing.T) {
	d := candidateDecision()
	now := d.Grant.AuthorizedAt
	script := &emailScript{t: t, steps: []emailStep{
		{contains: "channel='email' FOR UPDATE", values: []any{"pending", int64(6), 2, now.Add(-time.Second), d.Binding.StartsAt, d.Binding.RecipientID}, postLockTime: &now},
		{contains: "MAX(ordinal)", values: []any{1}},
		{contains: "INSERT INTO delivery_attempts", tag: "INSERT 0 1"},
		{contains: "INSERT INTO notification_email_candidate_state", tag: "INSERT 0 1"},
		{contains: "retry_budget=retry_budget-1", tag: "UPDATE 1"},
	}}
	s := &EmailDeliveryCandidate{OwnerID: d.Binding.Fence.OwnerID, db: script}
	f, err := s.Claim(context.Background(), d.Binding.Fence.DeliveryID, now)
	if err != nil || f.Generation != 7 || f.OwnerID != s.OwnerID || f.AttemptID == uuid.Nil || !script.committed {
		t.Fatalf("fence=%+v err=%v", f, err)
	}
	script.done()
}
func TestEmailCandidateClaimNeverTakesOverLeaseOrTerminalHistory(t *testing.T) {
	for _, state := range []string{"claimed", "recovering", "relay_accepted", "indeterminate", "ineligible", "expired", "transient_not_accepted"} {
		t.Run(state, func(t *testing.T) {
			d := candidateDecision()
			now := d.Grant.AuthorizedAt
			script := &emailScript{t: t, steps: []emailStep{{contains: "FOR UPDATE", values: []any{state, int64(7), 2, now.Add(-time.Hour), d.Binding.StartsAt, d.Binding.RecipientID}, postLockTime: &now}}}
			s := &EmailDeliveryCandidate{OwnerID: d.Binding.Fence.OwnerID, db: script}
			if _, err := s.Claim(context.Background(), d.Binding.Fence.DeliveryID, now); err != domain.ErrConflict || script.committed {
				t.Fatal(err)
			}
			script.done()
		})
	}
}
func TestEmailCandidateBeginIntentIsNotIdempotentPermission(t *testing.T) {
	d := candidateDecision()
	launch := d.Grant.AuthorizedAt
	for _, prior := range []*time.Time{nil, &launch} {
		steps := []emailStep{lockStep(t, d, nil, prior, "claimed")}
		if prior == nil {
			steps = append(steps, emailStep{contains: "launch_intent_at IS NULL", tag: "UPDATE 1"})
		}
		script := &emailScript{t: t, steps: steps}
		s := &EmailDeliveryCandidate{db: script}
		err := s.BeginLaunchCAS(context.Background(), d.Binding.Fence, d.Grant.AuthorizedAt)
		if prior == nil && err != nil {
			t.Fatal(err)
		}
		if prior != nil && err != domain.ErrConflict {
			t.Fatalf("repeated intent must deny launch: %v", err)
		}
		script.done()
	}
}
func TestEmailCandidateStaleFenceDoesNotMutate(t *testing.T) {
	d := candidateDecision()
	script := &emailScript{t: t, steps: []emailStep{{contains: "FOR UPDATE OF d,a,c", err: pgx.ErrNoRows}}}
	s := &EmailDeliveryCandidate{db: script}
	if err := s.BeginLaunchCAS(context.Background(), d.Binding.Fence, d.ObservedAt); err != domain.ErrStaleFence || script.committed {
		t.Fatal(err)
	}
	script.done()
}
func TestEmailCandidateImmutableAcceptedAndIndeterminate(t *testing.T) {
	d := candidateDecision()
	launch := d.Grant.AuthorizedAt
	for _, outcome := range []entity.Outcome{entity.RelayAccepted, entity.Indeterminate} {
		stored := candidateEvidence(d, outcome)
		contradiction := stored
		contradiction.Outcome = entity.TransientNotAccepted
		script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, &stored, &launch, string(outcome))}}
		s := &EmailDeliveryCandidate{db: script}
		if err := s.RecordOutcomeCAS(context.Background(), d.Binding.Fence, contradiction); err != domain.ErrConflict || script.committed {
			t.Fatal(err)
		}
		script.done()
		script = &emailScript{t: t, steps: []emailStep{lockStep(t, d, &stored, &launch, string(outcome))}}
		s.db = script
		if err := s.RecordOutcomeCAS(context.Background(), d.Binding.Fence, stored); err != nil || !script.committed {
			t.Fatal(err)
		}
		script.done()
	}
}
func TestEmailCandidateOutcomeAndDeliveryAreOneTransaction(t *testing.T) {
	d := candidateDecision()
	launch := d.Grant.AuthorizedAt
	e := candidateEvidence(d, entity.RelayAccepted)
	script := &emailScript{t: t, commitErr: errors.New("lost primary commit reply"), steps: []emailStep{
		lockStep(t, d, nil, &launch, "claimed"), {contains: "INSERT INTO attempt_evidence", tag: "INSERT 0 1"},
		{contains: "SET outcome=$2::jsonb", tag: "UPDATE 1"}, {contains: "SET state=$2", tag: "UPDATE 1"},
	}}
	s := &EmailDeliveryCandidate{db: script}
	if err := s.RecordOutcomeCAS(context.Background(), d.Binding.Fence, e); err != domain.ErrUnavailable || !script.rolledBack {
		t.Fatal(err)
	}
	script.done()
}
func TestEmailCandidatePrimaryRecoveryPreservesExactNativeEvidence(t *testing.T) {
	d := candidateDecision()
	e := candidateEvidence(d, entity.TransientNotAccepted)
	launch := d.Grant.AuthorizedAt
	script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, &e, &launch, string(e.Outcome))}}
	s := &EmailDeliveryCandidate{db: script}
	recovered, err := s.RecoverPrimary(context.Background(), d.Binding.Fence)
	if err != nil || !emailcase.EqualDecision(recovered.Decision, d) || recovered.Outcome == nil || !recovered.Outcome.RecordedAt.Equal(e.RecordedAt) || recovered.Decision.Revision != d.Revision {
		t.Fatalf("recovered=%+v err=%v", recovered, err)
	}
	script.done()
	// A one-nanosecond change is different immutable evidence, even though PostgreSQL
	// scalar timestamptz projections cannot distinguish it.
	changed := e
	changed.RecordedAt = changed.RecordedAt.Add(time.Nanosecond)
	script = &emailScript{t: t, steps: []emailStep{lockStep(t, d, &e, &launch, string(e.Outcome))}}
	s.db = script
	if err = s.RecordOutcomeCAS(context.Background(), d.Binding.Fence, changed); err != domain.ErrConflict {
		t.Fatal(err)
	}
	script.done()
}
func TestEmailCandidateMissingOutcomeAndUnsafeRetry(t *testing.T) {
	d := candidateDecision()
	launch := d.Grant.AuthorizedAt
	for _, outcome := range []*entity.OutcomeEvidence{nil, ptrEvidence(candidateEvidence(d, entity.Indeterminate)), ptrEvidence(candidateEvidence(d, entity.RelayAccepted))} {
		script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, outcome, &launch, "claimed")}}
		s := &EmailDeliveryCandidate{db: script}
		if err := s.ScheduleKnownSafeRetry(context.Background(), d.Binding.Fence, d.ObservedAt.Add(time.Second)); err != domain.ErrConflict || script.committed {
			t.Fatal(err)
		}
		script.done()
	}
}
func ptrEvidence(e entity.OutcomeEvidence) *entity.OutcomeEvidence { return &e }
func TestEmailCandidateKnownSafeRetryConsumesFreshClaimBudget(t *testing.T) {
	d := candidateDecision()
	e := candidateEvidence(d, entity.TransientNotAccepted)
	launch := d.Grant.AuthorizedAt
	script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, &e, &launch, "transient_not_accepted"), {contains: "retry_budget>0", tag: "UPDATE 1"}}}
	s := &EmailDeliveryCandidate{db: script}
	if err := s.ScheduleKnownSafeRetry(context.Background(), d.Binding.Fence, d.ObservedAt.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	script.done()
}
func TestEmailCandidateUnstartedCannotClaimStartedOutcome(t *testing.T) {
	d := candidateDecision()
	script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, nil, nil, "claimed")}}
	s := &EmailDeliveryCandidate{db: script}
	if err := s.RecordOutcomeCAS(context.Background(), d.Binding.Fence, candidateEvidence(d, entity.RelayAccepted)); err != domain.ErrConflict || script.committed {
		t.Fatal(err)
	}
	script.done()
}
func TestEmailCandidateCASZeroRowsCannotAuthorizeLaunch(t *testing.T) {
	d := candidateDecision()
	script := &emailScript{t: t, steps: []emailStep{lockStep(t, d, nil, nil, "claimed"), {contains: "launch_intent_at IS NULL", tag: "UPDATE 0"}}}
	s := &EmailDeliveryCandidate{db: script}
	if err := s.BeginLaunchCAS(context.Background(), d.Binding.Fence, d.Grant.AuthorizedAt); err != domain.ErrStaleFence || script.committed {
		t.Fatal(err)
	}
	script.done()
}

func TestEmailCandidateCannotGuessLostOriginalStartPrecision(t *testing.T) {
	d := candidateDecision()
	row := emailLocked{contest: d.Binding.ContestID, revision: d.Binding.ScheduleRevision, reminder: d.Binding.ReminderID, recipient: d.Binding.RecipientID, starts: d.Binding.StartsAt}
	d.Binding.StartsAt = d.Binding.StartsAt.Add(time.Nanosecond)
	if row.matches(d.Binding, d.Binding.Fence) {
		t.Fatal("a nanosecond mismatch was rounded into accepted binding")
	}
	// Source-only limitation: frozen schema2 cannot prove the original start's lost
	// nanoseconds. Promotion must address this reviewed gap rather than truncate.
}

func TestEmailCandidateAdmissionUsesPostLockDatabaseTime(t *testing.T) {
	d := candidateDecision()
	for _, method := range []string{"launch-grant", "launch-lease", "renew-lease", "renew-grant", "decision-grant", "decision-lease", "retry-start"} {
		t.Run(method, func(t *testing.T) {
			decision := d
			step := lockStep(t, decision, nil, nil, "claimed")
			after := d.Grant.NotAfter
			expected := domain.ErrDeadline
			switch method {
			case "launch-lease", "renew-lease", "decision-lease":
				after = d.Binding.StartsAt
			case "retry-start":
				e := candidateEvidence(d, entity.TransientNotAccepted)
				launch := d.Grant.AuthorizedAt
				step = lockStep(t, d, &e, &launch, "transient_not_accepted")
				after = d.Binding.StartsAt
			}
			if strings.HasPrefix(method, "decision-") {
				// First authoritative grant storage, not an immutable evidence replay.
				step.values[8] = []byte(nil)
				if method == "decision-lease" {
					expected = domain.ErrStaleFence
				}
			}
			step.postLockTime = &after
			script := &emailScript{t: t, steps: []emailStep{step}}
			store := &EmailDeliveryCandidate{db: script}
			var err error
			switch {
			case strings.HasPrefix(method, "launch"):
				err = store.BeginLaunchCAS(context.Background(), d.Binding.Fence, d.Grant.AuthorizedAt)
			case strings.HasPrefix(method, "renew"):
				err = store.RenewCAS(context.Background(), d.Binding.Fence, d.Grant.NotAfter)
			case strings.HasPrefix(method, "decision"):
				err = store.StoreDecisionCAS(context.Background(), d.Binding.Fence, d)
			default:
				err = store.ScheduleKnownSafeRetry(context.Background(), d.Binding.Fence, d.Binding.StartsAt.Add(-time.Nanosecond))
			}
			if err != expected || script.committed {
				t.Fatalf("post-lock admission err=%v expected=%v committed=%v", err, expected, script.committed)
			}
			script.done()
		})
	}
}
func TestEmailCandidateClaimExpiryUsesPostLockClock(t *testing.T) {
	d := candidateDecision()
	after := d.Binding.StartsAt
	script := &emailScript{t: t, steps: []emailStep{{contains: "FOR UPDATE", values: []any{"pending", int64(6), 2, d.Grant.AuthorizedAt, d.Binding.StartsAt, d.Binding.RecipientID}, postLockTime: &after}}}
	store := &EmailDeliveryCandidate{OwnerID: d.Binding.Fence.OwnerID, db: script}
	if _, err := store.Claim(context.Background(), d.Binding.Fence.DeliveryID, d.Grant.AuthorizedAt); err != domain.ErrConflict || script.committed {
		t.Fatalf("claim after lock expiry: %v", err)
	}
	script.done()
}
func TestEmailCandidateTerminalEvidenceSurvivesPostLockExpiry(t *testing.T) {
	d := candidateDecision()
	e := candidateEvidence(d, entity.RelayAccepted)
	launch := d.Grant.AuthorizedAt
	after := d.Binding.StartsAt.Add(time.Hour)
	for _, operation := range []string{"recover", "record-identical", "decision-identical"} {
		t.Run(operation, func(t *testing.T) {
			step := lockStep(t, d, &e, &launch, "relay_accepted")
			step.postLockTime = &after
			script := &emailScript{t: t, steps: []emailStep{step}}
			store := &EmailDeliveryCandidate{db: script}
			var err error
			switch operation {
			case "recover":
				var recovered entity.AttemptState
				recovered, err = store.RecoverPrimary(context.Background(), d.Binding.Fence)
				if err == nil && (recovered.Outcome == nil || recovered.Outcome.ID != e.ID) {
					t.Fatal("lost terminal evidence")
				}
			case "record-identical":
				err = store.RecordOutcomeCAS(context.Background(), d.Binding.Fence, e)
			case "decision-identical":
				err = store.StoreDecisionCAS(context.Background(), d.Binding.Fence, d)
			}
			if err != nil || !script.committed {
				t.Fatalf("expiry erased immutable evidence: %v", err)
			}
			script.done()
		})
	}
}

func TestEmailCandidateAbandonedLaunchRequiresBothDeadlines(t *testing.T) {
	d := candidateDecision()
	launch := d.Grant.AuthorizedAt
	end := d.Grant.NotAfter
	before := end.Add(-time.Nanosecond)
	for _, tc := range []struct {
		name       string
		now, lease time.Time
		accepted   bool
		want       error
	}{
		{"live_grant_expired_lease", before, before, false, domain.ErrConflict},
		{"live_lease_expired_grant", end, end.Add(time.Second), false, domain.ErrConflict},
		{"both_expired", end, end, false, nil},
		{"accepted_is_immutable", end, end, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var prior *entity.OutcomeEvidence
			state := "claimed"
			if tc.accepted {
				accepted := candidateEvidence(d, entity.RelayAccepted)
				prior, state = &accepted, string(entity.RelayAccepted)
			}
			lock := lockStep(t, d, prior, &launch, state)
			lock.values[1], lock.postLockTime = tc.lease, nil
			var remainder int16
			script := &emailScript{t: t, steps: []emailStep{lock,
				{contains: "starts_at_submicro_ns", values: []any{&remainder}},
				{contains: "SELECT clock_timestamp()", values: []any{tc.now}},
			}}
			if tc.want == nil && !tc.accepted {
				script.steps = append(script.steps,
					emailStep{contains: "INSERT INTO attempt_evidence", tag: "INSERT 0 1"},
					emailStep{contains: "UPDATE notification_email_candidate_state SET outcome", tag: "UPDATE 1"},
					emailStep{contains: "UPDATE channel_deliveries SET state", tag: "UPDATE 1"})
			}
			store := &EmailDeliveryCandidate{db: script, schema5: true}
			binding, err := store.ClaimedEmailBinding(t.Context(), d.Binding.Fence)
			if !errors.Is(err, tc.want) || script.committed != (tc.want == nil) || (err == nil && !emailcase.EqualBinding(binding, d.Binding)) {
				t.Fatalf("commit=%t err=%v", script.committed, err)
			}
			script.done()
		})
	}
}

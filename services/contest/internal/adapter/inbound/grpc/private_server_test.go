package grpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const notificationTestURI = "spiffe://astracode.test/notification"

type testStoreFunc func(context.Context, string, func(application.Tx) error) error

func (f testStoreFunc) Transact(ctx context.Context, id string, run func(application.Tx) error) error {
	return f(ctx, id, run)
}

func startTestServer(t *testing.T, serverTLS *tls.Config, store application.Store) *PrivateServer {
	t.Helper()
	authority := application.NewReminderAuthority(store, func() (string, error) {
		return "a0000000-0000-4000-8000-000000000007", nil
	})
	server, err := NewPrivateServer("127.0.0.1:0", serverTLS, notificationTestURI, authority, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Start() }()
	t.Cleanup(func() {
		server.Stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("private listener did not stop")
		}
	})
	select {
	case <-server.Ready():
	case <-time.After(3 * time.Second):
		t.Fatal("private listener did not start")
	}
	return server
}

func testClient(t *testing.T, server *PrivateServer, config *tls.Config) (*googlegrpc.ClientConn, contestv1.ReminderAuthorizationServiceClient) {
	t.Helper()
	conn, err := googlegrpc.NewClient(server.Addr().String(),
		googlegrpc.WithTransportCredentials(credentials.NewTLS(config)), googlegrpc.WithDisableRetry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, contestv1.NewReminderAuthorizationServiceClient(conn)
}

func testBinding() *contestv1.ReminderBinding {
	return &contestv1.ReminderBinding{
		ContestId: "a0000000-0000-4000-8000-000000000001", ScheduleRevision: math.MaxInt64,
		UserId: "a0000000-0000-4000-8000-000000000002", ReminderId: "a0000000-0000-4000-8000-000000000003",
		DeliveryId: "a0000000-0000-4000-8000-000000000004", AttemptId: "a0000000-0000-4000-8000-000000000005",
		Channel:      contestv1.ReminderChannel_REMINDER_CHANNEL_EMAIL,
		ReminderKind: contestv1.ReminderKind_REMINDER_KIND_THIRTY_MINUTE,
		WorkerFence:  &contestv1.WorkerFence{OwnerId: "a0000000-0000-4000-8000-000000000006", Generation: math.MaxInt64},
		StartsAt:     timestamppb.New(time.Date(2026, 12, 13, 1, 0, 0, 123456789, time.UTC)),
	}
}

func observe(w *contestv1.ReminderBinding) *contestv1.ResolveReminderAttemptRequest {
	return &contestv1.ResolveReminderAttemptRequest{Binding: w, Intent: contestv1.ResolveIntent_RESOLVE_INTENT_OBSERVE}
}

func TestPrivateReminderDeniesPeersBeforeCallingAuthority(t *testing.T) {
	serverTLS, clientTLS := privateTestTLS(t)
	_, foreignTLS := privateTestTLS(t)
	var calls atomic.Int32
	store := testStoreFunc(func(_ context.Context, _ string, _ func(application.Tx) error) error {
		calls.Add(1)
		return errors.New("private SQL diagnostic sentinel")
	})
	server := startTestServer(t, serverTLS, store)
	w := testBinding()
	for _, tc := range []struct {
		name      string
		transport *tls.Config
		code      codes.Code
	}{
		{"same CA wrong URI", clientTLS(notificationTestURI + "-other"), codes.PermissionDenied},
		{"missing certificate", clientTLS(""), codes.Unavailable},
		{"foreign CA", foreignTLS(notificationTestURI), codes.Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, client := testClient(t, server, tc.transport)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", w.UserId, "x-workload-identity", notificationTestURI)
			_, authorizeErr := client.AuthorizeReminderAttempt(ctx, &contestv1.AuthorizeReminderAttemptRequest{Binding: w})
			_, resolveErr := client.ResolveReminderAttempt(ctx, observe(w))
			_, reportErr := client.RecordReminderAttemptOutcome(ctx, &contestv1.RecordReminderAttemptOutcomeRequest{Binding: w})
			for _, err := range []error{authorizeErr, resolveErr, reportErr} {
				if status.Code(err) != tc.code {
					t.Fatalf("got %v, want %s", err, tc.code)
				}
			}
		})
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("denied peers reached authority store %d times", got)
	}

	conn, client := testClient(t, server, clientTLS(notificationTestURI))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := conn.Invoke(ctx, "/contest.v1.ReminderAuthorizationService/OtherMethod", observe(w), new(contestv1.ReminderAttemptState)); status.Code(err) != codes.Unimplemented {
		t.Fatalf("unexpected extra method response: %v", err)
	}
	if _, err := client.ResolveReminderAttempt(ctx, observe(nil)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing binding: %v", err)
	}
	if _, err := client.ResolveReminderAttempt(ctx, &contestv1.ResolveReminderAttemptRequest{Binding: w, Intent: 99}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unknown resolve mode: %v", err)
	}
	oversize := testBinding()
	oversize.WorkerFence.OwnerId = strings.Repeat("x", privateMaxMessageBytes)
	if _, err := client.ResolveReminderAttempt(ctx, observe(oversize)); status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("oversize request: %v", err)
	}
	if calls.Load() != 0 {
		t.Fatal("invalid or unregistered RPC reached authority")
	}
	_, err := client.ResolveReminderAttempt(ctx, observe(w))
	if status.Code(err) != codes.Unavailable || strings.Contains(err.Error(), "sentinel") || calls.Load() != 1 {
		t.Fatalf("verified call error or invocation count: %v / %d", err, calls.Load())
	}
}

func TestPrivateReminderDeadlineAndAdmission(t *testing.T) {
	serverTLS, clientTLS := privateTestTLS(t)
	admitted := make(chan time.Duration, 3)
	store := testStoreFunc(func(ctx context.Context, _ string, _ func(application.Tx) error) error {
		deadline, _ := ctx.Deadline()
		admitted <- time.Until(deadline)
		<-ctx.Done()
		return ctx.Err()
	})
	server := startTestServer(t, serverTLS, store)
	_, client := testClient(t, server, clientTLS(notificationTestURI))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range 2 {
		go func() { _, _ = client.ResolveReminderAttempt(ctx, observe(testBinding())) }()
	}
	for range 2 {
		select {
		case remaining := <-admitted:
			if remaining <= 0 || remaining > privateRPCTimeout {
				t.Fatalf("unexpected server deadline: %v", remaining)
			}
		case <-ctx.Done():
			t.Fatal("call did not enter authority")
		}
	}
	if _, err := client.ResolveReminderAttempt(ctx, observe(testBinding())); status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("expected bounded admission rejection, got %v", err)
	}
	cancel()

	// A fresh listener avoids racing the first listener's cancellation drain.
	shortServer := startTestServer(t, serverTLS, store)
	_, shortClient := testClient(t, shortServer, clientTLS(notificationTestURI))
	short, stop := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer stop()
	if _, err := shortClient.ResolveReminderAttempt(short, observe(testBinding())); status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("earlier client deadline: %v", err)
	}
	select {
	case remaining := <-admitted:
		if remaining <= 0 || remaining > 500*time.Millisecond {
			t.Fatalf("client deadline was extended: %v", remaining)
		}
	default:
		t.Fatal("earlier-deadline call did not enter authority")
	}
}

type reminderTestTx struct {
	application.Tx
	schedule domain.Schedule
	binding  domain.Binding
	attempt  *domain.Attempt
	slot     *domain.Slot
	now      time.Time
	pending  bool
}

func (t *reminderTestTx) Now() (time.Time, error)                 { return t.now, nil }
func (t *reminderTestTx) Attempt(string) (*domain.Attempt, error) { return t.attempt, nil }
func (t *reminderTestTx) Contest() (*domain.Contest, error) {
	contest := &domain.Contest{ID: t.binding.ContestID, CurrentRevision: t.schedule.Revision}
	if t.pending {
		contest.Pending = &domain.Intent{Schedule: t.schedule}
	}
	return contest, nil
}
func (t *reminderTestTx) Schedule(int64) (*domain.Schedule, error) { return &t.schedule, nil }
func (t *reminderTestTx) Registration(user string) (*domain.Registration, error) {
	return &domain.Registration{ID: "a0000000-0000-4000-8000-000000000008", UserID: user}, nil
}
func (t *reminderTestTx) Reminder(revision int64, user string) (*domain.Reminder, error) {
	return &domain.Reminder{ID: t.binding.ReminderID, ContestID: t.binding.ContestID, Revision: revision, UserID: user}, nil
}
func (t *reminderTestTx) Slot(string, domain.Channel) (*domain.Slot, error) { return t.slot, nil }
func (t *reminderTestTx) SaveSlot(_ string, _ domain.Channel, slot domain.Slot) error {
	t.slot = &slot
	return nil
}
func (t *reminderTestTx) AppendDecision(b domain.Binding, d domain.Decision) error {
	t.attempt = &domain.Attempt{Binding: b, Decision: d}
	return nil
}
func (t *reminderTestTx) AppendOutcome(_ string, out domain.Outcome) error {
	t.attempt.Outcome = &out
	return nil
}

func TestPrivateReminderGrantSealOutcomeAndRecovery(t *testing.T) {
	for _, channel := range []contestv1.ReminderChannel{
		contestv1.ReminderChannel_REMINDER_CHANNEL_EMAIL,
		contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP,
	} {
		t.Run(channel.String(), func(t *testing.T) {
			serverTLS, clientTLS := privateTestTLS(t)
			w := testBinding()
			w.Channel = channel
			b, err := decodeBinding(w)
			if err != nil {
				t.Fatal(err)
			}
			now := b.StartsAt.Add(-10 * time.Second)
			tx := &reminderTestTx{binding: b, schedule: domain.Schedule{Revision: b.Revision, StartsAt: b.StartsAt}, now: now, pending: true}
			var mu sync.Mutex
			store := testStoreFunc(func(_ context.Context, _ string, fn func(application.Tx) error) error {
				mu.Lock()
				defer mu.Unlock()
				return fn(tx)
			})
			server := startTestServer(t, serverTLS, store)
			_, client := testClient(t, server, clientTLS(notificationTestURI))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			unknown, err := client.ResolveReminderAttempt(ctx, observe(w))
			if err != nil || !proto.Equal(unknown.GetDecision().GetBinding(), w) ||
				unknown.Decision.Decision != contestv1.ReminderDecisionClass_REMINDER_DECISION_UNKNOWN ||
				unknown.Decision.Category != contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RECOVERY_UNKNOWN ||
				unknown.Decision.DecisionRevision != 0 || unknown.Decision.ObservedAt != nil ||
				unknown.Decision.RetryAfter != nil || unknown.Decision.Grant != nil || unknown.Outcome != nil {
				t.Fatalf("invalid unknown evidence: %v / %v", unknown, err)
			}
			request := &contestv1.AuthorizeReminderAttemptRequest{Binding: w}
			deferred, err := client.AuthorizeReminderAttempt(ctx, request)
			if err != nil || deferred.GetDecision().GetCategory() != contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SCHEDULE_UNCONFIRMED ||
				!deferred.Decision.RetryAfter.AsTime().Equal(now.Add(time.Second)) {
				t.Fatalf("invalid deferred evidence: %v / %v", deferred, err)
			}
			mu.Lock()
			tx.pending = false
			mu.Unlock()
			granted, err := client.AuthorizeReminderAttempt(ctx, request)
			grant := granted.GetDecision().GetGrant()
			if err != nil || grant == nil || !proto.Equal(granted.Decision.Binding, w) ||
				granted.Decision.DecisionRevision != 2 || !grant.AuthorizedAt.AsTime().Equal(now) ||
				!proto.Equal(grant.StartsAt, w.StartsAt) || !proto.Equal(grant.NotAfter, w.StartsAt) {
				t.Fatalf("invalid grant: %v / %v", granted, err)
			}
			seal := &contestv1.ResolveReminderAttemptRequest{Binding: w, Intent: contestv1.ResolveIntent_RESOLVE_INTENT_SEAL_NO_GRANT}
			got, err := client.ResolveReminderAttempt(ctx, seal)
			if err != nil || !proto.Equal(got, granted) {
				t.Fatalf("seal changed winning grant: %v / %v", got, err)
			}
			mu.Lock()
			tx.now = b.StartsAt.Add(time.Minute)
			tx.schedule.Revision--
			mu.Unlock()
			outcome := contestv1.ReminderOutcome_REMINDER_OUTCOME_RELAY_ACCEPTED
			if channel == contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP {
				outcome = contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_COMMITTED
			}
			report := &contestv1.RecordReminderAttemptOutcomeRequest{
				Binding: w, AuthorizationId: grant.AuthorizationId, Outcome: outcome,
				EvidenceId: "a0000000-0000-4000-8000-000000000009", RecordedAt: timestamppb.New(now.Add(time.Nanosecond)),
			}
			saved, err := client.RecordReminderAttemptOutcome(ctx, report)
			out := saved.GetState().GetOutcome()
			if err != nil || out == nil || out.Outcome != outcome || out.EvidenceId != report.EvidenceId || out.AuthorizationId != grant.AuthorizationId ||
				out.OutcomeRevision != 1 || saved.State.Decision.DecisionRevision != 2 || !proto.Equal(out.Binding, w) ||
				!proto.Equal(out.NotificationRecordedAt, report.RecordedAt) || !out.CommittedAt.AsTime().Equal(b.StartsAt.Add(time.Minute)) {
				t.Fatalf("invalid outcome: %v / %v", saved, err)
			}
			replay, err := client.RecordReminderAttemptOutcome(ctx, report)
			if err != nil || !proto.Equal(replay, saved) {
				t.Fatalf("outcome replay changed authority: %v / %v", replay, err)
			}
			recovered, err := client.ResolveReminderAttempt(ctx, observe(w))
			if err != nil || !proto.Equal(recovered, saved.State) {
				t.Fatalf("historical recovery changed authority: %v / %v", recovered, err)
			}
			changed := proto.CloneOf(w)
			changed.StartsAt.Nanos++
			if _, err := client.ResolveReminderAttempt(ctx, observe(changed)); status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("changing the immutable start by 1ns: %v", err)
			}
			changedReport := proto.CloneOf(report)
			changedReport.RecordedAt.Nanos++
			if _, err := client.RecordReminderAttemptOutcome(ctx, changedReport); status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("changing recorded evidence by 1ns: %v", err)
			}
		})
	}
}

func privateTestTLS(t *testing.T) (*tls.Config, func(string) *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	issue := func(identity string, server bool) tls.Certificate {
		t.Helper()
		leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		if server {
			leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
			leaf.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		} else {
			uri, err := url.Parse(identity)
			if err != nil {
				t.Fatal(err)
			}
			leaf.URIs = []*url.URL{uri}
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: leafKey}
	}
	server := &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Certificates: []tls.Certificate{issue("", true)}}
	return server, func(identity string) *tls.Config {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "127.0.0.1"}
		if identity != "" {
			cfg.Certificates = []tls.Certificate{issue(identity, false)}
		}
		return cfg
	}
}

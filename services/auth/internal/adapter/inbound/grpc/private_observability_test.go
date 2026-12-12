package grpc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/metrics"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestPrivateReviewSharedObservability(t *testing.T) {
	for _, name := range []string{"success", "source_unavailable", "invalid_metadata"} {
		t.Run(name, func(t *testing.T) {
			transport, clientTLS := privateTestTLS(t)
			core, records := observer.New(zap.InfoLevel)
			log := zap.New(core)
			registry := metrics.New("auth-service")
			type correlation struct{ id, source string }
			observed := make(chan correlation, 1)
			const privateDiagnostic = "private-account-diagnostic@example.invalid"
			review := privateReviewHandler(t, func(ctx context.Context, _ uuid.UUID) (accountstate.Current, time.Time, error) {
				id, source := requestctx.Correlation(ctx)
				observed <- correlation{id, source}
				if name == "source_unavailable" {
					return accountstate.Current{}, time.Time{}, errors.New(privateDiagnostic)
				}
				return accountstate.Current{Known: true, Active: true}, time.Now().UTC(), nil
			})
			server, err := NewPrivateServerWithObservability("127.0.0.1:0", transport, nil, nil, log, registry, review)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- server.Start() }()
			t.Cleanup(func() {
				server.Stop()
				if err := <-done; err != nil {
					t.Error(err)
				}
			})
			conn, err := googlegrpc.NewClient(server.listener.Addr().String(), googlegrpc.WithTransportCredentials(credentials.NewTLS(clientTLS(privateProblemIdentity))))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			id := uuid.NewString()
			wantSource := "propagated"
			if name == "invalid_metadata" {
				id = privateDiagnostic
				wantSource = "internal_generated"
			}
			ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-request-id", id))
			request := privateReviewRequest()
			response, err := authv1.NewReviewAccountServiceClient(conn).ObserveAccount(ctx, request)
			want := codes.OK
			if name == "source_unavailable" {
				want = codes.Unavailable
			}
			if status.Code(err) != want {
				t.Fatalf("RPC code=%s want=%s", status.Code(err), want)
			}
			if want == codes.OK && (response.GetOriginalRequest().GetRequestId() != request.GetRequestId() || !response.GetEligible()) {
				t.Fatal("observability changed business result/binding")
			}
			var got correlation
			select {
			case got = <-observed:
			case <-ctx.Done():
				t.Fatal("missing owning observation")
			}
			if !requestctx.ValidCorrelation(got.id) || got.source != wantSource || (name != "invalid_metadata" && got.id != id) {
				t.Fatal("shared canonical transport correlation did not reach usecase")
			}
			if records.Len() != 1 {
				t.Fatal("configured logger did not record RPC completion")
			}
			record := records.All()[0]
			fields := record.ContextMap()
			if fields["event"] != "grpc.request.completed" || fields["correlation_id"] != got.id || fields["grpc_code"] != want.String() {
				t.Fatal("missing shared completion metadata")
			}
			raw, _ := json.Marshal(fields)
			for _, secret := range []string{privateDiagnostic, request.GetAuthorId(), request.GetReviewId(), request.GetRevisionId(), request.GetRequestId()} {
				if strings.Contains(string(raw), secret) {
					t.Fatal("private payload/source leaked through completion logging")
				}
			}
			families, err := registry.Registry.Gather()
			if err != nil {
				t.Fatal(err)
			}
			count := 0.0
			for _, family := range families {
				if family.GetName() == "astra_grpc_requests_total" {
					for _, metric := range family.Metric {
						count += metric.GetCounter().GetValue()
					}
				}
			}
			if count != 1 {
				t.Fatal("shared RPC metric missing or duplicated")
			}
		})
	}
}

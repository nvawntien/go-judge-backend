package main

import (
	"context"
	"errors"
	shared "go-judge-system/pkg/grpc"
	authpb "go-judge-system/pkg/pb/auth/v1"
	contestpb "go-judge-system/pkg/pb/contest/v1"
	inbound "go-judge-system/services/problem/internal/adapter/inbound/grpc"
	accounts "go-judge-system/services/problem/internal/adapter/outbound/auth"
	private "go-judge-system/services/problem/internal/adapter/outbound/grpc"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/usecase/contestreservation"
	"google.golang.org/grpc"
	"os"
	"time"
)

func (s *problemServer) withReservations(ctx context.Context, run func(context.Context) error) error {
	addr := os.Getenv("PROBLEM_RESERVATION_LISTEN")
	if addr == "" {
		return run(ctx)
	}
	dir, caller := os.Getenv("PROBLEM_RESERVATION_TLS_DIR"), os.Getenv("PROBLEM_RESERVATION_CALLER_URI")
	if dir == "" || caller == "" {
		return errors.New("reservation trust is required")
	}
	cfg, err := shared.WorkloadTLS(dir, true)
	if err != nil {
		return err
	}
	pool, err := s.primary.DB()
	if err != nil {
		return err
	}
	if endpoint := os.Getenv("PROBLEM_STATEMENT_CONTEST"); endpoint != "" {
		contest, err := shared.DialWorkload(endpoint, dir)
		if err != nil {
			return err
		}
		defer contest.Close()
		if address := os.Getenv("PROBLEM_METADATA_LISTEN"); address != "" {
			reader := contestreservation.NewSubmissionMetadata(postgres.NewContestReservationRepository(pool), private.AdmissionVerifier{Client: contestpb.NewAdmissionAuthorityClient(contest)})
			stop, err := shared.ServeWorkload(address, dir, map[string]string{contestpb.ReservedProblem_Metadata_FullMethodName: os.Getenv("PROBLEM_SUBMISSION_URI")}, func(reg grpc.ServiceRegistrar) {
				contestpb.RegisterReservedProblemServer(reg, &inbound.ReservedProblem{Reader: reader})
			})
			if err != nil {
				return err
			}
			defer stop()
		}
		auth, err := shared.DialWorkload(os.Getenv("PROBLEM_STATEMENT_AUTH"), dir)
		if err != nil {
			return err
		}
		defer auth.Close()
		if err = s.app.ConfigureContestStatements(pool, private.Statements{Client: contestpb.NewStatementAuthorityClient(contest)}, accounts.NewCurrentStatementAccount(authpb.NewPublicUserServiceClient(auth))); err != nil {
			return err
		}
	}
	listener := inbound.NewReservationServer(addr, caller, cfg, contestreservation.New(postgres.NewContestReservationRepository(pool)))
	child, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- listener.Start(); stop() }()
	err = run(child)
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(err, listener.Shutdown(shutdown), <-done)
}

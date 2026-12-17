package container

import (
	"context"
	"errors"
	"os"
	"time"

	shared "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/workers/judge/internal/adapter/outbound/problem"
	usecase "go-judge-system/workers/judge/internal/application/usecase/judge"
)

func (a *App) startReferences(parent context.Context) (func(), error) {
	switch os.Getenv("CODING_REFERENCE_ENABLED") {
	case "", "false":
		return func() {}, nil
	case "true":
	default:
		return nil, errors.New("invalid reference profile")
	}
	addr := os.Getenv("REFERENCE_PROBLEM_ADDRESS")
	if addr == "" {
		return nil, errors.New("private reference address required")
	}
	conn, err := shared.DialWorkload(addr, os.Getenv("REFERENCE_JUDGE_TLS_DIR"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	authority := problem.References{Client: pb.NewReferenceExecutionClient(conn)}
	runner := usecase.NewReferences(authority, a.OfficialLoader, a.SandboxExecutor, a.JobConsumer.SharedPool())
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := runner.ProcessOne(ctx); err != nil && ctx.Err() == nil {
					a.Logger.Warn("reference check unresolved")
				}
			}
		}
	}()
	return func() { cancel(); conn.Close(); <-done }, nil
}

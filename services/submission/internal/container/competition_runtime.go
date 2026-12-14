package container

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	shared "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/outbox/kafkasender"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/pkg/practicehistory"
	in "go-judge-system/services/submission/internal/adapter/inbound/grpc"
	"go-judge-system/services/submission/internal/adapter/outbound/competition"
	"go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"google.golang.org/grpc"
)

// WithParticipationPorts retains the Wire-owned practice path and SSE hub.
func WithParticipationPorts(app *App, practice user.CreateSubmissionUseCase, hub outbound.SubmissionEventHub, problems outbound.ProblemReader, cooldown outbound.SubmissionCooldown) *Runtime {
	return &Runtime{App: app, practice: practice, hub: hub, problems: problems, cooldown: cooldown}
}

type Runtime struct {
	problems outbound.ProblemReader
	cooldown outbound.SubmissionCooldown
	*App
	practice user.CreateSubmissionUseCase
	hub      outbound.SubmissionEventHub
}

func (r *Runtime) Run() error {
	dir := os.Getenv("SUBMISSION_CONTEST_TLS_DIR")
	if tlsDir := os.Getenv("LEARNING_PRACTICE_TLS_DIR"); tlsDir != "" {
		if dir != "" {
			return errors.New("independent practice and contest profiles overlap")
		}
		graph, err := r.ConfigurePracticeCredit(PracticeCreditDependencies{Problems: r.problems, Cooldown: r.cooldown, EventHub: r.hub, Metrics: r.registry})
		if err != nil {
			return err
		}
		stop, err := practicehistory.Serve(os.Getenv("LEARNING_HISTORY_LISTEN"), tlsDir, os.Getenv("LEARNING_HISTORY_CALLER_URI"), graph.History.ReadQualifiedPracticeFacts)
		if err != nil {
			return err
		}
		defer stop()
		runner, closeSender, err := kafkasender.ProcessRunner(graph.JudgedStore, r.Config.Kafka, "--contest-judged-sender")
		if err != nil {
			return err
		}
		defer closeSender()
		r.judgedRelay = runner.Run
		return r.App.Run()
	}
	if dir == "" {
		return r.App.Run()
	}
	contest, err := shared.DialWorkload(os.Getenv("SUBMISSION_CONTEST_ADDRESS"), dir)
	if err != nil {
		return err
	}
	defer contest.Close()
	problem, err := shared.DialWorkload(os.Getenv("SUBMISSION_RESERVED_PROBLEM_ADDRESS"), dir)
	if err != nil {
		return err
	}
	defer problem.Close()
	clients := competition.Clients{Contest: pb.NewAdmissionAuthorityClient(contest), Problem: pb.NewReservedProblemClient(problem)}
	graph, err := r.ConfigureContestParticipation(ContestParticipationDependencies{Practice: r.practice, Admission: clients, Problems: clients, ContestJobTopic: os.Getenv("KAFKA_CONTEST_JOB_TOPIC"), Metrics: r.registry, EventHub: r.hub})
	if err != nil {
		return err
	}
	stop, err := shared.ServeWorkload(os.Getenv("SUBMISSION_SNAPSHOT_LISTEN"), dir, map[string]string{pb.SubmissionAuthority_Snapshot_FullMethodName: os.Getenv("SUBMISSION_CONTEST_URI")}, func(reg grpc.ServiceRegistrar) {
		pb.RegisterSubmissionAuthorityServer(reg, &in.Snapshots{Live: graph.Operations, Final: graph.Finalization})
	})
	if err != nil {
		return err
	}
	defer stop()
	path, err := os.Executable()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(kafkasender.Profile{Brokers: strings.Split(r.Config.Kafka.Brokers, ","), TLS: r.Config.Kafka.TLS})
	if err != nil {
		return err
	}
	policy := outbox.DefaultPolicy()
	sender, err := outbox.NewProcessSender(outbox.ProcessConfig{Path: path, Args: []string{"--contest-judged-sender"}, Capacity: policy.Capacity, MaxFrame: 1 << 20, Deadline: policy.SendTimeout, Cleanup: policy.CleanupTimeout, Configuration: raw})
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		sender.Close(ctx)
	}()
	runner, err := outbox.NewRunner(graph.JudgedStore, sender, outbox.WallClock{}, policy, uuid.NewString())
	if err != nil {
		return err
	}
	r.judgedRelay = runner.Run
	return r.App.Run()
}
func ServeJudgedSender() error { return kafkasender.Serve() }

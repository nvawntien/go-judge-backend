package container

import (
	"errors"
	"os"

	shared "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/outbox/kafkasender"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/pkg/practicehistory"
	in "go-judge-system/services/submission/internal/adapter/inbound/grpc"
	"go-judge-system/services/submission/internal/adapter/outbound/competition"
	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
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
	tlsDir := os.Getenv("LEARNING_PRACTICE_TLS_DIR")
	if tlsDir != "" && dir == "" {
		graph, err := r.ConfigurePracticeCredit(PracticeCreditDependencies{Problems: r.problems, Cooldown: r.cooldown, EventHub: r.hub, Metrics: r.registry})
		if err != nil {
			return err
		}
		stop, err := serveHistory(tlsDir, graph.History)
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
	deps := ContestParticipationDependencies{Practice: r.practice, Admission: clients, Problems: clients, ContestJobTopic: os.Getenv("KAFKA_CONTEST_JOB_TOPIC"), Metrics: r.registry, EventHub: r.hub}
	if tlsDir != "" {
		deps.Evidence = &PracticeEvidence{Problems: r.problems, Cooldown: r.cooldown}
	}
	graph, err := r.ConfigureContestParticipation(deps)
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
	if tlsDir != "" {
		if graph.History == nil {
			return errors.New("practice history unavailable")
		}
		stopHistory, err := serveHistory(tlsDir, graph.History)
		if err != nil {
			return err
		}
		defer stopHistory()
	}
	runner, closeSender, err := kafkasender.ProcessRunner(graph.JudgedStore, r.Config.Kafka, "--contest-judged-sender")
	if err != nil {
		return err
	}
	defer closeSender()
	r.judgedRelay = runner.Run
	return r.App.Run()
}
func ServeJudgedSender() error { return kafkasender.Serve() }

func serveHistory(dir string, h *postgres.PracticeHistory) (func(), error) {
	if h == nil {
		return nil, errors.New("practice history unavailable")
	}
	addr, caller := os.Getenv("LEARNING_HISTORY_LISTEN"), os.Getenv("LEARNING_HISTORY_CALLER_URI")
	switch os.Getenv("LEARNING_CONTEST_ACTIVITY_ENABLED") {
	case "", "false":
		return practicehistory.Serve(addr, dir, caller, h.ReadQualifiedPracticeFacts)
	case "true":
		return practicehistory.ServeSubmission(addr, dir, caller, h.ReadQualifiedPracticeFacts, h.ReadContestActivity)
	default:
		return nil, errors.New("invalid Learning activity setting")
	}
}

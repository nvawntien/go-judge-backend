package container

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	shared "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/outbox"
	pb "go-judge-system/pkg/pb/contest/v1"
	in "go-judge-system/services/submission/internal/adapter/inbound/grpc"
	"go-judge-system/services/submission/internal/adapter/outbound/competition"
	"go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"google.golang.org/grpc"
)

// WithParticipationPorts retains the Wire-owned practice path and SSE hub.
func WithParticipationPorts(app *App, practice user.CreateSubmissionUseCase, hub outbound.SubmissionEventHub) *Runtime {
	return &Runtime{App: app, practice: practice, hub: hub}
}

type Runtime struct {
	*App
	practice user.CreateSubmissionUseCase
	hub      outbound.SubmissionEventHub
}

func (r *Runtime) Run() error {
	dir := os.Getenv("SUBMISSION_CONTEST_TLS_DIR")
	if dir == "" {
		return r.App.Run()
	}
	if r.Config.Kafka.TLS.Enabled {
		return errors.New("local competition profile requires local Kafka")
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
	raw, err := json.Marshal(strings.Split(r.Config.Kafka.Brokers, ","))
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
func ServeJudgedSender() error {
	return outbox.ServeSender(os.Stdin, os.Stdout, 1<<20, func(raw json.RawMessage) (outbox.Transport, error) {
		var brokers []string
		if json.Unmarshal(raw, &brokers) != nil || len(brokers) == 0 {
			return nil, outbox.ErrInvalid
		}
		c := sarama.NewConfig()
		c.Net.DialTimeout = 5 * time.Second
		c.Net.ReadTimeout = 10 * time.Second
		c.Net.WriteTimeout = 10 * time.Second
		c.Producer.Timeout = 10 * time.Second
		return outbox.NewSaramaTransport(brokers, c)
	})
}

package container

import (
	"context"
	"database/sql"
	"errors"
	"sync"

	"go-judge-system/pkg/config"
	rpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/kafka"
	"go-judge-system/pkg/outbox/kafkasender"
	"go-judge-system/pkg/practicehistory"
	"go-judge-system/services/learning/internal/adapter/inbound/practice"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/learning/internal/application/usecase/learning"
	"golang.org/x/sync/errgroup"
)

func runPractice(ctx context.Context, c ProcessConfig, db *sql.DB, warm chan struct{}) error {
	repo, err := postgres.NewCreditStore(db)
	if err != nil {
		return err
	}
	store, err := postgres.CompletionPublications(db)
	if err != nil {
		return err
	}
	cfg := config.KafkaConfig{Brokers: c.Brokers, ConsumerGroup: "learning-practice-v1"}
	relay, stop, err := kafkasender.ProcessRunner(store, cfg, "--learning-sender")
	if err != nil {
		return err
	}
	defer stop()
	owners := map[string]practice.ReadPage{}
	for topic, addr := range map[string]string{practice.SubmissionTopic: c.Submission, practice.QuizTopic: c.Quiz} {
		conn, err := rpc.DialWorkload(addr, c.PracticeTLS)
		if err != nil {
			return err
		}
		defer conn.Close()
		owners[topic] = practicehistory.Client(conn)
	}
	group, err := kafka.NewConsumerGroup(cfg, c.Server.Logger)
	if err != nil {
		return err
	}
	defer group.Close()
	var once sync.Once
	consumer := practice.Verified{Owners: owners, Projection: learning.NewPracticeProjection(repo), Ready: func() { once.Do(func() { close(warm) }) }}
	g, work := errgroup.WithContext(ctx)
	g.Go(func() error { return relay.Run(work) })
	g.Go(func() error {
		select {
		case <-work.Done():
			return nil
		case <-group.Errors():
			return errors.New("practice consumer interrupted")
		}
	})
	g.Go(func() error {
		for work.Err() == nil {
			if err := group.Consume(work, []string{practice.SubmissionTopic, practice.QuizTopic}, consumer); err != nil {
				return err
			}
		}
		return nil
	})
	return g.Wait()
}

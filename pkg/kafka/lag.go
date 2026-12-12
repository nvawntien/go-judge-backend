package kafka

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/metrics"
)

// CommittedLag treats missing/uninitialized/ahead-of-log offsets as unknown.
// There is deliberately no commit/reset/consume operation in this calculation.
func CommittedLag(partitions []int32, newest, committed map[int32]int64) (float64, error) {
	if len(partitions) == 0 {
		return 0, errors.New("no partition observation")
	}
	var total int64
	seen := map[int32]bool{}
	for _, partition := range partitions {
		head, headOK := newest[partition]
		offset, offsetOK := committed[partition]
		if seen[partition] || !headOK || !offsetOK || head < 0 || offset < 0 || offset > head {
			return 0, errors.New("unknown committed offset")
		}
		seen[partition] = true
		delta := head - offset
		if delta > math.MaxInt64-total {
			return 0, errors.New("lag overflow")
		}
		total += delta
	}
	return float64(total), nil
}

// ReadOwnLag uses a separate read-only Sarama connection inside the owning
// consumer process. It does not join the group or create an offset manager.
func ReadOwnLag(ctx context.Context, cfg config.KafkaConfig, topic string) (metrics.Sample, error) {
	if topic != "judge.submission.jobs" && topic != "judge.submission.results" {
		return metrics.Sample{}, errors.New("unsupported observation topic")
	}
	if cfg.ConsumerGroup == "" || ctx.Err() != nil {
		return metrics.Sample{}, errors.New("consumer group unavailable")
	}
	options := newBaseSaramaConfig()
	options.Metadata.Retry.Max = 0
	options.Metadata.AllowAutoTopicCreation = false
	options.Net.DialTimeout = time.Second
	options.Net.ReadTimeout = time.Second
	options.Net.WriteTimeout = time.Second
	options.Admin.Timeout = time.Second
	if err := ConfigureTransport(options, cfg); err != nil {
		return metrics.Sample{}, err
	}
	client, err := sarama.NewClient(parseBrokers(cfg.Brokers), options)
	if err != nil {
		return metrics.Sample{}, err
	}
	defer client.Close()
	// Closing the observation connection interrupts bounded broker I/O when
	// its five-second parent observation is cancelled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			client.Close()
		case <-done:
		}
	}()
	admin, err := sarama.NewClusterAdminFromClient(client)
	if err != nil {
		return metrics.Sample{}, err
	}
	partitions, err := client.Partitions(topic)
	if err != nil {
		return metrics.Sample{}, err
	}
	response, err := admin.ListConsumerGroupOffsets(cfg.ConsumerGroup, map[string][]int32{topic: partitions})
	if err != nil {
		return metrics.Sample{}, err
	}
	if response.Err != sarama.ErrNoError {
		return metrics.Sample{}, response.Err
	}
	newest, committed := map[int32]int64{}, map[int32]int64{}
	for _, partition := range partitions {
		if ctx.Err() != nil {
			return metrics.Sample{}, ctx.Err()
		}
		block := response.GetBlock(topic, partition)
		if block == nil || block.Err != sarama.ErrNoError {
			return metrics.Sample{}, errors.New("offset unavailable")
		}
		committed[partition] = block.Offset
		newest[partition], err = client.GetOffset(topic, partition, sarama.OffsetNewest)
		if err != nil {
			return metrics.Sample{}, err
		}
	}
	lag, err := CommittedLag(partitions, newest, committed)
	if err != nil {
		return metrics.Sample{}, err
	}
	return metrics.Sample{Lag: lag, Group: cfg.ConsumerGroup, Topic: topic}, ctx.Err()
}

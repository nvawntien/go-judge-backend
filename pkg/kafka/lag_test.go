package kafka

import (
	"context"
	"testing"

	"go-judge-system/pkg/config"
)

func TestReadOnlyCommittedLagUnknownOffsets(t *testing.T) {
	for _, test := range []struct {
		name         string
		head, offset map[int32]int64
		want         float64
		valid        bool
	}{
		{"zero", map[int32]int64{0: 4}, map[int32]int64{0: 4}, 0, true},
		{"positive", map[int32]int64{0: 9}, map[int32]int64{0: 4}, 5, true},
		{"missing", map[int32]int64{0: 9}, map[int32]int64{}, 0, false},
		{"uninitialized", map[int32]int64{0: 9}, map[int32]int64{0: -1}, 0, false},
		{"invalid high water", map[int32]int64{0: -1}, map[int32]int64{0: 0}, 0, false},
		{"ahead", map[int32]int64{0: 2}, map[int32]int64{0: 4}, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := CommittedLag([]int32{0}, test.head, test.offset)
			if (err == nil) != test.valid || got != test.want {
				t.Fatal(got, err)
			}
		})
	}
}

func TestReadOwnLagValidatesTransportBeforeConnecting(t *testing.T) {
	cfg := config.KafkaConfig{
		Brokers: "invalid-endpoint", ConsumerGroup: "judge-worker-v1",
		TLS: config.KafkaTLSConfig{CAFile: "unexpected-ca.pem"},
	}
	want := ConfigureTransport(newBaseSaramaConfig(), cfg)
	if want == nil {
		t.Fatal("expected a transport configuration error")
	}
	if _, err := ReadOwnLag(context.Background(), cfg, "judge.submission.jobs"); err == nil || err.Error() != want.Error() {
		t.Fatalf("lag read returned %v, want %v", err, want)
	}
}

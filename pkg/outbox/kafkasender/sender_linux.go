// Package kafkasender loads the same broker trust profile in isolated
// outbox children as in the owning service. Only file references cross IPC.
package kafkasender

import (
	"encoding/json"
	"os"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/kafka"
	"go-judge-system/pkg/outbox"
)

type Profile struct {
	Brokers []string
	TLS     config.KafkaTLSConfig
}

func Serve() error {
	return outbox.ServeSender(os.Stdin, os.Stdout, 1<<20, transport)
}
func transport(raw json.RawMessage) (outbox.Transport, error) {
	var p Profile
	if json.Unmarshal(raw, &p) != nil || len(p.Brokers) == 0 {
		return nil, outbox.ErrInvalid
	}
	c := sarama.NewConfig()
	if err := kafka.ConfigureTransport(c, config.KafkaConfig{TLS: p.TLS}); err != nil {
		return nil, err
	}
	c.Net.DialTimeout = 5 * time.Second
	c.Net.ReadTimeout = 10 * time.Second
	c.Net.WriteTimeout = 10 * time.Second
	c.Producer.Timeout = 10 * time.Second
	return outbox.NewSaramaTransport(p.Brokers, c)
}

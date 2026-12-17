package kafkasender

import "testing"

func TestRefuseIncompleteTrustProfile(t *testing.T) {
	for _, cfg := range []string{`["broker:9092"]`, `{"Brokers":["broker:9092"],"TLS":{"Enabled":true}}`, `{"Brokers":["broker:9092"],"TLS":{"CAFile":"partial"}}`} {
		if _, err := transport([]byte(cfg)); err == nil {
			t.Fatal("invalid profile reached broker")
		}
	}
}

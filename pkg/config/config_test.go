package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadConfigDecodesJudgeTestcaseCache(t *testing.T) {
	dir := t.TempDir()
	contents := []byte(`testcase_cache:
  enabled: true
  max_bytes: 25165824
  max_entries: 256
  idle_ttl: 10m
  cleanup_interval: 30s
`)
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), contents, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	got := cfg.TestcaseCache
	if !got.Enabled || got.MaxBytes != 25_165_824 || got.MaxEntries != 256 || got.IdleTTL != 10*time.Minute || got.CleanupInterval != 30*time.Second {
		t.Fatalf("decoded testcase cache config = %#v", got)
	}
}

func TestLoadConfigMissingTestcaseCacheIsDisabled(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("server:\n  grpc_port: 9094\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.TestcaseCache.Enabled {
		t.Fatalf("missing testcase_cache decoded as enabled: %#v", cfg.TestcaseCache)
	}
}

func TestLoadConfigKafkaTLSDefaultsPreserveLegacyConfig(t *testing.T) {
	clearKafkaTLSEnv(t)
	dir := t.TempDir()
	contents := []byte(`kafka:
  brokers: kafka:9092
  job_topic: judge.submission.jobs
  result_topic: judge.submission.results
  dlt_topic: judge.submission.jobs.dlt
  consumer_group: submission-service-v1
`)
	writeConfig(t, dir, contents)
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if got := cfg.Kafka; got.Brokers != "kafka:9092" || got.JobTopic != "judge.submission.jobs" || got.ResultTopic != "judge.submission.results" || got.DLTTopic != "judge.submission.jobs.dlt" || got.ConsumerGroup != "submission-service-v1" || got.TLS != (KafkaTLSConfig{}) {
		t.Fatalf("decoded Kafka config = %#v", got)
	}
}

func TestLoadKafkaBrokersWithoutKafkaSection(t *testing.T) {
	clearKafkaTLSEnv(t)
	dir := t.TempDir()
	writeConfig(t, dir, []byte("server:\n  name: problem-service\n"))
	for _, address := range []string{"", "kafka.astracode-app.svc:9092"} {
		t.Setenv("KAFKA_BROKERS", address)
		cfg, err := LoadConfig(dir)
		if err != nil || cfg.Kafka.Brokers != address || cfg.Kafka.TLS.Enabled {
			t.Fatal("broker address must follow the environment independently of TLS selection")
		}
	}
}

func TestLoadConfigKafkaTLSFromEnvironmentWithoutYAMLKeys(t *testing.T) {
	setKafkaTLSEnv(t, "true", "/env/ca.pem", "/env/client.pem", "/env/client-key.pem", "broker.internal")
	dir := t.TempDir()
	writeConfig(t, dir, []byte("kafka:\n  brokers: kafka:9092\n"))
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	want := KafkaTLSConfig{Enabled: true, CAFile: "/env/ca.pem", CertFile: "/env/client.pem", KeyFile: "/env/client-key.pem", ServerName: "broker.internal"}
	if cfg.Kafka.TLS != want {
		t.Fatalf("Kafka TLS config = %#v, want %#v", cfg.Kafka.TLS, want)
	}
}

func TestLoadConfigKafkaTLSYAMLAndEnvironmentPrecedence(t *testing.T) {
	setKafkaTLSEnv(t, "", "/env/ca.pem", "", "", "")
	dir := t.TempDir()
	writeConfig(t, dir, []byte(`kafka:
  tls:
    enabled: true
    ca_file: /yaml/ca.pem
    cert_file: /yaml/client.pem
    key_file: /yaml/client-key.pem
    server_name: broker.yaml.internal
`))
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	want := KafkaTLSConfig{Enabled: true, CAFile: "/env/ca.pem", CertFile: "/yaml/client.pem", KeyFile: "/yaml/client-key.pem", ServerName: "broker.yaml.internal"}
	if cfg.Kafka.TLS != want {
		t.Fatalf("Kafka TLS config = %#v, want %#v", cfg.Kafka.TLS, want)
	}
}

func TestLoadConfigMalformedKafkaTLSEnabledFails(t *testing.T) {
	setKafkaTLSEnv(t, "definitely-not-a-bool", "", "", "", "")
	dir := t.TempDir()
	writeConfig(t, dir, []byte("kafka:\n  brokers: kafka:9092\n"))
	if _, err := LoadConfig(dir); err == nil {
		t.Fatal("LoadConfig() accepted malformed KAFKA_TLS_ENABLED")
	}
}

func writeConfig(t *testing.T, dir string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), contents, 0o600); err != nil {
		t.Fatal(err)
	}
}

func setKafkaTLSEnv(t *testing.T, enabled, caFile, certFile, keyFile, serverName string) {
	t.Helper()
	for key, value := range map[string]string{
		"KAFKA_TLS_ENABLED":     enabled,
		"KAFKA_TLS_CA_FILE":     caFile,
		"KAFKA_TLS_CERT_FILE":   certFile,
		"KAFKA_TLS_KEY_FILE":    keyFile,
		"KAFKA_TLS_SERVER_NAME": serverName,
	} {
		t.Setenv(key, value)
	}
}

func clearKafkaTLSEnv(t *testing.T) {
	t.Helper()
	setKafkaTLSEnv(t, "", "", "", "", "")
}

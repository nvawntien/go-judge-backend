package runtime

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const reminderFlag = "CONTEST_PRIVATE_ENABLE_REMINDER_AUTHORITY"

func TestReminderAuthorityDisabled(t *testing.T) {
	for _, v := range []string{"", "false"} {
		c, err := loadReminderConfig("", func(key string) string {
			if key != reminderFlag {
				t.Fatal("disabled authority inspected private settings")
			}
			return v
		})
		if c != nil || err != nil {
			t.Fatal("disabled authority must be inert")
		}
		if s, err := c.bind(nil, nil); s != nil || err != nil {
			t.Fatal("disabled listener")
		}
	}
	t.Setenv("CONTEST_DATABASE_URL", "synthetic")
	t.Setenv("CONTEST_KAFKA_BROKERS", "")
	t.Setenv("CONTEST_TRUSTED_GATEWAY_CIDRS", "")
	t.Setenv(reminderFlag, "false")
	t.Setenv("CONTEST_ENABLE_REMINDERS", "true")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("physical reminder execution enabled")
	}
}

type authorityProbe struct{ called chan bool }

func (s authorityProbe) Transact(ctx context.Context, _ string, _ func(application.Tx) error) error {
	deadline, ok := ctx.Deadline()
	s.called <- ok && time.Until(deadline) <= 2*time.Second
	return application.ErrUnavailable
}

func TestPrivateAuthorityConfigurationAndHandoff(t *testing.T) {
	dir := t.TempDir()
	write := func(name, kind string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: b}), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	uri := &url.URL{Scheme: "spiffe", Host: "example.test", Path: "/notification"}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, URIs: []*url.URL{uri},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert := write("cert", "CERTIFICATE", der)
	cfg := map[string]string{
		reminderFlag: "true", "CONTEST_PRIVATE_LISTEN_ADDRESS": "127.0.0.1:9021",
		"CONTEST_PRIVATE_NOTIFICATION_URI": uri.String(), "CONTEST_PRIVATE_TLS_CERT_FILE": cert,
		"CONTEST_PRIVATE_TLS_KEY_FILE": write("key", "EC PRIVATE KEY", keyBytes), "CONTEST_PRIVATE_CLIENT_CA_FILE": cert,
	}
	read := func(k string) string { return cfg[k] }
	for _, bad := range [][2]string{
		{reminderFlag, "yes"}, {"CONTEST_PRIVATE_LISTEN_ADDRESS", "127.0.0.1:8085"}, {"CONTEST_PRIVATE_LISTEN_ADDRESS", "0.0.0.0:9021"},
		{"CONTEST_PRIVATE_LISTEN_ADDRESS", "192.0.2.1:9021"}, {"CONTEST_PRIVATE_LISTEN_ADDRESS", "[::1]:0"},
		{"CONTEST_PRIVATE_NOTIFICATION_URI", ""}, {"CONTEST_PRIVATE_TLS_KEY_FILE", "missing-secret"},
		{"CONTEST_PRIVATE_CLIENT_CA_FILE", cfg["CONTEST_PRIVATE_TLS_KEY_FILE"]},
	} {
		prev := cfg[bad[0]]
		cfg[bad[0]] = bad[1]
		if c, err := loadReminderConfig(":8085", read); c != nil || err != errPrivateReminder {
			t.Fatalf("invalid %s not rejected safely", bad[0])
		}
		cfg[bad[0]] = prev
	}
	for k, v := range cfg {
		t.Setenv(k, v)
	}
	t.Setenv("CONTEST_ENABLE_REMINDERS", "")
	t.Setenv("CONTEST_DATABASE_URL", "synthetic")
	t.Setenv("CONTEST_HTTP_ADDR", ":8085")
	t.Setenv("CONTEST_KAFKA_BROKERS", "")
	t.Setenv("CONTEST_TRUSTED_GATEWAY_CIDRS", "")
	runtime, err := ConfigFromEnv()
	if err != nil || runtime.reminder == nil {
		t.Fatal("missing private runtime")
	}
	c := runtime.reminder
	c.address = "127.0.0.1:0"
	probe := authorityProbe{make(chan bool, 1)}
	newID := func() (string, error) { return uuid.NewString(), nil }
	c.notificationURI = "http://example.test/notification"
	if server, err := c.bind(probe, newID); server != nil || err != errPrivateReminder {
		t.Fatal("invalid workload identity")
	}
	c.notificationURI = uri.String()
	server, err := c.bind(probe, newID)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	c.address = server.Addr().String()
	if duplicate, err := c.bind(probe, newID); duplicate != nil || err != errPrivateReminder {
		t.Fatal("duplicate listener was not rejected")
	}
	done := make(chan error, 1)
	go func() { done <- server.Start() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	select {
	case <-server.Ready():
	case <-ctx.Done():
		t.Fatal("listener timeout")
	}
	clientTLS := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: c.transport.ClientCAs, Certificates: c.transport.Certificates}
	conn, err := grpc.NewClient(server.Addr().String(), grpc.WithTransportCredentials(credentials.NewTLS(clientTLS)), grpc.WithDisableRetry())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client := contestv1.NewReminderAuthorizationServiceClient(conn)
	_, err = client.ResolveReminderAttempt(ctx, &contestv1.ResolveReminderAttemptRequest{
		Intent: contestv1.ResolveIntent_RESOLVE_INTENT_OBSERVE,
		Binding: &contestv1.ReminderBinding{ContestId: uuid.NewString(), ScheduleRevision: 1, UserId: uuid.NewString(), ReminderId: uuid.NewString(),
			DeliveryId: uuid.NewString(), AttemptId: uuid.NewString(), StartsAt: timestamppb.New(now.Add(time.Minute)),
			Channel: contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP, ReminderKind: contestv1.ReminderKind_REMINDER_KIND_THIRTY_MINUTE,
			WorkerFence: &contestv1.WorkerFence{OwnerId: uuid.NewString(), Generation: 1}},
	})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("unexpected authority status %v", err)
	}
	select {
	case bounded := <-probe.called:
		if !bounded {
			t.Fatal("missing transaction deadline")
		}
	default:
		t.Fatal("verified call missed owning store")
	}
	server.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("listener did not stop")
	}
}

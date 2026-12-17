package runtime

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	contestgrpc "go-judge-system/services/contest/internal/adapter/inbound/grpc"
	"go-judge-system/services/contest/internal/application"
)

var errPrivateReminder = errors.New("private Contest reminder authority unavailable")

type reminderConfig struct {
	address, notificationURI string
	transport                *tls.Config
}

// Selecting the private authority does not start a scheduler or a delivery worker.
func loadReminderConfig(httpAddr string, getenv func(string) string) (*reminderConfig, error) {
	switch getenv("CONTEST_PRIVATE_ENABLE_REMINDER_AUTHORITY") {
	case "", "false":
		return nil, nil
	case "true":
	default:
		return nil, errPrivateReminder
	}
	addr, err := netip.ParseAddrPort(getenv("CONTEST_PRIVATE_LISTEN_ADDRESS"))
	_, httpPort, splitErr := net.SplitHostPort(httpAddr)
	port, portErr := strconv.ParseUint(httpPort, 10, 16)
	if err != nil || splitErr != nil || portErr != nil || addr.Port() == 0 || addr.Port() == uint16(port) ||
		(!addr.Addr().IsPrivate() && !addr.Addr().IsLoopback()) {
		return nil, errPrivateReminder
	}
	uri := getenv("CONTEST_PRIVATE_NOTIFICATION_URI")
	if uri == "" {
		return nil, errPrivateReminder
	}
	cert, err := tls.LoadX509KeyPair(getenv("CONTEST_PRIVATE_TLS_CERT_FILE"), getenv("CONTEST_PRIVATE_TLS_KEY_FILE"))
	if err != nil {
		return nil, errPrivateReminder
	}
	pem, err := os.ReadFile(getenv("CONTEST_PRIVATE_CLIENT_CA_FILE"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return nil, errPrivateReminder
	}
	return &reminderConfig{
		address: addr.String(), notificationURI: uri,
		transport: &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Certificates: []tls.Certificate{cert}},
	}, nil
}

func (r *reminderConfig) bind(store application.Store, newID application.NewID) (*contestgrpc.PrivateServer, error) {
	if r == nil {
		return nil, nil
	}
	if store == nil || newID == nil {
		return nil, errPrivateReminder
	}
	authority := application.NewReminderAuthority(store, newID)
	const service = "contest-service"
	log := logger.NewLogger(config.LoggerConfig{Service: service, Level: "info"}, "release")
	server, err := contestgrpc.NewPrivateServer(r.address, r.transport, r.notificationURI, authority, log, metrics.New(service))
	if err != nil {
		return nil, errPrivateReminder
	}
	return server, nil
}

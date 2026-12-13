package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"net"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/container"
)

func validateDigestSelection(getenv func(string) string) error {
	switch getenv("NOTIFICATION_ENABLE_DIGEST") {
	case "", "false":
		return nil
	case "true":
		if getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" {
			return nil
		}
	}
	return errors.New("Notification Digest requires Inbox/Realtime and explicit supported selection")
}

func enableDigest(ctx context.Context, app *container.App, pool *pgxpool.Pool, getenv func(string) string) error {
	identity, err := tls.LoadX509KeyPair(getenv("NOTIFICATION_DIGEST_TLS_CERT_FILE"), getenv("NOTIFICATION_DIGEST_TLS_KEY_FILE"))
	if err != nil {
		return err
	}
	problemTarget := getenv("NOTIFICATION_DIGEST_PROBLEM_TARGET")
	problemTLS, err := privateAuthorityTLS(problemTarget, getenv("NOTIFICATION_DIGEST_PROBLEM_CA_FILE"), identity)
	if err != nil {
		return err
	}
	authTarget := getenv("NOTIFICATION_DIGEST_AUTH_TARGET")
	authTLS, err := privateAuthorityTLS(authTarget, getenv("NOTIFICATION_DIGEST_AUTH_CA_FILE"), identity)
	if err != nil {
		return err
	}
	return app.EnableDigest(ctx, pool, problemTarget, problemTLS, authTarget, authTLS, func(error) {
		log.Print("Notification Digest run did not complete")
	})
}

func privateAuthorityTLS(target, caFile string, identity tls.Certificate) (*tls.Config, error) {
	host, port, err := net.SplitHostPort(target)
	portNumber, portErr := strconv.Atoi(port)
	if err != nil || host == "" || portErr != nil || portNumber < 1 || portNumber > 65535 {
		return nil, errors.New("invalid Notification private authority target")
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("invalid Notification private authority roots")
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		RootCAs:      roots,
		ServerName:   host,
		Certificates: []tls.Certificate{identity},
	}, nil
}

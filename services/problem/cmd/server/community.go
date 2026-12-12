package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"

	"go-judge-system/pkg/config"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
)

type communityAuthorities struct {
	authAddress, submissionAddress string
	authTLS, submissionTLS         *tls.Config
}

func loadCommunityModeration(cfg *config.Config) (*moderationBinding, error) {
	raw, configured := os.LookupEnv("PROBLEM_COMMUNITY_ENABLED")
	if !configured {
		return nil, nil
	}
	enabled, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, errors.New("invalid Problem Community enablement")
	}
	if !enabled {
		return nil, nil
	}
	if cfg == nil || !cfg.Kafka.TLS.Enabled {
		return nil, errors.New("Problem Community requires authenticated Kafka")
	}
	owner := strings.TrimSpace(os.Getenv("ASTRA_POD_UID"))
	if owner == "" {
		return nil, errors.New("Problem Community requires a workload identity")
	}

	cert, err := tls.LoadX509KeyPair(os.Getenv("PROBLEM_COMMUNITY_TLS_CERT_FILE"), os.Getenv("PROBLEM_COMMUNITY_TLS_KEY_FILE"))
	if err != nil {
		return nil, errors.New("Problem Community client credentials unavailable")
	}
	authAddress, authTLS, err := communityAuthorityTLS("PROBLEM_COMMUNITY_AUTH", cert)
	if err != nil {
		return nil, err
	}
	submissionAddress, submissionTLS, err := communityAuthorityTLS("PROBLEM_COMMUNITY_SUBMISSION", cert)
	if err != nil {
		return nil, err
	}
	return &moderationBinding{
		verifyGrants: postgres.VerifyCommunityRuntimeSchema, brokerProfile: cfg.Kafka, owner: owner,
		authorities: communityAuthorities{authAddress: authAddress, submissionAddress: submissionAddress, authTLS: authTLS, submissionTLS: submissionTLS},
	}, nil
}

func communityAuthorityTLS(prefix string, cert tls.Certificate) (string, *tls.Config, error) {
	address := strings.TrimSpace(os.Getenv(prefix + "_ADDRESS"))
	host, port, err := net.SplitHostPort(address)
	name := strings.TrimSpace(os.Getenv(prefix + "_SERVER_NAME"))
	if err != nil || host == "" || port == "" || name == "" {
		return "", nil, errors.New("invalid Problem Community private authority endpoint")
	}
	pem, err := os.ReadFile(os.Getenv(prefix + "_CA_FILE"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return "", nil, errors.New("Problem Community authority trust roots unavailable")
	}
	return address, &tls.Config{
		ServerName: name, RootCAs: roots, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
	}, nil
}

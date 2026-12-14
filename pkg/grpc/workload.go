package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"net"
	"os"
	"path/filepath"
	"time"
)

// WorkloadTLS loads one service's private key and its dedicated trust bundle.
// The client additionally verifies the destination DNS name via gRPC.
func WorkloadTLS(dir string, server bool) (*tls.Config, error) {
	if dir == "" {
		return nil, errors.New("missing workload identity directory")
	}
	pair, e := tls.LoadX509KeyPair(filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"))
	if e != nil {
		return nil, e
	}
	raw, e := os.ReadFile(filepath.Join(dir, "ca.pem"))
	pool := x509.NewCertPool()
	if e != nil || !pool.AppendCertsFromPEM(raw) {
		return nil, errors.New("invalid workload trust bundle")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}, RootCAs: pool}
	if server {
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		cfg.ClientCAs = pool
	}
	return cfg, nil
}

// ServeWorkload reserves a dedicated private listener before returning. Its
// method allowlist is independent of the service's ordinary gRPC registration.
func ServeWorkload(addr, dir string, acl map[string]string, register func(grpc.ServiceRegistrar)) (func(), error) {
	cfg, err := WorkloadTLS(dir, true)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(cfg)), grpc.UnaryInterceptor(workloadGuard(acl)), grpc.MaxRecvMsgSize(maxWorkloadBytes), grpc.MaxSendMsgSize(maxWorkloadBytes), grpc.MaxConcurrentStreams(32))
	register(server)
	go server.Serve(listener)
	return server.Stop, nil
}
func DialWorkload(addr, dir string) (*grpc.ClientConn, error) {
	cfg, e := WorkloadTLS(dir, false)
	if e != nil {
		return nil, e
	}
	return grpc.NewClient(addr, grpc.WithTransportCredentials(credentials.NewTLS(cfg)), grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(maxWorkloadBytes), grpc.MaxCallSendMsgSize(maxWorkloadBytes)))
}

// Finalization transmits a whole admission manifest and its frozen snapshot.
// Keep a finite symmetric bound on both sides of the private channel.
const maxWorkloadBytes = 8 << 20

func workloadGuard(acl map[string]string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		p, ok := peer.FromContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "workload required")
		}
		t, ok := p.AuthInfo.(credentials.TLSInfo)
		if !ok || len(t.State.VerifiedChains) == 0 || len(t.State.VerifiedChains[0]) == 0 {
			return nil, status.Error(codes.Unauthenticated, "verified certificate required")
		}
		leaf := t.State.VerifiedChains[0][0]
		want := acl[info.FullMethod]
		if want == "" || len(leaf.URIs) != 1 || leaf.URIs[0].String() != want || !time.Now().Before(leaf.NotAfter) {
			return nil, status.Error(codes.PermissionDenied, "unauthorized workload")
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return next(ctx, req)
	}
}

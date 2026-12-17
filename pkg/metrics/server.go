package metrics

import (
	"context"
	"errors"
	"fmt"
	"go-judge-system/pkg/config"
	"go.uber.org/zap"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type Server struct {
	registry  *Registry
	address   string
	sources   []Source
	mu        sync.Mutex
	server    *http.Server
	closed    bool
	ready     chan struct{}
	readyOnce sync.Once
}

func NewServer(cfg *config.Config, registry *Registry) *Server {
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 5 * time.Second}
	health := Source{Name: "application_health", Read: func(ctx context.Context) (Sample, error) {
		if registry.Service == "judge-worker" {
			connection, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Server.GRPCPort)))
			if err != nil {
				return Sample{}, err
			}
			return Sample{}, connection.Close()
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Server.Port))+"/health", nil)
		if err != nil {
			return Sample{}, err
		}
		response, err := client.Do(request)
		if err != nil {
			return Sample{}, err
		}
		defer response.Body.Close()
		if response.StatusCode != 200 {
			return Sample{}, fmt.Errorf("application probe failed")
		}
		return Sample{}, nil
	}}
	return &Server{ready: make(chan struct{}), registry: registry, address: cfg.Server.ListenAddress(cfg.Metrics.Port), sources: []Source{health}}
}
func (s *Server) AddSource(source Source) { s.sources = append(s.sources, source) }
func (s *Server) Run(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", s.registry.Handler())
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 6 * time.Second, IdleTimeout: 15 * time.Second}
	s.mu.Lock()
	if s.closed || ctx.Err() != nil {
		s.mu.Unlock()
		listener.Close()
		return nil
	}
	s.server = server
	s.address = listener.Addr().String()
	s.readyOnce.Do(func() { close(s.ready) })
	s.mu.Unlock()
	observerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go NewObserver(s.registry, s.sources...).Run(observerCtx, 60*time.Second, 5*time.Second)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			s.Close()
		case <-done:
		}
	}()
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.server != nil {
		return s.server.Close()
	}
	return nil
}

// Start isolates telemetry listener failure from application startup/readiness.
func Start(ctx context.Context, server *Server, log *zap.Logger) {
	if server == nil {
		return
	}
	go func() {
		if err := server.Run(ctx); err != nil {
			log.Warn("Private metrics listener unavailable", zap.String("error_type", "configuration"))
		}
	}()
}

func (s *Server) Ready() <-chan struct{} { return s.ready }
func (s *Server) Address() string        { s.mu.Lock(); defer s.mu.Unlock(); return s.address }

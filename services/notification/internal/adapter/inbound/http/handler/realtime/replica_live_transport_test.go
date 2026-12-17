package realtime

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
)

const c04ScopeProbeHeader = "X-Notification-Fixture-Scope"

type c04ScopeProbe struct {
	done    chan struct{}
	wrote   atomic.Bool
	claimed atomic.Bool
}

type c04ObservedResponse struct {
	http.ResponseWriter
	wrote *atomic.Bool
}

func (w c04ObservedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w c04ObservedResponse) Write(p []byte) (int, error) {
	w.wrote.Store(true)
	return w.ResponseWriter.Write(p)
}

func (w c04ObservedResponse) WriteHeader(code int) {
	w.wrote.Store(true)
	w.ResponseWriter.WriteHeader(code)
}

// c04HTTP owns the goroutines and client for a listener already enrolled by central.
type c04HTTP struct {
	url     string
	client  *http.Client
	tickets *usecase.TicketService
}

func c04ListenerURL(addr net.Addr) (string, error) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || !tcp.IP.IsLoopback() || tcp.Port < 1 || tcp.Port > 65535 || tcp.Zone != "" {
		return "", errors.New("C04 requires a bound TCP loopback listener")
	}
	return (&url.URL{Scheme: "http", Host: tcp.String(), Path: pathStream}).String(), nil
}

func startC04HTTP(t *testing.T, ctx context.Context, listener net.Listener, endpoint string, handler http.Handler,
	hub *stream.Hub, tickets *usecase.TicketService, probe *c04ScopeProbe,
) c04HTTP {
	t.Helper()
	serving, stop := context.WithCancel(ctx)
	transport := &http.Transport{}
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var admitting sync.Mutex
	var requests sync.WaitGroup
	closed := false
	server := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return serving },
		ReadHeaderTimeout: streamIOTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			admitting.Lock()
			if closed {
				admitting.Unlock()
				return
			}
			requests.Add(1)
			admitting.Unlock()
			defer requests.Done()
			if probe != nil && r.Header.Get(c04ScopeProbeHeader) == "canceled" && probe.claimed.CompareAndSwap(false, true) {
				defer close(probe.done)
				w = c04ObservedResponse{ResponseWriter: w, wrote: &probe.wrote}
			}
			handler.ServeHTTP(w, r)
		}),
	}
	httpDone := make(chan error, 1)
	hubDone := make(chan error, 1)
	t.Cleanup(func() {
		admitting.Lock()
		closed = true
		admitting.Unlock()
		stop()
		client.CloseIdleConnections()
		if err := server.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("C04 HTTP shutdown failed: %T", err)
		}
		// Close the supplied listener even if Serve did not start before cleanup.
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("C04 listener shutdown failed: %T", err)
		}
		if err := receive(t, httpDone); !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
			t.Errorf("C04 HTTP runner ended unexpectedly: %T", err)
		}
		if err := receive(t, hubDone); !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("C04 hub runner ended unexpectedly: %T", err)
		}
		// Stop accepting requests before waiting. All tracked handlers must finish
		// before the owning fixture may close their pools.
		drained := make(chan struct{})
		go func() { requests.Wait(); close(drained) }()
		receive(t, drained)
	})
	go func() { httpDone <- server.Serve(listener) }()
	go func() { hubDone <- hub.Run(serving) }()
	return c04HTTP{url: endpoint, client: client, tickets: tickets}
}

func (r c04HTTP) request(t *testing.T, ctx context.Context, actor auth.Actor, lastID string) *http.Request {
	t.Helper()
	ticket, err := r.tickets.Issue(ctx, actor)
	if err != nil {
		t.Fatalf("C04 ticket issuance failed: %T", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, r.url+"?ticket="+url.QueryEscape(ticket.Value), nil)
	if err != nil {
		t.Fatalf("C04 stream request creation failed: %T", err)
	}
	if lastID != "" {
		request.Header.Set("Last-Event-ID", lastID)
	}
	return request
}

type c04WireStream struct {
	body   io.ReadCloser
	buf    *bufio.Reader
	cancel context.CancelFunc
}

func (r c04HTTP) connect(t *testing.T, parent context.Context, actor auth.Actor, lastID string, snapshot string) c04WireStream {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	t.Cleanup(cancel)
	req := r.request(t, ctx, actor, lastID)
	res, err := r.client.Do(req)
	if err != nil {
		t.Fatalf("C04 stream request failed: %T", err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("Cache-Control") != "no-cache,no-transform" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("C04 expected SSE status and headers, got status %d", res.StatusCode)
	}
	wire := c04WireStream{body: res.Body, buf: bufio.NewReaderSize(res.Body, 4096), cancel: cancel}
	wire.expect(t, retryFrame)
	wire.expect(t, snapshot)
	return wire
}

func (w c04WireStream) expect(t *testing.T, want string) {
	t.Helper()
	for {
		got, err := readC04Frame(w.buf)
		if err != nil {
			t.Fatalf("C04 expected frame %q: %v", want, err)
		}
		if got == heartbeatFrame {
			continue
		}
		if got != want {
			t.Fatalf("C04 unexpected SSE record (%d bytes) while waiting for %q", len(got), want)
		}
		return
	}
}

// Read a complete SSE record with a memory bound and no frame prefetch goroutine.
func readC04Frame(reader *bufio.Reader) (string, error) {
	var frame strings.Builder
	for {
		line, err := reader.ReadSlice('\n')
		if err != nil {
			if errors.Is(err, io.EOF) && (frame.Len() != 0 || len(line) != 0) {
				return "", io.ErrUnexpectedEOF
			}
			return "", err
		}
		if frame.Len()+len(line) > 4096 {
			return "", errors.New("C04 SSE frame exceeded 4096 bytes")
		}
		frame.Write(line)
		if len(line) == 1 {
			return frame.String(), nil
		}
	}
}

func TestC04FixtureFrameReader(t *testing.T) {
	wire := retryFrame + replicaSnapshotFrame(9007199254740993, 2) + heartbeatFrame + replicaChangedFrame(9007199254740994)
	reader := bufio.NewReaderSize(strings.NewReader(wire), 4096)
	want := []string{retryFrame, replicaSnapshotFrame(9007199254740993, 2), heartbeatFrame, replicaChangedFrame(9007199254740994)}
	for _, frame := range want {
		got, err := readC04Frame(reader)
		if err != nil || got != frame {
			t.Fatalf("frame = %q, %v; want %q", got, err, frame)
		}
	}
	if _, err := readC04Frame(reader); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF after final frame, got %v", err)
	}
	if _, err := readC04Frame(bufio.NewReader(strings.NewReader("data: truncated\n"))); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected incomplete record error, got %v", err)
	}
	if _, err := readC04Frame(bufio.NewReader(strings.NewReader(strings.Repeat("data: x\n", 600) + "\n"))); err == nil {
		t.Fatal("accepted an oversized SSE record")
	}
}

func TestC04FixtureLoopbackListenerValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		address net.Addr
		want    string
	}{
		{"ipv4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}, "http://127.0.0.1:8080/events/notifications"},
		{"ipv6", &net.TCPAddr{IP: net.IPv6loopback, Port: 8080}, "http://[::1]:8080/events/notifications"},
		{"non_loopback", &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 8080}, ""},
		{"unbound", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, ""},
		{"unix", &net.UnixAddr{Name: "notification.sock", Net: "unix"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := c04ListenerURL(tc.address)
			if got != tc.want || (err != nil) != (tc.want == "") {
				t.Fatalf("endpoint = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// This implements a blocking listener in memory. It never binds a socket.
type c04MemoryListener struct {
	started chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (l *c04MemoryListener) Accept() (net.Conn, error) {
	close(l.started)
	<-l.closed
	return nil, net.ErrClosed
}

func (l *c04MemoryListener) Close() error {
	closed := false
	l.once.Do(func() { close(l.closed); closed = true })
	if !closed {
		return net.ErrClosed
	}
	return nil
}

func (l *c04MemoryListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
}

func TestC04FixtureClosesEnrolledListenerOnTestExit(t *testing.T) {
	listener := &c04MemoryListener{started: make(chan struct{}), closed: make(chan struct{})}
	t.Run("registered_cleanup", func(t *testing.T) {
		hub, err := stream.NewHub(nil, c04Clock{}, nil, stream.DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		_ = startC04HTTP(t, t.Context(), listener, "", http.NotFoundHandler(), hub, nil, nil)
		receive(t, listener.started)
	})
	select {
	case <-listener.closed:
	default:
		t.Fatal("C04 fixture left its supplied listener open")
	}
}

func TestC04FixtureRequiresEnrollment(t *testing.T) {
	var input c04FixtureResources
	if _, err := input.validate(t.Context()); err == nil {
		t.Fatal("C04 source accepted an unbounded context")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if _, err := input.validate(ctx); err == nil {
		t.Fatal("C04 source accepted missing central enrollment")
	}
	input.AuthorizationRef = "synthetic unit-test reference"
	input.SourceSHA = strings.Repeat("a", 40)
	if _, err := input.validate(ctx); err == nil {
		t.Fatal("C04 source accepted enrollment with no dedicated pools or listeners")
	}
}

package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/adapter/inbound/http/handler"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

const (
	pathStream     = "/events/notifications"
	testOrigin     = "https://astra.example"
	ticketKey      = "synthetic-notification-stream-test-key"
	ticketKID      = "synthetic-c03"
	ticketIssuer   = "astracode/notification-service"
	retryFrame     = "retry: 3000\n\n"
	heartbeatFrame = ": heartbeat\n\n"
	snapshotFrame  = "event: notification.snapshot\nid: 9007199254740993\ndata: {\"version\":\"9007199254740993\",\"unread_count\":2}\n\n"
)

type revisionFunc func(context.Context, auth.Actor) (entity.Snapshot, error)

func (f revisionFunc) Snapshot(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	return f(ctx, actor)
}

type versionsFunc func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error)

func (f versionsFunc) Versions(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	return f(ctx, ids)
}

type revocationsFunc func(context.Context, uuid.UUID) (int64, error)

func (f revocationsFunc) Cutoff(ctx context.Context, id uuid.UUID) (int64, error) {
	return f(ctx, id)
}

type scheduledWait struct {
	duration time.Duration
	fire     context.CancelFunc
	done     <-chan struct{}
}

type streamFixture struct {
	clock       *testkit.Clock
	cutoff      *testkit.Revocations
	lookup      revocationsFunc
	revocations auth.Revocations
	tickets     *usecase.TicketService
	hub         *stream.Hub
	read        revisionFunc
	reads       atomic.Int64
	timers      chan scheduledWait
}

func newStreamFixture(t *testing.T, versions versionsFunc) *streamFixture {
	t.Helper()
	tickets, err := auth.NewTickets([]byte(ticketKey), ticketIssuer, ticketKID)
	if err != nil {
		t.Fatal(err)
	}
	f := &streamFixture{
		clock:  testkit.NewClock(time.Unix(200, 0)),
		cutoff: new(testkit.Revocations),
		timers: make(chan scheduledWait, 32),
		read: func(context.Context, auth.Actor) (entity.Snapshot, error) {
			return entity.Snapshot{Version: 9007199254740993, UnreadCount: 2}, nil
		},
	}
	f.lookup = f.cutoff.Cutoff
	f.revocations = revocationsFunc(func(ctx context.Context, id uuid.UUID) (int64, error) {
		return f.lookup(ctx, id)
	})
	f.tickets = usecase.NewTicketService(tickets, f.clock, f.revocations)
	limits := stream.DefaultLimits()
	limits.Connections, limits.PerOwner = 1, 1
	if versions != nil {
		// Real hub tick, with tests synchronized on completed polls rather than sleeps.
		limits.Interval = 5 * time.Millisecond
	}
	f.hub, err = stream.NewHub(versions, f.clock, f.revocations, limits)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *streamFixture) handler() http.Handler {
	reader := revisionFunc(func(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
		f.reads.Add(1)
		return f.read(ctx, actor)
	})
	snapshot := usecase.NewSnapshotService(reader, f.clock, f.revocations)
	h := NewStreamHandler(f.tickets, snapshot, f.hub, f.clock, f.revocations, testOrigin).(streamHandler)
	h.withTimeout = func(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(parent)
		f.timers <- scheduledWait{d, cancel, ctx.Done()}
		return ctx, cancel
	}
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.NoRoute(handler.RoutingFallback)
	router.GET(pathStream, GinStream(h))
	return router
}

func (f *streamFixture) request(t *testing.T, actor auth.Actor) *http.Request {
	t.Helper()
	issued, err := f.tickets.Issue(t.Context(), actor)
	if err != nil {
		t.Fatalf("could not issue test ticket: %v", err)
	}
	return httptest.NewRequest(http.MethodGet, pathStream+"?ticket="+url.QueryEscape(issued.Value), nil)
}

func (f *streamFixture) wait(t *testing.T, duration time.Duration) scheduledWait {
	t.Helper()
	wait := receive(t, f.timers)
	if wait.duration != duration {
		t.Fatalf("wait = %v, want %v", wait.duration, duration)
	}
	return wait
}

func (f *streamFixture) assertReleased(t *testing.T, timers ...scheduledWait) {
	t.Helper()
	for _, timer := range timers {
		select {
		case <-timer.done:
		default:
			t.Fatal("handler left an active timer context")
		}
	}
	f.cutoff.Set(0, false)
	sub, err := f.hub.Subscribe(t.Context(), testkit.Actor(), 0)
	if err != nil {
		t.Fatalf("handler did not release connection slot: %v", err)
	}
	sub.Close()
}

type streamRecorder struct {
	*httptest.ResponseRecorder
	flushed   chan string
	deadline  time.Time
	deadlines []time.Time
	writeHook func([]byte) (int, error)
	flushHook func() error
	lastFrame string
}

func newStreamRecorder() *streamRecorder {
	return &streamRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: make(chan string, 16)}
}

func (w *streamRecorder) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	w.deadlines = append(w.deadlines, deadline)
	return nil
}

func (w *streamRecorder) Write(p []byte) (int, error) {
	if w.Header().Get("Content-Type") == "text/event-stream" {
		if w.deadline.IsZero() || time.Until(w.deadline) > streamIOTimeout {
			return 0, errors.New("missing bounded stream write deadline")
		}
		if w.writeHook != nil {
			return w.writeHook(p)
		}
		w.lastFrame = string(p)
	}
	return w.ResponseRecorder.Write(p)
}

func (w *streamRecorder) FlushError() error {
	if w.flushHook != nil {
		if err := w.flushHook(); err != nil {
			return err
		}
	}
	w.ResponseRecorder.Flush()
	w.flushed <- w.lastFrame
	return nil
}

func receive[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case result := <-c:
		return result
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for stream test")
		var zero T
		return zero
	}
}

func serveStream(t *testing.T, h http.Handler, w http.ResponseWriter, r *http.Request) (<-chan struct{}, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		receive(t, done)
	})
	go func() {
		defer close(done)
		h.ServeHTTP(w, r.WithContext(ctx))
	}()
	return done, cancel
}

func requireFrame(t *testing.T, response *streamRecorder, want string) {
	t.Helper()
	if got := receive(t, response.flushed); got != want {
		t.Fatalf("frame = %q, want %q", got, want)
	}
}

func requireStreamError(t *testing.T, w *streamRecorder, status, code int, message string) {
	t.Helper()
	if w.Code != status || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("wrong error HTTP status or headers: %d %v", w.Code, w.Header())
	}
	var body struct {
		Status string
		Code   int
		Msg    string
	}
	decoder := json.NewDecoder(w.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || body.Status != "error" || body.Code != code || body.Msg != message {
		t.Fatalf("wrong safe REST error: %v", err)
	}
}

func TestStreamRejectsInvalidAdmission(t *testing.T) {
	for _, tc := range []struct {
		name         string
		alter        func(*testing.T, *streamFixture, *http.Request)
		status, code int
		message      string
	}{
		{"duplicate ticket", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery += "&ticket=other" }, 400, 40000, "invalid request"},
		{"foreign owner override", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery += "&user_id=other" }, 400, 40000, "invalid request"},
		{"malformed query escape", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery = "ticket=%ZZ" }, 400, 40000, "invalid request"},
		{"unknown length body", func(_ *testing.T, _ *streamFixture, r *http.Request) {
			r.Body, r.ContentLength = io.NopCloser(strings.NewReader("{}")), -1
		}, 400, 40000, "invalid request"},
		{"missing ticket", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery = "" }, 401, 40100, "authentication required"},
		{"empty ticket", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery = "ticket=" }, 401, 40100, "authentication required"},
		{"tampered ticket", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.URL.RawQuery += "x" }, 401, 40100, "authentication required"},
		{"wrong purpose", func(t *testing.T, _ *streamFixture, r *http.Request) {
			setSignedTicket(t, r, "submission_stream", auth.User)
		}, 401, 40100, "authentication required"},
		{"unsupported role", func(t *testing.T, _ *streamFixture, r *http.Request) {
			setSignedTicket(t, r, "notification_stream", "contributor")
		}, 403, 40300, "forbidden"},
		{"expired ticket", func(_ *testing.T, f *streamFixture, _ *http.Request) { f.clock.Advance(time.Minute) }, 401, 40100, "authentication required"},
		{"original session revoked", func(_ *testing.T, f *streamFixture, _ *http.Request) { f.cutoff.Set(150, false) }, 401, 40100, "authentication required"},
		{"revocation unavailable", func(_ *testing.T, f *streamFixture, _ *http.Request) { f.cutoff.Set(0, true) }, 503, 50300, "temporarily unavailable"},
		{"foreign origin", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.Header.Set("Origin", "https://other.example") }, 403, 40300, "forbidden"},
		{"null origin", func(_ *testing.T, _ *streamFixture, r *http.Request) { r.Header.Set("Origin", "null") }, 403, 40300, "forbidden"},
		{"duplicate origin", func(_ *testing.T, _ *streamFixture, r *http.Request) {
			r.Header["Origin"] = []string{testOrigin, testOrigin}
		}, 403, 40300, "forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStreamFixture(t, nil)
			r := f.request(t, testkit.Actor())
			tc.alter(t, f, r)
			w := newStreamRecorder()
			f.handler().ServeHTTP(w, r)
			requireStreamError(t, w, tc.status, tc.code, tc.message)
			if f.reads.Load() != 0 || w.Header().Get("Vary") != "Origin" || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("invalid request reached snapshot or leaked Origin authorization")
			}
			f.assertReleased(t)
		})
	}
}

func setSignedTicket(t *testing.T, r *http.Request, purpose string, role auth.Role) {
	t.Helper()
	actor := testkit.Actor()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, auth.TicketClaims{
		Issuer: ticketIssuer, Subject: actor.UserID.String(), Audience: "notification-stream",
		IssuedAt: 200, ExpiresAt: 260, Purpose: purpose, Role: role,
		SessionIAT: actor.SessionIAT, SessionEXP: actor.SessionEXP,
	})
	token.Header["kid"] = ticketKID
	signed, err := token.SignedString([]byte(ticketKey))
	if err != nil {
		t.Fatal(err)
	}
	r.URL.RawQuery = "ticket=" + url.QueryEscape(signed)
}

func TestStreamCapacityRejectsBeforeSnapshot(t *testing.T) {
	f := newStreamFixture(t, nil)
	actor := testkit.Actor()
	slot, err := f.hub.Subscribe(t.Context(), actor, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer slot.Close()

	r := f.request(t, actor)
	r.Header.Set("Origin", testOrigin)
	w := newStreamRecorder()
	f.handler().ServeHTTP(w, r)
	requireStreamError(t, w, 429, 42900, "too many streams")
	if f.reads.Load() != 0 || w.Header().Get("Access-Control-Allow-Origin") != testOrigin {
		t.Fatal("overload must precede snapshot and keep matching error CORS")
	}
	f.wait(t, 5*time.Minute)
	slot.Close()
	f.assertReleased(t)
}

func TestStreamFramesAndTicketAdmissionOnly(t *testing.T) {
	for _, origin := range []string{"", testOrigin} {
		t.Run("origin="+origin, func(t *testing.T) {
			f := newStreamFixture(t, nil)
			actor := testkit.Actor()
			actor.Role = auth.Moderator
			f.read = func(_ context.Context, verified auth.Actor) (entity.Snapshot, error) {
				if verified != actor {
					return entity.Snapshot{}, errors.New("original role/session changed")
				}
				return entity.Snapshot{Version: 9007199254740993, UnreadCount: 2}, nil
			}
			r := f.request(t, actor)
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			r.Header.Set("Last-Event-ID", "9223372036854775807")
			w := newStreamRecorder()
			done, disconnect := serveStream(t, f.handler(), w, r)
			lifetime := f.wait(t, 5*time.Minute)
			requireFrame(t, w, retryFrame)
			requireFrame(t, w, snapshotFrame)
			wait := f.wait(t, 15*time.Second)
			f.clock.Advance(61 * time.Second)
			wait.fire()
			requireFrame(t, w, heartbeatFrame)
			nextWait := f.wait(t, 15*time.Second)
			disconnect()
			receive(t, done)

			want := map[string]string{
				"Content-Type": "text/event-stream", "Cache-Control": "no-cache,no-transform",
				"X-Accel-Buffering": "no", "Vary": "Origin", "Access-Control-Allow-Origin": origin,
			}
			for name, value := range want {
				if w.Header().Get(name) != value {
					t.Errorf("%s = %q, want %q", name, w.Header().Get(name), value)
				}
			}
			if w.Code != 200 || w.Body.String() != retryFrame+snapshotFrame+heartbeatFrame || !w.deadline.IsZero() || len(w.deadlines) != 6 {
				t.Fatal("unexpected body, flush, or idle write deadline")
			}
			f.assertReleased(t, lifetime, wait, nextWait)
		})
	}
}

func TestStreamRejectsRevocationOrPauseDuringSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name         string
		after        func(*streamFixture)
		status, code int
		message      string
	}{
		{"logout", func(f *streamFixture) { f.cutoff.Set(150, false) }, 401, 40100, "authentication required"},
		{"revocation outage", func(f *streamFixture) { f.cutoff.Set(0, true) }, 503, 50300, "temporarily unavailable"},
		{"original session expiry", func(f *streamFixture) { f.clock.Advance(30 * time.Second) }, 401, 40100, "authentication required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStreamFixture(t, nil)
			f.read = func(context.Context, auth.Actor) (entity.Snapshot, error) {
				tc.after(f)
				return entity.Snapshot{Version: 1, UnreadCount: 2}, nil
			}
			actor := testkit.Actor()
			actor.SessionEXP = 230
			w := newStreamRecorder()
			f.handler().ServeHTTP(w, f.request(t, actor))
			requireStreamError(t, w, tc.status, tc.code, tc.message)
			f.assertReleased(t, f.wait(t, 30*time.Second))
		})
	}
}

func TestStreamClosesWithoutOutputOnHeartbeatAuthFailure(t *testing.T) {
	for _, outage := range []bool{false, true} {
		name := "logout"
		if outage {
			name = "revocation outage"
		}
		t.Run(name, func(t *testing.T) {
			f := newStreamFixture(t, nil)
			r := f.request(t, testkit.Actor())
			w := newStreamRecorder()
			done, _ := serveStream(t, f.handler(), w, r)
			lifetime := f.wait(t, 5*time.Minute)
			requireFrame(t, w, retryFrame)
			requireFrame(t, w, snapshotFrame)
			wait := f.wait(t, 15*time.Second)
			f.cutoff.Set(150, outage)
			f.clock.Advance(15 * time.Second)
			wait.fire()
			receive(t, done)
			if w.Body.String() != retryFrame+snapshotFrame || w.Code != http.StatusOK {
				t.Fatal("revoked stream emitted a heartbeat or JSON after headers")
			}
			f.assertReleased(t, lifetime, wait)
		})
	}
}

func TestStreamStopsAtEarliestLifetime(t *testing.T) {
	for _, duration := range []time.Duration{24 * time.Second, 5 * time.Minute} {
		t.Run(duration.String(), func(t *testing.T) {
			f := newStreamFixture(t, nil)
			actor := testkit.Actor()
			if duration < 5*time.Minute {
				actor.SessionEXP = f.clock.Now().Add(duration).Unix()
			}
			w := newStreamRecorder()
			done, _ := serveStream(t, f.handler(), w, f.request(t, actor))
			life := f.wait(t, duration)
			requireFrame(t, w, retryFrame)
			requireFrame(t, w, snapshotFrame)
			wait := f.wait(t, 15*time.Second)
			f.clock.Advance(duration)
			life.fire()
			receive(t, done)
			if w.Body.String() != retryFrame+snapshotFrame {
				t.Fatal("connection emitted output after lifetime")
			}
			f.assertReleased(t, life, wait)
		})
	}
}

func TestStreamChecksExpiryAfterOutputAuthorizationPause(t *testing.T) {
	f := newStreamFixture(t, nil)
	rActor := testkit.Actor()
	rActor.SessionEXP = 230
	var pause atomic.Bool
	entered, resume := make(chan struct{}), make(chan struct{})
	f.revocations = revocationsFunc(func(ctx context.Context, id uuid.UUID) (int64, error) {
		if pause.CompareAndSwap(true, false) {
			close(entered)
			select {
			case <-resume:
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}
		return f.cutoff.Cutoff(ctx, id)
	})
	w := newStreamRecorder()
	done, _ := serveStream(t, f.handler(), w, f.request(t, rActor))
	life := f.wait(t, 30*time.Second)
	requireFrame(t, w, retryFrame)
	requireFrame(t, w, snapshotFrame)
	wait := f.wait(t, 15*time.Second)
	pause.Store(true)
	f.clock.Advance(15 * time.Second)
	wait.fire()
	receive(t, entered)
	f.clock.Advance(15 * time.Second)
	close(resume)
	receive(t, done)
	if w.Body.String() != retryFrame+snapshotFrame {
		t.Fatal("authorization sampled before a pause must not allow output after expiry")
	}
	f.assertReleased(t, life, wait)
}

func TestStreamIOFailureAndCancellationReleaseSlot(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault func(*streamRecorder)
	}{
		{"write deadline", func(w *streamRecorder) { w.writeHook = func([]byte) (int, error) { return 0, os.ErrDeadlineExceeded } }},
		{"short write", func(w *streamRecorder) { w.writeHook = func([]byte) (int, error) { return 1, nil } }},
		{"disconnect while writing", func(w *streamRecorder) { w.writeHook = func([]byte) (int, error) { return 0, io.ErrClosedPipe } }},
		{"flush failure", func(w *streamRecorder) { w.flushHook = func() error { return io.ErrClosedPipe } }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newStreamFixture(t, nil)
			w := newStreamRecorder()
			tc.fault(w)
			done, _ := serveStream(t, f.handler(), w, f.request(t, testkit.Actor()))
			receive(t, done)
			if strings.Contains(w.Body.String(), "notification.snapshot") || strings.Contains(w.Body.String(), "internal error") {
				t.Fatal("output continued or fell back to JSON after stream I/O failed")
			}
			if len(w.deadlines) != 1 || w.deadlines[0].IsZero() {
				t.Fatal("write or flush did not have a deadline")
			}
			f.assertReleased(t, f.wait(t, 5*time.Minute))
		})
	}
	t.Run("disconnect during snapshot", func(t *testing.T) {
		f := newStreamFixture(t, nil)
		started := make(chan struct{})
		f.read = func(ctx context.Context, _ auth.Actor) (entity.Snapshot, error) {
			close(started)
			<-ctx.Done()
			return entity.Snapshot{}, ctx.Err()
		}
		w := newStreamRecorder()
		done, disconnect := serveStream(t, f.handler(), w, f.request(t, testkit.Actor()))
		receive(t, started)
		disconnect()
		receive(t, done)
		if w.Body.Len() != 0 {
			t.Fatal("canceled request emitted data")
		}
		f.assertReleased(t, f.wait(t, 5*time.Minute))
	})
}

func TestGinStreamWriterWithoutTransportFlush(t *testing.T) {
	w := ginStreamWriter{ResponseWriter: httptest.NewRecorder()}
	if supportsFlush(w) {
		t.Fatal("stream admitted without an unwrapped transport")
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now()); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("write deadline error = %v, want transport unsupported", err)
	}
}

func TestStreamSlowClientGetsLatestPendingVersionOnly(t *testing.T) {
	const initial = int64(9007199254740993)
	var version atomic.Int64
	version.Store(initial)
	sampled := make(chan int64, 32)
	f := newStreamFixture(t, func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
		current := version.Load()
		select {
		case sampled <- current:
		default:
		}
		return map[uuid.UUID]int64{ids[0]: current}, nil
	})
	runCtx, stopHub := context.WithCancel(t.Context())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		_ = f.hub.Run(runCtx)
	}()
	t.Cleanup(func() { stopHub(); receive(t, hubDone) })

	w := newStreamRecorder()
	held, release := make(chan struct{}), make(chan struct{})
	w.flushHook = func() error {
		if w.lastFrame == snapshotFrame {
			close(held)
			select {
			case <-release:
			case <-t.Context().Done():
				return io.ErrClosedPipe
			}
		}
		return nil
	}
	done, disconnect := serveStream(t, f.handler(), w, f.request(t, testkit.Actor()))
	life := f.wait(t, 5*time.Minute)
	requireFrame(t, w, retryFrame)
	receive(t, held)

	for _, committed := range []int64{initial + 1, initial + 2, initial + 3} {
		version.Store(committed)
		// The next cycle starts only after offering the previous cycle's result.
		for seen := 0; seen < 2; {
			if receive(t, sampled) == committed {
				seen++
			}
		}
	}
	close(release)
	requireFrame(t, w, snapshotFrame)
	requireFrame(t, w, "event: notification.changed\nid: 9007199254740996\ndata: {\"version\":\"9007199254740996\"}\n\n")
	disconnect()
	receive(t, done)
	f.assertReleased(t, life)
}

func TestStreamDoesNotWritePrivateDataAfterRetryFrame(t *testing.T) {
	f := newStreamFixture(t, nil)
	w := newStreamRecorder()
	w.flushHook = func() error {
		f.cutoff.Set(150, false)
		return nil
	}
	f.handler().ServeHTTP(w, f.request(t, testkit.Actor()))
	if w.Code != http.StatusOK || w.Body.String() != retryFrame {
		t.Fatal("stream did not stop before writing a now-unauthorized snapshot")
	}
	f.assertReleased(t, f.wait(t, 5*time.Minute))
}

func TestStreamUnavailableSnapshotReturnsJSON(t *testing.T) {
	f := newStreamFixture(t, nil)
	f.read = func(context.Context, auth.Actor) (entity.Snapshot, error) {
		return entity.Snapshot{}, domain.ErrUnavailable
	}
	w := newStreamRecorder()
	f.handler().ServeHTTP(w, f.request(t, testkit.Actor()))
	requireStreamError(t, w, 503, 50300, "temporarily unavailable")
	f.assertReleased(t, f.wait(t, 5*time.Minute))
}

func TestStreamHeadDoesNotOpenAStream(t *testing.T) {
	f := newStreamFixture(t, nil)
	r := f.request(t, testkit.Actor())
	r.Method = http.MethodHead
	w := newStreamRecorder()
	f.handler().ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != http.MethodGet || w.Body.Len() != 0 {
		t.Fatal("HEAD opened a GET stream")
	}
	if f.reads.Load() != 0 {
		t.Fatal("HEAD reached the snapshot reader")
	}
	f.assertReleased(t)
}

func TestStreamTicketExpiresDuringAdmissionRevocationCheck(t *testing.T) {
	f := newStreamFixture(t, nil)
	r := f.request(t, testkit.Actor())
	f.clock.Advance(59 * time.Second)
	f.lookup = func(context.Context, uuid.UUID) (int64, error) {
		f.clock.Advance(time.Second)
		return 0, nil
	}
	w := newStreamRecorder()
	f.handler().ServeHTTP(w, r)
	requireStreamError(t, w, 401, 40100, "authentication required")
	if f.reads.Load() != 0 || len(f.timers) != 0 {
		t.Fatal("expired admission allocated a slot or began a snapshot")
	}
	f.assertReleased(t)
}

func TestStreamSessionExpiresDuringBlockedSnapshot(t *testing.T) {
	f := newStreamFixture(t, nil)
	entered := make(chan struct{})
	f.read = func(ctx context.Context, _ auth.Actor) (entity.Snapshot, error) {
		close(entered)
		<-ctx.Done()
		return entity.Snapshot{}, ctx.Err()
	}
	actor := testkit.Actor()
	actor.SessionEXP = 202
	w := newStreamRecorder()
	done, _ := serveStream(t, f.handler(), w, f.request(t, actor))
	life := f.wait(t, 2*time.Second)
	receive(t, entered)
	f.clock.Advance(2 * time.Second)
	life.fire()
	receive(t, done)
	requireStreamError(t, w, 401, 40100, "authentication required")
	f.assertReleased(t, life)
}

func TestStreamPollingOutageCancelsBlockedSnapshot(t *testing.T) {
	entered := make(chan struct{})
	f := newStreamFixture(t, func(ctx context.Context, _ []uuid.UUID) (map[uuid.UUID]int64, error) {
		select {
		case <-entered:
			return nil, domain.ErrUnavailable
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	f.read = func(ctx context.Context, _ auth.Actor) (entity.Snapshot, error) {
		close(entered)
		<-ctx.Done()
		return entity.Snapshot{}, ctx.Err()
	}
	runCtx, stopHub := context.WithCancel(t.Context())
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		_ = f.hub.Run(runCtx)
	}()
	t.Cleanup(func() { stopHub(); receive(t, hubDone) })

	w := newStreamRecorder()
	done, _ := serveStream(t, f.handler(), w, f.request(t, testkit.Actor()))
	life := f.wait(t, 5*time.Minute)
	receive(t, entered)
	receive(t, done)
	requireStreamError(t, w, 503, 50300, "temporarily unavailable")
	f.assertReleased(t, life)
}

func TestStreamSubscribeAuthorizationTimeoutReturns503(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newStreamFixture(t, nil)
		r := f.request(t, testkit.Actor())
		start := time.Now()
		lookups := 0
		f.lookup = func(ctx context.Context, _ uuid.UUID) (int64, error) {
			lookups++
			if deadline, ok := ctx.Deadline(); !ok || deadline != start.Add(5*time.Second) {
				t.Fatalf("lookup %d deadline = %v, want 5s from admission", lookups, deadline)
			}
			switch lookups {
			case 1:
				return 0, nil // Ticket verification succeeds.
			case 2:
				<-ctx.Done() // Subscribe's own authorization check times out.
				return 0, ctx.Err()
			default:
				t.Fatal("failed Subscribe started snapshot or output checks")
				return 0, domain.ErrUnavailable
			}
		}

		w := newStreamRecorder()
		f.handler().ServeHTTP(w, r)
		requireStreamError(t, w, 503, 50300, "temporarily unavailable")
		if lookups != 2 || f.reads.Load() != 0 || len(w.flushed) != 0 || w.Header().Get("X-Accel-Buffering") != "" {
			t.Fatal("failed Subscribe opened an SSE stream or read a snapshot")
		}
		f.lookup = f.cutoff.Cutoff
		f.assertReleased(t, f.wait(t, 5*time.Minute))
	})
}

func TestStreamChecksAuthorizationAgainBeforeChangedFrame(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cutoff int64
		err    error
	}{
		{"logout_after_dequeue", 150, nil},
		{"revocation_outage_after_dequeue", 0, domain.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var version atomic.Int64
			f := newStreamFixture(t, func(_ context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
				return map[uuid.UUID]int64{owners[0]: version.Load()}, nil
			})
			actor := testkit.Actor()
			var armed atomic.Bool
			var checks atomic.Int32
			f.lookup = func(ctx context.Context, id uuid.UUID) (int64, error) {
				if armed.Load() && checks.Add(1) > 1 {
					return tc.cutoff, tc.err
				}
				return f.cutoff.Cutoff(ctx, id)
			}

			hubContext, stopHub := context.WithCancel(t.Context())
			hubDone := make(chan struct{})
			go func() { defer close(hubDone); _ = f.hub.Run(hubContext) }()
			t.Cleanup(func() { stopHub(); receive(t, hubDone) })

			w := newStreamRecorder()
			done, _ := serveStream(t, f.handler(), w, f.request(t, actor))
			lifetime := f.wait(t, 5*time.Minute)
			requireFrame(t, w, retryFrame)
			requireFrame(t, w, snapshotFrame)
			wait := f.wait(t, 15*time.Second)
			// The hub's Next allows this revision. The handler must recheck
			// before writing, using the original session iat rather than the
			// newer time at which the ticket was issued.
			armed.Store(true)
			version.Store(9007199254740994)
			receive(t, done)
			if checks.Load() != 2 || w.Body.String() != retryFrame+snapshotFrame {
				t.Fatal("authorization changed after dequeue but the stream did not stop at the initial snapshot")
			}
			armed.Store(false)
			f.assertReleased(t, lifetime, wait)
		})
	}
}

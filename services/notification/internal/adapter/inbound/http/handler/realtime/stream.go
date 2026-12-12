package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"go-judge-system/pkg/response"
	"go-judge-system/services/notification/internal/application/port/outbound"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

const (
	streamLifetime    = 5 * time.Minute
	heartbeatInterval = 15 * time.Second
	streamIOTimeout   = 5 * time.Second
)

type streamHandler struct {
	tickets     *usecase.TicketService
	snapshots   *usecase.SnapshotService
	hub         outbound.StreamSubscriber
	clock       outbound.Clock
	revocations auth.Revocations
	origin      string
	withTimeout func(context.Context, time.Duration) (context.Context, context.CancelFunc)
}

// NewStreamHandler serves the isolated REST r1 Notification stream operation.
// Its caller supplies the trusted policy dependencies and runs the hub.
func NewStreamHandler(tickets *usecase.TicketService, snapshots *usecase.SnapshotService, hub outbound.StreamSubscriber,
	clock outbound.Clock, revocations auth.Revocations, allowedOrigin string,
) http.Handler {
	return streamHandler{
		tickets: tickets, snapshots: snapshots, hub: hub, clock: clock,
		revocations: revocations, origin: allowedOrigin, withTimeout: context.WithTimeout,
	}
}

type streamSession struct {
	ctx        context.Context
	actor      auth.Actor
	admittedAt time.Time
	endsAt     time.Time
}

type sseWriter struct {
	http.ResponseWriter
	controller  *http.ResponseController
	started     bool
	writeFailed bool
}

func (h streamHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/events/notifications" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Origin")
	if !h.allowOrigin(w, r) {
		writeStreamError(w, response.CodeForbidden, "forbidden")
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	values := query["ticket"]
	if err != nil || len(query) > 1 || (len(query) == 1 && len(values) != 1) ||
		r.ContentLength != 0 || !emptyBody(r) {
		writeStreamError(w, response.CodeBadRequest, "invalid request")
		return
	}
	if len(values) == 0 || values[0] == "" {
		writeStreamError(w, response.CodeUnauthorized, "authentication required")
		return
	}

	actor, ticketExpiry, err := h.verifyAdmission(r.Context(), values[0])
	if err != nil {
		writeStreamFailure(w, r, err)
		return
	}
	admittedAt := h.clock.Now()
	if !admittedAt.Before(ticketExpiry) {
		writeStreamFailure(w, r, domain.ErrUnauthenticated)
		return
	}

	endsAt := admittedAt.Add(streamLifetime)
	if expiry := time.Unix(actor.SessionEXP, 0); expiry.Before(endsAt) {
		endsAt = expiry
	}
	remaining := endsAt.Sub(h.clock.Now())
	if remaining <= 0 {
		writeStreamFailure(w, r, domain.ErrDeadline)
		return
	}
	ctx, cancel := h.withTimeout(r.Context(), remaining)
	defer cancel()
	session := streamSession{ctx: ctx, actor: actor, admittedAt: admittedAt, endsAt: endsAt}

	// Reserve capacity before waiting on the database. The initial snapshot becomes
	// the cursor, so earlier queued versions cannot be replayed as changes.
	sub, err := h.hub.Subscribe(ctx, actor, 0)
	if err != nil {
		h.writeAdmissionFailure(w, r, session, err)
		return
	}
	defer sub.Close()
	session.ctx = sub.Context()

	readCtx, stopRead := context.WithTimeout(session.ctx, streamIOTimeout)
	snapshot, err := h.snapshots.Read(readCtx, actor)
	if err == nil {
		err = readCtx.Err()
	}
	stopRead()
	if err != nil {
		h.writeAdmissionFailure(w, r, session, err)
		return
	}
	frame, err := eventFrame("notification.snapshot", snapshot.Version, snapshot)
	if err != nil || !supportsFlush(w) {
		writeStreamFailure(w, r, errors.ErrUnsupported)
		return
	}
	writer := &sseWriter{ResponseWriter: w, controller: http.NewResponseController(w)}
	if transport, ok := w.(ginStreamWriter); ok {
		defer func() {
			if writer.started {
				transport.recordClose(writer.writeFailed)
			}
		}()
	}
	if err := h.writeFrame(writer, session, "retry: 3000\n\n"); err != nil {
		if !writer.started {
			h.writeAdmissionFailure(w, r, session, err)
		}
		return
	}
	if err := h.writeFrame(writer, session, frame); err != nil {
		return
	}
	h.writeChanges(writer, session, sub, snapshot.Version)
}

func (h streamHandler) verifyAdmission(ctx context.Context, raw string) (auth.Actor, time.Time, error) {
	ctx, cancel := context.WithTimeout(ctx, streamIOTimeout)
	defer cancel()
	actor, err := h.tickets.Verify(ctx, raw)
	if err != nil {
		return auth.Actor{}, time.Time{}, err
	}
	if err := ctx.Err(); err != nil {
		return auth.Actor{}, time.Time{}, err
	}

	// Verify already authenticated this exact credential. Read its signed expiry
	// so the admission decision also accounts for time spent checking revocation.
	claims := new(auth.TicketClaims)
	if _, _, err := jwt.NewParser().ParseUnverified(raw, claims); err != nil {
		return auth.Actor{}, time.Time{}, domain.ErrUnauthenticated
	}
	return actor, time.Unix(claims.ExpiresAt, 0), nil
}

func (h streamHandler) writeAdmissionFailure(w http.ResponseWriter, r *http.Request, session streamSession, err error) {
	if !h.clock.Now().Before(session.endsAt) {
		err = domain.ErrDeadline
	} else if cause := context.Cause(session.ctx); cause != nil {
		err = cause
		if errors.Is(cause, context.Canceled) {
			err = domain.ErrUnavailable
		}
	}
	writeStreamFailure(w, r, err)
}

func (h streamHandler) allowOrigin(w http.ResponseWriter, r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 || (len(origins) == 1 && origins[0] == "") {
		return true
	}
	if len(origins) != 1 || origins[0] == "null" || origins[0] == "*" || origins[0] != h.origin {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", h.origin)
	return true
}

func writeStreamFailure(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() != nil {
		return
	}
	switch {
	case errors.Is(err, outbound.ErrStreamCapacity):
		writeStreamError(w, response.CodeRateLimitExceeded, "too many streams")
		return
	case errors.Is(err, domain.ErrDeadline):
		err = domain.ErrUnauthenticated
	case errors.Is(err, context.DeadlineExceeded):
		err = domain.ErrUnavailable
	}
	code, message := realtimeErrorCode(err)
	writeStreamError(w, code, message)
}

// Stream admission failures are JSON. Established streams never use this writer.
func writeStreamError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.GetHTTPStatus(code))
	_ = json.NewEncoder(w).Encode(response.APIResponse{Status: "error", Code: code, Msg: message})
}

func supportsFlush(w http.ResponseWriter) bool {
	for {
		switch writer := w.(type) {
		case interface{ FlushError() error }, http.Flusher:
			return true
		case interface{ Unwrap() http.ResponseWriter }:
			w = writer.Unwrap()
		default:
			return false
		}
	}
}

func eventFrame(event string, version usecase.Version, payload any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return "event: " + event + "\nid: " + version.String() + "\ndata: " + string(data) + "\n\n", nil
}

func (h streamHandler) writeChanges(w *sseWriter, session streamSession, sub outbound.StreamSubscription, last usecase.Version) {
	heartbeatAt := h.clock.Now().Add(heartbeatInterval)
	for session.ctx.Err() == nil {
		if delay := heartbeatAt.Sub(h.clock.Now()); delay > 0 {
			wait, cancel := h.withTimeout(session.ctx, delay)
			next, err := sub.Next(wait)
			waitErr := wait.Err()
			cancel()
			if err == nil {
				version := usecase.Version(next)
				if version <= last {
					continue
				}
				frame, err := eventFrame("notification.changed", version, struct {
					Version usecase.Version `json:"version"`
				}{Version: version})
				if err != nil || h.writeFrame(w, session, frame) != nil {
					return
				}
				last = version
				continue
			}
			if session.ctx.Err() != nil || waitErr == nil || !errors.Is(err, waitErr) {
				return
			}
		}

		if err := h.writeFrame(w, session, ": heartbeat\n\n"); err != nil {
			return
		}
		heartbeatAt = h.clock.Now().Add(heartbeatInterval)
	}
}

func (h streamHandler) writeFrame(w *sseWriter, session streamSession, frame string) error {
	if err := session.ctx.Err(); err != nil {
		return err
	}
	remaining := session.endsAt.Sub(h.clock.Now())
	if remaining <= 0 {
		return domain.ErrDeadline
	}
	deadline := time.Now().Add(min(remaining, streamIOTimeout))
	if earlier, ok := session.ctx.Deadline(); ok && earlier.Before(deadline) {
		deadline = earlier
	}
	// Bound the fresh revocation lookup as part of this output attempt.
	checkCtx, cancel := context.WithDeadline(session.ctx, deadline)
	err := auth.CheckOutput(checkCtx, session.actor, session.admittedAt, h.clock.Now(), h.revocations)
	checkErr := checkCtx.Err()
	cancel()
	if err != nil || checkErr != nil {
		if err == nil {
			err = checkErr
		}
		return err
	}
	if err := session.ctx.Err(); err != nil {
		return err
	}
	if now := h.clock.Now(); now.Before(session.admittedAt) || !now.Before(session.endsAt) {
		return domain.ErrDeadline
	}
	if !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	w.writeFailed = true
	if err := w.controller.SetWriteDeadline(deadline); err != nil {
		return err
	}

	firstFrame := !w.started
	if firstFrame {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache,no-transform")
		w.Header().Set("X-Accel-Buffering", "no")
		w.started = true
	}
	n, err := w.Write([]byte(frame))
	if err != nil {
		return err
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	if err := w.controller.Flush(); err != nil {
		return err
	}
	if firstFrame {
		if transport, ok := w.ResponseWriter.(ginStreamWriter); ok {
			response.StreamEstablished(transport.context)
		}
	}
	err = w.controller.SetWriteDeadline(time.Time{})
	w.writeFailed = err != nil
	return err
}

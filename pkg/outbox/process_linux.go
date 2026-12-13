package outbox

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/IBM/sarama"
)

// ProcessConfig is trusted composition input. Credentials belong only in the
// private Configuration frame, never Args. Environment and extra FDs are not inherited.
type ProcessConfig struct {
	Path               string
	Args               []string
	Capacity, MaxFrame int
	Deadline, Cleanup  time.Duration
	Configuration      json.RawMessage
}
type ProcessSender struct {
	done      chan struct{}
	config    ProcessConfig
	slots     chan struct{}
	stop      chan struct{}
	once      sync.Once
	mu        sync.Mutex
	unhealthy bool
	bound     bool
	active    sync.WaitGroup
	stats     ProcessStats
}
type ProcessStats struct {
	Starts, Reaped uint64
	MaxRSSKiB      int64
	TotalDuration  time.Duration
}

func (s *ProcessSender) Stats() ProcessStats { s.mu.Lock(); defer s.mu.Unlock(); return s.stats }

type WireRequest struct {
	Publication   Record
	Configuration json.RawMessage
}

func NewProcessSender(c ProcessConfig) (*ProcessSender, error) {
	if !filepath.IsAbs(c.Path) || c.Capacity < 1 || c.Capacity > 100 || c.MaxFrame < 1024 || c.MaxFrame > 32<<20 || c.Deadline <= 0 || c.Cleanup <= 0 || len(c.Args) > 16 || len(c.Configuration) > c.MaxFrame {
		return nil, ErrInvalid
	}
	for _, a := range c.Args {
		if len(a) > 4096 {
			return nil, ErrInvalid
		}
	}
	c.Args = append([]string(nil), c.Args...)
	c.Configuration = append([]byte(nil), c.Configuration...)
	return &ProcessSender{config: c, slots: make(chan struct{}, c.Capacity), stop: make(chan struct{}), done: make(chan struct{})}, nil
}

// A process sender has one runner owner; sharing it would invalidate capacity-first claims.
func (s *ProcessSender) bindRunner() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bound || s.unhealthy {
		return ErrInvalid
	}
	select {
	case <-s.stop:
		return ErrInvalid
	default:
	}
	if len(s.slots) != 0 {
		return ErrInvalid
	}
	s.bound = true
	return nil
}

func (s *ProcessSender) Bounds() (time.Duration, time.Duration) {
	return s.config.Deadline, s.config.Cleanup
}
func (s *ProcessSender) Capacity() int { return cap(s.slots) }
func (s *ProcessSender) Active() int   { return len(s.slots) }
func (s *ProcessSender) Close(ctx context.Context) error {
	s.mu.Lock()
	s.once.Do(func() { close(s.stop); go func() { s.active.Wait(); close(s.done) }() })
	s.mu.Unlock()
	select {
	case <-s.done:
		s.mu.Lock()
		bad := s.unhealthy
		s.mu.Unlock()
		if bad {
			return ErrUnhealthy
		}
		return nil
	case <-ctx.Done():
		return ErrUnhealthy
	}
}
func WriteFrame(w io.Writer, v any, max int) error {
	b, e := json.Marshal(v)
	if e != nil || len(b) > max {
		return ErrInvalid
	}
	h := [4]byte{}
	binary.BigEndian.PutUint32(h[:], uint32(len(b)))
	if e = writeAll(w, h[:]); e == nil {
		e = writeAll(w, b)
	}
	if e != nil {
		return ErrUncertain
	}
	return nil
}
func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, e := w.Write(b)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func ReadFrame(r io.Reader, v any, max int) error {
	var h [4]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return ErrUncertain
	}
	n := binary.BigEndian.Uint32(h[:])
	if n == 0 || uint64(n) > uint64(max) {
		return ErrInvalid
	}
	b := make([]byte, int(n))
	if _, e := io.ReadFull(r, b); e != nil {
		return ErrUncertain
	}
	if json.Unmarshal(b, v) != nil {
		return ErrInvalid
	}
	return nil
}
func (s *ProcessSender) Send(ctx context.Context, p Publication) (Result, error) {
	s.mu.Lock()
	select {
	case <-s.stop:
		s.mu.Unlock()
		return Result{}, ErrUnhealthy
	default:
	}
	if s.unhealthy {
		s.mu.Unlock()
		return Result{}, ErrUnhealthy
	}
	select {
	case s.slots <- struct{}{}:
	default:
		s.mu.Unlock()
		return Result{}, ErrCapacity
	}
	s.active.Add(1)
	s.mu.Unlock()
	sendCtx, cancel := context.WithTimeout(ctx, s.config.Deadline)
	defer cancel()
	ctx = sendCtx
	reaped := true
	defer func() {
		s.active.Done()
		if reaped {
			<-s.slots
		}
	}()
	if len(p.record.Input.Payload) > s.config.MaxFrame {
		return Result{}, ErrInvalid
	}
	req := WireRequest{p.Record(), s.config.Configuration}
	data, e := json.Marshal(req)
	if e != nil || len(data) > s.config.MaxFrame {
		return Result{}, ErrInvalid
	}
	if e = ctx.Err(); e != nil {
		return Result{}, e
	}
	// Linux parent-death signal belongs to the creating OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	in, cin, e := os.Pipe()
	if e != nil {
		return Result{}, ErrUncertain
	}
	defer in.Close()
	defer cin.Close()
	cout, out, e := os.Pipe()
	if e != nil {
		return Result{}, ErrUncertain
	}
	defer cout.Close()
	defer out.Close()
	cmd := exec.Command(s.config.Path, s.config.Args...)
	cmd.Env = []string{"LANG=C", "LC_ALL=C"}
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if cmd.Start() != nil {
		return Result{Outcome: Deferred}, nil
	}
	in.Close()
	out.Close()
	reaped = false
	started := time.Now()
	s.mu.Lock()
	s.stats.Starts++
	s.mu.Unlock()
	wrote := make(chan error, 1)
	go func() { wrote <- WriteFrame(cin, req, s.config.MaxFrame); cin.Close() }()
	type reply struct {
		v Result
		e error
	}
	read := make(chan reply, 1)
	go func() { var v Result; e := ReadFrame(cout, &v, s.config.MaxFrame); read <- reply{v, e} }()
	deadline := time.NewTimer(s.config.Deadline)
	defer deadline.Stop()
	var result Result
	var writeErr, readErr error
	var gotWrite, gotRead bool
	aborted := false
	for !gotWrite || !gotRead {
		select {
		case writeErr = <-wrote:
			gotWrite = true
			wrote = nil
		case v := <-read:
			result = v.v
			readErr = v.e
			gotRead = true
			read = nil
		case <-ctx.Done():
			aborted = true
		case <-s.stop:
			aborted = true
		case <-deadline.C:
			aborted = true
		}
		if aborted {
			break
		}
	}
	// No waiter has run: even an exited child still reserves its PID/PGID.
	// Signal exactly once BEFORE starting Wait; never signal a numeric group after reaping.
	life := childLifecycle{
		terminate: func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) },
		wait: func() error {
			e := cmd.Wait()
			s.mu.Lock()
			s.stats.Reaped++
			s.stats.TotalDuration += time.Since(started)
			if cmd.ProcessState != nil {
				if u, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok && u.Maxrss > s.stats.MaxRSSKiB {
					s.stats.MaxRSSKiB = u.Maxrss
				}
			}
			s.mu.Unlock()
			return e
		},
	}
	waited := life.stopAndReap()
	cin.Close()
	cout.Close()
	cleanup := time.NewTimer(s.config.Cleanup)
	defer cleanup.Stop()
	gotWait := false
	for !gotWait || !gotWrite || !gotRead {
		select {
		case <-waited:
			gotWait = true
			waited = nil
		case writeErr = <-wrote:
			gotWrite = true
			wrote = nil
		case v := <-read:
			result = v.v
			readErr = v.e
			gotRead = true
			read = nil
		case <-cleanup.C:
			s.mu.Lock()
			s.unhealthy = true
			s.mu.Unlock()
			return Result{}, ErrUnhealthy
		}
	}
	reaped = true
	if aborted || writeErr != nil || readErr != nil {
		return Result{Outcome: Uncertain}, ErrUncertain
	}
	// ServeSender writes its one result only after transport Send and Close finish.
	// The supervisor then terminates the helper; its exit code cannot replace that result.
	if result.Outcome != Acknowledged && result.Outcome != Retryable && result.Outcome != Uncertain && result.Outcome != Deferred {
		return Result{Outcome: Uncertain}, ErrUncertain
	}
	if result.Outcome == Acknowledged && (result.Ack.Partition < 0 || result.Ack.Offset < 0) {
		return Result{Outcome: Uncertain}, ErrUncertain
	}

	return result, nil
}

// childLifecycle owns the only Wait call and the only numeric group signal.
// All callers share one completion; observing/recycling a reaped PID cannot trigger another signal.
type childLifecycle struct {
	mu        sync.Mutex
	terminate func() error
	wait      func() error
	done      chan error
}

func (c *childLifecycle) stopAndReap() <-chan error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.done != nil {
		return c.done
	}
	c.done = make(chan error, 1)
	_ = c.terminate()
	go func() { c.done <- c.wait(); close(c.done) }()
	return c.done
}

type Transport interface {
	Send(Record) (Ack, error)
	Close() error
}

// ServeSender runs only in a supervised child: Send and Close may block.
func ServeSender(in io.Reader, out io.Writer, max int, factory func(json.RawMessage) (Transport, error)) error {
	var req WireRequest
	if ReadFrame(in, &req, max) != nil {
		return ErrInvalid
	}
	t, e := factory(req.Configuration)
	if e != nil {
		return WriteFrame(out, Result{Outcome: Deferred}, max)
	}
	ack, e := t.Send(req.Publication)
	r := Result{Outcome: Acknowledged, Ack: ack}
	if e != nil {
		r.Outcome = Uncertain
	}
	if closeErr := t.Close(); closeErr != nil && r.Outcome != Acknowledged {
		r.Outcome = Uncertain
	}
	return WriteFrame(out, r, max)
}

type SaramaTransport struct{ producer sarama.SyncProducer }

func NewSaramaTransport(brokers []string, c *sarama.Config) (*SaramaTransport, error) {
	if c == nil {
		return nil, ErrInvalid
	}
	// Copy caller configuration; retain authentication and reviewed transport settings.
	cfg := *c
	cfg.Producer.RequiredAcks = sarama.WaitForAll
	cfg.Producer.Idempotent = true
	cfg.Producer.Return.Successes = true
	cfg.Producer.Return.Errors = true
	cfg.Net.MaxOpenRequests = 1
	if cfg.Producer.Retry.Max < 1 {
		cfg.Producer.Retry.Max = 1
	}
	p, e := sarama.NewSyncProducer(brokers, &cfg)
	if e != nil {
		return nil, ErrUncertain
	}
	return &SaramaTransport{p}, nil
}
func (t *SaramaTransport) Send(r Record) (Ack, error) {
	p, o, e := t.producer.SendMessage(&sarama.ProducerMessage{Topic: r.Input.Destination, Key: sarama.ByteEncoder([]byte(r.Input.Key)), Value: sarama.ByteEncoder(r.Input.Payload)})
	if e != nil {
		return Ack{}, ErrUncertain
	}
	return Ack{p, o}, nil
}
func (t *SaramaTransport) Close() error {
	if t.producer.Close() != nil {
		return ErrUncertain
	}
	return nil
}

var _ Sender = (*ProcessSender)(nil)

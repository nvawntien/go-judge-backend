package outbox

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/IBM/sarama"
)

type helperConfig struct{ Marker, SecretPath string }
type fakeTransport struct{ mode string }

func (t fakeTransport) Send(Record) (Ack, error) {
	if t.mode == "hang_send" {
		select {}
	}
	return Ack{3, 17}, nil
}
func (t fakeTransport) Close() error {
	if t.mode == "hang_close" {
		select {}
	}
	return nil
}
func TestProcessHelper(t *testing.T) {
	index := -1
	for i, a := range os.Args {
		if a == "--" {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	mode := os.Args[index+1]
	if mode == "reaper" {
		if helperReaper(os.Args[index+2]) != nil {
			syscall.Exit(2)
		}
		syscall.Exit(0)
	}
	if mode == "parent" {
		c := helperProcessConfig("hang_send", 3*time.Second)
		c.Configuration, _ = json.Marshal(helperConfig{Marker: os.Args[index+2]})
		s, _ := NewProcessSender(c)
		_, _ = s.Send(context.Background(), Publication{})
		syscall.Exit(2)
	}
	if mode == "no_read" {
		select {}
	}
	if mode == "oversized" {
		var h [4]byte
		binary.BigEndian.PutUint32(h[:], 1<<30)
		_, _ = os.Stdout.Write(h[:])
		syscall.Exit(0)
	}
	err := ServeSender(os.Stdin, os.Stdout, 8<<20, func(raw json.RawMessage) (Transport, error) {
		var cfg helperConfig
		if json.Unmarshal(raw, &cfg) != nil {
			return nil, ErrInvalid
		}
		if os.Geteuid() == 0 || os.Getenv("DATABASE_PASSWORD") != "" {
			return nil, ErrInvalid
		}
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "LANG=") && !strings.HasPrefix(e, "LC_ALL=") {
				return nil, ErrInvalid
			}
		}
		fs, _ := os.ReadDir("/proc/self/fd")
		for _, f := range fs {
			target, _ := os.Readlink("/proc/self/fd/" + f.Name())
			if cfg.SecretPath != "" && target == cfg.SecretPath {
				return nil, ErrInvalid
			}
		}
		if cfg.Marker != "" {
			if publishPIDMarker(cfg.Marker, os.Getpid(), os.Rename) != nil {
				return nil, ErrInvalid
			}
		}
		fmt.Fprintln(os.Stderr, "synthetic diagnostic that must never escape")
		if mode == "hang_init" {
			select {}
		}
		if mode == "sarama_init" {
			c := sarama.NewConfig()
			c.Net.DialTimeout = 50 * time.Millisecond
			c.Net.ReadTimeout = 50 * time.Millisecond
			c.Net.WriteTimeout = 50 * time.Millisecond
			c.Metadata.Retry.Max = 0
			c.Producer.Retry.Max = 0
			c.Producer.Return.Successes = true
			return NewSaramaTransport([]string{"127.0.0.1:0"}, c)
		}
		return fakeTransport{mode}, nil
	})
	if err != nil {
		syscall.Exit(2)
	}
	syscall.Exit(0)
}
func helperProcessConfig(mode string, d time.Duration) ProcessConfig {
	path, _ := os.Executable()
	return ProcessConfig{Path: path, Args: []string{"-test.run=^TestProcessHelper$", "--", mode}, Capacity: 1, MaxFrame: 8 << 20, Deadline: d, Cleanup: time.Second, Configuration: []byte(`{}`)}
}
func samplePublication(t *testing.T) Publication {
	r := registry(t, "v")
	v := batch(t, r, "42", "v1").Records()[0]
	v.Sequence = 1
	p, e := r.FromRecord(v)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestProcessNormalIsolationAndInitialization(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("non-root evidence must run as non-root")
	}
	t.Setenv("DATABASE_PASSWORD", "synthetic-not-a-credential")
	f, e := os.CreateTemp(t.TempDir(), "not-inherited")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	c := helperProcessConfig("normal", 3*time.Second)
	c.Configuration, _ = json.Marshal(helperConfig{SecretPath: f.Name()})
	s, e := NewProcessSender(c)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		r, e := s.Send(context.Background(), samplePublication(t))
		if e != nil || r.Outcome != Acknowledged || r.Ack.Offset != 17 {
			t.Fatal(r, e)
		}
		if s.Active() != 0 {
			t.Fatal("slot returned before reaping")
		}
	}
	st := s.Stats()
	if st.Starts != 3 || st.Reaped != 3 {
		t.Fatal(st)
	}
	t.Logf("non-root helpers: starts=%d reaped=%d peak_RSS_KiB=%d total_elapsed=%s", st.Starts, st.Reaped, st.MaxRSSKiB, st.TotalDuration)
	init, _ := NewProcessSender(helperProcessConfig("sarama_init", 3*time.Second))
	r, e := init.Send(context.Background(), samplePublication(t))
	if e != nil || r.Outcome != Deferred {
		t.Fatal("connection initialization failure not bounded", r, e)
	}
	t.Logf("real Sarama refused-endpoint initialization: %+v", init.Stats())
}
func TestProcessDeadlineHungSendCloseAndIPC(t *testing.T) {
	for _, mode := range []string{"hang_send", "hang_close", "hang_init", "no_read", "oversized"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := NewProcessSender(helperProcessConfig(mode, 250*time.Millisecond))
			start := time.Now()
			_, e := s.Send(context.Background(), samplePublication(t))
			if !errors.Is(e, ErrUncertain) {
				t.Fatal(e)
			}
			if time.Since(start) > 2*time.Second || s.Active() != 0 || s.Stats().Reaped != 1 {
				t.Fatal("cleanup unbounded", s.Stats())
			}
			if strings.Contains(e.Error(), "synthetic diagnostic") {
				t.Fatal("diagnostic leak")
			}
		})
	}
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], 999999)
	if ReadFrame(bytes.NewReader(h[:]), new(Result), 1024) != ErrInvalid {
		t.Fatal("unbounded frame accepted")
	}
	c := helperProcessConfig("normal", time.Second)
	c.MaxFrame = 1024
	s, _ := NewProcessSender(c)
	p := samplePublication(t)
	p.record.Input.Payload = make([]byte, 1025)
	if _, e := s.Send(context.Background(), p); e != ErrInvalid || s.Stats().Starts != 0 {
		t.Fatal("oversized request launched helper")
	}
}

// Publish only a complete PID. A readable empty or partial marker can make the
// reaper fail, or worse, target a different PID while the helper is still writing.
func publishPIDMarker(path string, pid int, rename func(string, string) error) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pid-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(strconv.Itoa(pid)); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return rename(f.Name(), path)
}

func TestPIDMarkerPublishesOnlyCompleteIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pid")
	wantPID := os.Getpid()
	renamed := false
	err := publishPIDMarker(path, wantPID, func(stagedPath, finalPath string) error {
		// The writer cannot publish until these checks finish and we rename.
		if filepath.Dir(stagedPath) != dir || finalPath != path {
			t.Fatalf("unexpected rename paths %q -> %q", stagedPath, finalPath)
		}
		if _, err := os.Lstat(finalPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("final marker must be absent before rename, got %v", err)
		}
		data, err := os.ReadFile(stagedPath)
		if err != nil || string(data) != strconv.Itoa(wantPID) {
			t.Fatalf("staged PID = %q, want %d, read error %v", data, wantPID, err)
		}
		staged, err := os.Stat(stagedPath)
		if err != nil {
			t.Fatal(err)
		}
		if got := staged.Mode().Perm(); got != 0600 {
			t.Fatalf("staged marker permissions = %04o, want 0600", got)
		}
		fds, err := os.ReadDir("/proc/self/fd")
		if err != nil {
			t.Fatal(err)
		}
		for _, fd := range fds {
			info, err := os.Stat(filepath.Join("/proc/self/fd", fd.Name()))
			if errors.Is(err, os.ErrNotExist) {
				continue // A descriptor can close after ReadDir.
			}
			if err != nil {
				t.Fatal(err)
			}
			if os.SameFile(info, staged) {
				t.Fatalf("staged marker still open on descriptor %s", fd.Name())
			}
		}
		renamed = true
		return os.Rename(stagedPath, finalPath)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !renamed {
		t.Fatal("marker writer bypassed the rename")
	}
	// waitMarker reads once before checking cancellation. A missing marker
	// after the synchronous rename must fail immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pid, err := waitMarker(ctx, path)
	if err != nil || pid != wantPID {
		t.Fatalf("published PID = %d, want %d, read error %v", pid, wantPID, err)
	}
}

func waitMarker(ctx context.Context, path string) (int, error) {
	for {
		b, e := os.ReadFile(path)
		if e == nil {
			return strconv.Atoi(string(b))
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}
func TestProcessCapacityCancellationAndShutdown(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		t.Run(fmt.Sprint(shutdown), func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "pid")
			c := helperProcessConfig("hang_send", 3*time.Second)
			c.Configuration, _ = json.Marshal(helperConfig{Marker: marker})
			s, _ := NewProcessSender(c)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			p := samplePublication(t)
			go func() { _, e := s.Send(ctx, p); done <- e }()
			limit, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			pid, e := waitMarker(limit, marker)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = s.Send(context.Background(), p); e != ErrCapacity || s.Active() != 1 {
				t.Fatal("capacity not bounded", e)
			}
			if shutdown {
				if e = s.Close(limit); e != nil {
					t.Fatal(e)
				}
			} else {
				cancel()
			}
			if e = <-done; !errors.Is(e, ErrUncertain) {
				t.Fatal(e)
			}
			if syscall.Kill(pid, 0) != syscall.ESRCH || s.Active() != 0 {
				t.Fatal("child not reaped")
			}
			if !shutdown {
				if e = s.Close(limit); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}

// A local subprocess acts as init/subreaper; this is process-local state, not a host change.
func helperReaper(dir string) error {
	_, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, 36, 1, 0, 0, 0, 0)
	if errno != 0 {
		return errno
	}
	marker := filepath.Join(dir, "pid")
	path, _ := os.Executable()
	parent := exec.Command(path, "-test.run=^TestProcessHelper$", "--", "parent", marker)
	parent.Env = []string{"LANG=C", "LC_ALL=C"}
	if parent.Start() != nil {
		return ErrUncertain
	}
	defer parent.Process.Kill()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	pid, e := waitMarker(ctx, marker)
	if e != nil {
		_ = parent.Process.Kill()
		_ = parent.Wait()
		return e
	}
	_ = parent.Process.Kill()
	_ = parent.Wait()
	for {
		var status syscall.WaitStatus
		n, e := syscall.Wait4(pid, &status, syscall.WNOHANG, nil)
		if n == pid {
			if status.Signal() != syscall.SIGKILL {
				return ErrUncertain
			}
			return nil
		}
		if e != nil && e != syscall.EINTR {
			return e
		}
		select {
		case <-ctx.Done():
			_ = syscall.Kill(pid, syscall.SIGKILL)
			return ctx.Err()
		case <-time.After(5 * time.Millisecond):
		}
	}
}
func TestProcessParentDeathAndReaping(t *testing.T) {
	path, _ := os.Executable()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-test.run=^TestProcessHelper$", "--", "reaper", t.TempDir())
	cmd.Env = []string{"LANG=C", "LC_ALL=C"}
	if e := cmd.Run(); e != nil {
		t.Fatal("parent-death helper/reaper failed", e)
	}
	t.Log("parent death: child killed by kernel SIGKILL and reaped by isolated non-root subreaper")
}

func TestProcessConfigurationAndUnhealthyClose(t *testing.T) {
	c := helperProcessConfig("normal", time.Second)
	c.Configuration = make([]byte, c.MaxFrame+1)
	if _, e := NewProcessSender(c); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	c = helperProcessConfig("normal", time.Second)
	c.Args = append(c.Args, strings.Repeat("x", 4097))
	if _, e := NewProcessSender(c); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	c = helperProcessConfig("normal", time.Second)
	s, _ := NewProcessSender(c)
	s.mu.Lock()
	s.unhealthy = true
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := s.Close(ctx); !errors.Is(e, ErrUnhealthy) {
		t.Fatal("cleanup failure hidden", e)
	}
	p := DefaultPolicy()
	p.Capacity = 1
	p.CleanupTimeout = time.Millisecond
	if _, e := NewRunner(&modelStore{}, s, WallClock{}, p, "test"); !errors.Is(e, ErrInvalid) {
		t.Fatal("cleanup margin mismatch", e)
	}
}

func TestProcessSingleRunnerCapacityOwner(t *testing.T) {
	c := helperProcessConfig("normal", time.Second)
	s, e := NewProcessSender(c)
	if e != nil {
		t.Fatal(e)
	}
	p := DefaultPolicy()
	p.Capacity = 1
	m := newModel(registry(t, "v"))
	if _, e = NewRunner(m, s, WallClock{}, p, "first"); e != nil {
		t.Fatal(e)
	}
	if _, e = NewRunner(m, s, WallClock{}, p, "second"); !errors.Is(e, ErrInvalid) {
		t.Fatal("shared sender would overclaim", e)
	}
	if e = s.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
}

func TestCleanupCannotSignalRecycledIdentity(t *testing.T) {
	var signals atomic.Int32
	var recycled atomic.Bool
	c := childLifecycle{
		terminate: func() error {
			if recycled.Load() {
				t.Error("signal targeted recycled identity")
			}
			signals.Add(1)
			return nil
		},
		wait: func() error { recycled.Store(true); return nil },
	}
	done := c.stopAndReap()
	<-done
	var callers sync.WaitGroup
	for i := 0; i < 32; i++ {
		callers.Add(1)
		go func() { defer callers.Done(); <-c.stopAndReap() }()
	}
	callers.Wait()
	if signals.Load() != 1 {
		t.Fatal("cleanup signaled after first reaping", signals.Load())
	}
}

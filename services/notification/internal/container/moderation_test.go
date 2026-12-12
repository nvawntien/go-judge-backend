package container

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
)

type lifecycleGroup struct {
	sarama.ConsumerGroup
	failure      error
	active       context.Context
	closed       atomic.Bool
	errors       chan error
	closeStarted chan struct{}
	closeRelease <-chan struct{}
	closeDone    chan struct{}
}

func (g *lifecycleGroup) Consume(ctx context.Context, _ []string, h sarama.ConsumerGroupHandler) error {
	if g.failure != nil {
		return g.failure
	}
	g.active = ctx
	if err := h.Setup(nil); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}
func (g *lifecycleGroup) Errors() <-chan error { return g.errors }
func (g *lifecycleGroup) Close() error {
	if g.closeStarted != nil {
		close(g.closeStarted)
	}
	if g.closeRelease != nil {
		<-g.closeRelease
	}
	g.closed.Store(true)
	if g.closeDone != nil {
		close(g.closeDone)
	}
	return nil
}

func TestModerationWorkerUsesExistingAppLifecycle(t *testing.T) {
	group := &lifecycleGroup{errors: make(chan error)}
	stopped := atomic.Bool{}
	app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}, stop: func() { stopped.Store(true) }}
	// No record is delivered: this test verifies joining/cancellation only. Real
	// schema/transactions use the existing registered moderation SQL tests.
	if err := app.EnableModeration(context.Background(), context.Background(), &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group); err != nil {
		t.Fatal(err)
	}
	if !app.Config.Moderation || app.Config.Email || app.Config.Digest || app.Config.Reminders {
		t.Fatal("wrong feature activation")
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !stopped.Load() || !group.closed.Load() {
		t.Fatal("consumer/hub shutdown not joined")
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
func TestModerationStartupFailureDoesNotClaimReady(t *testing.T) {
	group := &lifecycleGroup{failure: domain.ErrUnavailable, errors: make(chan error)}
	app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
	err := app.EnableModeration(context.Background(), context.Background(), &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group)
	if !errors.Is(err, domain.ErrUnavailable) || app.Config.Moderation {
		t.Fatalf("unready worker accepted: %v", err)
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !group.closed.Load() {
		t.Fatal("failed startup leaked consumer group")
	}
}
func TestDisabledAppCannotEnableModeration(t *testing.T) {
	group := &lifecycleGroup{closeDone: make(chan struct{})}
	app := &App{Config: DefaultConfig()}
	if app.EnableModeration(context.Background(), context.Background(), &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group) == nil {
		t.Fatal("disabled app accepted consumer")
	}
	select {
	case <-group.closeDone:
	case <-time.After(time.Second):
		t.Fatal("rejected consumer not closed")
	}
}

func TestModerationStartupBudgetDoesNotBecomeWorkerLifetime(t *testing.T) {
	group := &lifecycleGroup{errors: make(chan error)}
	app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
	startup, cancelStartup := context.WithCancel(context.Background())
	if err := app.EnableModeration(context.Background(), startup, &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group); err != nil {
		cancelStartup()
		t.Fatal(err)
	}
	cancelStartup()
	if group.active.Err() != nil {
		t.Fatal("worker inherited expired startup budget")
	}
	if err := app.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestModerationInvalidAssetsCannotBlockStartupOnUnusedGroupClose(t *testing.T) {
	started, release, closed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	group := &lifecycleGroup{closeStarted: started, closeRelease: release, closeDone: closed}
	app := &App{Config: Config{Inbox: true, Realtime: true}, Server: &http.Server{}}
	startup, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := app.EnableModeration(context.Background(), startup, &pgxpool.Pool{}, fstest.MapFS{}, group)
	if !errors.Is(err, domain.ErrUnavailable) || time.Since(start) > time.Second {
		close(release)
		t.Fatalf("failed startup waited for unused group: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("unused group cleanup not initiated")
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("unused group cleanup leaked")
	}
}

type cancelOnOpenFS struct {
	fs.FS
	cancel context.CancelFunc
}

func (f cancelOnOpenFS) Open(name string) (fs.File, error) {
	f.cancel()
	return f.FS.Open(name)
}

func TestModerationExpiredStartupNeverLaunchesWorker(t *testing.T) {
	for _, stage := range []string{"already canceled", "already expired", "during decoder construction", "lifetime canceled"} {
		t.Run(stage, func(t *testing.T) {
			startup, stopStartup := context.WithCancel(context.Background())
			defer stopStartup()
			lifetime, stopLifetime := context.WithCancel(context.Background())
			defer stopLifetime()
			var assets fs.FS = os.DirFS(testkit.EventAssets())
			switch stage {
			case "already canceled":
				stopStartup()
			case "already expired":
				var cancel context.CancelFunc
				startup, cancel = context.WithDeadline(context.Background(), time.Unix(1, 0))
				defer cancel()
			case "during decoder construction":
				assets = cancelOnOpenFS{FS: assets, cancel: stopStartup}
			case "lifetime canceled":
				stopLifetime()
			}
			closed := make(chan struct{})
			group := &lifecycleGroup{errors: make(chan error), closeDone: closed}
			app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
			err := app.EnableModeration(lifetime, startup, &pgxpool.Pool{}, assets, group)
			if !errors.Is(err, domain.ErrUnavailable) || app.Config.Moderation || app.workerDone != nil || app.WorkerErrors != nil {
				_ = app.Close(context.Background())
				t.Fatalf("expired startup launched or enabled a worker: %v", err)
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("unused group was not closed")
			}
		})
	}
}

type cancelBeforeReadyGroup struct {
	lifecycleGroup
	cancel context.CancelFunc
}

func (g *cancelBeforeReadyGroup) Consume(ctx context.Context, _ []string, h sarama.ConsumerGroupHandler) error {
	g.cancel()
	if err := h.Setup(nil); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestModerationCanceledReadinessCannotEnableWorker(t *testing.T) {
	for _, phase := range []string{"startup", "worker lifetime"} {
		t.Run(phase, func(t *testing.T) {
			startup, stopStartup := context.WithCancel(context.Background())
			defer stopStartup()
			lifetime, stopLifetime := context.WithCancel(context.Background())
			defer stopLifetime()
			cancel := stopStartup
			if phase == "worker lifetime" {
				cancel = stopLifetime
			}
			group := &cancelBeforeReadyGroup{lifecycleGroup: lifecycleGroup{errors: make(chan error)}, cancel: cancel}
			app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
			err := app.EnableModeration(lifetime, startup, &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group)
			if !errors.Is(err, domain.ErrUnavailable) || app.Config.Moderation {
				_ = app.Close(context.Background())
				t.Fatalf("canceled readiness accepted: %v", err)
			}
			if err := app.Close(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !group.closed.Load() {
				t.Fatal("canceled worker was not joined")
			}
		})
	}
}

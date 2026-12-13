package container

import (
	"context"
	"net/http"
	"os"
	"testing"
	"testing/fstest"
	"time"

	"github.com/IBM/sarama"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/testkit"
)

func TestReminderIntakeUsesAppLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	app := &App{
		Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second},
		Server: &http.Server{},
	}
	group := &lifecycleGroup{errors: make(chan error)}
	if err := app.enableReminderIntake(ctx, &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), func(startup context.Context) (sarama.ConsumerGroup, error) {
		if _, ok := startup.Deadline(); !ok {
			t.Fatal("unbounded broker startup")
		}
		return group, nil
	}); err != nil {
		t.Fatal(err)
	}
	if app.Config.Moderation || app.Config.Digest || app.Config.Email || app.Config.Reminders {
		t.Fatal("intake activated delivery or an unrelated consumer")
	}
	if err := app.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if !group.closed.Load() || group.active.Err() == nil {
		t.Fatal("application returned before Reminder broker shutdown")
	}
}

func TestReminderIntakeValidatesBeforeOpeningKafka(t *testing.T) {
	app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
	open := func(context.Context) (sarama.ConsumerGroup, error) {
		t.Fatal("unexpected broker open")
		return nil, nil
	}
	if err := app.enableReminderIntake(t.Context(), &pgxpool.Pool{}, fstest.MapFS{}, open); err == nil || app.reminderDone != nil {
		t.Fatal("invalid contract assets admitted")
	}
	app.Config.Realtime = false
	if err := app.enableReminderIntake(t.Context(), &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), open); err == nil {
		t.Fatal("disabled Realtime admitted")
	}
}

func TestReminderIntakeJoinsGroupOnCancellationDuringOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	app := &App{Config: Config{Inbox: true, Realtime: true, ShutdownTimeout: time.Second}, Server: &http.Server{}}
	release := make(chan struct{})
	group := &lifecycleGroup{closeStarted: make(chan struct{}), closeRelease: release}
	err := app.enableReminderIntake(ctx, &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), func(context.Context) (sarama.ConsumerGroup, error) {
		cancel()
		return group, nil
	})
	if err == nil || app.reminderDone == nil {
		close(release)
		t.Fatal("lost cancelled broker ownership")
	}
	select {
	case <-group.closeStarted:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("group close did not start")
	}
	if err := app.Close(ctx); err == nil {
		close(release)
		t.Fatal("reported shutdown while group remained open")
	}
	close(release)
	if err := app.Close(t.Context()); err != nil || !group.closed.Load() || group.active != nil {
		t.Fatal("cancelled startup used group or failed to join close")
	}
}

package container

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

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
	if err := app.EnableReminderIntake(ctx, ctx, &pgxpool.Pool{}, os.DirFS(testkit.EventAssets()), group); err != nil {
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

package container

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestEmailShutdownJoinsWorkerBeforeClosingClients(t *testing.T) {
	app := &App{Config: DefaultConfig(), Server: &http.Server{}}
	exited := make(chan struct{})
	closed := make(chan bool, 1)
	app.startEmail(context.Background(), func(ctx context.Context) {
		<-ctx.Done()
		close(exited)
	}, func() {
		select {
		case <-exited:
			closed <- true
		default:
			closed <- false
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := app.Close(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case afterExit := <-closed:
		if !afterExit {
			t.Fatal("private clients closed before Email worker exit")
		}
	default:
		t.Fatal("shutdown returned before private clients closed")
	}
	select {
	case <-app.EmailErrors:
		t.Fatal("graceful cancellation was reported as worker failure")
	default:
	}
}

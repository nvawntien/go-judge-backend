package container

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestDigestRuntimeJoinsBeforeClosingClients(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	app := &App{Server: &http.Server{}, Config: DefaultConfig()}
	kafkaDone := make(chan struct{})
	app.workerDone = kafkaDone
	app.stop = func() { close(kafkaDone) }

	canceled, release, clientsClosed := make(chan struct{}), make(chan struct{}), make(chan struct{})
	app.startDigest(ctx, func(worker context.Context) {
		<-worker.Done()
		close(canceled)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}, func() { close(clientsClosed) })

	done := make(chan error, 1)
	go func() { done <- app.Close(ctx) }()
	select {
	case <-canceled:
	case <-ctx.Done():
		t.Fatal("shutdown did not cancel Digest")
	}
	select {
	case <-clientsClosed:
		t.Fatal("Digest closed its clients during an in-flight run")
	default:
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("shutdown did not join Digest")
	}
	select {
	case <-clientsClosed:
	default:
		t.Fatal("Digest clients were still open after shutdown")
	}
	if app.workerDone != kafkaDone {
		t.Fatal("Digest replaced the moderation worker slot")
	}
	select {
	case err := <-app.DigestErrors:
		t.Fatalf("normal cancellation was reported as worker failure: %v", err)
	default:
	}
}

func TestDigestRuntimeReportsUnexpectedExit(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	app := &App{Server: &http.Server{}, Config: DefaultConfig()}
	clientsClosed := make(chan struct{})
	app.startDigest(ctx, func(context.Context) {}, func() { close(clientsClosed) })
	select {
	case err := <-app.DigestErrors:
		if err == nil {
			t.Fatal("missing Digest worker failure")
		}
	case <-ctx.Done():
		t.Fatal("unexpected Digest exit was silent")
	}
	if err := app.Close(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-clientsClosed:
	default:
		t.Fatal("Digest clients were still open after joining")
	}
}

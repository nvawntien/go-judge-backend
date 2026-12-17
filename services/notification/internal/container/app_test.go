package container

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestNoWorkersUnderDefaultFlags(t *testing.T) {
	if _, e := New(context.Background(), DefaultConfig(), nil); e == nil {
		t.Fatal("missing schema gate")
	}
	if _, e := New(context.Background(), DefaultConfig(), func(context.Context) error { return errors.New("mismatch") }); e == nil {
		t.Fatal("ignored schema mismatch")
	}
	app, e := New(context.Background(), DefaultConfig(), func(context.Context) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/api/v1/notifications", "/events/notifications", "/internal/reminders"} {
		r := httptest.NewRecorder()
		app.Server.Handler.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		if r.Code != 404 {
			t.Fatal("feature route enabled")
		}
	}
	r := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(r, httptest.NewRequest("GET", "/healthz", nil))
	if r.Code != 200 {
		t.Fatal("health")
	}
	if e = app.Close(context.Background()); e != nil {
		t.Fatal(e)
	}
}

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type canceledSuccessTransport struct{ cancel context.CancelFunc }

func (rt canceledSuccessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.cancel()
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

type timeoutSuccessTransport struct{}

func (timeoutSuccessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
}

func TestCheckRejectsSuccessAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &http.Client{Transport: canceledSuccessTransport{cancel: cancel}}
	err := check(ctx, client, "https://notification-service/healthz", func(context.Context) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled successful response must fail closed: %v", err)
	}
}

func TestCheckRejectsSuccessAfterHTTPClientTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &http.Client{Timeout: 25 * time.Millisecond, Transport: timeoutSuccessTransport{}}
	err := check(ctx, client, "https://notification-service/healthz", func(context.Context) error { return nil })
	if err := ctx.Err(); err != nil {
		t.Fatalf("caller context should remain live after the HTTP client timeout: %v", err)
	}
	if err == nil {
		t.Fatal("HTTP 200 after the HTTP client timeout must fail")
	}
}

package container

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/IBM/sarama"
)

func TestIntegratedWorkersWaitForBoundListener(t *testing.T) {
	for _, mode := range []string{"rejected profile", "bind failure", "TLS failure", "serving"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			a := &App{Config: DefaultConfig(), Server: &http.Server{Addr: l.Addr().String()}}
			a.holdWorkers(ctx)
			ran := make(chan struct{}, 2)
			var closed atomic.Int32
			cleanup := func() { closed.Add(1) }
			task := func(ctx context.Context) { ran <- struct{}{}; <-ctx.Done() }
			a.startEmail(ctx, task, cleanup)
			a.startDigest(ctx, task, cleanup)
			defer a.Close(ctx)
			select {
			case <-ran:
				t.Fatal("started before listener")
			default:
			}
			switch mode {
			case "bind failure":
				if a.Server.ListenAndServeTLS("", "") == nil {
					t.Fatal("unexpected successful bind")
				}
			case "TLS failure":
				if a.Server.ServeTLS(l, "", "") == nil {
					t.Fatal("unexpected successful TLS setup")
				}
			case "serving":
				seed := httptest.NewTLSServer(nil)
				a.Server.TLSConfig = seed.TLS.Clone()
				seed.Close()
				done := make(chan error, 1)
				go func() { done <- a.Server.ServeTLS(l, "", "") }()
				for range 2 {
					select {
					case <-ran:
					case err := <-done:
						t.Fatal(err)
					case <-time.After(2 * time.Second):
						t.Fatal("worker still blocked")
					}
				}
				if err := a.Close(ctx); err != nil {
					t.Fatal(err)
				}
				if !errors.Is(<-done, http.ErrServerClosed) {
					t.Fatal("listener did not shut down")
				}
			}
			if err := a.Close(ctx); err != nil {
				t.Fatal(err)
			}
			if len(ran) != 0 || closed.Load() != 2 {
				t.Fatal("business work escaped failed assembly or clients leaked")
			}
		})
	}
}

type startupSession struct {
	sarama.ConsumerGroupSession
	ctx context.Context
}

func (s startupSession) Context() context.Context { return s.ctx }

type startupClaim struct {
	sarama.ConsumerGroupHandler
	calls int
}

func (c *startupClaim) ConsumeClaim(sarama.ConsumerGroupSession, sarama.ConsumerGroupClaim) error {
	c.calls++
	return nil
}

func TestClaimsWaitAndRespectRebalanceBeforeServing(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ready := make(chan struct{})
			claim := new(startupClaim)
			h := startupHandler{claim, ready}
			done := make(chan error, 1)
			go func() { done <- h.ConsumeClaim(startupSession{ctx: ctx}, nil) }()
			synctest.Wait()
			if claim.calls != 0 {
				t.Fatal("read before startup")
			}
			if revoke {
				cancel()
			}
			close(ready)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if revoke && claim.calls != 0 || !revoke && claim.calls != 1 {
				t.Fatal("wrong claim count", claim.calls)
			}
		})
	}
}

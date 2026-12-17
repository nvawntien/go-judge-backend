package container

import (
	"context"
	"errors"
	"net/http"
)

// App owns the HTTP listener and, for the minimum runtime, the version polling hub.
type App struct {
	design         bool
	syntheticMail  bool
	serving        <-chan struct{}
	Config         Config
	Server         *http.Server
	stop           context.CancelFunc
	done           <-chan struct{}
	workerDone     <-chan struct{}
	WorkerErrors   <-chan error
	digestStop     context.CancelFunc
	digestDone     <-chan struct{}
	DigestErrors   <-chan error
	emailStop      context.CancelFunc
	emailDone      <-chan struct{}
	EmailErrors    <-chan error
	reminderStop   context.CancelFunc
	reminderDone   <-chan struct{}
	ReminderErrors <-chan error
	reportStop     context.CancelFunc
	reportDone     <-chan struct{}
}

func New(ctx context.Context, cfg Config, verifySchema func(context.Context) error) (*App, error) {
	if e := cfg.Validate(); e != nil {
		return nil, e
	}
	if verifySchema == nil {
		return nil, errors.New("owning schema gate required")
	}
	if e := verifySchema(ctx); e != nil {
		return nil, e
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
	})
	return &App{Config: cfg, Server: &http.Server{Addr: cfg.ListenAddress, Handler: mux, ReadHeaderTimeout: cfg.ShutdownTimeout, ReadTimeout: cfg.ShutdownTimeout, WriteTimeout: cfg.ShutdownTimeout, IdleTimeout: cfg.ShutdownTimeout}}, nil
}
func (a *App) Close(ctx context.Context) error {
	bounded, cancel := context.WithTimeout(ctx, a.Config.ShutdownTimeout)
	defer cancel()
	if a.stop != nil {
		a.stop()
	}
	if a.digestStop != nil {
		a.digestStop()
	}
	if a.emailStop != nil {
		a.emailStop()
	}
	if a.reportStop != nil {
		a.reportStop()
	}
	if a.reminderStop != nil {
		a.reminderStop()
	}
	err := a.Server.Shutdown(bounded)
	if err != nil {
		_ = a.Server.Close()
	}
	if a.done != nil {
		select {
		case <-a.done:
		case <-bounded.Done():
			if err == nil {
				err = bounded.Err()
			}
		}
	}
	if a.workerDone != nil {
		select {
		case <-a.workerDone:
		case <-bounded.Done():
			err = errors.Join(err, bounded.Err())
		}
	}
	if a.digestDone != nil {
		select {
		case <-a.digestDone:
		case <-bounded.Done():
			err = errors.Join(err, bounded.Err())
		}
	}
	if a.emailDone != nil {
		select {
		case <-a.emailDone:
		case <-bounded.Done():
			err = errors.Join(err, bounded.Err())
		}
	}
	if a.reportDone != nil {
		select {
		case <-a.reportDone:
		case <-bounded.Done():
			err = errors.Join(err, bounded.Err())
		}
	}
	if a.reminderDone != nil {
		select {
		case <-a.reminderDone:
		case <-bounded.Done():
			err = errors.Join(err, bounded.Err())
		}
	}
	return err
}

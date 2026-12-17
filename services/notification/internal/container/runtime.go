package container

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/pkg/metrics"
	notificationhttp "go-judge-system/services/notification/internal/adapter/inbound/http"
	inboxhttp "go-judge-system/services/notification/internal/adapter/inbound/http/handler/inbox"
	realtimehttp "go-judge-system/services/notification/internal/adapter/inbound/http/handler/realtime"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	inboxapp "go-judge-system/services/notification/internal/application/usecase/inbox"
	realtimeapp "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go.uber.org/zap"
)

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now().UTC() }

// NewRuntime binds only the reviewed Inbox and Realtime slice. The caller owns
// database/Redis connections and certificate provisioning; no schema DDL runs here.
func NewRuntime(ctx context.Context, address, gatewayURI, origin string, pool *pgxpool.Pool, version int,
	revocations auth.Revocations, tickets *auth.Tickets, transport *tls.Config, logger *zap.Logger, registry *metrics.Registry,
) (*App, error) {
	uri, err := url.Parse(gatewayURI)
	web, webErr := url.Parse(origin)
	if err != nil || uri.Scheme != "spiffe" || uri.Host == "" || uri.RawQuery != "" || uri.Fragment != "" ||
		webErr != nil || web.Scheme != "https" || web.Host == "" || web.User != nil || web.Path != "" || web.RawQuery != "" || web.Fragment != "" ||
		address == "" || pool == nil || revocations == nil || tickets == nil || transport == nil || logger == nil ||
		transport.MinVersion < tls.VersionTLS12 || transport.ClientAuth != tls.RequireAndVerifyClientCert ||
		transport.ClientCAs == nil || len(transport.Certificates) == 0 {
		return nil, errors.New("Notification runtime requires owning storage, revocation, signing and trusted gateway TLS dependencies")
	}
	startup, stopStartup := context.WithTimeout(ctx, 5*time.Second)
	defer stopStartup()
	if err := postgres.VerifySchemaVersion(startup, pool, version); err != nil {
		return nil, err
	}
	clock := wallClock{}
	reader := postgres.NewRevisionReader(pool)
	hub, err := stream.NewHub(reader, clock, revocations, stream.DefaultLimits())
	if err != nil {
		return nil, err
	}
	ingress := func(r *http.Request) trust.IngressVerifier {
		return trust.GatewayHeaders{Request: r, GatewayURI: gatewayURI, Now: clock.Now, Revocations: revocations}
	}
	inbox := inboxapp.NewService(postgres.NewInboxStore(pool), revocations, clock)
	ticketService := realtimeapp.NewTicketService(tickets, clock, revocations)
	var preferences *inboxhttp.PreferencesHandler
	if postgres.SupportsCommunity(version) {
		store := postgres.NewInboxStore(pool)
		store.Premium = postgres.SupportsPremium(version)
		preferences = &inboxhttp.PreferencesHandler{Premium: store.Premium, Service: inboxapp.Preferences{Inbox: inbox, Store: store}, Resolve: ingress}
	}
	router := notificationhttp.NewRouter(
		inboxhttp.NewListNotificationsHandler(inbox, ingress),
		inboxhttp.NewGetUnreadCountHandler(inbox, ingress),
		inboxhttp.NewMarkReadHandler(inbox, ingress),
		realtimehttp.NewTicketHandler(ticketService, ingress),
		realtimehttp.NewStreamHandler(ticketService, realtimeapp.NewSnapshotService(reader, clock, revocations),
			hub, clock, revocations, origin), logger, registry, preferences)
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); _ = hub.Run(run) }()
	app := &App{design: version == postgres.DesignSchemaVersion, Config: Config{Inbox: true, Realtime: true, ListenAddress: address, ShutdownTimeout: 5 * time.Second},
		Server: &http.Server{Addr: address, Handler: runtimeHTTPHandler(router, pool.Ping), TLSConfig: transport.Clone(), ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}, stop: cancel, done: done}
	app.holdWorkers(ctx)
	return app, nil
}

func runtimeHTTPHandler(router http.Handler, ping func(context.Context) error) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", router)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		check, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		if ping(check) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

// Package container composes Learning without starting listeners or running DDL.
package container

import (
	"go-judge-system/pkg/rankings"
	"go-judge-system/pkg/rankings/transport"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/adapter/outbound/persistence/postgres"

	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"net/http"
	"net/url"

	"time"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go.uber.org/zap"
)

// ExpectedSchemaVersion is supplied only after Codex1 allocates the owning
// migration. No Learning version, listener, certificate or deployment is selected here.
type Config struct {
	Directory rankings.Directory
	Catalog   outbound.PracticeCatalog
	// Logger is process-configured. Nil uses shared release logging for embedded callers.
	Logger                *zap.Logger
	Metrics               *metrics.Registry
	Addr                  string
	ExpectedSchemaVersion int
	GatewayURI            string
	TLS                   *tls.Config
}

// NewServer verifies owning schema before returning a configured server. The
// caller owns db/revocations/certificates and must use ListenAndServeTLS("", "").
// This function never listens, migrates, seeds content or starts background work.
func NewServer(ctx context.Context, cfg Config, db *sql.DB, revocations auth.LogoutAllIATStore) (*http.Server, error) {
	uri, err := url.Parse(cfg.GatewayURI)
	if err != nil || uri == nil || !uri.IsAbs() || uri.Host == "" || uri.User != nil || cfg.Addr == "" || cfg.ExpectedSchemaVersion <= 0 || db == nil || revocations == nil || cfg.TLS == nil || cfg.TLS.ClientAuth != tls.RequireAndVerifyClientCert || cfg.TLS.ClientCAs == nil || len(cfg.TLS.Certificates) == 0 || len(cfg.TLS.Certificates[0].Certificate) == 0 || cfg.TLS.Certificates[0].PrivateKey == nil {
		return nil, errors.New("Learning requires allocated schema, database, revocations and verified gateway TLS configuration")
	}
	tlsConfig := cfg.TLS.Clone()
	if tlsConfig.MinVersion < tls.VersionTLS12 {
		tlsConfig.MinVersion = tls.VersionTLS12
	}
	if tlsConfig.MaxVersion != 0 && tlsConfig.MaxVersion < tlsConfig.MinVersion {
		return nil, errors.New("Learning requires TLS 1.2 or newer")
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err = schema.VerifyVersion(startup, db, "learning_db", cfg.ExpectedSchemaVersion); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(startup, `SELECT r.id,r.title,r.owner_id,r.track,r.published,r.nodes,p.user_id,p.roadmap_id,p.followed,p.reading_done,s.user_id,s.kind,s.item_id FROM public.learning_roadmaps r CROSS JOIN public.learning_progress p CROSS JOIN public.learning_solved_items s LIMIT 0`)
	if err != nil {
		return nil, errors.New("Learning owning schema columns are unavailable")
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = startup.Err(); err != nil {
		return nil, err
	}
	log := cfg.Logger
	if log == nil {
		log = pkglogger.NewLogger(config.LoggerConfig{Service: "learning-service"}, "release")
	}
	registry := cfg.Metrics
	if registry == nil {
		registry = metrics.New("learning-service")
	}
	var handler *gin.Engine
	private := privateMiddleware(cfg.GatewayURI, revocations, time.Now)
	switch cfg.ExpectedSchemaVersion {
	case 1:
		handler = initializeHTTP(db, private, log, registry)
	case 3, 4:
		tags, ok := cfg.Catalog.(outbound.ProfileTags)
		if !ok {
			return nil, errors.New("activity requires profile catalog")
		}
		initHTTP := initializeActivityHTTP
		if cfg.ExpectedSchemaVersion == 4 {
			initHTTP = initializeDesignHTTP
		}
		handler, err = initHTTP(db, cfg.Catalog, tags, private, log, registry)
		if err != nil {
			return nil, err
		}
	case 2:
		handler, err = initializeCreditHTTP(db, cfg.Catalog, private, log, registry)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unsupported Learning schema")
	}
	if cfg.ExpectedSchemaVersion == 4 {
		studio, err := initializeStudio(db)
		if err != nil {
			return nil, err
		}
		group := handler.Group("/api/v1/me/learning", private, common.RequireClaims(false))
		group.GET("/designs", studio.Browse)
		group.POST("/designs", studio.Execute)
	}
	if cfg.Directory != nil {
		if cfg.ExpectedSchemaVersion < 3 {
			return nil, errors.New("activity required")
		}
		board := rankings.Board{Source: postgres.Scores{DB: db}, Directory: cfg.Directory}
		transport.Register(handler.Group("/api/v1"), handler.Group("/api/v1/me", private, common.RequireClaims(false)), board, rankings.XP, rankings.Solved)
	}
	return &http.Server{Addr: cfg.Addr, Handler: handler, TLSConfig: tlsConfig, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}, nil
}

// Private identity is accepted only from the verified gateway certificate URI.
// Ordinary headers, plaintext peers and client-supplied provenance flags cannot
// reach the existing auth/revocation middleware. Public handlers remain Guest.
func privateMiddleware(gatewayURI string, revocations auth.LogoutAllIATStore, now func() time.Time) gin.HandlerFunc {
	return middleware.VerifiedGatewayClaims(gatewayURI, revocations, now)
}

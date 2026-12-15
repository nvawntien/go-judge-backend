// kpi-auth-report reads aggregate observations from Auth's own retained data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/database"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/auth/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/application/usecase/analytics"
	d "go-judge-system/services/auth/internal/domain/analytics"
)

type source struct {
	reader outbound.KPISourceReader
	close  func()
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, time.Now, openSource); err != nil {
		fmt.Fprintln(os.Stderr, "Auth KPI report failed; check month, configuration and source availability")
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer, now func() time.Time, open func(string) (source, error)) error {
	flags := flag.NewFlagSet("kpi-auth-report", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configDir := flags.String("config-dir", "/app/config", "existing Auth config directory")
	month := flags.String("month", "", "UTC calendar month YYYY-MM (required)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err = fmt.Fprintln(out, "kpi-auth-report --config-dir /app/config --month YYYY-MM\nRead-only retained Auth counts; activity-dependent KPIs remain unavailable.")
			return err
		}
		return d.ErrInvalidMonth
	}
	if flags.NArg() != 0 {
		return d.ErrInvalidMonth
	}
	// Fix the snapshot cutoff before connecting, and reject invalid input before
	// config/database access. The usecase uses this same instant.
	cutoff := now()
	if _, err := d.MonthInterval(*month, cutoff); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s, err := open(*configDir)
	if err != nil {
		return d.ErrUnavailable
	}
	defer s.close()
	report, err := analytics.NewSourceReport(s.reader, func() time.Time { return cutoff }).Execute(ctx, *month)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		return d.ErrUnavailable
	}
	return nil
}

func openSource(configDir string) (source, error) {
	cfg, err := config.LoadConfig(configDir)
	if err != nil {
		return source{}, d.ErrUnavailable
	}
	// Reuse existing bounded connection/schema checks without composing a server,
	// Redis, SMTP, migrations or any background worker.
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.ConnectServiceDatabase(cfg.Database, "auth", schema.AuthRuntimeVersion())
	if err != nil {
		return source{}, d.ErrUnavailable
	}
	sqlDB, err := db.DB()
	if err != nil {
		return source{}, d.ErrUnavailable
	}
	reader, err := postgres.NewKPISourceReader(db)
	if err != nil {
		_ = sqlDB.Close()
		return source{}, d.ErrUnavailable
	}
	return source{reader: reader, close: func() { _ = sqlDB.Close() }}, nil
}

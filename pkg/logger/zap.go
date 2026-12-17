package logger

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"io"
	"os"
	"strings"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/requestctx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

const MaxRecordBytes = 16 * 1024

// ConfigureIdentity binds process-owned identity before dependency injection.
func ConfigureIdentity(cfg *config.Config, service, version string) {
	cfg.Logger.Service = service
	cfg.Logger.Version = version
	if (cfg.Logger.Environment == "" || cfg.Logger.Environment == "unknown") && cfg.Server.Mode == "debug" {
		cfg.Logger.Environment = "local"
	}
}

func NewLogger(cfg config.LoggerConfig, mode string) *zap.Logger {
	encoding := zap.NewProductionEncoderConfig()
	encoding.TimeKey = "timestamp"
	encoding.MessageKey = "message"
	encoding.EncodeTime = func(t time.Time, encoder zapcore.PrimitiveArrayEncoder) {
		encoder.AppendString(t.UTC().Format(time.RFC3339Nano))
	}
	var encoder zapcore.Encoder = zapcore.NewJSONEncoder(encoding)
	if mode != "release" {
		encoding.EncodeLevel = zapcore.CapitalLevelEncoder
		encoder = zapcore.NewConsoleEncoder(encoding)
	}
	level := zap.InfoLevel
	if cfg.Level == "debug" || mode == "debug" {
		level = zap.DebugLevel
	}
	cores := []zapcore.Core{zapcore.NewCore(encoder, boundedWriter{zapcore.Lock(os.Stdout)}, level)}
	if strings.TrimSpace(cfg.Filename) != "" {
		sink := zapcore.AddSync(&lumberjack.Logger{Filename: cfg.Filename, MaxSize: cfg.MaxSize,
			MaxBackups: cfg.MaxBackups, MaxAge: cfg.MaxAge, Compress: cfg.Compress})
		cores = append(cores, zapcore.NewCore(encoder, boundedWriter{sink}, level))
	}
	identity := []zap.Field{
		zap.String("service", serviceIdentity(cfg.Service)),
		zap.String("environment", environmentIdentity(cfg.Environment)),
		zap.String("version", versionIdentity(cfg.Version)),
	}
	core := &safeCore{Core: zapcore.NewTee(cores...), identity: identity, limiter: newLimiter()}
	return zap.New(core, zap.AddCaller())
}

// FromContext adds validated diagnostic context without transport dependencies.
func FromContext(ctx context.Context, base *zap.Logger) *zap.Logger {
	id, source := requestctx.Correlation(ctx)
	if id == "" {
		return base
	}
	return base.With(zap.String("correlation_id", id), zap.String("correlation_source", source))
}

type boundedWriter struct{ zapcore.WriteSyncer }

func (w boundedWriter) Write(data []byte) (int, error) {
	originalLength := len(data)
	if originalLength > MaxRecordBytes {
		var record map[string]any
		if json.Unmarshal(data, &record) == nil {
			minimal := map[string]any{"details_truncated": true}
			for _, key := range []string{"timestamp", "level", "service", "environment", "version", "event", "message", "correlation_id", "correlation_source"} {
				if value, ok := record[key]; ok {
					minimal[key] = value
				}
			}
			data, _ = json.Marshal(minimal)
			data = append(data, '\n')
		} else {
			data = []byte("Diagnostic record exceeded size limit\n")
		}
	}
	written, err := w.WriteSyncer.Write(data)
	if err == nil && written != len(data) {
		err = io.ErrShortWrite
	}
	return originalLength, err
}

// FromAttempt enriches an already-restored durable context. An unusable
// diagnostic identity is classified without inventing authority.
func FromAttempt(ctx context.Context, base *zap.Logger, attempt string) *zap.Logger {
	result := FromContext(ctx, base)
	if parsed, err := uuid.Parse(attempt); err == nil {
		result = result.With(zap.String("attempt_id", parsed.String()))
	}
	if id, _ := requestctx.Correlation(ctx); id == "" {
		result = result.With(zap.String("error_type", "invalid_metadata"))
	}
	return result
}

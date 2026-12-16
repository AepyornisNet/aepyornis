package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	dbmigrations "github.com/AepyornisNet/aepyornis/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const (
	slowQueryThreshold = 100 * time.Millisecond
	defaultMaxConns    = 25
	defaultMinConns    = 2
	defaultMaxConnLife = 30 * time.Minute
	defaultMaxConnIdle = 5 * time.Minute
)

var ErrUnsupportedDriver = errors.New("unsupported driver")

type traceStartTimeKey struct{}

type slogQueryTracer struct {
	logger *slog.Logger
	debug  bool
}

func (t *slogQueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, traceStartTimeKey{}, queryTraceData{
		startedAt: time.Now(),
		sql:       data.SQL,
	})
}

func (t *slogQueryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if t.logger == nil {
		return
	}

	traceData, ok := ctx.Value(traceStartTimeKey{}).(queryTraceData)
	if !ok {
		return
	}

	elapsed := time.Since(traceData.startedAt)
	if data.Err != nil {
		t.logger.Error("SQL query failed", "elapsed", elapsed, "sql", traceData.sql, "error", data.Err)
		return
	}

	if elapsed >= slowQueryThreshold {
		t.logger.Warn("Slow SQL query", "elapsed", elapsed, "sql", traceData.sql)
		return
	}

	if t.debug {
		t.logger.Debug("SQL query", "elapsed", elapsed, "sql", traceData.sql)
	}
}

type queryTraceData struct {
	startedAt time.Time
	sql       string
}

// Connect opens a pgxpool connection pool for PostgreSQL/PostGIS, verifies connectivity,
// and applies embedded Goose SQL migrations.
func Connect(ctx context.Context, driver, dsn string, debug bool, logger *slog.Logger) (*pgxpool.Pool, error) {
	if err := validateDriver(driver); err != nil {
		return nil, err
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database dsn: %w", err)
	}

	cfg.MaxConns = defaultMaxConns
	cfg.MinConns = defaultMinConns
	cfg.MaxConnLifetime = defaultMaxConnLife
	cfg.MaxConnIdleTime = defaultMaxConnIdle

	if logger != nil {
		cfg.ConnConfig.Tracer = &slogQueryTracer{
			logger: logger.With("module", "database"),
			debug:  debug,
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	if err := RunMigrations(ctx, pool, logger); err != nil {
		pool.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return pool, nil
}

// RunMigrations executes all pending Goose SQL migrations using the provided pgxpool.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	return RunMigrationsSQL(ctx, sqlDB, logger)
}

// RunMigrationsSQL executes all pending Goose SQL migrations using a standard *sql.DB handle.
func RunMigrationsSQL(ctx context.Context, sqlDB *sql.DB, logger *slog.Logger) error {
	migrationsFS, err := fs.Sub(dbmigrations.MigrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("open embedded migrations fs: %w", err)
	}

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrationsFS)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply goose migrations: %w", err)
	}

	if logger != nil {
		for _, res := range results {
			if res == nil || res.Source == nil {
				continue
			}
			logger.Info("Applied database migration", "version", res.Source.Version, "path", res.Source.Path, "duration", res.Duration)
		}
	}

	return nil
}

func validateDriver(driver string) error {
	switch driver {
	case "postgres", "postgis", "postgresql":
		return nil
	default:
		return fmt.Errorf("%w: %s (postgis is the only supported database)", ErrUnsupportedDriver, driver)
	}
}

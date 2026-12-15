package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io/fs"
	"os"
	"sort"
	"testing"

	dbmigrations "github.com/AepyornisNet/aepyornis/db"
	"github.com/fsouza/slognil"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/peterldowns/pgtestdb"
	"github.com/stretchr/testify/require"
)

// GooseMigrator implements pgtestdb.Migrator using embedded Goose SQL migrations.
type GooseMigrator struct{}

func (GooseMigrator) Hash() (string, error) {
	h := sha256.New()

	var paths []string
	if err := fs.WalkDir(dbmigrations.MigrationsFS, "migrations", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			paths = append(paths, path)
		}
		return nil
	}); err != nil {
		return "", err
	}

	sort.Strings(paths)
	for _, p := range paths {
		content, err := fs.ReadFile(dbmigrations.MigrationsFS, p)
		if err != nil {
			return "", err
		}
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write(content)
		h.Write([]byte{0})
	}

	return "goose-" + hex.EncodeToString(h.Sum(nil)), nil
}

func (GooseMigrator) Migrate(ctx context.Context, sqlDB *sql.DB, _ pgtestdb.Config) error {
	return RunMigrationsSQL(ctx, sqlDB, slognil.NewLogger())
}

// TestPGConfig returns a pgtestdb.Config pointing to the configured PostgreSQL test instance.
func TestPGConfig() pgtestdb.Config {
	user := os.Getenv("PGUSER")
	if user == "" {
		user = "postgres"
	}
	password := os.Getenv("PGPASSWORD")
	if password == "" {
		password = "password"
	}
	host := os.Getenv("PGHOST")
	if host == "" {
		host = "localhost"
	}
	port := os.Getenv("PGPORT")
	if port == "" {
		port = "5433"
	}
	database := os.Getenv("PGDATABASE")
	if database == "" {
		database = "postgres"
	}

	role := pgtestdb.Role{
		Username:     "pgtdbuser",
		Password:     "pgtdbpass",
		Capabilities: "SUPERUSER",
	}

	return pgtestdb.Config{
		DriverName:                "pgx",
		User:                      user,
		Password:                  password,
		Host:                      host,
		Port:                      port,
		Database:                  database,
		Options:                   "sslmode=disable",
		TestRole:                  &role,
		ForceTerminateConnections: true,
	}
}

// TestPoolURL provisions a Goose-migrated test database via pgtestdb and returns its connection URL.
func TestPoolURL(t *testing.T) string {
	t.Helper()

	dbConf := pgtestdb.Custom(t, TestPGConfig(), GooseMigrator{})
	return dbConf.URL()
}

// TestPool provisions a fresh, isolated, Goose-migrated pgxpool.Pool for testing.
func TestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := Connect(t.Context(), "postgres", TestPoolURL(t), false, slognil.NewLogger())
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	return pool
}

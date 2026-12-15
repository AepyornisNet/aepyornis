package model

import (
	"context"
	"database/sql"
	"testing"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/fsouza/slognil"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/peterldowns/pgtestdb"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// GormMigrator implements pgtestdb.Migrator using embedded Goose SQL migrations.
type GormMigrator struct{}

func (GormMigrator) Hash() (string, error) {
	return dbpkg.GooseMigrator{}.Hash()
}

func (GormMigrator) Migrate(ctx context.Context, sqlDB *sql.DB, conf pgtestdb.Config) error {
	return dbpkg.GooseMigrator{}.Migrate(ctx, sqlDB, conf)
}

// TestDBURL provisions a test database via pgtestdb and returns its connection URL.
func TestDBURL(t *testing.T) string {
	t.Helper()

	return dbpkg.TestPoolURL(t)
}

// TestDB is a test helper that returns a fresh, isolated, fully-migrated
// GORM DB connected to a test database provisioned by pgtestdb.
func TestDB(t *testing.T) *gorm.DB {
	t.Helper()

	url := TestDBURL(t)
	db, err := ConnectExisting("postgres", url, false, slognil.NewLogger())
	require.NoError(t, err)
	return db
}

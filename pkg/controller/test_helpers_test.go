package controller

import (
	"context"
	"testing"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/fsouza/slognil"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createTestDBAndPool(t *testing.T) (*gorm.DB, *pgxpool.Pool) {
	t.Helper()

	dsn := model.TestDBURL(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	db, err := model.ConnectExisting("postgres", dsn, true, slognil.NewLogger())
	require.NoError(t, err)

	return db, pool
}

func provideTestDB(injector do.Injector, db *gorm.DB, pool *pgxpool.Pool) {
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, db)
}

func createTestUser(t *testing.T, db *gorm.DB, u *model.User) {
	t.Helper()

	require.NoError(t, u.PrepareForSave())
	u.Profile.Normalize()
	require.NoError(t, db.Create(u).Error)
	u.SetDB(db)
}

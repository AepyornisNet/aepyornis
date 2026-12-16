package controller

import (
	"context"
	"testing"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/require"
)

func createTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return dbpkg.TestPool(t)
}

func provideTestDB(injector do.Injector, pool *pgxpool.Pool) {
	dbpkg.Provide(injector, pool)
}

func createTestUser(t *testing.T, injector do.Injector, u *model.User) {
	t.Helper()
	require.NoError(t, do.MustInvoke[repository.User](injector).Create(context.Background(), u))
}

package db

import (
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
)

// Provide registers the pgxpool, sqlc Queries, and TxManager in the given DI injector.
func Provide(injector do.Injector, pool *pgxpool.Pool) {
	do.ProvideValue(injector, pool)
	do.ProvideValue(injector, sqlc.New(pool))
	do.ProvideValue(injector, NewTxManager(pool))
}

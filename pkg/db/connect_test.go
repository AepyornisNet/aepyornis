package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/fsouza/slognil"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConnect(t *testing.T) {
	ctx := t.Context()

	pool, err := Connect(ctx, "postgres", TestPoolURL(t), true, slognil.NewLogger())
	require.NoError(t, err)
	require.NotNil(t, pool)
	defer pool.Close()

	require.NoError(t, pool.Ping(ctx))

	for _, invalid := range []string{"sqlite", "mysql", "invalid-driver"} {
		badPool, badErr := Connect(ctx, invalid, "host=localhost", false, slognil.NewLogger())
		require.Error(t, badErr)
		require.ErrorIs(t, badErr, ErrUnsupportedDriver)
		assert.Nil(t, badPool)
	}
}

func TestTxManager(t *testing.T) {
	pool := TestPool(t)
	ctx := t.Context()
	txm := NewTxManager(pool)

	// Commit succeeds and persists data, including nested WithTx reuse.
	err := txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if innerErr := q.CommitSession(txCtx, sqlc.CommitSessionParams{
			Token:  "tx-commit-1",
			Data:   []byte("ok"),
			Expiry: testFutureTime(),
		}); innerErr != nil {
			return innerErr
		}

		return txm.WithPgxTx(txCtx, func(nestedCtx context.Context, _ pgx.Tx, nq *sqlc.Queries) error {
			return nq.CommitSession(nestedCtx, sqlc.CommitSessionParams{
				Token:  testSessionToken("commit", 2),
				Data:   []byte("nested"),
				Expiry: testFutureTime(),
			})
		})
	})
	require.NoError(t, err)

	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE token IN ('tx-commit-1', 'tx-commit-2')`).Scan(&count))
	assert.Equal(t, 2, count)

	// Rollback on error leaves no changes committed.
	sentinelErr := errors.New("boom")
	err = txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		require.NoError(t, q.CommitSession(txCtx, sqlc.CommitSessionParams{
			Token:  testSessionToken("rollback", 1),
			Data:   []byte("nope"),
			Expiry: testFutureTime(),
		}))
		return sentinelErr
	})
	require.ErrorIs(t, err, sentinelErr)

	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions WHERE token = 'tx-rollback-1'`).Scan(&count))
	assert.Equal(t, 0, count)
}

func testSessionToken(prefix string, n int) string {
	return fmt.Sprintf("tx-%s-%d", prefix, n)
}

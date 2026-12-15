package db

import (
	"testing"
	"time"

	"github.com/fsouza/slognil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testFutureTime() time.Time {
	return time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
}

func TestSCSSessionStore(t *testing.T) {
	pool := TestPool(t)
	ctx := t.Context()
	store := NewSCSSessionStore(pool, slognil.NewLogger())

	// Missing token returns (nil, false, nil).
	data, found, err := store.FindCtx(ctx, "missing-token")
	require.NoError(t, err)
	assert.False(t, found)
	assert.Nil(t, data)

	// Commit and FindCtx.
	future := testFutureTime()
	require.NoError(t, store.CommitCtx(ctx, "tok-1", []byte("session-v1"), future))

	data, found, err = store.FindCtx(ctx, "tok-1")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []byte("session-v1"), data)

	// Overwrite existing token.
	require.NoError(t, store.CommitCtx(ctx, "tok-1", []byte("session-v2"), future.Add(time.Minute)))
	data, found, err = store.FindCtx(ctx, "tok-1")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []byte("session-v2"), data)

	// Expired token is not returned by FindCtx or AllCtx.
	past := time.Now().UTC().Add(-time.Minute)
	require.NoError(t, store.CommitCtx(ctx, "tok-expired", []byte("old"), past))

	data, found, err = store.FindCtx(ctx, "tok-expired")
	require.NoError(t, err)
	assert.False(t, found)
	assert.Nil(t, data)

	all, err := store.AllCtx(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 1)
	assert.Equal(t, []byte("session-v2"), all["tok-1"])

	// DeleteExpired removes expired row while preserving active row.
	require.NoError(t, store.DeleteExpired(ctx))
	var totalRows int
	require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&totalRows))
	assert.Equal(t, 1, totalRows)

	// DeleteCtx removes active token and is a no-op on non-existent tokens.
	require.NoError(t, store.DeleteCtx(ctx, "tok-1"))
	require.NoError(t, store.DeleteCtx(ctx, "tok-1"))

	_, found, err = store.FindCtx(ctx, "tok-1")
	require.NoError(t, err)
	assert.False(t, found)
}

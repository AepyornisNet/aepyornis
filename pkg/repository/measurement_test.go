package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMeasurementRepository_CRUDAndLatestValuesAt(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[Measurement](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "meas-user", "Meas User", "meas-key")

	d1 := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)

	m1 := &model.Measurement{UserID: u.ID, Date: model.DateFromTime(d1), Weight: 75.5, Height: 180}
	require.NoError(t, repo.Save(ctx, m1))
	require.NotZero(t, m1.ID)

	m2 := &model.Measurement{UserID: u.ID, Date: model.DateFromTime(d2), Weight: 73.2, RestingHeartRate: 52}
	require.NoError(t, repo.Save(ctx, m2))

	count, err := repo.CountByUserID(ctx, u.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 2, count)

	list, err := repo.ListByUserID(ctx, u.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 2)

	snap, err := repo.LatestValuesAt(ctx, u.ID, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.InDelta(t, 73.2, snap.Weight, 0.001)
	assert.InDelta(t, 180, snap.Height, 0.001)
	assert.InDelta(t, 52, snap.RestingHeartRate, 0.001)

	require.NoError(t, repo.Delete(ctx, m2))
	count, err = repo.CountByUserID(ctx, u.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)
}

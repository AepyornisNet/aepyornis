package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkoutSQLC_CopyFromAndPostGISQueries(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "w-sqlc-user", "W SQLC", "w-sqlc-key")
	now := time.Now().UTC().Truncate(time.Second)
	wt := string(model.WorkoutTypeRunning)
	vis := string(model.WorkoutVisibilityPublic)
	dist := 2500.0
	dur := int64(600 * time.Second)
	pause := int64(0)

	w, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Date: now, Visibility: &vis, Name: "PostGIS Run", Type: &wt,
		TotalDistance: &dist, TotalDuration: &dur, PauseDuration: &pause,
	})
	require.NoError(t, err)

	// Bulk insert workout_records using pgx.CopyFrom with binary EWKB geometry(Point,4326)
	rows := [][]any{
		{w.ID, int64(0), now, []byte(`{"heart_rate":150,"power":280}`), encodeEWKBPoint(50.95786, 4.72410), 25.0, 0.0, 0.0, 0.0, 0.0, int64(time.Second), int64(time.Second), 1.5, false},
		{w.ID, int64(1), now.Add(time.Second), []byte(`{"heart_rate":152,"power":290}`), encodeEWKBPoint(50.95816, 4.72391), 26.0, 10.0, 10.0, 10.0, 10.0, int64(time.Second), int64(2 * time.Second), 2.0, false},
		{w.ID, int64(2), now.Add(2 * time.Second), []byte(`{"heart_rate":155,"power":300}`), encodeEWKBPoint(50.95900, 4.72500), 27.0, 15.0, 15.0, 25.0, 25.0, int64(time.Second), int64(3 * time.Second), 2.5, false},
	}
	copied, err := pool.CopyFrom(
		ctx,
		pgx.Identifier{"workout_records"},
		[]string{"workout_id", "sort_order", "time", "extra_metrics", "point", "elevation", "distance", "distance2_d", "total_distance", "total_distance2_d", "duration", "total_duration", "slope_grade", "pause"},
		pgx.CopyFromRows(rows),
	)
	require.NoError(t, err)
	assert.EqualValues(t, 3, copied)

	// Verify PostGIS point round-trip
	recs, err := queries.ListWorkoutRecordsByWorkoutID(ctx, w.ID)
	require.NoError(t, err)
	require.Len(t, recs, 3)
	assert.True(t, recs[0].HasPoint)
	assert.InDelta(t, 50.95786, recs[0].Lat, 0.0001)
	assert.InDelta(t, 4.72410, recs[0].Lng, 0.0001)

	// Verify heatmap raw + aggregated queries
	rawCoords, err := queries.ListWorkoutCoordinatesRaw(ctx, sqlc.ListWorkoutCoordinatesRawParams{
		ProfileID: uint64ToInt64(u.Profile.ID),
	})
	require.NoError(t, err)
	require.Len(t, rawCoords, 3)

	aggCoords, err := queries.ListWorkoutCoordinatesAggregated(ctx, sqlc.ListWorkoutCoordinatesAggregatedParams{
		ProfileID: uint64ToInt64(u.Profile.ID),
		CellSize:  0.1,
	})
	require.NoError(t, err)
	require.Len(t, aggCoords, 1)
	assert.EqualValues(t, 3, aggCoords[0].Weight)

	// Verify single-statement PurgeWorkoutRecordMetrics
	require.NoError(t, queries.PurgeWorkoutRecordMetrics(ctx, sqlc.PurgeWorkoutRecordMetricsParams{
		WorkoutID:      w.ID,
		Keys:           []string{"power"},
		ClearElevation: true,
	}))
	recsAfter, err := queries.ListWorkoutRecordsByWorkoutID(ctx, w.ID)
	require.NoError(t, err)
	assert.NotContains(t, string(recsAfter[0].ExtraMetrics), "power")
	assert.Contains(t, string(recsAfter[0].ExtraMetrics), "heart_rate")
	assert.Equal(t, 0.0, derefFloat64(recsAfter[0].Elevation))

	// Verify CanReadWorkout
	canRead, err := queries.CanReadWorkout(ctx, sqlc.CanReadWorkoutParams{
		WorkoutID:       w.ID,
		ViewerProfileID: uint64ToInt64(u.Profile.ID),
		ViewerIsAdmin:   false,
	})
	require.NoError(t, err)
	assert.True(t, canRead)

	// Ensure unused helper warning never triggers on pool type
	var _ *pgxpool.Pool = pool
}

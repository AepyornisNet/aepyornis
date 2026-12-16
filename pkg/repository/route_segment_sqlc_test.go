package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/jackc/pgx/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSegmentSQLC_MapAndCTEMatching(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "rs-sqlc-user", "RS SQLC", "rs-sqlc-key")
	now := time.Now().UTC().Truncate(time.Second)
	cat := "running"
	vis := "public"
	totalDist := 1000.0
	bidir := false
	circ := false

	// Create a linear route segment with 8 points (~800m north)
	lineEWKT := "SRID=4326;LINESTRING(4.7240 50.9500, 4.7240 50.9510, 4.7240 50.9520, 4.7240 50.9530, 4.7240 50.9540, 4.7240 50.9550, 4.7240 50.9560, 4.7240 50.9570)"
	rs, err := queries.CreateRouteSegment(ctx, sqlc.CreateRouteSegmentParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Category: &cat, Visibility: vis, Name: "North Straight",
		Column13: lineEWKT, Checksum: []byte("rs-checksum-1"),
		TotalDistance: &totalDist, Bidirectional: &bidir, Circular: &circ,
	})
	require.NoError(t, err)
	assert.NotZero(t, rs.ID)
	assert.Contains(t, rs.PointsEwkt, "LINESTRING")

	// ListForMap with GeoJSON simplification
	minLon, minLat, maxLon, maxLat := 4.70, 50.94, 4.75, 50.97
	mapRows, err := queries.ListRouteSegmentsForMap(ctx, sqlc.ListRouteSegmentsForMapParams{
		Tolerance:       0.0001,
		ViewerProfileID: uint64ToInt64(u.Profile.ID),
		ViewerIsAdmin:   false,
		MinLon:          &minLon,
		MinLat:          &minLat,
		MaxLon:          &maxLon,
		MaxLat:          &maxLat,
		LimitRows:       50,
	})
	require.NoError(t, err)
	require.Len(t, mapRows, 1)
	assert.Contains(t, mapRows[0].GeometryJson, "LineString")

	// Create matching workout along the exact same line
	wt := string(model.WorkoutTypeRunning)
	w, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Date: now, Visibility: &vis, Name: "Matching Run", Type: &wt,
	})
	require.NoError(t, err)

	pts := []float64{50.9500, 50.9510, 50.9520, 50.9530, 50.9540, 50.9550, 50.9560, 50.9570}
	recRows := make([][]any, len(pts))
	for i, lat := range pts {
		recRows[i] = []any{
			w.ID,
			int64(i),
			now.Add(time.Duration(i*10) * time.Second),
			[]byte(`{}`),
			encodeEWKBPoint(lat, 4.7240),
			10.0,
			100.0,
			100.0,
			float64(i * 100),
			float64(i * 100),
			int64(10 * time.Second),
			int64(time.Duration(i*10) * time.Second),
			0.0,
			false,
		}
	}
	_, err = pool.CopyFrom(
		ctx,
		pgx.Identifier{"workout_records"},
		[]string{"workout_id", "sort_order", "time", "extra_metrics", "point", "elevation", "distance", "distance2_d", "total_distance", "total_distance2_d", "duration", "total_duration", "slope_grade", "pause"},
		pgx.CopyFromRows(recRows),
	)
	require.NoError(t, err)

	// Candidate workouts
	candWorkouts, err := queries.FindCandidateWorkoutsForRouteSegment(ctx, sqlc.FindCandidateWorkoutsForRouteSegmentParams{
		SegmentID:     rs.ID,
		BboxExpansion: model.RouteSegmentBoundingBoxExpansionDegrees,
	})
	require.NoError(t, err)
	require.Equal(t, []int64{w.ID}, candWorkouts)

	// Candidate segments
	candSegs, err := queries.FindCandidateSegmentsForWorkout(ctx, sqlc.FindCandidateSegmentsForWorkoutParams{
		WorkoutID:     w.ID,
		BboxExpansion: model.RouteSegmentBoundingBoxExpansionDegrees,
	})
	require.NoError(t, err)
	require.Equal(t, []int64{rs.ID}, candSegs)

	// Full PostGIS CTE matching query using = ANY($3::bigint[])
	matches, err := queries.MatchRouteSegmentBatched(ctx, sqlc.MatchRouteSegmentBatchedParams{
		SegmentID:         rs.ID,
		WorkoutIds:        []int64{w.ID},
		BboxExpansion:     model.RouteSegmentBoundingBoxExpansionDegrees,
		ZoneBufferM:       model.RouteSegmentZoneBufferMeters,
		MinPointInterval:  model.RouteSegmentMinPointInterval,
		MinLengthFraction: model.RouteSegmentMinLengthFraction,
		MaxHausdorffM:     model.RouteSegmentMaxHausdorffDistance,
	})
	require.NoError(t, err)
	require.Len(t, matches, 1)
	assert.Equal(t, w.ID, matches[0].WorkoutID)
	assert.EqualValues(t, 0, matches[0].StartSort)
	assert.EqualValues(t, 7, matches[0].EndSort)
}

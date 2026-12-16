package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatisticsRepository_TotalsStatsAndRankings(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	statsRepo := do.MustInvoke[Statistics](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "stats-user", "Stats User", "stats-key")
	now := time.Now().UTC().Truncate(time.Second)

	wtRun := string(model.WorkoutTypeRunning)
	wtCycle := string(model.WorkoutTypeCycling)
	visPub := string(model.WorkoutVisibilityPublic)
	dist1 := 10000.0
	dur1 := int64(3000 * time.Second)
	pause1 := int64(0)
	up1 := 120.0
	maxSpeed1 := 4.5

	ws1, err := queries.InsertWorkoutStats(ctx, sqlc.InsertWorkoutStatsParams{
		CreatedAt: &now, UpdatedAt: &now, TotalUp: &up1, MaxSpeed: &maxSpeed1,
	})
	require.NoError(t, err)

	w1, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Date: now.Add(-24 * time.Hour), Visibility: &visPub, Name: "Morning Run",
		Type: &wtRun, StatsID: &ws1.ID, TotalDistance: &dist1, TotalDuration: &dur1, PauseDuration: &pause1,
	})
	require.NoError(t, err)

	dist2 := 5000.0
	dur2 := int64(1400 * time.Second)
	w2, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Date: now.Add(-48 * time.Hour), Visibility: &visPub, Name: "Short Run",
		Type: &wtRun, TotalDistance: &dist2, TotalDuration: &dur2, PauseDuration: &pause1,
	})
	require.NoError(t, err)

	dist3 := 40000.0
	dur3 := int64(5400 * time.Second)
	w3, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now, ProfileID: uint64ToInt64(u.Profile.ID),
		Date: now.Add(-72 * time.Hour), Visibility: &visPub, Name: "Hill Ride",
		Type: &wtCycle, TotalDistance: &dist3, TotalDuration: &dur3, PauseDuration: &pause1,
	})
	require.NoError(t, err)

	// Insert climbs on cycling workout
	gain := 450.0
	length := 6000.0
	slope := 7.5
	climbDur := int64(1800 * time.Second)
	cat := "2"
	require.NoError(t, queries.InsertWorkoutClimb(ctx, sqlc.InsertWorkoutClimbParams{
		WorkoutID: w3.ID, SortOrder: 0, Gain: &gain, Length: &length, AvgSlope: &slope, Duration: &climbDur, Category: &cat,
	}))

	// Insert interval records
	lbl5k := "5 km"
	tDist := 5000.0
	dSec1 := 1300.0
	dSec2 := 1250.0
	avg1 := tDist / dSec1
	avg2 := tDist / dSec2
	require.NoError(t, queries.InsertIntervalRecord(ctx, sqlc.InsertIntervalRecordParams{
		CreatedAt: &now, UpdatedAt: &now, WorkoutID: w1.ID, Label: &lbl5k, TargetDistance: &tDist, Distance: &tDist, DurationSeconds: &dSec1, Average: &avg1, Type: "speed",
	}))
	require.NoError(t, queries.InsertIntervalRecord(ctx, sqlc.InsertIntervalRecordParams{
		CreatedAt: &now, UpdatedAt: &now, WorkoutID: w2.ID, Label: &lbl5k, TargetDistance: &tDist, Distance: &tDist, DurationSeconds: &dSec2, Average: &avg2, Type: "speed",
	}))

	// Highest workout type
	highest, err := statsRepo.GetHighestWorkoutType(ctx, u.Profile.ID)
	require.NoError(t, err)
	assert.Equal(t, model.WorkoutTypeRunning, highest)

	// Count visible
	visible, err := statsRepo.CountVisibleWorkouts(ctx, u.Profile.ID, u.Profile.ID, false)
	require.NoError(t, err)
	assert.EqualValues(t, 3, visible)

	// Totals
	totals, err := statsRepo.GetTotals(ctx, u.Profile.ID, u.Profile.ID, false, model.WorkoutTypeRunning, nil, nil)
	require.NoError(t, err)
	require.Len(t, totals, 1)
	assert.Equal(t, 2, totals[0].Workouts)
	assert.InDelta(t, 15000.0, totals[0].Distance, 0.1)

	// Statistics
	stat, err := statsRepo.GetStatistics(ctx, u, model.StatConfig{Since: "forever", Per: "month"})
	require.NoError(t, err)
	assert.Contains(t, stat.Buckets, model.WorkoutTypeRunning)
	assert.Contains(t, stat.Buckets, model.WorkoutTypeCycling)

	// Distance ranking
	ranking, total, err := statsRepo.GetDistanceRecordRanking(ctx, u.Profile.ID, u.Profile.ID, false, model.WorkoutTypeRunning, "5 km", nil, nil, 10, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	require.Len(t, ranking, 2)
	assert.Equal(t, int64ToUint64(w2.ID), ranking[0].WorkoutID)

	// Interval records with rank
	ranked, err := statsRepo.GetIntervalRecordsWithRank(ctx, u.Profile.ID, int64ToUint64(w1.ID), model.WorkoutTypeRunning, "speed")
	require.NoError(t, err)
	require.Len(t, ranked, 1)
	assert.EqualValues(t, 2, ranked[0].Rank)

	// Climb ranking
	climbs, climbTotal, err := statsRepo.GetClimbRanking(ctx, u.Profile.ID, u.Profile.ID, false, model.WorkoutTypeCycling, nil, nil, 10, 0)
	require.NoError(t, err)
	assert.EqualValues(t, 1, climbTotal)
	require.Len(t, climbs, 1)
	assert.InDelta(t, 450.0, climbs[0].Gain, 0.1)
}

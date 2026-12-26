package repository

import (
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSinceTime(t *testing.T) {
	now := time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)

	sevenDays := parseSinceTime("7 days", now)
	require.NotNil(t, sevenDays)
	assert.Equal(t, time.Date(2026, time.June, 8, 12, 0, 0, 0, time.UTC), *sevenDays)

	thirtyDays := parseSinceTime("30 days", now)
	require.NotNil(t, thirtyDays)
	assert.Equal(t, time.Date(2026, time.May, 16, 12, 0, 0, 0, time.UTC), *thirtyDays)

	ytd := parseSinceTime("ytd", now)
	require.NotNil(t, ytd)
	assert.Equal(t, time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC), *ytd)

	assert.Nil(t, parseSinceTime("forever", now))
}

func TestComputeDayStreaks(t *testing.T) {
	now := time.Date(2026, time.June, 15, 18, 0, 0, 0, time.UTC)
	d := func(day int) time.Time {
		return time.Date(2026, time.June, day, 0, 0, 0, 0, time.UTC)
	}

	cur, longest := computeDayStreaks([]time.Time{d(1), d(2), d(3), d(4), d(13), d(14), d(15)}, now)
	assert.Equal(t, 3, cur)
	assert.Equal(t, 4, longest)

	// Streak expired if last activity was > 1 day ago
	curExpired, longestExpired := computeDayStreaks([]time.Time{d(10), d(11), d(12)}, now)
	assert.Equal(t, 0, curExpired)
	assert.Equal(t, 3, longestExpired)

	// Yesterday counts as active current streak
	curYest, longestYest := computeDayStreaks([]time.Time{d(13), d(14)}, now)
	assert.Equal(t, 2, curYest)
	assert.Equal(t, 2, longestYest)
}

func TestBuildYearlyComparison(t *testing.T) {
	rows := []sqlc.GetUserYearlyMonthlyStatsRow{
		{Year: 2025, Month: 1, Workouts: 5, Distance: 50000, Duration: int64(5 * time.Hour), Up: 400},
		{Year: 2025, Month: 3, Workouts: 4, Distance: 40000, Duration: int64(4 * time.Hour), Up: 300},
		{Year: 2026, Month: 1, Workouts: 7, Distance: 70000, Duration: int64(7 * time.Hour), Up: 650},
	}

	series := buildYearlyComparison(rows)
	require.Len(t, series, 2)
	assert.Equal(t, 2025, series[0].Year)
	assert.Len(t, series[0].Months, 12)
	assert.Equal(t, float64(50000), series[0].Months[0].Distance)
	assert.Equal(t, float64(0), series[0].Months[1].Distance)
	assert.Equal(t, float64(40000), series[0].Months[2].Distance)
	assert.Equal(t, 2026, series[1].Year)
	assert.Equal(t, float64(70000), series[1].Months[0].Distance)
}

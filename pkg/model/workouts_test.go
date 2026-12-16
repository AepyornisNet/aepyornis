package model

import (
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/geocoder"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() { //nolint:gochecknoinits
	goOffline()
}

func goOffline() {
	geocoder.ForceOffline()
}

func defaultWorkout(t *testing.T) *Workout {
	t.Helper()

	u := defaultUser()
	f1, err := gpxFS.ReadFile("sample1.gpx")
	require.NoError(t, err)

	w, err := NewWorkout(
		&u.Profile,
		WorkoutTypeAutoDetect,
		"some notes",
		"file.gpx",
		f1,
	)

	require.NoError(t, err)
	assert.Len(t, w, 1)

	return w[0]
}

func TestWorkout_ParseWithType(t *testing.T) {
	u := defaultUser()
	f1, err := gpxFS.ReadFile("sample1.gpx")
	require.NoError(t, err)

	w, err := NewWorkout(
		&u.Profile,
		WorkoutTypeWalking,
		"some notes",
		"file.gpx",
		f1,
	)

	require.NoError(t, err)

	assert.NotNil(t, w)
	assert.Len(t, w, 1)
	assert.Equal(t, WorkoutTypeWalking, w[0].Type)
}

func TestWorkout_Parse(t *testing.T) {
	w := defaultWorkout(t)

	assert.NotNil(t, w)
	assert.Equal(t, WorkoutTypeRunning, w.Type)
	assert.Equal(t, "Garmin Connect", w.Creator)
	assert.Equal(t, "some notes", w.Notes)
	assert.InDelta(t, 39, w.Data.Center.Lat, 1)
	assert.InDelta(t, -77, w.Data.Center.Lng, 1)

	assert.Len(t, w.Records, 206)
	assert.InDelta(t, 3125, w.TotalDistance, 1)
	assert.InDelta(t, 3096, w.TotalDistance2D, 1)
	if assert.NotNil(t, w.Stats) {
		assert.InDelta(t, 3.297, w.Stats.AverageSpeed, 0.01)
		assert.InDelta(t, 3.297, w.Stats.AverageSpeedNoPause, 0.01)
	}
	assert.Equal(t, "Some name", w.Name)
	assert.Nil(t, w.Data.Address)
}

func TestWorkout_ProcessRawRecords_NilPoints(t *testing.T) {
	w := &Workout{
		Type: WorkoutTypeRunning,
		Records: []WorkoutRecord{
			{Time: time.Now(), Point: nil, Distance: 10, Duration: 5 * time.Second},
			{Time: time.Now().Add(5 * time.Second), Point: nil, Distance: 10, Duration: 5 * time.Second},
		},
	}

	assert.NotPanics(t, func() {
		w.ProcessRawRecords()
	})
	assert.Nil(t, w.Data)
}

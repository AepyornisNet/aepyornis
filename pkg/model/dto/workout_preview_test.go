package dto

import (
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/restayway/gogis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownsampleCoordinates(t *testing.T) {
	t.Run("empty input returns empty slice", func(t *testing.T) {
		coords := downsampleCoordinates(nil, 10)
		assert.Empty(t, coords)
	})

	t.Run("filters invalid coordinates and keeps order", func(t *testing.T) {
		records := []model.WorkoutRecord{
			{Point: nil},
			{Point: &gogis.Point{Lat: 0, Lng: 0}},
			{Point: &gogis.Point{Lat: 52.5, Lng: 13.4}},
			{Point: &gogis.Point{Lat: 52.6, Lng: 13.5}},
		}
		coords := downsampleCoordinates(records, 10)
		require.Len(t, coords, 2)
		assert.Equal(t, [2]float64{13.4, 52.5}, coords[0])
		assert.Equal(t, [2]float64{13.5, 52.6}, coords[1])
	})

	t.Run("caps points and preserves start and end", func(t *testing.T) {
		records := make([]model.WorkoutRecord, 1000)
		for i := range records {
			records[i] = model.WorkoutRecord{
				Point: &gogis.Point{
					Lat: 50.0 + float64(i)*0.001,
					Lng: 10.0 + float64(i)*0.001,
				},
			}
		}

		coords := downsampleCoordinates(records, 50)
		require.Len(t, coords, 50)
		assert.Equal(t, [2]float64{10.0, 50.0}, coords[0])
		assert.Equal(t, [2]float64{10.999, 50.999}, coords[49])
	})
}

func TestNewWorkoutPreviewResponse(t *testing.T) {
	date := time.Date(2026, 5, 1, 8, 30, 0, 0, time.UTC)
	w := &model.Workout{
		Name:             "Morning Run",
		Type:             model.WorkoutTypeRunning,
		Date:             date,
		TotalDistance:    10000,
		TotalDuration:    45 * time.Minute,
		PauseDuration:    2 * time.Minute,
		TotalRepetitions: 12,
		TotalWeight:      40.5,
		Stats: &model.WorkoutStats{
			MinElevation:        80,
			MaxElevation:        195,
			TotalUp:             120,
			TotalDown:           115,
			AverageSpeed:        3.5,
			AverageSpeedNoPause: 3.7,
			MaxSpeed:            4.8,
			AverageHeartRate:    152,
			MaxHeartRate:        176,
			AveragePower:        265,
			MaxPower:            390,
			AverageCadence:      178,
		},
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 52.52, Lng: 13.40}},
			{Point: &gogis.Point{Lat: 52.53, Lng: 13.41}},
		},
	}

	resp := NewWorkoutPreviewResponse(w, "run.gpx")
	assert.Equal(t, "run.gpx", resp.Filename)
	assert.Equal(t, "Morning Run", resp.Name)
	assert.Equal(t, "running", resp.Type)
	assert.Equal(t, date, resp.Date)
	assert.Equal(t, float64(10000), resp.TotalDistance)
	assert.Equal(t, int64(2700), resp.TotalDuration)
	assert.Equal(t, int64(120), resp.PauseDuration)
	assert.Equal(t, float64(80), resp.MinElevation)
	assert.Equal(t, float64(195), resp.MaxElevation)
	assert.Equal(t, float64(120), resp.TotalUp)
	assert.Equal(t, float64(115), resp.TotalDown)
	assert.Equal(t, float64(3.7), resp.AverageSpeed)
	assert.Equal(t, float64(3.7), resp.AverageSpeedNoPause)
	assert.Equal(t, float64(4.8), resp.MaxSpeed)
	assert.Equal(t, float64(152), resp.AverageHR)
	assert.Equal(t, float64(176), resp.MaxHR)
	assert.Equal(t, float64(265), resp.AveragePower)
	assert.Equal(t, float64(390), resp.MaxPower)
	assert.Equal(t, float64(178), resp.AverageCadence)
	assert.Equal(t, 12, resp.TotalRepetitions)
	assert.Equal(t, 40.5, resp.TotalWeight)
	assert.True(t, resp.HasGPS)
	assert.Equal(t, 2, resp.RecordCount)
	assert.False(t, resp.IsDuplicate)
	require.Len(t, resp.Coordinates, 2)
}

package aputil

import (
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
)

func TestWorkoutNoteContent_RespectsMetricVisibility(t *testing.T) {
	w := &model.Workout{
		Name:          "Morning Run",
		Visibility:    model.WorkoutVisibilityPublic,
		TotalDistance: 10000,
		TotalDuration: 40 * time.Minute,
		Stats: &model.WorkoutStats{
			AverageSpeed: 4.16,
			TotalUp:      120,
		},
		MetricPreferences: model.MetricPreferences{
			model.MetricSpeed:     {Store: true, Visibility: model.WorkoutVisibilityFollowers},
			model.MetricElevation: {Store: true, Visibility: model.WorkoutVisibilityPublic},
		},
	}

	note := WorkoutNoteContent(w)
	assert.Contains(t, note, "distance: 10.00 km")
	assert.Contains(t, note, "elevation gain: 120 m")
	assert.NotContains(t, note, "avg speed:")
}

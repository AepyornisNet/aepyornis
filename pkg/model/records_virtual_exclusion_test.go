package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExcludeFromRecords(t *testing.T) {
	testCases := []struct {
		name        string
		workoutType WorkoutType
		subType     string
		expected    bool
	}{
		{"virtual_activity type", WorkoutTypeVirtualActivity, "", true},
		{"indoor_hand_cycling type", WorkoutTypeIndoorHandCycling, "", true},
		{"cycling road", WorkoutTypeCycling, "road", false},
		{"cycling empty", WorkoutTypeCycling, "", false},
		{"cycling spin", WorkoutTypeCycling, "spin", true},
		{"cycling indoor", WorkoutTypeCycling, "indoor_cycling", true},
		{"cycling virtual_ride", WorkoutTypeCycling, "virtual_ride", true},
		{"cycling case-insensitive virtual", WorkoutTypeCycling, "Zwift Virtual Cycling", true},
		{"running outdoor", WorkoutTypeRunning, "", false},
		{"running trail", WorkoutTypeRunning, "trail", false},
		{"running treadmill", WorkoutTypeRunning, "treadmill", true},
		{"running indoor", WorkoutTypeRunning, "indoor_running", true},
		{"running virtual_run", WorkoutTypeRunning, "virtual_run", true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := &Workout{
				Type:    tc.workoutType,
				SubType: tc.subType,
			}
			assert.Equal(t, tc.expected, w.ExcludeFromRecords())
		})
	}
}

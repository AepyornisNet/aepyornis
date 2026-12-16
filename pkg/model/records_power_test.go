package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBestPowerIntervalsForWorkout(t *testing.T) {
	t.Run("nil or empty workout returns nil", func(t *testing.T) {
		assert.Nil(t, bestPowerIntervalsForWorkout(nil, nil))
		assert.Nil(t, bestPowerIntervalsForWorkout(&Workout{}, nil))
	})

	t.Run("workout without power metrics returns nil", func(t *testing.T) {
		w := &Workout{
			Records: []WorkoutRecord{
				{Distance: 10, Duration: time.Second},
				{Distance: 10, Duration: time.Second},
			},
		}
		targets := []PowerRecordTarget{
			{Label: "5 s", TargetDuration: 5},
		}
		assert.Nil(t, bestPowerIntervalsForWorkout(w, targets))
	})

	t.Run("calculates peak power intervals accurately", func(t *testing.T) {
		// 60 seconds total, 1-second samples
		// 0..19: 100W
		// 20..24: 500W (5 seconds peak of 500W)
		// 25..34: 400W (overall 20..34 is 15 seconds: 5*500 + 10*400 = 2500 + 4000 = 6500 / 15 = 433.33W)
		// 35..59: 150W
		now := time.Now()
		records := make([]WorkoutRecord, 60)
		for i := 0; i < 60; i++ {
			var power float64
			switch {
			case i >= 20 && i < 25:
				power = 500.0
			case i >= 25 && i < 35:
				power = 400.0
			case i >= 35:
				power = 150.0
			default:
				power = 100.0
			}

			records[i] = WorkoutRecord{
				Time:         now.Add(time.Duration(i) * time.Second),
				Duration:     time.Second,
				Distance:     10.0,
				ExtraMetrics: ExtraMetrics{"power": power},
			}
		}

		w := &Workout{
			Model:   Model{ID: 42},
			Type:    WorkoutTypeCycling,
			Date:    now,
			Records: records,
		}

		targets := []PowerRecordTarget{
			{Label: "5 s", TargetDuration: 5},
			{Label: "15 s", TargetDuration: 15},
			{Label: "30 s", TargetDuration: 30},
			{Label: "1 min", TargetDuration: 60},
			{Label: "5 min", TargetDuration: 300}, // Longer than workout duration (60s) -> should be skipped
		}

		results := bestPowerIntervalsForWorkout(w, targets)
		require.Len(t, results, 4)

		// 5s target
		assert.Equal(t, "5 s", results[0].Label)
		assert.Equal(t, 5.0, results[0].TargetDuration)
		assert.InDelta(t, 500.0, results[0].AveragePower, 0.01)
		assert.Equal(t, 20, results[0].StartIndex)
		assert.Equal(t, 24, results[0].EndIndex)

		// 15s target (indices 20..34)
		assert.Equal(t, "15 s", results[1].Label)
		assert.Equal(t, 15.0, results[1].TargetDuration)
		assert.InDelta(t, 433.33, results[1].AveragePower, 0.01)
		assert.Equal(t, 20, results[1].StartIndex)
		assert.Equal(t, 34, results[1].EndIndex)

		// 30s target
		assert.Equal(t, "30 s", results[2].Label)
		assert.Equal(t, 30.0, results[2].TargetDuration)
		assert.True(t, results[2].AveragePower > 200.0)

		// 1 min target
		assert.Equal(t, "1 min", results[3].Label)
		assert.Equal(t, 60.0, results[3].TargetDuration)
		assert.Equal(t, 0, results[3].StartIndex)
		assert.Equal(t, 59, results[3].EndIndex)
	})
}

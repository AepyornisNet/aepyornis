package dto

import (
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func floatPtr(v float64) *float64 { return &v }
func uint16Ptr(v uint16) *uint16  { return &v }

func TestNewPlannedWorkoutResponse_ExplicitLapMatchingAndCompliance(t *testing.T) {
	base := time.Date(2026, time.May, 10, 8, 0, 0, 0, time.UTC)

	// 4 records for step 0 (10s each, target power 200-250W: 180W, 220W, 230W, 270W -> 25% below, 50% in, 25% above)
	// 2 records for step 1 (10s each, target 80-90% FTP with FTP=250 -> 200-225W: 210W, 220W -> 100% in)
	records := []model.WorkoutRecord{
		{Time: base.Add(0 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 180}},
		{Time: base.Add(10 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 220}},
		{Time: base.Add(20 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 230}},
		{Time: base.Add(30 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 270}},
		{Time: base.Add(40 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 210}},
		{Time: base.Add(50 * time.Second), Duration: 10 * time.Second, ExtraMetrics: model.ExtraMetrics{"power": 220}},
	}

	w := &model.Workout{
		Date:    base,
		Records: records,
		Laps: []model.WorkoutLap{
			{
				Start:            base,
				Stop:             base.Add(30 * time.Second),
				TotalDuration:    40 * time.Second,
				WorkoutStepIndex: uint16Ptr(0),
			},
			{
				Start:            base.Add(40 * time.Second),
				Stop:             base.Add(50 * time.Second),
				TotalDuration:    20 * time.Second,
				WorkoutStepIndex: uint16Ptr(1),
			},
		},
		PlannedWorkout: &model.PlannedWorkout{
			Name: "Power Intervals",
			FTP:  250,
			Steps: []model.PlannedWorkoutStep{
				{
					MessageIndex:  0,
					Name:          "Interval 1",
					Intensity:     "active",
					DurationType:  "time",
					DurationValue: 40,
					Target: &model.PlannedWorkoutTarget{
						Type: "power",
						Unit: "watts",
						Low:  floatPtr(200),
						High: floatPtr(250),
					},
				},
				{
					MessageIndex:  1,
					Name:          "Sweetspot",
					Intensity:     "active",
					DurationType:  "time",
					DurationValue: 20,
					Target: &model.PlannedWorkoutTarget{
						Type: "power",
						Unit: "percent_ftp",
						Low:  floatPtr(80),
						High: floatPtr(90),
					},
				},
			},
		},
	}

	resp := NewPlannedWorkoutResponse(w, UserZoneMetrics{})
	require.NotNil(t, resp)
	require.Len(t, resp.Steps, 2)

	// Step 1: 180, 220, 230, 270 -> avg 225 (in_target), 25% below / 50% in / 25% above
	s0 := resp.Steps[0]
	assert.Equal(t, "in_target", s0.Status)
	require.NotNil(t, s0.ActualAverage)
	assert.InDelta(t, 225.0, *s0.ActualAverage, 0.1)
	require.NotNil(t, s0.InTargetPercent)
	assert.InDelta(t, 50.0, *s0.InTargetPercent, 0.1)
	assert.InDelta(t, 25.0, *s0.BelowTargetPercent, 0.1)
	assert.InDelta(t, 25.0, *s0.AboveTargetPercent, 0.1)

	// Step 2: 80-90% of 250W -> 200-225W, samples 210 & 220 -> 100% in_target
	s1 := resp.Steps[1]
	require.NotNil(t, s1.Target.ResolvedLow)
	require.NotNil(t, s1.Target.ResolvedHigh)
	assert.InDelta(t, 200.0, *s1.Target.ResolvedLow, 0.1)
	assert.InDelta(t, 225.0, *s1.Target.ResolvedHigh, 0.1)
	assert.Equal(t, "in_target", s1.Status)
	require.NotNil(t, s1.InTargetPercent)
	assert.InDelta(t, 100.0, *s1.InTargetPercent, 0.1)

	// Overall: 40s in target out of 60s -> 66.7%
	require.NotNil(t, resp.Compliance)
	assert.InDelta(t, 66.7, resp.Compliance.InTargetPercent, 0.1)
	assert.InDelta(t, 16.7, resp.Compliance.BelowTargetPercent, 0.1)
	assert.InDelta(t, 16.7, resp.Compliance.AboveTargetPercent, 0.1)
	assert.Equal(t, 2, resp.Compliance.TargetedStepsCount)
}

func TestExpandPlannedSteps_UnrollsRepeatBlocks(t *testing.T) {
	steps := []model.PlannedWorkoutStep{
		{MessageIndex: 0, Name: "Warmup", DurationType: "time", DurationValue: 300},
		{MessageIndex: 1, Name: "Hard", DurationType: "time", DurationValue: 60},
		{MessageIndex: 2, Name: "Easy", DurationType: "time", DurationValue: 60},
		{MessageIndex: 3, DurationType: "repeat_until_steps_cmplt", RepeatFromStepIndex: uint16Ptr(1), RepeatCount: 3},
		{MessageIndex: 4, Name: "Cooldown", DurationType: "time", DurationValue: 300},
	}

	expanded := expandPlannedSteps(steps)
	names := make([]string, len(expanded))
	for i, s := range expanded {
		names[i] = s.Name
	}

	assert.Equal(t, []string{
		"Warmup",
		"Hard", "Easy",
		"Hard", "Easy",
		"Hard", "Easy",
		"Cooldown",
	}, names)
}

func TestRedactPlannedWorkout_HidesRedactedMetrics(t *testing.T) {
	resp := &WorkoutDetailResponse{
		PlannedWorkout: &PlannedWorkoutResponse{
			Name:         "HR + Power Test",
			FTP:          260,
			MaxHeartRate: 185,
			Compliance: &PlannedWorkoutComplianceResponse{
				InTargetPercent: 80,
			},
			Steps: []PlannedWorkoutStepExecutionResult{
				{
					Index:           1,
					Target:          &PlannedWorkoutTargetResponse{Type: "heart-rate", Unit: "bpm", Low: floatPtr(140), High: floatPtr(155)},
					ActualAverage:   floatPtr(148),
					InTargetPercent: floatPtr(90),
					Status:          "in_target",
				},
			},
		},
	}

	prefs := model.MetricPreferences{
		model.MetricHeartRate: {Store: true, Visibility: model.WorkoutVisibilityPrivate},
	}.Normalize()

	RedactWorkoutDetailResponse(resp, prefs, model.WorkoutVisibilityPublic)

	require.NotNil(t, resp.PlannedWorkout)
	assert.Equal(t, uint8(0), resp.PlannedWorkout.MaxHeartRate)
	assert.Nil(t, resp.PlannedWorkout.Compliance)
	assert.Nil(t, resp.PlannedWorkout.Steps[0].Target)
	assert.Nil(t, resp.PlannedWorkout.Steps[0].ActualAverage)
	assert.Nil(t, resp.PlannedWorkout.Steps[0].InTargetPercent)
	assert.Equal(t, "open", resp.PlannedWorkout.Steps[0].Status)
}

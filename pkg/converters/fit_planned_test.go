package converters

import (
	"bytes"
	"testing"
	"time"

	"github.com/muktihari/fit/encoder"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/mesgdef"
	"github.com/muktihari/fit/profile/typedef"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFit_EmbeddedPlannedWorkoutAndLapStepIndices(t *testing.T) {
	start := time.Date(2026, time.May, 10, 8, 0, 0, 0, time.UTC)

	act := filedef.NewActivity()
	act.FileId = *mesgdef.NewFileId(nil).
		SetType(typedef.FileActivity).
		SetManufacturer(typedef.ManufacturerGarmin).
		SetTimeCreated(start)

	act.ZonesTargets = append(act.ZonesTargets, mesgdef.NewZonesTarget(nil).
		SetFunctionalThresholdPower(250).
		SetMaxHeartRate(190).
		SetThresholdHeartRate(172))

	act.Workouts = append(act.Workouts, mesgdef.NewWorkout(nil).
		SetWktName("Threshold 2x5m").
		SetWktDescription("Warmup then 2x5m at threshold").
		SetSport(typedef.SportCycling).
		SetNumValidSteps(5))

	// Step 0: 10 min warmup, HR 120-140 bpm (offset +100)
	act.WorkoutSteps = append(act.WorkoutSteps,
		mesgdef.NewWorkoutStep(nil).
			SetMessageIndex(0).
			SetWktStepName("Warmup").
			SetIntensity(typedef.IntensityWarmup).
			SetDurationType(typedef.WktStepDurationTime).
			SetDurationValue(600*1000).
			SetTargetType(typedef.WktStepTargetHeartRate).
			SetTargetValue(0).
			SetCustomTargetValueLow(220).
			SetCustomTargetValueHigh(240),
		// Step 1: 5 min active, Power 240-260 W (offset +1000)
		mesgdef.NewWorkoutStep(nil).
			SetMessageIndex(1).
			SetWktStepName("Threshold").
			SetIntensity(typedef.IntensityActive).
			SetDurationType(typedef.WktStepDurationTime).
			SetDurationValue(300*1000).
			SetTargetType(typedef.WktStepTargetPower).
			SetTargetValue(0).
			SetCustomTargetValueLow(1240).
			SetCustomTargetValueHigh(1260),
		// Step 2: 2 min recovery, 50-65% FTP (<= 1000)
		mesgdef.NewWorkoutStep(nil).
			SetMessageIndex(2).
			SetWktStepName("Recovery").
			SetIntensity(typedef.IntensityRecovery).
			SetDurationType(typedef.WktStepDurationTime).
			SetDurationValue(120*1000).
			SetTargetType(typedef.WktStepTargetPower).
			SetTargetValue(0).
			SetCustomTargetValueLow(50).
			SetCustomTargetValueHigh(65),
		// Step 3: Repeat steps 1..2 twice
		mesgdef.NewWorkoutStep(nil).
			SetMessageIndex(3).
			SetDurationType(typedef.WktStepDurationRepeatUntilStepsCmplt).
			SetDurationValue(1).
			SetTargetValue(2),
		// Step 4: 1000m cooldown, speed 3.0-4.0 m/s (mm/s)
		mesgdef.NewWorkoutStep(nil).
			SetMessageIndex(4).
			SetWktStepName("Cooldown").
			SetIntensity(typedef.IntensityCooldown).
			SetDurationType(typedef.WktStepDurationDistance).
			SetDurationValue(1000*100).
			SetTargetType(typedef.WktStepTargetSpeed).
			SetTargetValue(0).
			SetCustomTargetValueLow(3000).
			SetCustomTargetValueHigh(4000),
	)

	// Two laps referencing step 0 and step 1
	act.Laps = append(act.Laps,
		mesgdef.NewLap(nil).
			SetStartTime(start).
			SetTimestamp(start.Add(10*time.Minute)).
			SetTotalElapsedTimeScaled(600).
			SetTotalTimerTimeScaled(600).
			SetTotalDistanceScaled(4000).
			SetIntensity(typedef.IntensityWarmup).
			SetWktStepIndex(0),
		mesgdef.NewLap(nil).
			SetStartTime(start.Add(10*time.Minute)).
			SetTimestamp(start.Add(15*time.Minute)).
			SetTotalElapsedTimeScaled(300).
			SetTotalTimerTimeScaled(300).
			SetTotalDistanceScaled(3000).
			SetIntensity(typedef.IntensityActive).
			SetWktStepIndex(1),
	)

	act.Sessions = append(act.Sessions, mesgdef.NewSession(nil).
		SetStartTime(start).
		SetTimestamp(start.Add(15*time.Minute)).
		SetSport(typedef.SportCycling).
		SetTotalElapsedTimeScaled(900).
		SetTotalTimerTimeScaled(900).
		SetTotalDistanceScaled(7000))

	act.Records = append(act.Records,
		mesgdef.NewRecord(nil).SetTimestamp(start).SetDistanceScaled(0).SetHeartRate(130).SetPower(150),
		mesgdef.NewRecord(nil).SetTimestamp(start.Add(10*time.Minute)).SetDistanceScaled(4000).SetHeartRate(135).SetPower(250),
		mesgdef.NewRecord(nil).SetTimestamp(start.Add(15*time.Minute)).SetDistanceScaled(7000).SetHeartRate(165).SetPower(255),
	)

	var buf bytes.Buffer
	enc := encoder.New(&buf)
	fitData := act.ToFIT(nil)
	require.NoError(t, enc.Encode(&fitData))

	workouts, err := parseFit("planned.fit", buf.Bytes())
	require.NoError(t, err)
	require.Len(t, workouts, 1)

	pw := workouts[0].PlannedWorkout
	require.NotNil(t, pw)
	assert.Equal(t, "Threshold 2x5m", pw.Name)
	assert.Equal(t, "Warmup then 2x5m at threshold", pw.Description)
	assert.Equal(t, uint16(250), pw.FTP)
	assert.Equal(t, uint8(190), pw.MaxHeartRate)
	assert.Equal(t, uint8(172), pw.ThresholdHeartRate)
	require.Len(t, pw.Steps, 5)

	// Step 0: HR bpm
	assert.Equal(t, uint16(0), pw.Steps[0].MessageIndex)
	assert.Equal(t, "warmup", pw.Steps[0].Intensity)
	assert.Equal(t, "time", pw.Steps[0].DurationType)
	assert.InDelta(t, 600.0, pw.Steps[0].DurationValue, 0.001)
	require.NotNil(t, pw.Steps[0].Target)
	assert.Equal(t, "heart-rate", pw.Steps[0].Target.Type)
	assert.Equal(t, "bpm", pw.Steps[0].Target.Unit)
	require.NotNil(t, pw.Steps[0].Target.Low)
	require.NotNil(t, pw.Steps[0].Target.High)
	assert.InDelta(t, 120.0, *pw.Steps[0].Target.Low, 0.001)
	assert.InDelta(t, 140.0, *pw.Steps[0].Target.High, 0.001)

	// Step 1: Power watts
	require.NotNil(t, pw.Steps[1].Target)
	assert.Equal(t, "power", pw.Steps[1].Target.Type)
	assert.Equal(t, "watts", pw.Steps[1].Target.Unit)
	assert.InDelta(t, 240.0, *pw.Steps[1].Target.Low, 0.001)
	assert.InDelta(t, 260.0, *pw.Steps[1].Target.High, 0.001)

	// Step 2: Power % FTP
	require.NotNil(t, pw.Steps[2].Target)
	assert.Equal(t, "percent_ftp", pw.Steps[2].Target.Unit)
	assert.InDelta(t, 50.0, *pw.Steps[2].Target.Low, 0.001)
	assert.InDelta(t, 65.0, *pw.Steps[2].Target.High, 0.001)

	// Step 3: Repeat
	require.NotNil(t, pw.Steps[3].RepeatFromStepIndex)
	assert.Equal(t, uint16(1), *pw.Steps[3].RepeatFromStepIndex)
	assert.Equal(t, uint32(2), pw.Steps[3].RepeatCount)
	assert.Nil(t, pw.Steps[3].Target)

	// Step 4: Distance + Speed m/s
	assert.Equal(t, "distance", pw.Steps[4].DurationType)
	assert.InDelta(t, 1000.0, pw.Steps[4].DurationValue, 0.001)
	require.NotNil(t, pw.Steps[4].Target)
	assert.Equal(t, "speed", pw.Steps[4].Target.Type)
	assert.Equal(t, "m_s", pw.Steps[4].Target.Unit)
	assert.InDelta(t, 3.0, *pw.Steps[4].Target.Low, 0.001)
	assert.InDelta(t, 4.0, *pw.Steps[4].Target.High, 0.001)

	// Laps carry WorkoutStepIndex and Intensity
	require.Len(t, workouts[0].Laps, 2)
	require.NotNil(t, workouts[0].Laps[0].WorkoutStepIndex)
	assert.Equal(t, uint16(0), *workouts[0].Laps[0].WorkoutStepIndex)
	assert.Equal(t, "warmup", workouts[0].Laps[0].Intensity)
	require.NotNil(t, workouts[0].Laps[1].WorkoutStepIndex)
	assert.Equal(t, uint16(1), *workouts[0].Laps[1].WorkoutStepIndex)
	assert.Equal(t, "active", workouts[0].Laps[1].Intensity)
}

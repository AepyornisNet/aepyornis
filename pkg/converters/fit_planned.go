package converters

import (
	"math"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/mesgdef"
	"github.com/muktihari/fit/profile/typedef"
)

func parsePlannedWorkout(act *filedef.Activity) *model.PlannedWorkout {
	if act == nil || (len(act.Workouts) == 0 && len(act.WorkoutSteps) == 0) {
		return nil
	}

	pw := &model.PlannedWorkout{}
	populatePlannedHeader(pw, act.Workouts)
	populatePlannedZones(pw, act.ZonesTargets)

	steps := make([]model.PlannedWorkoutStep, 0, len(act.WorkoutSteps))
	for i, raw := range act.WorkoutSteps {
		if raw == nil {
			continue
		}
		steps = append(steps, decodeFitWorkoutStep(raw, uint16(i)))
	}
	pw.Steps = steps

	if len(pw.Steps) == 0 && pw.Name == "" {
		return nil
	}

	return pw
}

func populatePlannedHeader(pw *model.PlannedWorkout, workouts []*mesgdef.Workout) {
	if len(workouts) == 0 || workouts[0] == nil {
		return
	}
	wkt := workouts[0]
	pw.Name = strings.TrimSpace(wkt.WktName)
	pw.Description = strings.TrimSpace(wkt.WktDescription)
	if wkt.Sport != typedef.SportInvalid {
		pw.Sport = wkt.Sport.String()
	}
	if wkt.SubSport != typedef.SubSportInvalid {
		pw.SubSport = wkt.SubSport.String()
	}
}

func populatePlannedZones(pw *model.PlannedWorkout, zones []*mesgdef.ZonesTarget) {
	for _, zt := range zones {
		if zt == nil {
			continue
		}
		if pw.FTP == 0 && zt.FunctionalThresholdPower != math.MaxUint16 && zt.FunctionalThresholdPower > 0 {
			pw.FTP = zt.FunctionalThresholdPower
		}
		if pw.MaxHeartRate == 0 && zt.MaxHeartRate != math.MaxUint8 && zt.MaxHeartRate > 0 {
			pw.MaxHeartRate = zt.MaxHeartRate
		}
		if pw.ThresholdHeartRate == 0 && zt.ThresholdHeartRate != math.MaxUint8 && zt.ThresholdHeartRate > 0 {
			pw.ThresholdHeartRate = zt.ThresholdHeartRate
		}
	}
}

func decodeFitWorkoutStep(raw *mesgdef.WorkoutStep, fallbackIndex uint16) model.PlannedWorkoutStep {
	msgIdx := fallbackIndex
	if raw.MessageIndex != typedef.MessageIndexInvalid {
		msgIdx = uint16(raw.MessageIndex)
	}

	step := model.PlannedWorkoutStep{
		MessageIndex: msgIdx,
		Name:         strings.TrimSpace(raw.WktStepName),
		Notes:        strings.TrimSpace(raw.Notes),
		DurationType: "open",
	}

	if raw.Intensity != typedef.IntensityInvalid {
		step.Intensity = raw.Intensity.String()
	}
	if raw.DurationType != typedef.WktStepDurationInvalid {
		step.DurationType = raw.DurationType.String()
	}

	if isFitRepeatDuration(raw.DurationType) {
		decodeFitRepeatStep(&step, raw)
		return step
	}

	step.DurationValue = decodeFitDurationValue(raw.DurationType, raw.DurationValue)
	step.Target = decodeFitWorkoutTarget(raw.TargetType, raw.TargetValue, raw.CustomTargetValueLow, raw.CustomTargetValueHigh, true)
	step.SecondaryTarget = decodeFitWorkoutTarget(raw.SecondaryTargetType, raw.SecondaryTargetValue, raw.SecondaryCustomTargetValueLow, raw.SecondaryCustomTargetValueHigh, false)

	return step
}

func decodeFitRepeatStep(step *model.PlannedWorkoutStep, raw *mesgdef.WorkoutStep) {
	if raw.DurationValue != math.MaxUint32 && raw.DurationValue <= math.MaxUint16 {
		fromIdx := uint16(raw.DurationValue)
		step.RepeatFromStepIndex = &fromIdx
	}
	if raw.TargetValue == math.MaxUint32 {
		return
	}
	switch raw.DurationType {
	case typedef.WktStepDurationRepeatUntilStepsCmplt:
		step.RepeatCount = raw.TargetValue
	case typedef.WktStepDurationRepeatUntilTime:
		step.DurationValue = float64(raw.TargetValue) / 1000.0
	case typedef.WktStepDurationRepeatUntilDistance:
		step.DurationValue = float64(raw.TargetValue) / 100.0
	case typedef.WktStepDurationRepeatUntilCalories:
		step.DurationValue = float64(raw.TargetValue)
	}
}

func decodeFitDurationValue(dt typedef.WktStepDuration, rawVal uint32) float64 {
	if rawVal == math.MaxUint32 {
		return 0
	}
	switch dt {
	case typedef.WktStepDurationTime, typedef.WktStepDurationRepetitionTime, typedef.WktStepDurationTimeOnly:
		return float64(rawVal) / 1000.0
	case typedef.WktStepDurationDistance:
		return float64(rawVal) / 100.0
	case typedef.WktStepDurationCalories, typedef.WktStepDurationReps:
		return float64(rawVal)
	case typedef.WktStepDurationHrLessThan, typedef.WktStepDurationHrGreaterThan:
		return stripFitOffset(rawVal, uint32(typedef.WorkoutHrBpmOffset))
	case typedef.WktStepDurationPowerLessThan, typedef.WktStepDurationPowerGreaterThan,
		typedef.WktStepDurationPower3SLessThan, typedef.WktStepDurationPower10SLessThan, typedef.WktStepDurationPower30SLessThan,
		typedef.WktStepDurationPower3SGreaterThan, typedef.WktStepDurationPower10SGreaterThan, typedef.WktStepDurationPower30SGreaterThan,
		typedef.WktStepDurationPowerLapLessThan, typedef.WktStepDurationPowerLapGreaterThan:
		return stripFitOffset(rawVal, uint32(typedef.WorkoutPowerWattsOffset))
	default:
		return 0
	}
}

func stripFitOffset(raw, offset uint32) float64 {
	if raw > offset {
		return float64(raw - offset)
	}
	return float64(raw)
}

func isFitRepeatDuration(dt typedef.WktStepDuration) bool {
	switch dt {
	case typedef.WktStepDurationRepeatUntilStepsCmplt,
		typedef.WktStepDurationRepeatUntilTime,
		typedef.WktStepDurationRepeatUntilDistance,
		typedef.WktStepDurationRepeatUntilCalories,
		typedef.WktStepDurationRepeatUntilHrLessThan,
		typedef.WktStepDurationRepeatUntilHrGreaterThan,
		typedef.WktStepDurationRepeatUntilPowerLessThan,
		typedef.WktStepDurationRepeatUntilPowerGreaterThan,
		typedef.WktStepDurationRepeatUntilPowerLastLapLessThan,
		typedef.WktStepDurationRepeatUntilMaxPowerLastLapLessThan,
		typedef.WktStepDurationRepeatUntilTrainingPeaksTss:
		return true
	default:
		return false
	}
}

func decodeFitWorkoutTarget(
	targetType typedef.WktStepTarget,
	targetValue uint32,
	customLow uint32,
	customHigh uint32,
	includeOpen bool,
) *model.PlannedWorkoutTarget {
	if targetType == typedef.WktStepTargetInvalid {
		return nil
	}
	if targetType == typedef.WktStepTargetOpen {
		if !includeOpen {
			return nil
		}
		return &model.PlannedWorkoutTarget{Type: "open"}
	}

	switch targetType {
	case typedef.WktStepTargetPower,
		typedef.WktStepTargetPower3S,
		typedef.WktStepTargetPower10S,
		typedef.WktStepTargetPower30S,
		typedef.WktStepTargetPowerLap:
		return decodeFitOffsetTarget("power", "watts", "percent_ftp", uint32(typedef.WorkoutPowerWattsOffset), targetValue, customLow, customHigh)

	case typedef.WktStepTargetHeartRate, typedef.WktStepTargetHeartRateLap:
		return decodeFitOffsetTarget("heart-rate", "bpm", "percent_max_hr", uint32(typedef.WorkoutHrBpmOffset), targetValue, customLow, customHigh)

	case typedef.WktStepTargetSpeed, typedef.WktStepTargetSpeedLap:
		return decodeFitScaledTarget("speed", "m_s", 1000.0, targetValue, customLow, customHigh)

	case typedef.WktStepTargetCadence:
		return decodeFitScaledTarget("cadence", "rpm", 1.0, targetValue, customLow, customHigh)

	default:
		t := &model.PlannedWorkoutTarget{Type: targetType.String()}
		if targetValue != math.MaxUint32 && targetValue > 0 {
			t.Zone = targetValue
		}
		return t
	}
}

func decodeFitOffsetTarget(
	metricType, absUnit, pctUnit string,
	offset, targetValue, customLow, customHigh uint32,
) *model.PlannedWorkoutTarget {
	t := &model.PlannedWorkoutTarget{Type: metricType}
	if targetValue != math.MaxUint32 && targetValue > 0 {
		t.Unit = "zone"
		t.Zone = targetValue
		return t
	}

	hasLow := customLow != math.MaxUint32
	hasHigh := customHigh != math.MaxUint32
	if !hasLow && !hasHigh {
		return t
	}

	isAbsolute := (hasLow && customLow > offset) || (hasHigh && customHigh > offset)
	if isAbsolute {
		t.Unit = absUnit
		t.Low = offsetFloatPtr(customLow, offset)
		t.High = offsetFloatPtr(customHigh, offset)
		return t
	}

	t.Unit = pctUnit
	t.Low = scaledFloatPtr(customLow, 1.0)
	t.High = scaledFloatPtr(customHigh, 1.0)
	return t
}

func decodeFitScaledTarget(
	metricType, unit string,
	divisor float64,
	targetValue, customLow, customHigh uint32,
) *model.PlannedWorkoutTarget {
	t := &model.PlannedWorkoutTarget{Type: metricType}
	if targetValue != math.MaxUint32 && targetValue > 0 {
		t.Unit = "zone"
		t.Zone = targetValue
		return t
	}
	if customLow == math.MaxUint32 && customHigh == math.MaxUint32 {
		return t
	}
	t.Unit = unit
	t.Low = scaledFloatPtr(customLow, divisor)
	t.High = scaledFloatPtr(customHigh, divisor)
	return t
}

func offsetFloatPtr(raw, offset uint32) *float64 {
	if raw == math.MaxUint32 {
		return nil
	}
	v := 0.0
	if raw > offset {
		v = float64(raw - offset)
	}
	return &v
}

func scaledFloatPtr(raw uint32, divisor float64) *float64 {
	if raw == math.MaxUint32 {
		return nil
	}
	v := float64(raw) / divisor
	return &v
}

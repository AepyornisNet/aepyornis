package converters

import (
	"math"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/typedef"
)

// parseLaps extracts workout laps from FIT activity lap messages.
func parseLaps(act *filedef.Activity) []model.WorkoutLap {
	if act == nil || len(act.Laps) == 0 {
		return nil
	}

	laps := make([]model.WorkoutLap, 0, len(act.Laps))
	for _, lap := range act.Laps {
		if lap == nil {
			continue
		}

		elapsed := fitDurationFromUint32(lap.TotalElapsedTime, lap.TotalElapsedTimeScaled())
		timer := fitDurationFromUint32(lap.TotalTimerTime, lap.TotalTimerTimeScaled())

		totalDistance := 0.0
		if lap.TotalDistance != math.MaxUint32 {
			totalDistance = lap.TotalDistanceScaled()
		}

		lapStart := lap.StartTime.Local()
		lapStop := lapStart
		if !lapStart.IsZero() && elapsed > 0 {
			lapStop = lapStart.Add(elapsed)
		}

		pause := max(elapsed-timer, 0)
		movingDuration := elapsed - pause
		avgSpeed := fitEnhancedOrRawUint32(lap.EnhancedAvgSpeed, lap.EnhancedAvgSpeedScaled, lap.AvgSpeed, lap.AvgSpeedScaled)
		avgSpeedNoPause := avgSpeed
		if totalDistance > 0 && movingDuration > 0 {
			avgSpeedNoPause = totalDistance / movingDuration.Seconds()
		}

		var wktStepIdx *uint16
		if lap.WktStepIndex != typedef.MessageIndexInvalid {
			v := uint16(lap.WktStepIndex)
			wktStepIdx = &v
		}
		intensity := ""
		if lap.Intensity != typedef.IntensityInvalid {
			intensity = lap.Intensity.String()
		}

		laps = append(laps, model.WorkoutLap{
			Start:            lapStart,
			Stop:             lapStop,
			TotalDistance:    totalDistance,
			TotalDuration:    elapsed,
			PauseDuration:    pause,
			WorkoutStepIndex: wktStepIdx,
			Intensity:        intensity,
			Stats: &model.WorkoutStats{
				MinElevation:        fitEnhancedOrRawUint32(lap.EnhancedMinAltitude, lap.EnhancedMinAltitudeScaled, lap.MinAltitude, lap.MinAltitudeScaled),
				MaxElevation:        fitEnhancedOrRawUint32(lap.EnhancedMaxAltitude, lap.EnhancedMaxAltitudeScaled, lap.MaxAltitude, lap.MaxAltitudeScaled),
				TotalUp:             fitUint16Float(lap.TotalAscent),
				TotalDown:           fitUint16Float(lap.TotalDescent),
				AverageSpeed:        avgSpeed,
				AverageSpeedNoPause: avgSpeedNoPause,
				MaxSpeed:            fitEnhancedOrRawUint32(lap.EnhancedMaxSpeed, lap.EnhancedMaxSpeedScaled, lap.MaxSpeed, lap.MaxSpeedScaled),
				AverageCadence:      fitUint8Float(lap.AvgCadence),
				MaxCadence:          fitUint8Float(lap.MaxCadence),
				AverageHeartRate:    fitUint8Float(lap.AvgHeartRate),
				MaxHeartRate:        fitUint8Float(lap.MaxHeartRate),
				AveragePower:        fitUint16Float(lap.AvgPower),
				MaxPower:            fitUint16Float(lap.MaxPower),
			},
		})
	}

	return laps
}

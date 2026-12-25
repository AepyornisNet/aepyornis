package converters

import (
	"math"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/mesgdef"
)

// parseWorkoutStats extracts session stats and applies swim fallbacks if available.
func parseWorkoutStats(act *filedef.Activity, lengths []fitSwimLength) model.WorkoutStats {
	if act == nil || len(act.Sessions) == 0 {
		return model.WorkoutStats{}
	}

	session := act.Sessions[0]
	stats := model.WorkoutStats{
		AverageCadence:   fitUint8Float(session.AvgCadence),
		MaxCadence:       fitUint8Float(session.MaxCadence),
		AverageHeartRate: fitUint8Float(session.AvgHeartRate),
		MaxHeartRate:     fitUint8Float(session.MaxHeartRate),
		AverageSpeed:     fitEnhancedOrRawUint32(session.EnhancedAvgSpeed, session.EnhancedAvgSpeedScaled, session.AvgSpeed, session.AvgSpeedScaled),
		MinElevation:     fitEnhancedOrRawUint32(session.EnhancedMinAltitude, session.EnhancedMinAltitudeScaled, session.MinAltitude, session.MinAltitudeScaled),
		MaxElevation:     fitEnhancedOrRawUint32(session.EnhancedMaxAltitude, session.EnhancedMaxAltitudeScaled, session.MaxAltitude, session.MaxAltitudeScaled),
		AveragePower:     fitUint16Float(session.AvgPower),
		MaxPower:         fitUint16Float(session.MaxPower),
		TotalUp:          fitUint16Float(session.TotalAscent),
		TotalDown:        fitUint16Float(session.TotalDescent),
	}
	if session.MaxSpeed != math.MaxUint16 {
		stats.MaxSpeed = session.MaxSpeedScaled()
	}

	if len(lengths) > 0 {
		enrichStatsFromSwimLengths(&stats, session, lengths)
	}

	return stats
}

func enrichStatsFromSwimLengths(stats *model.WorkoutStats, session *mesgdef.Session, lengths []fitSwimLength) {
	sumSpeed := 0.0
	sumCadence := 0.0
	activeCount := 0
	maxCadence := stats.MaxCadence
	maxSpeed := stats.MaxSpeed

	for _, l := range lengths {
		if l.isActive {
			activeCount++
			sumSpeed += l.speed
			sumCadence += l.cadence
			maxCadence = max(maxCadence, l.cadence)
			maxSpeed = max(maxSpeed, l.speed)
		}
	}

	if stats.AverageCadence == 0 && activeCount > 0 {
		stats.AverageCadence = sumCadence / float64(activeCount)
	}
	if stats.MaxCadence == 0 {
		stats.MaxCadence = maxCadence
	}
	if (stats.AverageSpeed == 0 || math.IsNaN(stats.AverageSpeed)) && activeCount > 0 {
		if session.TotalElapsedTimeScaled() > 0 && session.TotalDistanceScaled() > 0 {
			stats.AverageSpeed = session.TotalDistanceScaled() / session.TotalElapsedTimeScaled()
		} else {
			stats.AverageSpeed = sumSpeed / float64(activeCount)
		}
	}
	if stats.MaxSpeed == 0 || math.IsNaN(stats.MaxSpeed) {
		stats.MaxSpeed = maxSpeed
	}
}

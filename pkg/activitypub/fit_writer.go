package activitypub

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/muktihari/fit/encoder"
	"github.com/muktihari/fit/profile/filedef"
	"github.com/muktihari/fit/profile/mesgdef"
	"github.com/muktihari/fit/profile/typedef"
)

var ErrWorkoutMissingData = errors.New("workout has no data")

const FitMIMEType = "application/vnd.ant.fit"

func GenerateWorkoutFIT(workout *model.Workout) ([]byte, error) {
	if workout == nil {
		return nil, ErrWorkoutMissingData
	}
	return GenerateWorkoutFITForAudience(workout, workout.Visibility)
}

func GenerateWorkoutFITForAudience(workout *model.Workout, audience model.WorkoutVisibility) ([]byte, error) {
	if workout == nil || workout.Data == nil {
		return nil, ErrWorkoutMissingData
	}

	prefs := workout.EffectiveMetricPreferences()
	visible := func(k model.MetricKey) bool {
		return prefs.VisibleForAudience(k, audience)
	}

	start := workout.Date.UTC()
	if start.IsZero() {
		start = time.Now().UTC()
	}

	totalDuration := workout.TotalDuration
	if totalDuration <= 0 {
		totalDuration = time.Second
	}

	end := start.Add(totalDuration)

	activity := filedef.NewActivity()
	activity.FileId.
		SetType(typedef.FileActivity).
		SetTimeCreated(start).
		SetManufacturer(typedef.ManufacturerDevelopment).
		SetProduct(0).
		SetProductName("Aepyornis")

	activity.Records = buildWorkoutRecords(workout, start, visible)
	activity.Laps = buildWorkoutLaps(workout, start, end, visible)

	timerDuration := max(totalDuration-workout.PauseDuration, 0)
	session := mesgdef.NewSession(nil).
		SetTimestamp(end).
		SetStartTime(start).
		SetSport(fitSportForWorkout(workout)).
		SetSubSport(fitSubSportForWorkout(workout)).
		SetTotalDistanceScaled(workout.TotalDistance).
		SetTotalElapsedTimeScaled(totalDuration.Seconds()).
		SetTotalTimerTimeScaled(timerDuration.Seconds()).
		SetSportProfileName(sportProfileName(workout))

	applySessionMetrics(session, workout, visible)

	activity.Sessions = append(activity.Sessions, session)
	activity.Activity = mesgdef.NewActivity(nil).
		SetType(typedef.ActivityManual).
		SetTimestamp(end).
		SetLocalTimestamp(end.Local()).
		SetNumSessions(1)

	fitData := activity.ToFIT(nil)
	buf := bytes.NewBuffer(nil)
	enc := encoder.New(buf)
	if err := enc.Encode(&fitData); err != nil {
		return nil, fmt.Errorf("failed to encode FIT file: %w", err)
	}

	return buf.Bytes(), nil
}

func WorkoutFITFilename(workout *model.Workout) string {
	if workout == nil {
		return "workout.fit"
	}

	return fmt.Sprintf("workout-%d.fit", workout.ID)
}

func WorkoutNoteContent(workout *model.Workout) string {
	if workout == nil {
		return "Workout"
	}
	return WorkoutNoteContentForAudience(workout, workout.Visibility)
}

func WorkoutNoteContentForAudience(workout *model.Workout, audience model.WorkoutVisibility) string {
	if workout == nil {
		return "Workout"
	}

	prefs := workout.EffectiveMetricPreferences()

	parts := []string{workout.Name}
	if d := workout.TotalDistance; d > 0 {
		parts = append(parts, fmt.Sprintf("distance: %.2f km", d/1000.0))
	}

	if dur := workout.TotalDuration; dur > 0 {
		parts = append(parts, "duration: "+dur.Round(time.Second).String())
	}

	if prefs.VisibleForAudience(model.MetricSpeed, audience) {
		if speed := workout.AverageSpeed(); speed > 0 {
			parts = append(parts, fmt.Sprintf("avg speed: %.2f km/h", speed*3.6))
		}
	}

	if prefs.VisibleForAudience(model.MetricElevation, audience) {
		if up := workout.TotalUp(); up > 0 {
			parts = append(parts, fmt.Sprintf("elevation gain: %.0f m", up))
		}
	}

	if reps := workout.Repetitions(); reps > 0 {
		parts = append(parts, fmt.Sprintf("repetitions: %d", reps))
	}

	if weight := workout.Weight(); weight > 0 {
		parts = append(parts, fmt.Sprintf("weight: %.2f kg", weight))
	}

	return strings.Join(parts, "\n")
}

func buildWorkoutRecords(workout *model.Workout, fallbackStart time.Time, visible func(model.MetricKey) bool) []*mesgdef.Record { //nolint:gocyclo
	if workout == nil || workout.Data == nil || len(workout.Records) == 0 {
		return nil
	}

	records := make([]*mesgdef.Record, 0, len(workout.Records))
	for i, p := range workout.Records {
		ts := p.Time
		if ts.IsZero() {
			ts = fallbackStart.Add(p.TotalDuration)
			if ts.IsZero() {
				ts = fallbackStart.Add(time.Duration(i) * time.Second)
			}
		}

		rec := mesgdef.NewRecord(nil).SetTimestamp(ts)
		if p.Point != nil && !math.IsNaN(p.Point.Lat) && !math.IsNaN(p.Point.Lng) && (p.Point.Lat != 0 || p.Point.Lng != 0) {
			rec.SetPositionLatDegrees(p.Point.Lat).SetPositionLongDegrees(p.Point.Lng)
		}

		if visible(model.MetricElevation) {
			elevation := p.EnhancedElevation()
			if !math.IsNaN(elevation) {
				rec.SetEnhancedAltitudeScaled(elevation)
			}
		}

		if p.TotalDistance > 0 {
			rec.SetDistanceScaled(p.TotalDistance)
		}

		if visible(model.MetricSpeed) {
			speed := p.AverageSpeed()
			if metricSpeed, ok := p.ExtraMetrics["speed"]; ok && !math.IsNaN(metricSpeed) && metricSpeed > 0 {
				speed = metricSpeed
			}
			if speed > 0 {
				rec.SetEnhancedSpeedScaled(speed)
			}
		}

		if visible(model.MetricCadence) {
			if cadence, ok := p.ExtraMetrics["cadence"]; ok && cadence > 0 {
				rec.SetCadence(clampUint8(math.Round(cadence)))
			}
		}

		if visible(model.MetricPower) {
			if power, ok := p.ExtraMetrics["power"]; ok && power > 0 {
				rec.SetPower(clampUint16(math.Round(power)))
			}
		}

		if visible(model.MetricHeartRate) {
			if hr, ok := p.ExtraMetrics["heart-rate"]; ok && hr > 0 {
				rec.SetHeartRate(clampUint8(math.Round(hr)))
			}
		}

		if visible(model.MetricTemperature) {
			if temp, ok := p.ExtraMetrics["temperature"]; ok && !math.IsNaN(temp) {
				rec.SetTemperature(int8(math.Round(temp)))
			}
		}

		records = append(records, rec)
	}

	return records
}

func buildWorkoutLaps(workout *model.Workout, start, end time.Time, visible func(model.MetricKey) bool) []*mesgdef.Lap {
	if workout == nil || workout.Data == nil || len(workout.Laps) == 0 {
		l := mesgdef.NewLap(nil).
			SetStartTime(start).
			SetTimestamp(end).
			SetTotalDistanceScaled(workout.TotalDistance).
			SetTotalElapsedTimeScaled(workout.TotalDuration.Seconds()).
			SetTotalTimerTimeScaled(max(workout.TotalDuration-workout.PauseDuration, 0).Seconds())
		if visible(model.MetricSpeed) {
			l.SetAvgSpeedScaled(workout.AverageSpeed())
		}
		return []*mesgdef.Lap{l}
	}

	laps := make([]*mesgdef.Lap, 0, len(workout.Laps))
	for _, lap := range workout.Laps {
		laps = append(laps, buildSingleWorkoutLap(lap, start, visible))
	}

	return laps
}

func applySessionMetrics(session *mesgdef.Session, workout *model.Workout, visible func(model.MetricKey) bool) {
	if visible(model.MetricSpeed) {
		session.SetAvgSpeedScaled(workout.AverageSpeed())
		if workout.MaxSpeed() > 0 {
			session.SetMaxSpeedScaled(workout.MaxSpeed())
		}
	}

	if visible(model.MetricElevation) {
		session.SetTotalAscent(clampUint16(math.Round(workout.TotalUp()))).
			SetTotalDescent(clampUint16(math.Round(workout.TotalDown())))
	}

	stats := workout.Stats
	if stats == nil {
		return
	}

	if visible(model.MetricCadence) {
		if stats.AverageCadence > 0 {
			session.SetAvgCadence(clampUint8(math.Round(stats.AverageCadence)))
		}
		if stats.MaxCadence > 0 {
			session.SetMaxCadence(clampUint8(math.Round(stats.MaxCadence)))
		}
	}

	if visible(model.MetricPower) {
		if stats.AveragePower > 0 {
			session.SetAvgPower(clampUint16(math.Round(stats.AveragePower)))
		}
		if stats.MaxPower > 0 {
			session.SetMaxPower(clampUint16(math.Round(stats.MaxPower)))
		}
	}

	if visible(model.MetricHeartRate) {
		if stats.AverageHeartRate > 0 {
			session.SetAvgHeartRate(clampUint8(math.Round(stats.AverageHeartRate)))
		}
		if stats.MaxHeartRate > 0 {
			session.SetMaxHeartRate(clampUint8(math.Round(stats.MaxHeartRate)))
		}
	}
}

func buildSingleWorkoutLap(lap model.WorkoutLap, fallbackStart time.Time, visible func(model.MetricKey) bool) *mesgdef.Lap {
	lapStart := lap.Start
	if lapStart.IsZero() {
		lapStart = fallbackStart
	}

	lapEnd := lap.Stop
	if lapEnd.IsZero() {
		lapEnd = lapStart.Add(max(lap.TotalDuration, time.Second))
	}

	moving := max(lap.TotalDuration-lap.PauseDuration, 0)
	lapStats := lap.Stats
	if lapStats == nil {
		lapStats = &model.WorkoutStats{}
	}

	l := mesgdef.NewLap(nil).
		SetStartTime(lapStart).
		SetTimestamp(lapEnd).
		SetTotalDistanceScaled(lap.TotalDistance).
		SetTotalElapsedTimeScaled(lap.TotalDuration.Seconds()).
		SetTotalTimerTimeScaled(moving.Seconds())

	if visible(model.MetricSpeed) {
		l.SetAvgSpeedScaled(lapStats.AverageSpeed).
			SetMaxSpeedScaled(lapStats.MaxSpeed)
	}

	if visible(model.MetricElevation) {
		l.SetTotalAscent(clampUint16(math.Round(lapStats.TotalUp))).
			SetTotalDescent(clampUint16(math.Round(lapStats.TotalDown)))
	}

	if visible(model.MetricCadence) {
		if lapStats.AverageCadence > 0 {
			l.SetAvgCadence(clampUint8(math.Round(lapStats.AverageCadence)))
		}
		if lapStats.MaxCadence > 0 {
			l.SetMaxCadence(clampUint8(math.Round(lapStats.MaxCadence)))
		}
	}

	if visible(model.MetricPower) {
		if lapStats.AveragePower > 0 {
			l.SetAvgPower(clampUint16(math.Round(lapStats.AveragePower)))
		}
		if lapStats.MaxPower > 0 {
			l.SetMaxPower(clampUint16(math.Round(lapStats.MaxPower)))
		}
	}

	if visible(model.MetricHeartRate) {
		if lapStats.AverageHeartRate > 0 {
			l.SetAvgHeartRate(clampUint8(math.Round(lapStats.AverageHeartRate)))
		}
		if lapStats.MaxHeartRate > 0 {
			l.SetMaxHeartRate(clampUint8(math.Round(lapStats.MaxHeartRate)))
		}
	}

	return l
}

func fitSportForWorkout(workout *model.Workout) typedef.Sport {
	if workout == nil {
		return typedef.SportGeneric
	}

	sport := typedef.SportFromString(workout.Type.String())
	if sport != typedef.SportInvalid {
		return sport
	}

	return typedef.SportGeneric
}

func fitSubSportForWorkout(workout *model.Workout) typedef.SubSport {
	if workout == nil {
		return typedef.SubSportGeneric
	}

	s := typedef.SubSportFromString(workout.SubType)
	if s == typedef.SubSportInvalid {
		return typedef.SubSportGeneric
	}

	return s
}

func sportProfileName(workout *model.Workout) string {
	if workout == nil {
		return "Workout"
	}

	name := strings.ReplaceAll(string(workout.Type), "-", " ")
	if name == "" {
		name = "Workout"
	}

	return name
}

func clampUint16(v float64) uint16 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}

	if v >= math.MaxUint16 {
		return math.MaxUint16
	}

	return uint16(v)
}

func clampUint8(v float64) uint8 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}

	if v >= math.MaxUint8 {
		return math.MaxUint8
	}

	return uint8(v)
}

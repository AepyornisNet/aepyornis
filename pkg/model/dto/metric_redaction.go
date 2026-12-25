package dto

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
)

// RedactWorkoutResponse removes metrics from a WorkoutResponse that are not visible to audience.
func RedactWorkoutResponse(resp *WorkoutResponse, prefs model.MetricPreferences, audience model.WorkoutVisibility) {
	if resp == nil || audience == model.WorkoutAudienceOwner {
		return
	}

	norm := prefs.Normalize()
	visible := func(k model.MetricKey) bool {
		return norm.VisibleForAudience(k, audience)
	}

	if !visible(model.MetricElevation) {
		resp.TotalUp = nil
		resp.TotalDown = nil
		resp.MinElevation = nil
		resp.MaxElevation = nil
	}
	if !visible(model.MetricSpeed) {
		resp.AverageSpeed = nil
		resp.AverageSpeedNoPause = nil
		resp.MaxSpeed = nil
	}
	if !visible(model.MetricCadence) {
		resp.AverageCadence = nil
		resp.MaxCadence = nil
	}
	if !visible(model.MetricHeartRate) {
		resp.AverageHeartRate = nil
		resp.MaxHeartRate = nil
	}
	if !visible(model.MetricPower) {
		resp.AveragePower = nil
		resp.MaxPower = nil
	}

	// Do not expose per-metric privacy configuration to other users.
	resp.MetricPreferences = nil
}

// RedactWorkoutDetailResponse removes metrics from a WorkoutDetailResponse that are not visible to audience.
func RedactWorkoutDetailResponse(resp *WorkoutDetailResponse, prefs model.MetricPreferences, audience model.WorkoutVisibility) {
	if resp == nil || audience == model.WorkoutAudienceOwner {
		return
	}

	RedactWorkoutResponse(&resp.WorkoutResponse, prefs, audience)

	norm := prefs.Normalize()
	visible := func(k model.MetricKey) bool {
		return norm.VisibleForAudience(k, audience)
	}

	if !visible(model.MetricElevation) {
		resp.Climbs = nil
	}
	if !visible(model.MetricSpeed) {
		resp.IntervalBests = nil
	}
	if !visible(model.MetricPower) {
		resp.IntervalPowerBests = nil
	}

	redactWorkoutLaps(resp.Laps, visible)
	redactWorkoutRecords(resp.Records, visible)
	redactPlannedWorkout(resp.PlannedWorkout, visible)
}

func redactWorkoutLaps(laps []WorkoutLapResponse, visible func(model.MetricKey) bool) {
	for i := range laps {
		if !visible(model.MetricElevation) {
			laps[i].MinElevation = 0
			laps[i].MaxElevation = 0
			laps[i].TotalUp = 0
			laps[i].TotalDown = 0
		}
		if !visible(model.MetricSpeed) {
			laps[i].AverageSpeed = 0
			laps[i].AverageSpeedNoPause = 0
			laps[i].MaxSpeed = 0
		}
		if !visible(model.MetricCadence) {
			laps[i].AverageCadence = 0
			laps[i].MaxCadence = 0
		}
		if !visible(model.MetricHeartRate) {
			laps[i].AverageHeartRate = 0
			laps[i].MaxHeartRate = 0
		}
		if !visible(model.MetricPower) {
			laps[i].AveragePower = 0
			laps[i].MaxPower = 0
		}
	}
}

func redactWorkoutRecords(records *WorkoutRecordsResponse, visible func(model.MetricKey) bool) {
	if records == nil {
		return
	}

	filteredExtra := make([]string, 0, len(records.ExtraMetrics))
	for _, m := range records.ExtraMetrics {
		if isDerivedOrMetricHidden(m, visible) {
			continue
		}
		filteredExtra = append(filteredExtra, m)
	}
	records.ExtraMetrics = filteredExtra

	if records.Details == nil {
		return
	}

	d := records.Details
	if !visible(model.MetricSpeed) {
		d.Speed = nil
	}
	if !visible(model.MetricElevation) {
		d.Elevation = nil
		d.Slope = nil
	}
	for key := range d.ExtraMetrics {
		if isDerivedOrMetricHidden(key, visible) {
			delete(d.ExtraMetrics, key)
		}
	}
	for key := range d.ZoneRanges {
		if isDerivedOrMetricHidden(key, visible) {
			delete(d.ZoneRanges, key)
		}
	}
	if len(d.ZoneRanges) == 0 {
		d.ZoneRanges = nil
	}
}

func redactPlannedWorkout(pw *PlannedWorkoutResponse, visible func(model.MetricKey) bool) {
	if pw == nil {
		return
	}

	if !visible(model.MetricPower) {
		pw.FTP = 0
	}
	if !visible(model.MetricHeartRate) {
		pw.MaxHeartRate = 0
		pw.ThresholdHeartRate = 0
	}

	redactedAnyTargeted := false
	for i := range pw.Steps {
		s := &pw.Steps[i]
		if s.Target != nil && isDerivedOrMetricHidden(s.Target.Type, visible) {
			s.Target = nil
			s.ActualAverage = nil
			s.InTargetPercent = nil
			s.BelowTargetPercent = nil
			s.AboveTargetPercent = nil
			s.Status = "open"
			redactedAnyTargeted = true
		}
		if s.SecondaryTarget != nil && isDerivedOrMetricHidden(s.SecondaryTarget.Type, visible) {
			s.SecondaryTarget = nil
		}
	}

	if redactedAnyTargeted {
		pw.Compliance = nil
	}
}

func isDerivedOrMetricHidden(key string, visible func(model.MetricKey) bool) bool {
	if k := model.MetricKey(key); k.IsValid() {
		return !visible(k)
	}
	switch key {
	case hrZoneMetricName:
		return !visible(model.MetricHeartRate)
	case ftpZoneMetricName:
		return !visible(model.MetricPower)
	case "slope":
		return !visible(model.MetricElevation)
	default:
		return false
	}
}

// RedactBreakdownItems clears hidden speed/elevation/metric fields on breakdown items.
func RedactBreakdownItems(items []WorkoutBreakdownItemResponse, prefs model.MetricPreferences, audience model.WorkoutVisibility) {
	if audience == model.WorkoutAudienceOwner {
		return
	}
	norm := prefs.Normalize()
	visible := func(k model.MetricKey) bool {
		return norm.VisibleForAudience(k, audience)
	}

	for i := range items {
		if !visible(model.MetricSpeed) {
			items[i].AverageSpeed = 0
			items[i].AverageSpeedNoPause = 0
			items[i].MaxSpeed = 0
			items[i].AveragePace = 0
		}
		if !visible(model.MetricElevation) {
			items[i].MinElevation = 0
			items[i].MaxElevation = 0
			items[i].TotalUp = 0
			items[i].TotalDown = 0
		}
		if !visible(model.MetricCadence) {
			items[i].AverageCadence = 0
			items[i].MaxCadence = 0
		}
		if !visible(model.MetricHeartRate) {
			items[i].AverageHeartRate = 0
			items[i].MaxHeartRate = 0
		}
		if !visible(model.MetricPower) {
			items[i].AveragePower = 0
			items[i].MaxPower = 0
		}
	}
}

// RedactRangeStats clears hidden metric fields on range stats.
func RedactRangeStats(stats *model.MapDataRangeStats, prefs model.MetricPreferences, audience model.WorkoutVisibility) {
	if stats == nil || audience == model.WorkoutAudienceOwner {
		return
	}
	norm := prefs.Normalize()
	visible := func(k model.MetricKey) bool {
		return norm.VisibleForAudience(k, audience)
	}

	if !visible(model.MetricElevation) {
		stats.MinElevation = 0
		stats.MaxElevation = 0
		stats.TotalUp = 0
		stats.TotalDown = 0
		stats.AverageSlope = 0
		stats.MinSlope = 0
		stats.MaxSlope = 0
	}
	if !visible(model.MetricSpeed) {
		stats.AverageSpeed = 0
		stats.AverageSpeedNoPause = 0
		stats.MinSpeed = 0
		stats.MaxSpeed = 0
	}
	if !visible(model.MetricCadence) {
		stats.AverageCadence = 0
		stats.MinCadence = 0
		stats.MaxCadence = 0
	}
	if !visible(model.MetricHeartRate) {
		stats.AverageHeartRate = 0
		stats.MinHeartRate = 0
		stats.MaxHeartRate = 0
	}
	if !visible(model.MetricRespirationRate) {
		stats.AverageRespirationRate = 0
		stats.MinRespirationRate = 0
		stats.MaxRespirationRate = 0
	}
	if !visible(model.MetricPower) {
		stats.AveragePower = 0
		stats.MinPower = 0
		stats.MaxPower = 0
	}
	if !visible(model.MetricTemperature) {
		stats.AverageTemperature = 0
		stats.MinTemperature = 0
		stats.MaxTemperature = 0
	}
}

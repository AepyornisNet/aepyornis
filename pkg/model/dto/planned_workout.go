package dto

import (
	"math"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

const maxExpandedPlannedSteps = 200

type PlannedWorkoutResponse struct {
	Name               string                              `json:"name,omitempty"`
	Description        string                              `json:"description,omitempty"`
	Sport              string                              `json:"sport,omitempty"`
	SubSport           string                              `json:"sub_sport,omitempty"`
	FTP                uint16                              `json:"ftp,omitempty"`
	MaxHeartRate       uint8                               `json:"max_heart_rate,omitempty"`
	ThresholdHeartRate uint8                               `json:"threshold_heart_rate,omitempty"`
	Compliance         *PlannedWorkoutComplianceResponse   `json:"compliance,omitempty"`
	Steps              []PlannedWorkoutStepExecutionResult `json:"steps"`
}

type PlannedWorkoutComplianceResponse struct {
	InTargetPercent       float64 `json:"in_target_percent"`
	BelowTargetPercent    float64 `json:"below_target_percent"`
	AboveTargetPercent    float64 `json:"above_target_percent"`
	TotalTargetedDuration float64 `json:"total_targeted_duration"` // seconds
	TargetedStepsCount    int     `json:"targeted_steps_count"`
	CompletedStepsCount   int     `json:"completed_steps_count"`
}

type PlannedWorkoutTargetResponse struct {
	Type         string   `json:"type"`
	Unit         string   `json:"unit,omitempty"`
	Zone         uint32   `json:"zone,omitempty"`
	Low          *float64 `json:"low,omitempty"`
	High         *float64 `json:"high,omitempty"`
	ResolvedLow  *float64 `json:"resolved_low,omitempty"`
	ResolvedHigh *float64 `json:"resolved_high,omitempty"`
	ResolvedUnit string   `json:"resolved_unit,omitempty"`
}

type PlannedWorkoutStepExecutionResult struct {
	Index              int                           `json:"index"`
	StepIndex          uint16                        `json:"step_index"`
	Name               string                        `json:"name,omitempty"`
	Notes              string                        `json:"notes,omitempty"`
	Intensity          string                        `json:"intensity,omitempty"`
	DurationType       string                        `json:"duration_type"`
	PlannedDuration    *float64                      `json:"planned_duration,omitempty"` // seconds
	PlannedDistance    *float64                      `json:"planned_distance,omitempty"` // meters
	Target             *PlannedWorkoutTargetResponse `json:"target,omitempty"`
	SecondaryTarget    *PlannedWorkoutTargetResponse `json:"secondary_target,omitempty"`
	StartIndex         *int                          `json:"start_index,omitempty"`
	EndIndex           *int                          `json:"end_index,omitempty"`
	StartTime          *time.Time                    `json:"start_time,omitempty"`
	EndTime            *time.Time                    `json:"end_time,omitempty"`
	ActualDuration     float64                       `json:"actual_duration"` // seconds
	ActualDistance     float64                       `json:"actual_distance"` // meters
	ActualAverage      *float64                      `json:"actual_average,omitempty"`
	Status             string                        `json:"status"` // in_target, below, above, open, skipped
	InTargetPercent    *float64                      `json:"in_target_percent,omitempty"`
	BelowTargetPercent *float64                      `json:"below_target_percent,omitempty"`
	AboveTargetPercent *float64                      `json:"above_target_percent,omitempty"`
}

type plannedStepAlignment struct {
	step           model.PlannedWorkoutStep
	startIdx       *int
	endIdx         *int
	startTime      *time.Time
	endTime        *time.Time
	actualDuration float64
	actualDistance float64
	lap            *model.WorkoutLap
}

type complianceTotals struct {
	inDur         float64
	belowDur      float64
	aboveDur      float64
	targetedSteps int
	completedCnt  int
}

// NewPlannedWorkoutResponse aligns embedded FIT planned workout steps against recorded laps/records
// and calculates time-weighted target compliance.
func NewPlannedWorkoutResponse(w *model.Workout, zm UserZoneMetrics) *PlannedWorkoutResponse {
	if w == nil || w.PlannedWorkout == nil {
		return nil
	}

	pw := w.PlannedWorkout
	alignments := alignPlannedSteps(pw, w.Laps, w.Records)
	if len(alignments) == 0 {
		return nil
	}

	effFTP := effectiveThreshold(float64(pw.FTP), zm.FTP)
	effMaxHR := effectiveThreshold(float64(pw.MaxHeartRate), zm.MaxHR)

	stepsResp := make([]PlannedWorkoutStepExecutionResult, 0, len(alignments))
	var totals complianceTotals

	for i, al := range alignments {
		item := buildPlannedStepExecution(i+1, al, w.Records, effFTP, effMaxHR, zm.RestHR, &totals)
		stepsResp = append(stepsResp, item)
	}

	resp := &PlannedWorkoutResponse{
		Name:               pw.Name,
		Description:        pw.Description,
		Sport:              pw.Sport,
		SubSport:           pw.SubSport,
		FTP:                pw.FTP,
		MaxHeartRate:       pw.MaxHeartRate,
		ThresholdHeartRate: pw.ThresholdHeartRate,
		Steps:              stepsResp,
		Compliance:         buildComplianceSummary(totals),
	}

	return resp
}

func effectiveThreshold(primary, fallback float64) float64 {
	if primary > 0 {
		return primary
	}
	return fallback
}

func buildPlannedStepExecution(
	index int,
	al plannedStepAlignment,
	records []model.WorkoutRecord,
	effFTP, effMaxHR, effRestHR float64,
	totals *complianceTotals,
) PlannedWorkoutStepExecutionResult {
	item := PlannedWorkoutStepExecutionResult{
		Index:          index,
		StepIndex:      al.step.MessageIndex,
		Name:           al.step.Name,
		Notes:          al.step.Notes,
		Intensity:      al.step.Intensity,
		DurationType:   al.step.DurationType,
		StartIndex:     al.startIdx,
		EndIndex:       al.endIdx,
		StartTime:      al.startTime,
		EndTime:        al.endTime,
		ActualDuration: al.actualDuration,
		ActualDistance: al.actualDistance,
		Status:         "open",
	}

	applyPlannedStepGoal(&item, al.step)

	if al.step.Target != nil {
		item.Target = buildPlannedTargetResponse(al.step.Target, effFTP, effMaxHR, effRestHR)
	}
	if al.step.SecondaryTarget != nil {
		item.SecondaryTarget = buildPlannedTargetResponse(al.step.SecondaryTarget, effFTP, effMaxHR, effRestHR)
	}

	if al.startIdx != nil && al.endIdx != nil && len(records) > 0 {
		totals.completedCnt++
	}

	applyStepCompliance(&item, records, al, totals)
	return item
}

func applyPlannedStepGoal(item *PlannedWorkoutStepExecutionResult, step model.PlannedWorkoutStep) {
	if step.DurationValue <= 0 {
		return
	}
	v := step.DurationValue
	switch step.DurationType {
	case "time", "repetition_time", "time_only":
		item.PlannedDuration = &v
	case "distance":
		item.PlannedDistance = &v
	}
}

func applyStepCompliance(
	item *PlannedWorkoutStepExecutionResult,
	records []model.WorkoutRecord,
	al plannedStepAlignment,
	totals *complianceTotals,
) {
	if item.Target == nil || item.Target.Type == "" || item.Target.Type == "open" {
		return
	}

	hasBounds := item.Target.ResolvedLow != nil || item.Target.ResolvedHigh != nil
	if hasBounds {
		totals.targetedSteps++
	}

	inDur, belowDur, aboveDur, avg, hasSamples := evaluateStepCompliance(records, al, item.Target)
	if hasSamples {
		item.ActualAverage = &avg
	}
	if !hasBounds {
		return
	}

	tot := inDur + belowDur + aboveDur
	switch {
	case tot > 0:
		inPct := roundPercent(inDur / tot * 100)
		belowPct := roundPercent(belowDur / tot * 100)
		abovePct := roundPercent(aboveDur / tot * 100)
		item.InTargetPercent = &inPct
		item.BelowTargetPercent = &belowPct
		item.AboveTargetPercent = &abovePct

		totals.inDur += inDur
		totals.belowDur += belowDur
		totals.aboveDur += aboveDur
		item.Status = classifyAverageAgainstBounds(avg, item.Target.ResolvedLow, item.Target.ResolvedHigh)
	case hasSamples:
		item.Status = classifyAverageAgainstBounds(avg, item.Target.ResolvedLow, item.Target.ResolvedHigh)
	default:
		item.Status = "skipped"
	}
}

func buildComplianceSummary(totals complianceTotals) *PlannedWorkoutComplianceResponse {
	totalTargeted := totals.inDur + totals.belowDur + totals.aboveDur
	if totalTargeted <= 0 {
		return nil
	}
	return &PlannedWorkoutComplianceResponse{
		InTargetPercent:       roundPercent(totals.inDur / totalTargeted * 100),
		BelowTargetPercent:    roundPercent(totals.belowDur / totalTargeted * 100),
		AboveTargetPercent:    roundPercent(totals.aboveDur / totalTargeted * 100),
		TotalTargetedDuration: totalTargeted,
		TargetedStepsCount:    totals.targetedSteps,
		CompletedStepsCount:   totals.completedCnt,
	}
}

func alignPlannedSteps(pw *model.PlannedWorkout, laps []model.WorkoutLap, records []model.WorkoutRecord) []plannedStepAlignment {
	if pw == nil || len(pw.Steps) == 0 {
		return nil
	}

	stepByMsgIdx := make(map[uint16]model.PlannedWorkoutStep, len(pw.Steps))
	for _, s := range pw.Steps {
		stepByMsgIdx[s.MessageIndex] = s
	}

	if alignments := alignByExplicitLapStepIndex(stepByMsgIdx, laps, records); len(alignments) > 0 {
		return alignments
	}

	expanded := expandPlannedSteps(pw.Steps)
	if len(expanded) == 0 {
		return nil
	}

	if len(laps) == len(expanded) && len(laps) > 0 {
		alignments := make([]plannedStepAlignment, 0, len(expanded))
		for i, step := range expanded {
			alignments = append(alignments, alignmentFromLap(step, &laps[i], records))
		}
		return alignments
	}

	return alignByRecordTimeline(expanded, records)
}

func alignByExplicitLapStepIndex(
	stepByMsgIdx map[uint16]model.PlannedWorkoutStep,
	laps []model.WorkoutLap,
	records []model.WorkoutRecord,
) []plannedStepAlignment {
	alignments := make([]plannedStepAlignment, 0, len(laps))
	for i := range laps {
		lap := &laps[i]
		if lap.WorkoutStepIndex == nil {
			continue
		}
		step, ok := stepByMsgIdx[*lap.WorkoutStepIndex]
		if !ok {
			continue
		}
		alignments = append(alignments, alignmentFromLap(step, lap, records))
	}
	return alignments
}

func alignmentFromLap(step model.PlannedWorkoutStep, lap *model.WorkoutLap, records []model.WorkoutRecord) plannedStepAlignment {
	al := plannedStepAlignment{
		step:           step,
		actualDuration: lap.TotalDuration.Seconds(),
		actualDistance: lap.TotalDistance,
		lap:            lap,
	}
	if !lap.Start.IsZero() {
		st := lap.Start
		al.startTime = &st
	}
	if !lap.Stop.IsZero() {
		et := lap.Stop
		al.endTime = &et
	}
	if len(records) > 0 && !lap.Start.IsZero() {
		sIdx := findClosestPointIndex(records, lap.Start)
		eIdx := sIdx
		if !lap.Stop.IsZero() {
			eIdx = findClosestPointIndex(records, lap.Stop)
		}
		if eIdx < sIdx {
			eIdx = sIdx
		}
		al.startIdx = &sIdx
		al.endIdx = &eIdx
	}
	return al
}

func alignByRecordTimeline(steps []model.PlannedWorkoutStep, records []model.WorkoutRecord) []plannedStepAlignment {
	alignments := make([]plannedStepAlignment, 0, len(steps))
	cursor := 0

	for _, step := range steps {
		if cursor >= len(records) {
			alignments = append(alignments, plannedStepAlignment{step: step})
			continue
		}

		startIdx := cursor
		endIdx := findTimelineStepEndIndex(step, records, startIdx, len(alignments) == len(steps)-1)

		sIdx := startIdx
		eIdx := endIdx
		st := records[startIdx].Time
		et := records[endIdx].Time
		dur := max(et.Sub(st).Seconds(), 0)
		dist := max(records[endIdx].TotalDistance-records[startIdx].TotalDistance, 0)

		alignments = append(alignments, plannedStepAlignment{
			step:           step,
			startIdx:       &sIdx,
			endIdx:         &eIdx,
			startTime:      &st,
			endTime:        &et,
			actualDuration: dur,
			actualDistance: dist,
		})

		cursor = endIdx + 1
	}

	return alignments
}

func findTimelineStepEndIndex(step model.PlannedWorkoutStep, records []model.WorkoutRecord, startIdx int, isLast bool) int {
	endIdx := startIdx
	switch step.DurationType {
	case "time", "repetition_time", "time_only":
		if step.DurationValue > 0 {
			targetEnd := records[startIdx].Time.Add(time.Duration(step.DurationValue * float64(time.Second)))
			for endIdx+1 < len(records) && !records[endIdx+1].Time.After(targetEnd) {
				endIdx++
			}
		}
	case "distance":
		if step.DurationValue > 0 {
			targetDist := records[startIdx].TotalDistance + step.DurationValue
			for endIdx+1 < len(records) && records[endIdx+1].TotalDistance <= targetDist {
				endIdx++
			}
		}
	default:
		if isLast {
			endIdx = len(records) - 1
		}
	}
	return endIdx
}

func expandPlannedSteps(steps []model.PlannedWorkoutStep) []model.PlannedWorkoutStep {
	if len(steps) == 0 {
		return nil
	}

	posByMsgIdx := make(map[uint16]int, len(steps))
	for i, s := range steps {
		posByMsgIdx[s.MessageIndex] = i
	}

	out := make([]model.PlannedWorkoutStep, 0, len(steps))
	remaining := make(map[int]uint32)

	for i := 0; i < len(steps) && len(out) < maxExpandedPlannedSteps; {
		s := steps[i]
		if s.RepeatFromStepIndex != nil {
			i = advanceRepeatStep(i, s, posByMsgIdx, remaining)
			continue
		}

		out = append(out, s)
		i++
	}

	return out
}

func advanceRepeatStep(i int, s model.PlannedWorkoutStep, posByMsgIdx map[uint16]int, remaining map[int]uint32) int {
	fromPos, ok := posByMsgIdx[*s.RepeatFromStepIndex]
	if !ok || fromPos >= i {
		return i + 1
	}

	rem, initialized := remaining[i]
	if !initialized {
		if s.RepeatCount > 1 {
			rem = s.RepeatCount - 1
		} else {
			rem = 0
		}
	}

	if rem > 0 {
		remaining[i] = rem - 1
		return fromPos
	}

	delete(remaining, i)
	return i + 1
}

func buildPlannedTargetResponse(t *model.PlannedWorkoutTarget, ftp, maxHR, restHR float64) *PlannedWorkoutTargetResponse {
	if t == nil {
		return nil
	}

	res := &PlannedWorkoutTargetResponse{
		Type: t.Type,
		Unit: t.Unit,
		Zone: t.Zone,
		Low:  copyFloatPtr(t.Low),
		High: copyFloatPtr(t.High),
	}

	switch t.Type {
	case "power":
		res.ResolvedUnit = "watts"
		res.ResolvedLow, res.ResolvedHigh = resolvePowerTargetBounds(t, ftp)
	case "heart-rate":
		res.ResolvedUnit = "bpm"
		res.ResolvedLow, res.ResolvedHigh = resolveHeartRateTargetBounds(t, maxHR, restHR)
	case "speed":
		res.ResolvedUnit = "m_s"
		if t.Unit == "m_s" {
			res.ResolvedLow = copyFloatPtr(t.Low)
			res.ResolvedHigh = copyFloatPtr(t.High)
		}
	case "cadence":
		res.ResolvedUnit = "rpm"
		if t.Unit == "rpm" {
			res.ResolvedLow = copyFloatPtr(t.Low)
			res.ResolvedHigh = copyFloatPtr(t.High)
		}
	}

	return res
}

func resolvePowerTargetBounds(t *model.PlannedWorkoutTarget, ftp float64) (*float64, *float64) {
	switch t.Unit {
	case "watts":
		return copyFloatPtr(t.Low), copyFloatPtr(t.High)
	case "percent_ftp":
		return scalePercentBound(t.Low, ftp), scalePercentBound(t.High, ftp)
	case "zone":
		if ftp > 0 && t.Zone > 0 {
			return lookupZoneRange(buildFTPZoneRanges(ftp), int(t.Zone))
		}
	}
	return nil, nil
}

func resolveHeartRateTargetBounds(t *model.PlannedWorkoutTarget, maxHR, restHR float64) (*float64, *float64) {
	switch t.Unit {
	case "bpm":
		return copyFloatPtr(t.Low), copyFloatPtr(t.High)
	case "percent_max_hr":
		return scalePercentBound(t.Low, maxHR), scalePercentBound(t.High, maxHR)
	case "zone":
		if maxHR > 0 && t.Zone > 0 {
			return lookupZoneRange(buildHeartRateZoneRanges(maxHR, restHR), int(t.Zone))
		}
	}
	return nil, nil
}

func scalePercentBound(pct *float64, reference float64) *float64 {
	if pct == nil || reference <= 0 {
		return nil
	}
	v := math.Round(*pct * reference / 100.0)
	return &v
}

func lookupZoneRange(ranges []ZoneRangeResponse, zone int) (*float64, *float64) {
	for _, r := range ranges {
		if r.Zone == zone {
			minVal := r.Min
			return &minVal, copyFloatPtr(r.Max)
		}
	}
	return nil, nil
}

func evaluateStepCompliance(
	records []model.WorkoutRecord,
	al plannedStepAlignment,
	target *PlannedWorkoutTargetResponse,
) (inDur, belowDur, aboveDur, avg float64, hasSamples bool) {
	if target == nil || target.Type == "" || target.Type == "open" {
		return 0, 0, 0, 0, false
	}

	if al.startIdx != nil && al.endIdx != nil && len(records) > 0 {
		start := max(*al.startIdx, 0)
		end := min(*al.endIdx, len(records)-1)
		inDur, belowDur, aboveDur, avg, hasSamples = evaluateRecordRangeCompliance(records[start:end+1], target)
		if hasSamples {
			return inDur, belowDur, aboveDur, avg, true
		}
	}

	if al.lap != nil && al.lap.Stats != nil {
		if lapAvg, ok := lapStatForTarget(al.lap.Stats, target.Type); ok {
			return 0, 0, 0, lapAvg, true
		}
	}

	return 0, 0, 0, 0, false
}

func evaluateRecordRangeCompliance(
	slice []model.WorkoutRecord,
	target *PlannedWorkoutTargetResponse,
) (inDur, belowDur, aboveDur, avg float64, hasSamples bool) {
	hasBounds := target.ResolvedLow != nil || target.ResolvedHigh != nil
	var weightedSum, totalWeight float64

	for _, rec := range slice {
		val, ok := recordMetricForTarget(rec, target.Type)
		if !ok {
			continue
		}

		dt := rec.Duration.Seconds()
		if dt <= 0 {
			dt = 1.0
		}

		weightedSum += val * dt
		totalWeight += dt

		if !hasBounds {
			continue
		}

		switch {
		case target.ResolvedLow != nil && val < *target.ResolvedLow:
			belowDur += dt
		case target.ResolvedHigh != nil && val > *target.ResolvedHigh:
			aboveDur += dt
		default:
			inDur += dt
		}
	}

	if totalWeight == 0 {
		return 0, 0, 0, 0, false
	}
	return inDur, belowDur, aboveDur, weightedSum / totalWeight, true
}

func recordMetricForTarget(rec model.WorkoutRecord, targetType string) (float64, bool) {
	switch strings.ToLower(targetType) {
	case "speed":
		if v, ok := rec.ExtraMetrics["speed"]; ok && !math.IsNaN(v) {
			return v, true
		}
		if rec.Duration > 0 && rec.Distance >= 0 {
			return rec.Distance / rec.Duration.Seconds(), true
		}
		return 0, false
	case "power", "heart-rate", "cadence":
		v, ok := rec.ExtraMetrics[targetType]
		if !ok || math.IsNaN(v) {
			return 0, false
		}
		if targetType == "heart-rate" && v <= 0 {
			return 0, false
		}
		return v, true
	default:
		return 0, false
	}
}

func lapStatForTarget(stats *model.WorkoutStats, targetType string) (float64, bool) {
	switch targetType {
	case "power":
		return stats.AveragePower, stats.AveragePower > 0
	case "heart-rate":
		return stats.AverageHeartRate, stats.AverageHeartRate > 0
	case "speed":
		if stats.AverageSpeedNoPause > 0 {
			return stats.AverageSpeedNoPause, true
		}
		return stats.AverageSpeed, stats.AverageSpeed > 0
	case "cadence":
		return stats.AverageCadence, stats.AverageCadence > 0
	default:
		return 0, false
	}
}

func classifyAverageAgainstBounds(avg float64, low, high *float64) string {
	if low != nil && avg < *low {
		return "below"
	}
	if high != nil && avg > *high {
		return "above"
	}
	return "in_target"
}

func copyFloatPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func roundPercent(v float64) float64 {
	return math.Round(v*10) / 10
}

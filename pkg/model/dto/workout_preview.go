package dto

import (
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

const defaultPreviewMaxPoints = 500

// WorkoutPreviewResponse summarizes a parsed workout file without persisting it.
type WorkoutPreviewResponse struct {
	Filename            string       `json:"filename"`
	Name                string       `json:"name"`
	Type                string       `json:"type"`
	Date                time.Time    `json:"date"`
	TotalDistance       float64      `json:"total_distance"`
	TotalDuration       int64        `json:"total_duration"`
	PauseDuration       int64        `json:"pause_duration,omitempty"`
	TotalUp             float64      `json:"total_up"`
	TotalDown           float64      `json:"total_down"`
	MinElevation        float64      `json:"min_elevation,omitempty"`
	MaxElevation        float64      `json:"max_elevation,omitempty"`
	AverageSpeed        float64      `json:"average_speed"`
	AverageSpeedNoPause float64      `json:"average_speed_no_pause,omitempty"`
	MaxSpeed            float64      `json:"max_speed,omitempty"`
	AverageHR           float64      `json:"average_heart_rate,omitempty"`
	MaxHR               float64      `json:"max_heart_rate,omitempty"`
	AveragePower        float64      `json:"average_power,omitempty"`
	MaxPower            float64      `json:"max_power,omitempty"`
	AverageCadence      float64      `json:"average_cadence,omitempty"`
	TotalRepetitions    int          `json:"total_repetitions,omitempty"`
	TotalWeight         float64      `json:"total_weight,omitempty"`
	Coordinates         [][2]float64 `json:"coordinates"`
	HasGPS              bool         `json:"has_gps"`
	RecordCount         int          `json:"record_count"`

	IsDuplicate         bool   `json:"is_duplicate"`
	ExistingWorkoutID   uint64 `json:"existing_workout_id,omitempty"`
	ExistingWorkoutUUID string `json:"existing_workout_uuid,omitempty"`
	ExistingWorkoutName string `json:"existing_workout_name,omitempty"`
}

// NewWorkoutPreviewResponse builds a preview DTO from a parsed workout model.
func NewWorkoutPreviewResponse(w *model.Workout, fallbackFilename string) WorkoutPreviewResponse {
	filename := fallbackFilename
	if w.File != nil && w.File.Filename != "" {
		filename = w.File.Filename
	}

	coords := downsampleCoordinates(w.Records, defaultPreviewMaxPoints)

	resp := WorkoutPreviewResponse{
		Filename:         filename,
		Name:             w.Name,
		Type:             string(w.Type),
		Date:             w.Date,
		TotalDistance:    w.TotalDistance,
		TotalDuration:    int64(w.TotalDuration.Seconds()),
		PauseDuration:    int64(w.PauseDuration.Seconds()),
		TotalRepetitions: w.TotalRepetitions,
		TotalWeight:      w.TotalWeight,
		Coordinates:      coords,
		HasGPS:           len(coords) > 0,
		RecordCount:      len(w.Records),
	}

	if w.Stats != nil {
		resp.TotalUp = w.Stats.TotalUp
		resp.TotalDown = w.Stats.TotalDown
		resp.MinElevation = w.Stats.MinElevation
		resp.MaxElevation = w.Stats.MaxElevation
		resp.AverageSpeedNoPause = w.Stats.AverageSpeedNoPause
		if w.Stats.AverageSpeedNoPause > 0 {
			resp.AverageSpeed = w.Stats.AverageSpeedNoPause
		} else {
			resp.AverageSpeed = w.Stats.AverageSpeed
		}
		resp.MaxSpeed = w.Stats.MaxSpeed
		resp.AverageHR = w.Stats.AverageHeartRate
		resp.MaxHR = w.Stats.MaxHeartRate
		resp.AveragePower = w.Stats.AveragePower
		resp.MaxPower = w.Stats.MaxPower
		resp.AverageCadence = w.Stats.AverageCadence
	}

	return resp
}

// downsampleCoordinates returns up to maxPoints [lng, lat] pairs from valid GPS records,
// always preserving the first and last valid coordinates when there are at least 2 points.
func downsampleCoordinates(records []model.WorkoutRecord, maxPoints int) [][2]float64 {
	if len(records) == 0 || maxPoints <= 0 {
		return [][2]float64{}
	}

	valid := make([][2]float64, 0, min(len(records), maxPoints))
	if len(records) <= maxPoints {
		for i := range records {
			if records[i].HasValidCoordinates() {
				valid = append(valid, [2]float64{records[i].Lng(), records[i].Lat()})
			}
		}
		return valid
	}

	// Collect indices of valid records when downsampling is required.
	validIndices := make([]int, 0, len(records))
	for i := range records {
		if records[i].HasValidCoordinates() {
			validIndices = append(validIndices, i)
		}
	}

	n := len(validIndices)
	if n == 0 {
		return [][2]float64{}
	}
	if n <= maxPoints {
		out := make([][2]float64, n)
		for i, idx := range validIndices {
			out[i] = [2]float64{records[idx].Lng(), records[idx].Lat()}
		}
		return out
	}

	if maxPoints == 1 {
		idx := validIndices[0]
		return [][2]float64{{records[idx].Lng(), records[idx].Lat()}}
	}

	out := make([][2]float64, 0, maxPoints)
	step := float64(n-1) / float64(maxPoints-1)
	for i := range maxPoints {
		pos := int(float64(i) * step)
		if i == maxPoints-1 {
			pos = n - 1
		}
		idx := validIndices[pos]
		out = append(out, [2]float64{records[idx].Lng(), records[idx].Lat()})
	}

	return out
}

package dto

import (
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

// TourRequest represents tour create/update payload
type TourRequest struct {
	Name        string `json:"name" form:"name" validate:"required,max=255"`
	Description string `json:"description" form:"description"`
	Visibility  string `json:"visibility" form:"visibility" validate:"omitempty,oneof=followers public"`
}

func (r *TourRequest) Update(t *model.Tour) {
	t.Name = r.Name
	t.Description = r.Description
	t.Visibility = model.TourVisibility(r.Visibility)
}

// TourWorkoutsRequest represents adding/removing workouts to a tour
type TourWorkoutsRequest struct {
	WorkoutIDs []uint64 `json:"workout_ids" form:"workout_ids" validate:"required,min=1"`
}

// TourResponse represents a tour in API v2 responses
type TourResponse struct {
	ID           uint64     `json:"id"`
	Name         string     `json:"name"`
	Description  string     `json:"description,omitempty"`
	Visibility   string     `json:"visibility"`
	WorkoutCount int64      `json:"workout_count"`
	ProfileID    uint64     `json:"profile_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Stats        *TourStats `json:"stats,omitempty"`
}

// TourStats represents aggregated statistics over all workouts of a tour
type TourStats struct {
	WorkoutCount  int64   `json:"workout_count"`
	TotalDistance float64 `json:"total_distance"`
	TotalDuration int64   `json:"total_duration"`
	TotalUp       float64 `json:"total_up"`
	TotalDown     float64 `json:"total_down"`
	FirstDate     *string `json:"first_date,omitempty"`
	LastDate      *string `json:"last_date,omitempty"`
}

// TourStatistics represents overall statistics over all tours of a user
type TourStatistics struct {
	TourCount     int64   `json:"tour_count"`
	WorkoutCount  int64   `json:"workout_count"`
	TotalDistance float64 `json:"total_distance"`
	TotalDuration int64   `json:"total_duration"`
	TotalUp       float64 `json:"total_up"`
	TotalDown     float64 `json:"total_down"`
}

// NewTourResponse converts a database tour to API response
func NewTourResponse(t *model.Tour) TourResponse {
	return NewTourResponseWithStats(t, t.Stats)
}

// NewTourResponseWithStats converts a database tour to API response, optionally
// including aggregated workout statistics.
func NewTourResponseWithStats(t *model.Tour, stats *model.TourStats) TourResponse {
	resp := TourResponse{
		ID:           t.ID,
		Name:         t.Name,
		Description:  t.Description,
		Visibility:   string(t.Visibility),
		WorkoutCount: t.WorkoutCount,
		ProfileID:    t.ProfileID,
		CreatedAt:    t.CreatedAt,
		UpdatedAt:    t.UpdatedAt,
	}
	if stats != nil {
		s := NewTourStatsResponse(stats)
		resp.Stats = &s
	}
	return resp
}

// NewTourStatsResponse converts tour stats to API response
func NewTourStatsResponse(s *model.TourStats) TourStats {
	resp := TourStats{
		WorkoutCount:  s.WorkoutCount,
		TotalDistance: s.TotalDistance,
		TotalDuration: int64(s.TotalDuration.Seconds()),
		TotalUp:       s.TotalUp,
		TotalDown:     s.TotalDown,
	}

	if !s.FirstDate.IsZero() {
		date := s.FirstDate.Format(time.RFC3339)
		resp.FirstDate = &date
	}
	if !s.LastDate.IsZero() {
		date := s.LastDate.Format(time.RFC3339)
		resp.LastDate = &date
	}

	return resp
}

// NewTourStatisticsResponse converts tour statistics to API response
func NewTourStatisticsResponse(s *model.TourStatistics) TourStatistics {
	return TourStatistics{
		TourCount:     s.TourCount,
		WorkoutCount:  s.WorkoutCount,
		TotalDistance: s.TotalDistance,
		TotalDuration: int64(s.TotalDuration.Seconds()),
		TotalUp:       s.TotalUp,
		TotalDown:     s.TotalDown,
	}
}

// NewTourListResponse converts database tour list to API responses
func NewTourListResponse(ts []*model.Tour) []TourResponse {
	results := make([]TourResponse, len(ts))
	for i, t := range ts {
		results[i] = NewTourResponseWithStats(t, t.Stats)
	}
	return results
}

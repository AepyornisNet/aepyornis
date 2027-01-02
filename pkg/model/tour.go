package model

import (
	"time"
)

// TourVisibility controls who can see a tour.
type TourVisibility string

const (
	TourVisibilityPrivate   TourVisibility = ""
	TourVisibilityFollowers TourVisibility = "followers"
	TourVisibilityPublic    TourVisibility = "public"
)

func (v TourVisibility) IsValid() bool {
	switch v {
	case TourVisibilityPrivate, TourVisibilityFollowers, TourVisibilityPublic:
		return true
	}
	return false
}

// Tour groups multiple workouts into a single entity, e.g. a multi-day event
// or a route that was completed over several sessions.
type Tour struct {
	Model

	Name        string         `json:"name" form:"name"`
	Description string         `json:"description" form:"description"`
	Visibility  TourVisibility `json:"visibility" form:"visibility"`

	ProfileID uint64    `json:"profile_id"`
	Workouts  []Workout `json:"workouts"`

	// WorkoutCount is an aggregate value filled in by list queries.
	WorkoutCount int64 `json:"workout_count"`

	// Stats contains aggregated workout statistics, filled in by list queries.
	Stats *TourStats `json:"stats,omitempty"`
}

// TourStats contains aggregated statistics over all workouts of a tour.
type TourStats struct {
	WorkoutCount  int64
	TotalDistance float64
	TotalDuration time.Duration
	TotalUp       float64
	TotalDown     float64
	FirstDate     time.Time
	LastDate      time.Time
}

// TourStatistics contains overall statistics over all tours of a user.
type TourStatistics struct {
	TourCount     int64
	WorkoutCount  int64
	TotalDistance float64
	TotalDuration time.Duration
	TotalUp       float64
	TotalDown     float64
}

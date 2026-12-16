package model

import (
	"time"
)

// Route segment matching thresholds and constants
const (
	// MaxDeltaMeter is the maximum distance in meters that a point can be away from
	// the route segment for slope calculations and legacy fallbacks.
	MaxDeltaMeter = 20.0

	// RouteSegmentBoundingBoxExpansionDegrees is the bounding box buffer in degrees
	// used for the spatial index pre-filter (~1.1 km at the equator).
	RouteSegmentBoundingBoxExpansionDegrees = 0.01

	// RouteSegmentZoneBufferMeters is the buffer radius in meters around the start
	// and end points to detect entry and exit zones on the WGS84 ellipsoid.
	RouteSegmentZoneBufferMeters = 25.0

	// RouteSegmentMinPointInterval is the minimum number of points between start and
	// exit points required for a valid segment effort.
	RouteSegmentMinPointInterval = 5

	// RouteSegmentMinLengthFraction is the minimum fraction of the route's total length
	// an effort track must cover to be considered a match (0.85 = 85%).
	RouteSegmentMinLengthFraction = 0.85

	// RouteSegmentMaxHausdorffDistance is the maximum Hausdorff distance threshold in
	// projected units (EPSG:3857) to ensure overall shape similarity.
	RouteSegmentMaxHausdorffDistance = 50.0

	// RouteSegmentWorkoutBatchSize is the default number of workouts processed in a single
	// matching query batch to prevent high database memory consumption.
	RouteSegmentWorkoutBatchSize = 50
)

// RouteSegmentMatch is a match between a route segment and a workout
type RouteSegmentMatch struct {
	ID           uint64        `gorm:"primaryKey;autoIncrement" json:"id"`
	Workout      *Workout      `json:"workout"`
	RouteSegment *RouteSegment `json:"routeSegment"`

	RouteSegmentID uint64        `gorm:"not null;index" json:"routeSegmentID"` // The ID of the route segment
	WorkoutID      uint64        `gorm:"not null;index" json:"workoutID"`      // The ID of the workout
	FirstID        int           `json:"firstID"`                              // The index of the first point of the route
	LastID         int           `json:"lastID"`                               // The index of the last point of the route
	Distance       float64       `json:"distance"`                             // The total distance of the route segment for this workout
	Duration       time.Duration `json:"duration"`                             // The total duration of the route segment for this workout
}

func (rsm *RouteSegmentMatch) AverageSpeed() float64 {
	if rsm.Duration.Seconds() == 0 {
		return 0
	}
	return rsm.Distance / rsm.Duration.Seconds()
}

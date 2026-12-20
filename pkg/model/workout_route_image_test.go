package model

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSimplifyRoutePoints_RoundTrackLaps(t *testing.T) {
	const (
		centerLat    = 52.5200
		centerLng    = 13.4050
		radiusLat    = 0.0005 // ~55m
		radiusLng    = 0.0008 // ~55m at lat 52.5
		laps         = 20
		pointsPerLap = 120
	)

	points := make([]routePoint, 0, laps*pointsPerLap+1)
	for lap := range laps {
		for step := range pointsPerLap {
			angle := 2 * math.Pi * float64(step) / float64(pointsPerLap)
			points = append(points, routePoint{
				Lat: centerLat + radiusLat*math.Sin(angle),
				Lng: centerLng + radiusLng*math.Cos(angle),
			})
		}
		_ = lap
	}
	// Close the final lap exactly at the start point to test start==end handling.
	points = append(points, points[0])

	bbox := routeBoundingBox(points)
	simplified := simplifyRoutePoints(points, bbox)

	require.LessOrEqual(t, len(simplified), routeImageMaxPoints)
	// With sub-pixel RDP, 20 laps must retain many points per lap so the track renders as a circle.
	assert.GreaterOrEqual(t, len(simplified), laps*20)

	// Verify no segment midpoint cuts significantly inside the circle.
	maxChordDeviation := 0.0
	for i := 1; i < len(simplified); i++ {
		midLat := (simplified[i-1].Lat + simplified[i].Lat) / 2
		midLng := (simplified[i-1].Lng + simplified[i].Lng) / 2
		normDist := math.Hypot((midLat-centerLat)/radiusLat, (midLng-centerLng)/radiusLng)
		deviation := math.Abs(1.0 - normDist)
		if deviation > maxChordDeviation {
			maxChordDeviation = deviation
		}
	}
	assert.Less(t, maxChordDeviation, 0.02, "chord midpoints should stay on the circle rather than cutting across the track")
}

func TestSimplifyRoutePoints_StraightLine(t *testing.T) {
	points := make([]routePoint, 0, 500)
	for i := range 500 {
		tFrac := float64(i) / 499.0
		points = append(points, routePoint{
			Lat: 50.0 + tFrac*0.05,
			Lng: 8.0 + tFrac*0.05,
		})
	}

	bbox := routeBoundingBox(points)
	simplified := simplifyRoutePoints(points, bbox)

	assert.Len(t, simplified, 2)
	assert.Equal(t, points[0], simplified[0])
	assert.Equal(t, points[len(points)-1], simplified[1])
}

func TestSimplifyRoutePoints_RespectsMaxPoints(t *testing.T) {
	// Dense zigzag exceeding routeImageMaxPoints even after epsilon scaling.
	points := make([]routePoint, 0, 10000)
	for i := range 10000 {
		lat := 50.0 + float64(i)*0.00001
		lng := 8.0
		if i%2 == 1 {
			lng += 0.01
		}
		points = append(points, routePoint{Lat: lat, Lng: lng})
	}

	bbox := routeBoundingBox(points)
	simplified := simplifyRoutePoints(points, bbox)

	assert.LessOrEqual(t, len(simplified), routeImageMaxPoints)
	assert.Equal(t, points[0], simplified[0])
	assert.Equal(t, points[len(points)-1], simplified[len(simplified)-1])
}

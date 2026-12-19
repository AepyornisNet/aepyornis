package model

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"math"

	sm "github.com/flopp/go-staticmaps"
	"github.com/golang/geo/s2"
)

const RouteImageMIMEType = "image/png"

const (
	routeImageWidth       = 1200
	routeImageHeight      = 630
	routeImageMaxPoints   = 120
	routeImagePadding     = 0.05
	routeRouteStrokeWidth = 5.0
)

var ErrWorkoutMissingCoordinates = errors.New("workout has no usable coordinates")

type routePoint struct {
	Lat float64
	Lng float64
}

func GenerateWorkoutRouteImage(workout *Workout) ([]byte, error) {
	return renderRoutePointsPNG(routePointsFromWorkout(workout))
}

func GenerateRouteSegmentImage(rs *RouteSegment) ([]byte, error) {
	if rs == nil || len(rs.Points.Points) < 2 {
		return nil, ErrWorkoutMissingCoordinates
	}
	pts := make([]routePoint, 0, len(rs.Points.Points))
	for _, p := range rs.Points.Points {
		if p.Lat != 0 || p.Lng != 0 {
			pts = append(pts, routePoint{Lat: p.Lat, Lng: p.Lng})
		}
	}
	return renderRoutePointsPNG(pts)
}

func renderRoutePointsPNG(points []routePoint) ([]byte, error) {
	if len(points) < 2 {
		return nil, ErrWorkoutMissingCoordinates
	}

	points = downsampleRoutePoints(points, routeImageMaxPoints)

	bbox := routeBoundingBox(points)
	bbox = padRouteBoundingBox(bbox, routeImagePadding)

	ctx := sm.NewContext()
	ctx.SetSize(routeImageWidth, routeImageHeight)
	ctx.SetUserAgent("workout-tracker/route-image")
	ctx.SetTileProvider(sm.NewTileProviderOpenStreetMaps())

	box, err := sm.CreateBBox(bbox.maxLat, bbox.minLng, bbox.minLat, bbox.maxLng)
	if err != nil {
		return nil, err
	}
	ctx.SetBoundingBox(*box)

	positions := make([]s2.LatLng, 0, len(points))
	for _, p := range points {
		positions = append(positions, s2.LatLngFromDegrees(p.Lat, p.Lng))
	}

	ctx.AddPath(sm.NewPath(positions, color.RGBA{R: 0, G: 85, B: 255, A: 255}, routeRouteStrokeWidth))

	img, err := ctx.Render()
	if err != nil {
		return nil, err
	}

	buf := bytes.NewBuffer(nil)
	if err := png.Encode(buf, img); err != nil {
		return nil, err
	}

	if buf.Len() == 0 {
		return nil, errors.New("generated route image is empty")
	}

	return buf.Bytes(), nil
}

func GenerateWorkoutAttachmentImage(workout *Workout) ([]byte, error) {
	return GenerateWorkoutRouteImage(workout)
}

func WorkoutRoutePointCount(workout *Workout) int {
	return len(routePointsFromWorkout(workout))
}

func WorkoutRouteImageFilename(workout *Workout) string {
	if workout == nil {
		return "workout-route.png"
	}

	return fmt.Sprintf("workout-%d-route.png", workout.ID)
}

func routePointsFromWorkout(workout *Workout) []routePoint {
	if workout == nil || workout.Data == nil {
		return nil
	}

	points := make([]routePoint, 0, len(workout.Records))
	for _, p := range workout.Records {
		lat, lng := p.Lat(), p.Lng()
		if math.IsNaN(lat) || math.IsNaN(lng) || (lat == 0 && lng == 0) {
			continue
		}

		if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			continue
		}

		if len(points) > 0 {
			last := points[len(points)-1]
			if last.Lat == lat && last.Lng == lng {
				continue
			}
		}

		points = append(points, routePoint{Lat: lat, Lng: lng})
	}

	return points
}

type routeBBox struct {
	minLat float64
	minLng float64
	maxLat float64
	maxLng float64
}

func routeBoundingBox(points []routePoint) routeBBox {
	bbox := routeBBox{
		minLat: points[0].Lat,
		minLng: points[0].Lng,
		maxLat: points[0].Lat,
		maxLng: points[0].Lng,
	}

	for _, p := range points[1:] {
		bbox.minLat = min(bbox.minLat, p.Lat)
		bbox.maxLat = max(bbox.maxLat, p.Lat)
		bbox.minLng = min(bbox.minLng, p.Lng)
		bbox.maxLng = max(bbox.maxLng, p.Lng)
	}

	return bbox
}

func padRouteBoundingBox(bbox routeBBox, factor float64) routeBBox {
	latSpan := bbox.maxLat - bbox.minLat
	lngSpan := bbox.maxLng - bbox.minLng

	if latSpan == 0 {
		latSpan = 0.01
	}

	if lngSpan == 0 {
		lngSpan = 0.01
	}

	latPad := latSpan * factor
	lngPad := lngSpan * factor

	bbox.minLat = max(-90.0, bbox.minLat-latPad)
	bbox.maxLat = min(90.0, bbox.maxLat+latPad)
	bbox.minLng = max(-180.0, bbox.minLng-lngPad)
	bbox.maxLng = min(180.0, bbox.maxLng+lngPad)

	return bbox
}

func downsampleRoutePoints(points []routePoint, maxPoints int) []routePoint {
	if len(points) <= maxPoints || maxPoints < 2 {
		return points
	}

	result := make([]routePoint, 0, maxPoints)
	result = append(result, points[0])

	step := float64(len(points)-1) / float64(maxPoints-1)
	for i := 1; i < maxPoints-1; i++ {
		idx := int(math.Round(float64(i) * step))
		idx = min(idx, len(points)-2)
		result = append(result, points[idx])
	}

	result = append(result, points[len(points)-1])
	return result
}

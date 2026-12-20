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
	routeImageMaxPoints   = 4000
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

	bbox := routeBoundingBox(points)
	points = simplifyRoutePoints(points, bbox)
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

func simplifyRoutePoints(points []routePoint, bbox routeBBox) []routePoint {
	if len(points) <= 2 {
		return points
	}

	latSpan := bbox.maxLat - bbox.minLat
	lngSpan := bbox.maxLng - bbox.minLng
	degPerPixel := max(latSpan/float64(routeImageHeight), lngSpan/float64(routeImageWidth))
	if degPerPixel <= 0 {
		return downsampleRoutePoints(points, routeImageMaxPoints)
	}

	epsilon := degPerPixel * 0.5
	simplified := points
	for range 8 {
		simplified = rdpSimplifyRoutePoints(points, epsilon)
		if len(simplified) <= routeImageMaxPoints {
			return simplified
		}
		epsilon *= 2
	}

	return downsampleRoutePoints(simplified, routeImageMaxPoints)
}

func rdpSimplifyRoutePoints(points []routePoint, epsilon float64) []routePoint {
	n := len(points)
	if n <= 2 || epsilon <= 0 {
		return points
	}

	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	type indexRange struct {
		start int
		end   int
	}
	stack := []indexRange{{start: 0, end: n - 1}}

	for len(stack) > 0 {
		seg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if seg.end-seg.start <= 1 {
			continue
		}

		maxDist := -1.0
		maxIdx := -1
		a := points[seg.start]
		b := points[seg.end]

		for i := seg.start + 1; i < seg.end; i++ {
			d := perpendicularDistance(points[i], a, b)
			if d > maxDist {
				maxDist = d
				maxIdx = i
			}
		}

		if maxDist > epsilon && maxIdx != -1 {
			keep[maxIdx] = true
			stack = append(stack,
				indexRange{start: seg.start, end: maxIdx},
				indexRange{start: maxIdx, end: seg.end},
			)
		}
	}

	result := make([]routePoint, 0, n)
	for i, p := range points {
		if keep[i] {
			result = append(result, p)
		}
	}
	return result
}

func perpendicularDistance(p, a, b routePoint) float64 {
	dx := b.Lng - a.Lng
	dy := b.Lat - a.Lat
	if dx == 0 && dy == 0 {
		return math.Hypot(p.Lng-a.Lng, p.Lat-a.Lat)
	}

	num := math.Abs(dy*p.Lng - dx*p.Lat + b.Lng*a.Lat - b.Lat*a.Lng)
	den := math.Hypot(dx, dy)
	return num / den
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

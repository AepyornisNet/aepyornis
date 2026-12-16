package model_test

import (
	"testing"

	_ "github.com/AepyornisNet/aepyornis/pkg/converters"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/restayway/gogis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSegment_Parse(t *testing.T) {
	{
		rs, err := model.NewRouteSegment("", "meer.gpx", []byte(meer))
		assert.NoError(t, err)
		assert.NotNil(t, rs)
		assert.Greater(t, rs.TotalDistance, 1800.0)
	}

	{
		rs, err := model.NewRouteSegment("", "finsepiste.gpx", []byte(finsepiste))
		assert.NoError(t, err)
		assert.NotNil(t, rs)
		assert.Greater(t, rs.TotalDistance, 900.0)
	}
}

func TestRouteSegment_RouteSegmentFromPoints_FiltersInvalidCoordinates(t *testing.T) {
	workout := &model.Workout{
		Records: []model.WorkoutRecord{
			{Point: nil},
			{Point: &gogis.Point{Lat: 0, Lng: 0}},
			{Point: &gogis.Point{Lat: 50.95786, Lng: 4.72410}},
			{Point: &gogis.Point{Lat: 0, Lng: 0}},
			{Point: &gogis.Point{Lat: 50.95816, Lng: 4.72391}},
			{Point: &gogis.Point{Lat: 50.95900, Lng: 4.72500}},
			{Point: nil},
		},
	}

	content, err := model.RouteSegmentFromPoints(workout, 1, 3)
	require.NoError(t, err)
	require.NotEmpty(t, content)

	rs, err := model.NewRouteSegment("", "test.gpx", content)
	require.NoError(t, err)
	assert.Len(t, rs.Points.Points, 3)
	assert.InDelta(t, 50.95786, rs.Points.Points[0].Lat, 0.0001)
	assert.InDelta(t, 50.95816, rs.Points.Points[1].Lat, 0.0001)
	assert.InDelta(t, 50.95900, rs.Points.Points[2].Lat, 0.0001)
}

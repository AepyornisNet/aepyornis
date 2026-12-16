package model

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetRouteSegmentFilters_BindAndNormalize(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(
		http.MethodGet,
		"/route-segments?q=%20Alpe%20&category=cycling&difficulty=difficult&min_distance=1000&max_distance=5000&min_elevation_gain=100&bidirectional=true&circular=false&owner=MINE&order_by=name",
		nil,
	)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	filters, err := GetRouteSegmentFilters(c)
	require.NoError(t, err)

	assert.Equal(t, "Alpe", filters.Query)
	assert.Equal(t, "cycling", filters.Category)
	assert.Equal(t, RouteSegmentDifficultyDifficult, filters.Difficulty)
	require.NotNil(t, filters.MinDistance)
	assert.Equal(t, 1000.0, *filters.MinDistance)
	require.NotNil(t, filters.MaxDistance)
	assert.Equal(t, 5000.0, *filters.MaxDistance)
	require.NotNil(t, filters.MinElevationGain)
	assert.Equal(t, 100.0, *filters.MinElevationGain)
	require.NotNil(t, filters.Bidirectional)
	assert.True(t, *filters.Bidirectional)
	require.NotNil(t, filters.Circular)
	assert.False(t, *filters.Circular)
	assert.Equal(t, "mine", filters.Owner)
	assert.Equal(t, "name", filters.OrderBy)
	assert.Equal(t, "asc", filters.OrderDir)
}

func TestRouteSegmentFilters_BoundingBoxAndZoom(t *testing.T) {
	f := &RouteSegmentFilters{}
	assert.False(t, f.HasBoundingBox())
	assert.Equal(t, 10.0, f.ZoomLevel())

	minLat, maxLat := 48.0, 49.0
	minLng, maxLng := 2.0, 3.0
	zoom := 12.5
	f = &RouteSegmentFilters{
		MinLat: &minLat,
		MaxLat: &maxLat,
		MinLng: &minLng,
		MaxLng: &maxLng,
		Zoom:   &zoom,
	}
	assert.True(t, f.HasBoundingBox())
	assert.Equal(t, 12.5, f.ZoomLevel())

	// Inverted bounding box is invalid
	badMinLat := 50.0
	f.MinLat = &badMinLat
	assert.False(t, f.HasBoundingBox())
}

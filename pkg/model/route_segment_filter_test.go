package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRouteSegmentFilters_Normalize(t *testing.T) {
	filters := &RouteSegmentFilters{
		Query:    " Alpe ",
		Category: " cycling ",
		Owner:    " MINE ",
		OrderBy:  "name",
	}
	filters.Normalize()

	assert.Equal(t, "Alpe", filters.Query)
	assert.Equal(t, "cycling", filters.Category)
	assert.Equal(t, "mine", filters.Owner)
	assert.Equal(t, "name", filters.OrderBy)
	assert.Equal(t, "asc", filters.OrderDir)

	defaultFilters := &RouteSegmentFilters{}
	defaultFilters.Normalize()
	assert.Equal(t, "created_at", defaultFilters.OrderBy)
	assert.Equal(t, "desc", defaultFilters.OrderDir)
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

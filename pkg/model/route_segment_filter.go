package model

import (
	"strings"

	"github.com/labstack/echo/v5"
)

// RouteSegmentFilters holds query parameters for filtering and ordering route segments.
type RouteSegmentFilters struct {
	Query            string                 `query:"q"`
	Category         string                 `query:"category"`
	Difficulty       RouteSegmentDifficulty `query:"difficulty"`
	MinDistance      *float64               `query:"min_distance"`
	MaxDistance      *float64               `query:"max_distance"`
	MinElevationGain *float64               `query:"min_elevation_gain"`
	MaxElevationGain *float64               `query:"max_elevation_gain"`
	Bidirectional    *bool                  `query:"bidirectional"`
	Circular         *bool                  `query:"circular"`
	Owner            string                 `query:"owner"`
	OwnerProfileID   *uint64                `query:"-"`
	Handle           string                 `query:"handle"`
	OrderBy          string                 `query:"order_by"`
	OrderDir         string                 `query:"order_dir"`
	MinLat           *float64               `query:"min_lat"`
	MinLng           *float64               `query:"min_lng"`
	MaxLat           *float64               `query:"max_lat"`
	MaxLng           *float64               `query:"max_lng"`
	Zoom             *float64               `query:"zoom"`
}

// GetRouteSegmentFilters binds and normalizes route segment query filters from an Echo context.
func GetRouteSegmentFilters(c *echo.Context) (*RouteSegmentFilters, error) {
	filters := RouteSegmentFilters{}
	if err := c.Bind(&filters); err != nil {
		return nil, err
	}

	filters.Normalize()
	return &filters, nil
}

// Normalize trims and applies default ordering values.
func (f *RouteSegmentFilters) Normalize() {
	f.Query = strings.TrimSpace(f.Query)
	f.Category = strings.TrimSpace(f.Category)
	f.Owner = strings.ToLower(strings.TrimSpace(f.Owner))

	if f.OrderBy == "" {
		f.OrderBy = "created_at"
	}
	f.OrderDir = strings.ToLower(strings.TrimSpace(f.OrderDir))
	if f.OrderDir != "asc" && f.OrderDir != "desc" {
		if f.OrderBy == "name" {
			f.OrderDir = "asc"
		} else {
			f.OrderDir = "desc"
		}
	}
}

// HasBoundingBox reports whether all four viewport coordinates are present and valid.
func (f *RouteSegmentFilters) HasBoundingBox() bool {
	if f == nil || f.MinLat == nil || f.MinLng == nil || f.MaxLat == nil || f.MaxLng == nil {
		return false
	}
	return *f.MinLat <= *f.MaxLat && *f.MinLng <= *f.MaxLng
}

// ZoomLevel returns the requested map zoom level or a sensible default.
func (f *RouteSegmentFilters) ZoomLevel() float64 {
	if f == nil || f.Zoom == nil {
		return 10
	}
	return *f.Zoom
}

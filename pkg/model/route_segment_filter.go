package model

import (
	"strings"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"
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

// ToQueryWithoutOrder applies all search and filter predicates without an ORDER BY clause.
func (f *RouteSegmentFilters) ToQueryWithoutOrder(db *gorm.DB, viewer *User) *gorm.DB {
	if f == nil {
		return db
	}

	if f.Query != "" {
		pattern := "%" + strings.ToLower(f.Query) + "%"
		db = db.Where(
			`(LOWER(route_segments.name) LIKE ? OR LOWER(route_segments.address_string) LIKE ? OR LOWER(CAST(route_segments.geo_address AS TEXT)) LIKE ? OR LOWER(route_segments.notes) LIKE ?)`,
			pattern, pattern, pattern, pattern,
		)
	}

	if f.Category != "" {
		db = db.Where("route_segments.category = ?", f.Category)
	}

	if f.Difficulty != "" {
		db = db.Where("route_segments.difficulty = ?", f.Difficulty)
	}

	if f.MinDistance != nil {
		db = db.Where("route_segments.total_distance >= ?", *f.MinDistance)
	}

	if f.MaxDistance != nil {
		db = db.Where("route_segments.total_distance <= ?", *f.MaxDistance)
	}

	if f.MinElevationGain != nil {
		db = db.Where("route_segments.total_up >= ?", *f.MinElevationGain)
	}

	if f.MaxElevationGain != nil {
		db = db.Where("route_segments.total_up <= ?", *f.MaxElevationGain)
	}

	if f.Bidirectional != nil {
		db = db.Where("route_segments.bidirectional = ?", *f.Bidirectional)
	}

	if f.Circular != nil {
		db = db.Where("route_segments.circular = ?", *f.Circular)
	}

	if f.Owner == "mine" {
		if viewer != nil && viewer.Profile.ID > 0 {
			db = db.Where("route_segments.profile_id = ?", viewer.Profile.ID)
		} else {
			db = db.Where("1 = 0")
		}
	}

	return db
}

// ToQuery applies all search, filter, and sort clauses.
func (f *RouteSegmentFilters) ToQuery(db *gorm.DB, viewer *User) *gorm.DB {
	db = f.ToQueryWithoutOrder(db, viewer)
	if f == nil {
		return db.Order("route_segments.created_at DESC")
	}

	dir := "DESC"
	if f.OrderDir == "asc" {
		dir = "ASC"
	}

	switch f.OrderBy {
	case "total_distance", "total_up", "name", "created_at":
		return db.Order("route_segments." + f.OrderBy + " " + dir)
	default:
		return db.Order("route_segments.created_at DESC")
	}
}

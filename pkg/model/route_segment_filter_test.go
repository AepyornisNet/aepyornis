package model

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/codingsince1985/geo-golang"
	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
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

func TestRouteSegmentFilters_QueryFiltering(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.Exec(`CREATE TABLE route_segments (
		id integer PRIMARY KEY AUTOINCREMENT,
		created_at datetime,
		updated_at datetime,
		profile_id integer NOT NULL,
		category text,
		visibility text NOT NULL DEFAULT 'public',
		description text,
		difficulty text,
		geo_address text,
		name text NOT NULL,
		notes text,
		address_string text,
		filename text,
		content blob,
		checksum blob NOT NULL,
		center text,
		total_distance real,
		min_elevation real,
		max_elevation real,
		total_up real,
		total_down real,
		bidirectional numeric,
		circular numeric,
		dirty numeric
	)`).Error)

	seg1 := &RouteSegment{
		ProfileID:     1,
		Name:          "Mont Ventoux Climb",
		Category:      "cycling",
		Visibility:    WorkoutVisibilityPublic,
		Difficulty:    RouteSegmentDifficultyDifficult,
		AddressString: "Bedoin, Provence, France",
		GeoAddress:    &geo.Address{City: "Bedoin", Country: "France", FormattedAddress: "Bedoin, Provence, France"},
		TotalDistance: 21500,
		TotalUp:       1610,
		Bidirectional: false,
		Circular:      false,
	}
	seg2 := &RouteSegment{
		ProfileID:     2,
		Name:          "Lake Loop",
		Category:      "running",
		Visibility:    WorkoutVisibilityPublic,
		Difficulty:    RouteSegmentDifficultyEasy,
		AddressString: "Zurich, Switzerland",
		GeoAddress:    &geo.Address{City: "Zurich", Country: "Switzerland", FormattedAddress: "Zurich, Switzerland"},
		TotalDistance: 5000,
		TotalUp:       45,
		Bidirectional: true,
		Circular:      true,
	}
	require.NoError(t, db.Omit("Points").Create(seg1).Error)
	require.NoError(t, db.Omit("Points").Create(seg2).Error)

	viewer := &User{Profile: Profile{Model: Model{ID: 1}}}

	// Search by address city
	f := &RouteSegmentFilters{Query: "zurich"}
	f.Normalize()
	var res []RouteSegment
	require.NoError(t, f.ToQuery(db.Model(&RouteSegment{}).Omit("Points"), viewer).Find(&res).Error)
	require.Len(t, res, 1)
	assert.Equal(t, "Lake Loop", res[0].Name)

	// Filter by difficulty + min distance + owner
	minDist := 15000.0
	f2 := &RouteSegmentFilters{
		Difficulty:  RouteSegmentDifficultyDifficult,
		MinDistance: &minDist,
		Owner:       "mine",
	}
	f2.Normalize()
	var res2 []RouteSegment
	require.NoError(t, f2.ToQuery(db.Model(&RouteSegment{}).Omit("Points"), viewer).Find(&res2).Error)
	require.Len(t, res2, 1)
	assert.Equal(t, "Mont Ventoux Climb", res2[0].Name)

	// Filter by circular=true
	circularTrue := true
	f3 := &RouteSegmentFilters{Circular: &circularTrue}
	f3.Normalize()
	var res3 []RouteSegment
	require.NoError(t, f3.ToQuery(db.Model(&RouteSegment{}).Omit("Points"), viewer).Find(&res3).Error)
	require.Len(t, res3, 1)
	assert.Equal(t, "Lake Loop", res3[0].Name)
}

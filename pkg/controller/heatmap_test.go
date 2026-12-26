package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/fsouza/slognil"
	"github.com/labstack/echo/v5"
	"github.com/restayway/gogis"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHeatmapController_GetWorkoutCoordinates(t *testing.T) {
	pool := createTestPool(t)

	injector := do.New(repository.Package, service.Package)
	provideTestDB(injector, pool)
	do.ProvideValue(injector, slognil.NewLogger())
	ctrl := NewHeatmapController(injector)

	user := &model.User{
		UserData: model.UserData{
			Active: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "heatmap@example.com",
			Password: "pass",
		},
		Profile: model.Profile{Username: "heatmapuser", DisplayName: "Heatmap User"},
	}
	createTestUser(t, injector, user)

	workout := &model.Workout{
		ProfileID: user.Profile.ID,
		Type:      model.WorkoutTypeRunning,
		Date:      time.Now().UTC(),
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 50.95786, Lng: 4.72410}, SortOrder: 0},
			{Point: &gogis.Point{Lat: 50.95816, Lng: 4.72391}, SortOrder: 1},
			{Point: &gogis.Point{Lat: 50.95900, Lng: 4.72500}, SortOrder: 2},
			{Point: nil, SortOrder: 3},
		},
	}
	require.NoError(t, do.MustInvoke[repository.Workout](injector).Save(context.Background(), workout))

	e := echo.New()
	e.Validator = validator.New()

	// 1. Without cell_size (raw coordinates)
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/coordinates", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCoordinates(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[][]float64]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results, 3)
		assert.InDelta(t, 50.95786, resp.Results[0][0], 0.0001)
		assert.InDelta(t, 4.72410, resp.Results[0][1], 0.0001)
		assert.Equal(t, float64(1), resp.Results[0][2])
	}

	// 2. With cell_size (ST_SnapToGrid aggregation)
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/coordinates?cell_size=0.01", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCoordinates(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[][]float64]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.NotEmpty(t, resp.Results)
		assert.Equal(t, float64(3), resp.Results[0][2]) // all 3 points in same 0.01 grid
	}

	// 3. With spatial viewport bounding box (ST_Intersects with ST_MakeEnvelope)
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/coordinates?min_lat=50.9570&max_lat=50.9580&min_lng=4.7230&max_lng=4.7250", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCoordinates(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[][]float64]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results, 1) // only 1 point falls inside this bounding box
		assert.InDelta(t, 50.95786, resp.Results[0][0], 0.0001)
	}
}

func TestHeatmapController_IncludeIndoor(t *testing.T) {
	pool := createTestPool(t)

	injector := do.New(repository.Package, service.Package)
	provideTestDB(injector, pool)
	do.ProvideValue(injector, slognil.NewLogger())
	ctrl := NewHeatmapController(injector)

	user := &model.User{
		UserData: model.UserData{
			Active: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "heatmap-indoor@example.com",
			Password: "pass",
		},
		Profile: model.Profile{Username: "heatmapindoor", DisplayName: "Heatmap Indoor"},
	}
	createTestUser(t, injector, user)

	repo := do.MustInvoke[repository.Workout](injector)

	outdoor := &model.Workout{
		ProfileID: user.Profile.ID,
		Type:      model.WorkoutTypeCycling,
		SubType:   "road",
		Date:      time.Now().UTC(),
		Data: &model.WorkoutGeoMeta{
			Center: model.MapCenter{Lat: 50.10, Lng: 4.10},
		},
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 50.10, Lng: 4.10}, SortOrder: 0},
		},
	}
	require.NoError(t, repo.Save(context.Background(), outdoor))

	indoorSubType := &model.Workout{
		ProfileID: user.Profile.ID,
		Type:      model.WorkoutTypeCycling,
		SubType:   "indoor_cycling",
		Date:      time.Now().UTC().Add(-time.Hour),
		Data: &model.WorkoutGeoMeta{
			Center: model.MapCenter{Lat: 51.20, Lng: 5.20},
		},
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 51.20, Lng: 5.20}, SortOrder: 0},
		},
	}
	require.NoError(t, repo.Save(context.Background(), indoorSubType))

	virtualType := &model.Workout{
		ProfileID: user.Profile.ID,
		Type:      model.WorkoutTypeVirtualActivity,
		Date:      time.Now().UTC().Add(-2 * time.Hour),
		Data: &model.WorkoutGeoMeta{
			Center: model.MapCenter{Lat: 52.30, Lng: 6.30},
		},
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 52.30, Lng: 6.30}, SortOrder: 0},
		},
	}
	require.NoError(t, repo.Save(context.Background(), virtualType))

	e := echo.New()
	e.Validator = validator.New()

	// Coordinates exclude indoor workouts by default (raw and aggregated)
	for _, path := range []string{"/workouts/coordinates", "/workouts/coordinates?cell_size=0.01"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCoordinates(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[][]float64]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results, 1)
		assert.InDelta(t, 50.10, resp.Results[0][0], 0.0001)
	}

	// Coordinates include indoor workouts when include_indoor=true
	for _, path := range []string{"/workouts/coordinates?include_indoor=true", "/workouts/coordinates?cell_size=0.01&include_indoor=true"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCoordinates(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[][]float64]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results, 3)
	}

	// Centers exclude indoor workouts by default
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/centers", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCenters(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp struct {
			Results struct {
				Features []any `json:"features"`
			} `json:"results"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results.Features, 1)
	}

	// Centers include indoor workouts when include_indoor=true
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/centers?include_indoor=true", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutCenters(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp struct {
			Results struct {
				Features []any `json:"features"`
			} `json:"results"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results.Features, 3)
	}
}

func TestHeatmapController_GetWorkoutTracks(t *testing.T) {
	pool := createTestPool(t)

	injector := do.New(repository.Package, service.Package)
	provideTestDB(injector, pool)
	do.ProvideValue(injector, slognil.NewLogger())
	ctrl := NewHeatmapController(injector)

	user := &model.User{
		UserData: model.UserData{Active: true},
		UserSecrets: model.UserSecrets{
			Email:    "heatmap-tracks@example.com",
			Password: "pass",
		},
		Profile: model.Profile{Username: "heatmaptracks", DisplayName: "Heatmap Tracks"},
	}
	createTestUser(t, injector, user)

	repo := do.MustInvoke[repository.Workout](injector)

	runWorkout := &model.Workout{
		ProfileID:     user.Profile.ID,
		Name:          "Morning Run",
		Type:          model.WorkoutTypeRunning,
		SubType:       "trail",
		Date:          time.Now().UTC(),
		TotalDistance: 5200,
		TotalDuration: 25 * time.Minute,
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 50.95786, Lng: 4.72410}, SortOrder: 0},
			{Point: &gogis.Point{Lat: 50.95850, Lng: 4.72500}, SortOrder: 1},
			{Point: &gogis.Point{Lat: 50.95920, Lng: 4.72610}, SortOrder: 2},
		},
	}
	require.NoError(t, repo.Save(context.Background(), runWorkout))

	indoorRide := &model.Workout{
		ProfileID: user.Profile.ID,
		Name:      "Indoor Zwift",
		Type:      model.WorkoutTypeCycling,
		SubType:   "indoor_cycling",
		Date:      time.Now().UTC().Add(-time.Hour),
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 51.10000, Lng: 5.10000}, SortOrder: 0},
			{Point: &gogis.Point{Lat: 51.10100, Lng: 5.10200}, SortOrder: 1},
		},
	}
	require.NoError(t, repo.Save(context.Background(), indoorRide))

	singlePoint := &model.Workout{
		ProfileID: user.Profile.ID,
		Name:      "Single Point",
		Type:      model.WorkoutTypeRunning,
		Date:      time.Now().UTC().Add(-2 * time.Hour),
		Records: []model.WorkoutRecord{
			{Point: &gogis.Point{Lat: 50.5, Lng: 4.5}, SortOrder: 0},
		},
	}
	require.NoError(t, repo.Save(context.Background(), singlePoint))

	e := echo.New()
	e.Validator = validator.New()

	// Default excludes indoor and skips <2-point workouts
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/tracks", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutTracks(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[]dto.HeatmapTrackResponse]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Results, 1)
		assert.Equal(t, "Morning Run", resp.Results[0].Name)
		assert.Equal(t, "running", resp.Results[0].Type)
		assert.Equal(t, "trail", resp.Results[0].SubType)
		assert.Equal(t, int64(1500), resp.Results[0].TotalDuration)
		assert.NotEmpty(t, resp.Results[0].Polyline)
	}

	// include_indoor=true returns both valid tracks
	{
		req := httptest.NewRequest(http.MethodGet, "/workouts/tracks?include_indoor=true", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", user)

		require.NoError(t, ctrl.GetWorkoutTracks(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp dto.Response[[]dto.HeatmapTrackResponse]
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Len(t, resp.Results, 2)
	}
}

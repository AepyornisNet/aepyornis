package controller

import (
	"errors"
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	geojson "github.com/paulmach/orb/geojson"
	"github.com/samber/do/v2"
)

const (
	defaultHeatmapCellSize = 0.0015
	minHeatmapCellSize     = 0.0001
	maxHeatmapCellSize     = 0.1
)

type HeatmapController interface {
	GetWorkoutCoordinates(c *echo.Context) error
	GetWorkoutCenters(c *echo.Context) error
	GetWorkoutTracks(c *echo.Context) error
}

type heatmapController struct {
	workoutRepo repository.Workout
}

func NewHeatmapController(injector do.Injector) HeatmapController {
	return &heatmapController{
		workoutRepo: do.MustInvoke[repository.Workout](injector),
	}
}

// GetWorkoutCoordinates returns all coordinates of all workouts of the current user
// @Summary      Get workout coordinates
// @Tags         heatmap
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        cell_size  query  number  false  "Grid cell size in degrees used for server-side aggregation"  default(0.0015)
// @Param        min_lat    query  number  false  "Minimum latitude for viewport filtering"
// @Param        min_lng    query  number  false  "Minimum longitude for viewport filtering"
// @Param        max_lat    query  number  false  "Maximum latitude for viewport filtering"
// @Param        max_lng    query  number  false  "Maximum longitude for viewport filtering"
// @Success      200  {object}  dto.Response[[][]float64]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/coordinates [get]
func (hc *heatmapController) GetWorkoutCoordinates(c *echo.Context) error {
	var req dto.HeatmapCoordinatesRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	cellSize := defaultHeatmapCellSize
	hasCellSize := false
	if req.CellSize != nil {
		cellSize = *req.CellSize
		hasCellSize = true
	}

	bounds, err := parseHeatmapBoundsFromRequest(&req)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	u := currentUser(c)

	filters, err := bindWorkoutFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	var pts []repository.CoordinatePoint
	if !hasCellSize {
		pts, err = hc.workoutRepo.GetCoordinates(c.Request().Context(), u.Profile.ID, filters, bounds)
	} else {
		pts, err = hc.workoutRepo.GetAggregatedCoordinates(c.Request().Context(), u.Profile.ID, filters, bounds, cellSize)
	}
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	coords := make([][]float64, 0, len(pts))
	for _, p := range pts {
		coords = append(coords, []float64{p.Lat, p.Lng, float64(p.Weight)})
	}

	return c.JSON(http.StatusOK, dto.Response[[][]float64]{
		Results: coords,
	})
}

func parseHeatmapBoundsFromRequest(req *dto.HeatmapCoordinatesRequest) (*repository.HeatmapBounds, error) {
	if req.MinLat == nil && req.MinLng == nil && req.MaxLat == nil && req.MaxLng == nil {
		return nil, nil
	}
	if req.MinLat == nil || req.MinLng == nil || req.MaxLat == nil || req.MaxLng == nil {
		return nil, errors.New("invalid viewport bounds")
	}

	minLat, minLng, maxLat, maxLng := *req.MinLat, *req.MinLng, *req.MaxLat, *req.MaxLng
	withinBounds := minLat < -90 || maxLat > 90 || minLng < -180 || maxLng > 180
	if withinBounds || minLat > maxLat || minLng > maxLng {
		return nil, errors.New("invalid viewport bounds")
	}

	return &repository.HeatmapBounds{
		MinLat: minLat,
		MinLng: minLng,
		MaxLat: maxLat,
		MaxLng: maxLng,
	}, nil
}

// GetWorkoutCenters returns the center of all workouts of the current user
// @Summary      Get workout centers
// @Tags         heatmap
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[geojson.FeatureCollection]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/centers [get]
func (hc *heatmapController) GetWorkoutCenters(c *echo.Context) error {
	coords := geojson.NewFeatureCollection()
	u := currentUser(c)

	filters, err := bindWorkoutFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	wos, err := hc.workoutRepo.ListByProfileAndFilters(c.Request().Context(), u.Profile.ID, filters, 0, 0)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	for _, w := range wos {
		if !filters.IncludeIndoor && w.IsIndoor() {
			continue
		}
		if w.Data == nil {
			continue
		}

		p := w.Data.Center
		if p.IsZero() {
			continue
		}

		f := geojson.NewFeature(p.ToOrbPoint())
		f.Properties["popup_data"] = dto.NewWorkoutPopupData(w)

		coords.Append(f)
	}

	return c.JSON(http.StatusOK, dto.Response[*geojson.FeatureCollection]{
		Results: coords,
	})
}

// GetWorkoutTracks returns simplified encoded polylines for all matching workouts of the current user
// @Summary      Get workout heatmap tracks
// @Tags         heatmap
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.HeatmapTrackResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/tracks [get]
func (hc *heatmapController) GetWorkoutTracks(c *echo.Context) error {
	u := currentUser(c)

	filters, err := bindWorkoutFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	tracks, err := hc.workoutRepo.GetHeatmapTracks(c.Request().Context(), u.Profile.ID, filters, 0)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.HeatmapTrackResponse, 0, len(tracks))
	for _, t := range tracks {
		results = append(results, dto.HeatmapTrackResponse{
			ID:            t.ID,
			PublicUUID:    t.PublicUUID,
			Name:          t.Name,
			Type:          t.Type,
			SubType:       t.SubType,
			Date:          t.Date,
			TotalDistance: t.TotalDistance,
			TotalDuration: int64(t.TotalDuration.Seconds()),
			Polyline:      t.Polyline,
		})
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.HeatmapTrackResponse]{
		Results: results,
	})
}

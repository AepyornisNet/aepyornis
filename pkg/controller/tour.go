package controller

import (
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
)

type TourController interface {
	GetTours(c *echo.Context) error
	GetTour(c *echo.Context) error
	CreateTour(c *echo.Context) error
	UpdateTour(c *echo.Context) error
	DeleteTour(c *echo.Context) error
	GetTourWorkouts(c *echo.Context) error
	AddTourWorkouts(c *echo.Context) error
	RemoveTourWorkouts(c *echo.Context) error
	GetTourTracks(c *echo.Context) error
	GetTourStats(c *echo.Context) error
	GetTourStatistics(c *echo.Context) error
}

type tourController struct {
	tourRepo repository.Tour
}

func NewTourController(injector do.Injector) TourController {
	return &tourController{
		tourRepo: do.MustInvoke[repository.Tour](injector),
	}
}

func (tc *tourController) viewerIsAdmin(c *echo.Context) bool {
	user := currentUser(c)
	if user == nil {
		return false
	}
	return user.Admin
}

func (tc *tourController) getTourForUser(c *echo.Context) (*model.Tour, error) {
	id, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return nil, err
	}

	user := currentUser(c)
	if user == nil {
		return nil, repository.ErrNotFound
	}

	return tc.tourRepo.GetByProfileAndID(c.Request().Context(), user.Profile.ID, id)
}

// GetTours returns a paginated list of tours visible to the current user
// @Summary      List tours
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        page      query  int false "Page"
// @Param        per_page  query  int false "Items per page"
// @Param        search    query  string false "Search in name and description"
// @Success      200  {object}  dto.PaginatedResponse[dto.TourResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /tours [get]
func (tc *tourController) GetTours(c *echo.Context) error {
	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, repository.ErrNotFound)
	}

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	var search string
	if s := c.QueryParam("search"); s != "" {
		search = s
	}

	ctx := c.Request().Context()
	totalCount, err := tc.tourRepo.CountByViewer(ctx, user.Profile.ID, tc.viewerIsAdmin(c), search)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	tours, err := tc.tourRepo.ListForViewer(ctx, repository.TourListQuery{
		ViewerProfileID: user.Profile.ID,
		ViewerIsAdmin:   tc.viewerIsAdmin(c),
		Search:          search,
		Limit:           pagination.PerPage,
		Offset:          pagination.GetOffset(),
	})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.PaginatedResponse[dto.TourResponse]{
		Results:    dto.NewTourListResponse(tours),
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetTour returns a single tour including its workouts
// @Summary      Get tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Tour ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.TourResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id} [get]
func (tc *tourController) GetTour(c *echo.Context) error {
	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	ctx := c.Request().Context()
	workouts, err := tc.tourRepo.ListWorkouts(ctx, tour.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	stats, err := tc.tourRepo.GetStats(ctx, tour.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.TourResponse]{
		Results: dto.NewTourResponse(tour),
	}
	resp.Results.Stats = nil
	if stats != nil {
		s := dto.NewTourStatsResponse(stats)
		resp.Results.Stats = &s
	}

	workoutResults := make([]dto.WorkoutResponse, 0, len(workouts))
	for _, w := range workouts {
		workoutResults = append(workoutResults, dto.NewWorkoutResponse(w))
	}

	return c.JSON(http.StatusOK, map[string]any{
		"results":  resp.Results,
		"workouts": workoutResults,
	})
}

// CreateTour creates a new tour
// @Summary      Create tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        tour  body  dto.TourRequest  true  "Tour payload"
// @Success      200  {object}  dto.Response[dto.TourResponse]
// @Failure      400  {object}  dto.Response[string]
// @Router       /tours [post]
func (tc *tourController) CreateTour(c *echo.Context) error {
	var req dto.TourRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, repository.ErrNotFound)
	}

	tour := &model.Tour{
		ProfileID: user.Profile.ID,
	}
	req.Update(tour)

	if err := tc.tourRepo.Save(c.Request().Context(), tour); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.TourResponse]{
		Results: dto.NewTourResponse(tour),
	})
}

// UpdateTour updates an existing tour
// @Summary      Update tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int           true  "Tour ID"
// @Param        tour  body  dto.TourRequest  true  "Tour payload"
// @Success      200  {object}  dto.Response[dto.TourResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id} [put]
func (tc *tourController) UpdateTour(c *echo.Context) error {
	var req dto.TourRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	req.Update(tour)
	if err := tc.tourRepo.Save(c.Request().Context(), tour); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.TourResponse]{
		Results: dto.NewTourResponse(tour),
	})
}

// DeleteTour deletes a tour
// @Summary      Delete tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Tour ID"
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id} [delete]
func (tc *tourController) DeleteTour(c *echo.Context) error {
	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, repository.ErrNotFound)
	}

	id, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := tc.tourRepo.Delete(c.Request().Context(), user.Profile.ID, id); err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Tour deleted"},
	})
}

// GetTourWorkouts returns all workouts of a tour
// @Summary      List tour workouts
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Tour ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id}/workouts [get]
func (tc *tourController) GetTourWorkouts(c *echo.Context) error {
	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	workouts, err := tc.tourRepo.ListWorkouts(c.Request().Context(), tour.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.WorkoutResponse, 0, len(workouts))
	for _, w := range workouts {
		results = append(results, dto.NewWorkoutResponse(w))
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.WorkoutResponse]{
		Results: results,
	})
}

// AddTourWorkouts adds workouts to a tour
// @Summary      Add workouts to tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int  true  "Tour ID"
// @Param        workouts  body  dto.TourWorkoutsRequest  true  "Workout IDs"
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id}/workouts [post]
func (tc *tourController) AddTourWorkouts(c *echo.Context) error {
	var req dto.TourWorkoutsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := tc.tourRepo.AddWorkouts(c.Request().Context(), tour.ID, req.WorkoutIDs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Workouts added to tour"},
	})
}

// RemoveTourWorkouts removes workouts from a tour
// @Summary      Remove workouts from tour
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        id    path  int  true  "Tour ID"
// @Param        workouts  body  dto.TourWorkoutsRequest  true  "Workout IDs"
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id}/workouts/remove [post]
func (tc *tourController) RemoveTourWorkouts(c *echo.Context) error {
	var req dto.TourWorkoutsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := tc.tourRepo.RemoveWorkouts(c.Request().Context(), tour.ID, req.WorkoutIDs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Workouts removed from tour"},
	})
}

// GetTourTracks returns encoded polylines for all workout tracks of a tour
// @Summary      Get tour workout tracks
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Tour ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.HeatmapTrackResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id}/tracks [get]
func (tc *tourController) GetTourTracks(c *echo.Context) error {
	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	tracks, err := tc.tourRepo.GetTracks(c.Request().Context(), tour.ID)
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

// GetTourStats returns aggregated statistics of a tour
// @Summary      Get tour statistics
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Tour ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.TourStats]
// @Failure      404  {object}  dto.Response[string]
// @Router       /tours/{id}/stats [get]
func (tc *tourController) GetTourStats(c *echo.Context) error {
	tour, err := tc.getTourForUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	stats, err := tc.tourRepo.GetStats(c.Request().Context(), tour.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.TourStats]{
		Results: dto.NewTourStatsResponse(stats),
	})
}

// GetTourStatistics returns overall statistics over all tours of the current user
// @Summary      Get overall tour statistics
// @Tags         tours
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[dto.TourStatistics]
// @Failure      500  {object}  dto.Response[string]
// @Router       /tours/statistics [get]
func (tc *tourController) GetTourStatistics(c *echo.Context) error {
	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, repository.ErrNotFound)
	}

	stats, err := tc.tourRepo.GetStatistics(c.Request().Context(), user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.TourStatistics]{
		Results: dto.NewTourStatisticsResponse(stats),
	})
}

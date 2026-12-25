package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/worker"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/paulmach/orb"
	geojson "github.com/paulmach/orb/geojson"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
	"github.com/vgarvardt/gue/v6"
)

type RouteSegmentController interface {
	GetRouteSegments(c *echo.Context) error
	GetRouteSegmentsMap(c *echo.Context) error
	GetRouteSegment(c *echo.Context) error
	CreateRouteSegment(c *echo.Context) error
	CreateRouteSegmentFromWorkout(c *echo.Context) error
	DeleteRouteSegment(c *echo.Context) error
	RefreshRouteSegment(c *echo.Context) error
	UpdateRouteSegment(c *echo.Context) error
	DownloadRouteSegment(c *echo.Context) error
	FindRouteSegmentMatches(c *echo.Context) error
	GetRouteSegmentMatches(c *echo.Context) error
	LikeRouteSegment(c *echo.Context) error
	UnlikeRouteSegment(c *echo.Context) error
	GetRouteSegmentLikers(c *echo.Context) error
	GetPreview(c *echo.Context) error
	GetReplies(c *echo.Context) error
	CreateReply(c *echo.Context) error
	DeleteReply(c *echo.Context) error
}

type routeSegmentController struct {
	cfg              *config.Config
	client           *gue.Client
	logger           *slog.Logger
	routeSegmentRepo repository.RouteSegment
	workoutRepo      repository.Workout
	userRepo         repository.User
	apProfileSvc     service.ActivityPubProfileService
}

func NewRouteSegmentController(injector do.Injector) RouteSegmentController {
	cfg, _ := do.Invoke[*config.Config](injector)
	userRepo, _ := do.Invoke[repository.User](injector)
	apProfileSvc, _ := do.Invoke[service.ActivityPubProfileService](injector)
	return &routeSegmentController{
		cfg:              cfg,
		client:           do.MustInvoke[*gue.Client](injector),
		logger:           do.MustInvoke[*slog.Logger](injector),
		routeSegmentRepo: do.MustInvoke[repository.RouteSegment](injector),
		workoutRepo:      do.MustInvoke[repository.Workout](injector),
		userRepo:         userRepo,
		apProfileSvc:     apProfileSvc,
	}
}

func canEditRouteSegment(user *model.User, rs *model.RouteSegment) bool {
	if user == nil || rs == nil {
		return false
	}
	if user.Admin {
		return true
	}
	return rs.ProfileID != 0 && rs.ProfileID == user.Profile.ID
}

func (rc *routeSegmentController) getRouteSegment(c *echo.Context) (*model.RouteSegment, error) {
	rawID := strings.TrimSpace(c.Param("id"))
	user := currentUser(c)
	ctx := c.Request().Context()

	var rs *model.RouteSegment
	if uid, uErr := uuid.Parse(rawID); uErr == nil {
		var err error
		rs, err = rc.routeSegmentRepo.GetByPublicUUID(ctx, uid)
		if err != nil {
			return nil, err
		}
	} else {
		// Prevent sequential numeric ID enumeration on public/anonymous requests.
		if user == nil || user.IsAnonymous() {
			return nil, repository.ErrNotFound
		}
		id, err := cast.ToUint64E(rawID)
		if err != nil {
			return nil, err
		}
		rs, err = rc.routeSegmentRepo.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
	}

	allowed, err := rc.routeSegmentRepo.CanRead(ctx, user, rs.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, repository.ErrNotFound
	}

	return rs, nil
}

// GetRouteSegments returns a paginated list of route segments
// @Summary      List route segments
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        page      query  int false "Page"
// @Param        per_page  query  int false "Items per page"
// @Success      200  {object}  dto.PaginatedResponse[dto.RouteSegmentResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments [get]
func (rc *routeSegmentController) GetRouteSegments(c *echo.Context) error {
	user := currentUser(c)

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	filters, err := bindRouteSegmentFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if handle := strings.TrimSpace(filters.Handle); handle != "" {
		resolvedProfileID := rc.resolveProfileIDByHandle(c, handle)
		if resolvedProfileID == 0 {
			return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.RouteSegmentResponse]{
				Results:    []dto.RouteSegmentResponse{},
				Page:       pagination.Page,
				PerPage:    pagination.PerPage,
				TotalPages: 0,
				TotalCount: 0,
			})
		}
		filters.OwnerProfileID = &resolvedProfileID
	}

	totalCount, err := rc.routeSegmentRepo.Count(c.Request().Context(), user, filters)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	routeSegments, err := rc.routeSegmentRepo.List(c.Request().Context(), user, filters, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	segmentIDs := make([]uint64, len(routeSegments))
	for i, rs := range routeSegments {
		segmentIDs[i] = rs.ID
	}
	matchCounts, err := rc.routeSegmentRepo.MatchCounts(c.Request().Context(), segmentIDs, user)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := dto.NewRouteSegmentsResponse(routeSegments)

	var currentProfileID uint64
	var isAdmin bool
	if user != nil {
		currentProfileID = user.Profile.ID
		isAdmin = user.Admin
	}
	for i := range results {
		results[i].MatchCount = matchCounts[results[i].ID]
		results[i].CanEdit = isAdmin || (results[i].ProfileID != 0 && results[i].ProfileID == currentProfileID)
		results[i].CanDelete = isAdmin || (results[i].ProfileID != 0 && results[i].ProfileID == currentProfileID)
	}

	resp := dto.PaginatedResponse[dto.RouteSegmentResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetRouteSegmentsMap returns a zoom-adaptive GeoJSON FeatureCollection of route segments for map rendering
// @Summary      Get route segments map GeoJSON
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[geojson.FeatureCollection]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments/map [get]
func (rc *routeSegmentController) GetRouteSegmentsMap(c *echo.Context) error {
	user := currentUser(c)

	filters, err := bindRouteSegmentFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	zoom := filters.ZoomLevel()
	includeGeometry := zoom >= 10
	simplifyTolerance := 0.0
	limit := 500
	if includeGeometry {
		limit = 250
		switch {
		case zoom < 12:
			simplifyTolerance = 0.001
		case zoom < 14:
			simplifyTolerance = 0.0003
		default:
			simplifyTolerance = 0.00008
		}
	}

	rows, err := rc.routeSegmentRepo.ListForMap(c.Request().Context(), user, filters, includeGeometry, simplifyTolerance, limit)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	fc := geojson.NewFeatureCollection()
	fc.Features = make([]*geojson.Feature, 0, len(rows))

	for _, row := range rows {
		var geom orb.Geometry
		if includeGeometry && row.PointsGeoJSON != "" {
			var parsed geojson.Geometry
			if err := json.Unmarshal([]byte(row.PointsGeoJSON), &parsed); err == nil {
				geom = parsed.Geometry()
			}
		}

		if geom == nil {
			lat, lng := row.CenterLat, row.CenterLng
			if lat == 0 && lng == 0 {
				lat, lng = row.Center.Lat, row.Center.Lng
			}
			geom = orb.Point{lng, lat}
		}

		feat := geojson.NewFeature(geom)
		feat.ID = row.ID
		feat.Properties = geojson.Properties{
			"id":             row.ID,
			"name":           row.Name,
			"category":       row.Category,
			"difficulty":     string(row.Difficulty),
			"address_string": row.Address(),
			"total_distance": row.TotalDistance,
			"total_up":       row.TotalUp,
			"bidirectional":  row.Bidirectional,
			"circular":       row.Circular,
		}
		fc.Append(feat)
	}

	return c.JSON(http.StatusOK, dto.Response[*geojson.FeatureCollection]{
		Results: fc,
	})
}

// GetRouteSegment returns a single route segment by ID with full details
// @Summary      Get route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.RouteSegmentDetailResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /route-segments/{id} [get]
func (rc *routeSegmentController) filterVisibleMatches(ctx context.Context, user *model.User, matches []*model.RouteSegmentMatch) []*model.RouteSegmentMatch {
	visible := make([]*model.RouteSegmentMatch, 0, len(matches))
	for _, m := range matches {
		if m != nil && m.Workout != nil {
			canRead, _ := rc.workoutRepo.CanRead(ctx, user, m.Workout.ID)
			if canRead {
				visible = append(visible, m)
			}
		}
	}
	return visible
}

func buildRouteSegmentStatsResponse(statsData *repository.RouteSegmentStats) *dto.RouteSegmentStatsResponse {
	if statsData == nil {
		return nil
	}
	statsResp := &dto.RouteSegmentStatsResponse{
		TotalEfforts:   statsData.TotalEfforts,
		UniqueAthletes: statsData.UniqueAthletes,
		AvgDuration:    statsData.AvgDuration,
		AvgSpeed:       statsData.AvgSpeed,
	}
	if cr := statsData.CourseRecord; cr != nil && cr.Workout != nil {
		statsResp.CourseRecord = &dto.CourseRecordInfo{
			WorkoutID:   cr.WorkoutID,
			WorkoutName: cr.Workout.Name,
			Duration:    int(cr.Duration.Seconds()),
			Speed:       cr.AverageSpeed(),
		}
		if cr.Workout.Profile != nil {
			statsResp.CourseRecord.ProfileID = cr.Workout.Profile.ID
			statsResp.CourseRecord.ProfileName = cr.Workout.Profile.DisplayName
		}
	}
	return statsResp
}

// GetRouteSegment returns a single route segment by ID with full details
// @Summary      Get route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.RouteSegmentDetailResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /route-segments/{id} [get]
func (rc *routeSegmentController) GetRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	var currentProfileID uint64
	var isAdmin bool
	user := currentUser(c)
	if user != nil {
		currentProfileID = user.Profile.ID
		isAdmin = user.Admin
	}

	rs.RouteSegmentMatches = rc.filterVisibleMatches(c.Request().Context(), user, rs.RouteSegmentMatches)

	detailResp := dto.NewRouteSegmentDetailResponse(rs)
	detailResp.CanEdit = isAdmin || (rs.ProfileID != 0 && rs.ProfileID == currentProfileID)
	detailResp.CanDelete = isAdmin || (rs.ProfileID != 0 && rs.ProfileID == currentProfileID)

	likeCount, _ := rc.routeSegmentRepo.CountLikes(c.Request().Context(), rs.ID)
	detailResp.LikeCount = likeCount
	if currentProfileID > 0 {
		hasLiked, _ := rc.routeSegmentRepo.HasLiked(c.Request().Context(), rs.ID, currentProfileID)
		detailResp.HasLiked = hasLiked
	}

	statsData, err := rc.routeSegmentRepo.GetStats(c.Request().Context(), rs.ID, user)
	if err == nil {
		detailResp.Stats = buildRouteSegmentStatsResponse(statsData)
	}

	resp := dto.Response[dto.RouteSegmentDetailResponse]{
		Results: detailResp,
	}

	return c.JSON(http.StatusOK, resp)
}

func resolveRouteSegmentCategory(category string, workoutType string) string {
	if category != "" && isValidRouteSegmentCategory(category) {
		return category
	}
	if workoutType != "" && isValidRouteSegmentCategory(workoutType) {
		return workoutType
	}
	return ""
}

func applyRouteSegmentCreationParams(rs *model.RouteSegment, params *dto.RouteSegmentFromWorkoutRequest, workout *model.Workout, user *model.User) {
	rs.Category = resolveRouteSegmentCategory(params.Category, workout.Type.String())
	rs.Bidirectional = params.Bidirectional
	rs.Circular = params.Circular
	if params.Difficulty.IsValid() {
		rs.Difficulty = params.Difficulty
	}
	if params.Visibility.IsValid() && params.Visibility != "" {
		rs.Visibility = params.Visibility
	}
	if params.Description != "" {
		rs.Description = params.Description
	}
	if params.Notes != "" {
		rs.Notes = params.Notes
	}
	if user != nil {
		rs.ProfileID = user.Profile.ID
	} else if workout.ProfileID != 0 {
		rs.ProfileID = workout.ProfileID
	}
}

// CreateRouteSegment uploads one or more route segment files
// @Summary      Create route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        file   formData  file   true  "GPX file"
// @Param        notes  formData  string false "Notes"
// @Success      201  {object}  dto.Response[dto.RouteSegmentsDetailResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments [post]
type routeSegmentUploadParams struct {
	profileID     uint64
	notes         string
	category      string
	visibility    string
	difficulty    string
	description   string
	bidirectional string
	circular      string
	names         []string
}

func (p *routeSegmentUploadParams) applyToSegment(w *model.RouteSegment, customName string) {
	if p.profileID != 0 {
		w.ProfileID = p.profileID
	}
	if customName != "" {
		w.Name = customName
	}
	if p.category != "" && isValidRouteSegmentCategory(p.category) {
		w.Category = p.category
	}
	if vis := model.WorkoutVisibility(p.visibility); vis.IsValid() && vis != "" {
		w.Visibility = vis
	}
	if diff := model.RouteSegmentDifficulty(p.difficulty); diff.IsValid() {
		w.Difficulty = diff
	}
	if p.description != "" {
		w.Description = p.description
	}
	if p.bidirectional != "" {
		w.Bidirectional = cast.ToBool(p.bidirectional)
	}
	if p.circular != "" {
		w.Circular = cast.ToBool(p.circular)
	}
}

func extractRouteSegmentUploadParams(form *multipart.Form, c *echo.Context) routeSegmentUploadParams {
	var profileID uint64
	if user := currentUser(c); user != nil {
		profileID = user.Profile.ID
	}

	names := form.Value["name"]
	if len(names) == 0 {
		names = form.Value["names"]
	}

	return routeSegmentUploadParams{
		profileID:     profileID,
		notes:         multipartFormValue(form, c, "notes"),
		category:      multipartFormValue(form, c, "category"),
		visibility:    multipartFormValue(form, c, "visibility"),
		difficulty:    multipartFormValue(form, c, "difficulty"),
		description:   multipartFormValue(form, c, "description"),
		bidirectional: multipartFormValue(form, c, "bidirectional"),
		circular:      multipartFormValue(form, c, "circular"),
		names:         names,
	}
}

func resolveCustomName(names []string, fileIndex int, totalFiles int) string {
	if fileIndex < len(names) {
		if name := strings.TrimSpace(names[fileIndex]); name != "" {
			return name
		}
	}
	if len(names) == 1 && totalFiles == 1 {
		return strings.TrimSpace(names[0])
	}
	return ""
}

func (rc *routeSegmentController) CreateRouteSegment(c *echo.Context) error {
	form, err := c.MultipartForm()
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	files := form.File["file"]
	errMsg := []string{}
	params := extractRouteSegmentUploadParams(form, c)

	segments := []*dto.RouteSegmentResponse{}
	for i, file := range files {
		content, parseErr := uploadedRouteSegmentFile(file)
		if parseErr != nil {
			errMsg = append(errMsg, parseErr.Error())
			continue
		}

		customName := resolveCustomName(params.names, i, len(files))

		w, addErr := rc.routeSegmentRepo.CreateFromContent(c.Request().Context(), currentUser(c).Profile.ID, params.notes, file.Filename, content)
		if addErr != nil {
			errMsg = append(errMsg, addErr.Error())
			continue
		}

		params.applyToSegment(w, customName)
		_ = rc.routeSegmentRepo.Save(c.Request().Context(), w)

		resp := dto.NewRouteSegmentResponse(w)
		segments = append(segments, &resp)

		if err := worker.EnqueueRouteSegmentUpdate(c.Request().Context(), rc.client, w.ID); err != nil {
			rc.logger.Error("Failed to enqueue route segment update", "route_segment_id", w.ID, "error", err)
		}
	}

	resp := dto.Response[dto.RouteSegmentsDetailResponse]{
		Results: segments,
		Errors:  errMsg,
	}

	return c.JSON(http.StatusCreated, resp)
}

// CreateRouteSegmentFromWorkout creates a route segment from a workout
// @Summary      Create route segment from workout
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Accept       json
// @Produce      json
// @Success      201  {object}  dto.Response[dto.RouteSegmentDetailResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/route-segment [post]
func (rc *routeSegmentController) CreateRouteSegmentFromWorkout(c *echo.Context) error {
	workoutID, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	workout, err := rc.workoutRepo.GetDetailsByID(c.Request().Context(), workoutID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	canRead, err := rc.workoutRepo.CanRead(c.Request().Context(), user, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if !canRead {
		return renderApiError(c, http.StatusNotFound, repository.ErrNotFound)
	}

	var params dto.RouteSegmentFromWorkoutRequest
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if !isValidRouteSegmentCategory(params.Category) {
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("invalid route segment category: %s", params.Category))
	}

	content, err := model.RouteSegmentFromPoints(workout, params.Start, params.End)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	rs, err := rc.routeSegmentRepo.CreateFromContent(c.Request().Context(), user.Profile.ID, "", params.Filename(), content)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	applyRouteSegmentCreationParams(rs, &params, workout, user)
	if err := rc.routeSegmentRepo.Save(c.Request().Context(), rs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueRouteSegmentUpdate(c.Request().Context(), rc.client, rs.ID); err != nil {
		rc.logger.Error("Failed to enqueue route segment update", "route_segment_id", rs.ID, "error", err)
	}

	resp := dto.Response[dto.RouteSegmentDetailResponse]{
		Results: dto.NewRouteSegmentDetailResponse(rs),
	}

	return c.JSON(http.StatusCreated, resp)
}

// DeleteRouteSegment deletes a route segment
// @Summary      Delete route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments/{id} [delete]
func (rc *routeSegmentController) DeleteRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if !canEditRouteSegment(user, rs) {
		return renderApiError(c, http.StatusForbidden, errors.New("forbidden"))
	}

	if err := rc.routeSegmentRepo.Delete(c.Request().Context(), rs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Route segment deleted successfully"},
	}

	return c.JSON(http.StatusOK, resp)
}

// RefreshRouteSegment marks a route segment for refresh
// @Summary      Refresh route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments/{id}/refresh [post]
func (rc *routeSegmentController) RefreshRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if !canEditRouteSegment(user, rs) {
		return renderApiError(c, http.StatusForbidden, errors.New("forbidden"))
	}

	if err := rs.UpdateFromContent(); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if len(rs.Points.Points) >= 2 {
		if img, imgErr := model.GenerateRouteSegmentImage(rs); imgErr == nil && len(img) > 0 {
			rs.CoverImage = img
			rs.CoverImageContentType = model.RouteImageMIMEType
		} else if imgErr != nil {
			rc.logger.Warn("failed to regenerate route segment cover image on refresh", "route_segment_id", rs.ID, "error", imgErr)
		}
	}

	if err := rc.routeSegmentRepo.Save(c.Request().Context(), rs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Route segment refreshed successfully"},
	}

	return c.JSON(http.StatusOK, resp)
}

// UpdateRouteSegment updates a route segment
// @Summary      Update route segment
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.RouteSegmentDetailResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments/{id} [put]
func (rc *routeSegmentController) UpdateRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if !canEditRouteSegment(user, rs) {
		return renderApiError(c, http.StatusForbidden, errors.New("forbidden"))
	}

	var params dto.RouteSegmentUpdateRequest
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if !isValidRouteSegmentCategory(params.Category) {
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("invalid route segment category: %s", params.Category))
	}

	rs.Name = params.Name
	rs.Notes = params.Notes
	rs.Category = params.Category
	if params.Visibility != "" {
		rs.Visibility = params.Visibility
	}
	rs.Description = params.Description
	rs.Difficulty = params.Difficulty
	rs.Bidirectional = params.Bidirectional
	rs.Circular = params.Circular
	rs.Dirty = true

	if err := rc.routeSegmentRepo.Save(c.Request().Context(), rs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueRouteSegmentUpdate(c.Request().Context(), rc.client, rs.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.RouteSegmentDetailResponse]{
		Results: dto.NewRouteSegmentDetailResponse(rs),
	}

	return c.JSON(http.StatusOK, resp)
}

// DownloadRouteSegment downloads the original route segment file
// @Summary      Download route segment file
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary GPX content"
// @Failure      404  {object}  dto.Response[string]
// @Router       /route-segments/{id}/download [get]
func (rc *routeSegmentController) DownloadRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	basename := path.Base(rs.Filename)
	c.Response().Header().Set(echo.HeaderContentDisposition, formatContentDisposition("attachment", basename))

	return c.Stream(http.StatusOK, "application/binary", bytes.NewReader(rs.Content))
}

// FindRouteSegmentMatches finds matching workouts for a route segment
// @Summary      Find matching workouts
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Route segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /route-segments/{id}/matches [post]
func (rc *routeSegmentController) FindRouteSegmentMatches(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if !canEditRouteSegment(user, rs) {
		return renderApiError(c, http.StatusForbidden, errors.New("forbidden"))
	}

	rs.Dirty = true
	if err := rc.routeSegmentRepo.Save(c.Request().Context(), rs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueRouteSegmentUpdate(c.Request().Context(), rc.client, rs.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Finding matches in background"},
	}

	return c.JSON(http.StatusOK, resp)
}

func (rc *routeSegmentController) GetRouteSegmentMatches(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	var query dto.RouteSegmentMatchesQuery
	if err := c.Bind(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	query.SetDefaults()

	matches, totalCount, err := rc.routeSegmentRepo.GetMatches(c.Request().Context(), rs.ID, user, query.Sort, query.PerPage, query.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.RouteSegmentMatch, len(matches))
	for i, m := range matches {
		results[i] = dto.NewRouteSegmentMatchResponse(m)
	}

	resp := dto.PaginatedResponse[dto.RouteSegmentMatch]{
		Results:    results,
		Page:       query.Page,
		PerPage:    query.PerPage,
		TotalPages: query.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

func (rc *routeSegmentController) LikeRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, errors.New("unauthorized"))
	}

	if err := rc.routeSegmentRepo.Like(c.Request().Context(), rs.ID, user.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	count, _ := rc.routeSegmentRepo.CountLikes(c.Request().Context(), rs.ID)
	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{"liked": true, "like_count": count},
	})
}

func (rc *routeSegmentController) UnlikeRouteSegment(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user := currentUser(c)
	if user == nil {
		return renderApiError(c, http.StatusUnauthorized, errors.New("unauthorized"))
	}

	if err := rc.routeSegmentRepo.Unlike(c.Request().Context(), rs.ID, user.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	count, _ := rc.routeSegmentRepo.CountLikes(c.Request().Context(), rs.ID)
	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{"liked": false, "like_count": count},
	})
}

// GetRouteSegmentLikers returns users who liked the route segment
// @Summary      Get route segment likers
// @Tags         route-segments
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path      int  true  "Route Segment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutLikeResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /route-segments/{id}/likes [get]
func (rc *routeSegmentController) GetRouteSegmentLikers(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	likes, err := rc.routeSegmentRepo.GetLikes(c.Request().Context(), rs.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.WorkoutLikeResponse, 0, len(likes))
	for i := range likes {
		likeResponse := dto.NewWorkoutLikeResponse(&likes[i])
		results = append(results, likeResponse)
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.WorkoutLikeResponse]{
		Results: results,
	})
}

func uploadedRouteSegmentFile(file *multipart.FileHeader) ([]byte, error) {
	src, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()

	content, err := io.ReadAll(io.LimitReader(src, maxWorkoutUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxWorkoutUploadBytes {
		return nil, errors.New("uploaded route segment file exceeds maximum allowed size")
	}

	return content, nil
}

func isValidRouteSegmentCategory(cat string) bool {
	if cat == "" {
		return true
	}
	wt, valid := model.ParseWorkoutType(cat)
	return valid && wt != model.WorkoutTypeAll && wt != model.WorkoutTypeUnknown
}

func (rc *routeSegmentController) resolveProfileIDByHandle(c *echo.Context, handle string) uint64 {
	host := ""
	if rc.cfg != nil {
		host = rc.cfg.Host
	}
	if host == "" {
		host = c.Request().Host
	}
	if rc.userRepo != nil {
		if targetUser, uErr := rc.userRepo.GetByHandle(c.Request().Context(), handle, host); uErr == nil && targetUser != nil {
			return targetUser.Profile.ID
		}
	}
	if rc.apProfileSvc != nil {
		if remoteProfile, rErr := rc.apProfileSvc.GetByHandleOrIRI(c.Request().Context(), handle); rErr == nil && remoteProfile != nil {
			return remoteProfile.ID
		}
	}
	return 0
}

func (rc *routeSegmentController) GetPreview(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}
	imgBytes, contentType, err := rc.routeSegmentRepo.GetCoverImage(c.Request().Context(), rs.ID)
	if err != nil || len(imgBytes) == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("preview image not found"))
	}
	if contentType == "" {
		contentType = "image/png"
	}
	return c.Blob(http.StatusOK, contentType, imgBytes)
}

func (rc *routeSegmentController) GetReplies(c *echo.Context) error {
	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	ctx := c.Request().Context()
	totalCount, err := rc.routeSegmentRepo.CountReplies(ctx, rs.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	replies, err := rc.routeSegmentRepo.ListReplies(ctx, rs.ID, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.WorkoutReplyResponse, 0, len(replies))
	for i := range replies {
		results = append(results, dto.NewWorkoutReplyResponse(&replies[i]))
	}
	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.WorkoutReplyResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	})
}

func (rc *routeSegmentController) CreateReply(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	var params dto.WorkoutReplyCreateRequest
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	content := strings.TrimSpace(params.Content)
	if content == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("reply content is required"))
	}

	objectID := "/ap/statuses/" + uuid.NewString()
	reply, err := rc.routeSegmentRepo.CreateReply(c.Request().Context(), rs.ID, viewer.Profile.ID, content, objectID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	reply.Profile = &viewer.Profile
	reply.Profile.User = viewer

	return c.JSON(http.StatusCreated, dto.Response[dto.WorkoutReplyResponse]{
		Results: dto.NewWorkoutReplyResponse(reply),
	})
}

func (rc *routeSegmentController) DeleteReply(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	rs, err := rc.getRouteSegment(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	replyID, err := cast.ToUint64E(c.Param("replyId"))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	reply, err := rc.routeSegmentRepo.GetReplyByID(ctx, rs.ID, replyID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	isReplyAuthor := reply.ProfileID != nil && *reply.ProfileID == viewer.Profile.ID
	if !isReplyAuthor && !canEditRouteSegment(viewer, rs) && !viewer.Admin {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if err := rc.routeSegmentRepo.DeleteReply(ctx, rs.ID, reply.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	return c.NoContent(http.StatusNoContent)
}

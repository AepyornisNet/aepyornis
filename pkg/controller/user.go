package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/notification"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
)

type UserController interface {
	GetWhoami(c *echo.Context) error
	GetUserProfileByHandle(c *echo.Context) error
	GetUserFollowersByHandle(c *echo.Context) error
	GetUserFollowingByHandle(c *echo.Context) error
	SearchProfiles(c *echo.Context) error
	FollowUserByHandle(c *echo.Context) error
	UnfollowUserByHandle(c *echo.Context) error
	GetTotals(c *echo.Context) error
	GetRecords(c *echo.Context) error
	GetRecordsRanking(c *echo.Context) error
	GetClimbRecordsRanking(c *echo.Context) error
	GetUserByID(c *echo.Context) error
	GetUserAvatar(c *echo.Context) error
}

type userController struct {
	cfg          *config.Config
	apProfileSvc service.ActivityPubProfileService
	actorService service.ActivityPubActorService
	deliverySvc  service.ActivityPubDeliveryService
	logger       *slog.Logger
	notify       service.NotificationService
	followerRepo repository.Follower
	modRepo      repository.APModeration
	profileRepo  repository.Profile
	statsRepo    repository.Statistics
	userRepo     repository.User
}

func NewUserController(injector do.Injector) UserController {
	deliverySvc, _ := do.Invoke[service.ActivityPubDeliveryService](injector)
	modRepo, _ := do.Invoke[repository.APModeration](injector)
	return &userController{
		cfg:          do.MustInvoke[*config.Config](injector),
		logger:       do.MustInvoke[*slog.Logger](injector),
		apProfileSvc: do.MustInvoke[service.ActivityPubProfileService](injector),
		actorService: do.MustInvoke[service.ActivityPubActorService](injector),
		deliverySvc:  deliverySvc,
		notify:       do.MustInvoke[service.NotificationService](injector),
		followerRepo: do.MustInvoke[repository.Follower](injector),
		modRepo:      modRepo,
		profileRepo:  do.MustInvoke[repository.Profile](injector),
		statsRepo:    do.MustInvoke[repository.Statistics](injector),
		userRepo:     do.MustInvoke[repository.User](injector),
	}
}

// GetWhoami returns current user information
// @Summary      Get current user profile
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      401  {object}  dto.Response[string]
// @Router       /whoami [get]
func (uc *userController) GetWhoami(c *echo.Context) error {
	user := currentUser(c)

	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	return c.JSON(http.StatusOK, resp)
}

// GetUserAvatar serves a local user's profile picture
// @Summary      Get user avatar
// @Tags         user
// @Param        username  path  string  true  "Username"
// @Produce      image/png
// @Success      200  {string}  string  "avatar image bytes"
// @Failure      404  {object}  dto.Response[string]
// @Router       /users/{username}/avatar [get]
func (uc *userController) GetUserAvatar(c *echo.Context) error {
	username := strings.TrimSpace(c.Param("username"))
	if username == "" {
		return renderApiError(c, http.StatusNotFound, errors.New("avatar not found"))
	}

	content, contentType, _, err := uc.profileRepo.GetAvatarByUsername(c.Request().Context(), username)
	if err != nil || len(content) == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("avatar not found"))
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "image/png"
	}

	if strings.TrimSpace(c.QueryParam("v")) != "" {
		c.Response().Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		c.Response().Header().Set("Cache-Control", "no-cache")
	}
	return c.Blob(http.StatusOK, contentType, content)
}

// GetTotals returns user's workout totals
// @Summary      Get workout totals
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        start  query     string  false  "Start date (YYYY-MM-DD)"
// @Param        end    query     string  false  "End date (YYYY-MM-DD, inclusive)"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.TotalsResponse]
// @Failure      500  {object}  dto.Response[string]
// @Router       /totals [get]
func (uc *userController) GetTotals(c *echo.Context) error {
	var req dto.TotalsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	viewer := currentUser(c)
	targetUser := viewer
	if handle := strings.TrimSpace(req.Handle); handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	startDate, endDate, err := parseDateRange(req.Start, req.End)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	totalsShow := targetUser.TotalsShow
	if totalsShow == model.WorkoutTypeAutoDetect {
		totalsShow = model.WorkoutTypeRunning
	}

	totals, err := uc.statsRepo.GetTotals(
		c.Request().Context(),
		targetUser.Profile.ID,
		viewer.Profile.ID,
		viewer.Admin,
		totalsShow,
		startDate,
		endDate,
	)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.TotalsResponse]{
		Results: dto.NewTotalsResponse(totals),
	}

	return c.JSON(http.StatusOK, resp)
}

// GetRecords returns user's workout records
// @Summary      Get workout records
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        start  query     string  false  "Start date (YYYY-MM-DD)"
// @Param        end    query     string  false  "End date (YYYY-MM-DD, inclusive)"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutRecordResponse]
// @Failure      500  {object}  dto.Response[string]
// @Router       /records [get]
func (uc *userController) GetRecords(c *echo.Context) error {
	var req dto.RecordsRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	viewer := currentUser(c)
	targetUser := viewer
	if handle := strings.TrimSpace(req.Handle); handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusNotFound, dto.ErrNotAuthorized)
	}

	startDate, endDate, err := parseDateRange(req.Start, req.End)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	records, err := uc.getVisibleRecords(c.Request().Context(), targetUser, viewer, viewer.Profile.ID, startDate, endDate)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[[]dto.WorkoutRecordResponse]{
		Results: dto.NewWorkoutRecordsResponse(records),
	}

	return c.JSON(http.StatusOK, resp)
}

// GetRecordsRanking returns ranked workouts for a given distance label
// @Summary      Get ranked distance records
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        workout_type  query     string  true   "Workout type (e.g. running)"
// @Param        label         query     string  true   "Distance label (e.g. 10 km)"
// @Param        start         query     string  false  "Start date (YYYY-MM-DD)"
// @Param        end           query     string  false  "End date (YYYY-MM-DD, inclusive)"
// @Param        page          query     int     false  "Page"
// @Param        per_page      query     int     false  "Per page"
// @Produce      json
// @Success      200  {object}  dto.PaginatedResponse[dto.DistanceRecordResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /records/ranking [get]
func (uc *userController) GetRecordsRanking(c *echo.Context) error {
	var req dto.RecordsRankingRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	req.SetDefaults()

	viewer := currentUser(c)
	targetUser := viewer
	if handle := strings.TrimSpace(req.Handle); handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusNotFound, dto.ErrNotAuthorized)
	}

	wt := model.AsWorkoutType(req.WorkoutType)

	startDate, endDate, err := parseDateRange(req.Start, req.End)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	isPower := false
	for _, target := range model.PowerRecordTargetsFor(wt) {
		if target.Label == req.Label {
			isPower = true
			break
		}
	}

	var totalCount int64
	var recordResponses []dto.DistanceRecordResponse

	if isPower {
		powerRecords, count, err := uc.getVisiblePowerRanking(c.Request().Context(), targetUser, viewer, wt, req.Label, startDate, endDate, req.PerPage, req.GetOffset())
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		totalCount = count
		recordResponses = dto.NewPowerRecordRankingResponses(powerRecords)
	} else {
		records, count, err := uc.getVisibleDistanceRanking(c.Request().Context(), targetUser, viewer, wt, req.Label, startDate, endDate, req.PerPage, req.GetOffset())
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		totalCount = count
		recordResponses = dto.NewDistanceRecordResponses(records)
	}

	resp := dto.PaginatedResponse[dto.DistanceRecordResponse]{
		Results:    recordResponses,
		Page:       req.Page,
		PerPage:    req.PerPage,
		TotalPages: req.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetClimbRecordsRanking returns ranked climb segments ordered by elevation gain
// @Summary      Get ranked climb records
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        workout_type  query     string  true   "Workout type (e.g. cycling)"
// @Param        start         query     string  false  "Start date (YYYY-MM-DD)"
// @Param        end           query     string  false  "End date (YYYY-MM-DD, inclusive)"
// @Param        page          query     int     false  "Page"
// @Param        per_page      query     int     false  "Per page"
// @Produce      json
// @Success      200  {object}  dto.PaginatedResponse[dto.ClimbRecordResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /records/climbs/ranking [get]
func (uc *userController) GetClimbRecordsRanking(c *echo.Context) error {
	var req dto.ClimbRecordsRankingRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	req.SetDefaults()

	viewer := currentUser(c)
	targetUser := viewer
	if handle := strings.TrimSpace(req.Handle); handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusNotFound, dto.ErrNotAuthorized)
	}

	wt := model.AsWorkoutType(req.WorkoutType)

	startDate, endDate, err := parseDateRange(req.Start, req.End)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	records, totalCount, err := uc.getVisibleClimbRanking(c.Request().Context(), targetUser, viewer, wt, startDate, endDate, req.PerPage, req.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.PaginatedResponse[dto.ClimbRecordResponse]{
		Results:    dto.NewClimbRecordResponses(records),
		Page:       req.Page,
		PerPage:    req.PerPage,
		TotalPages: req.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetUserByID returns a specific user's workout records
// @Summary      Get user profile by ID
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        start  query     string  false  "Start date (YYYY-MM-DD)"
// @Param        end    query     string  false  "End date (YYYY-MM-DD, inclusive)"
// @Param        id   path      int  true  "User ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutRecordResponse]
// @Failure      403  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /{id} [get]
// TODO: Add more data. This will be used for public profiles.
func (uc *userController) GetUserByID(c *echo.Context) error {
	id, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	var req dto.DateRangeRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	u, err := uc.userRepo.GetByID(c.Request().Context(), id)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if u.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	startDate, endDate, err := parseDateRange(req.Start, req.End)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	records, err := uc.statsRepo.GetAllPersonalRecords(c.Request().Context(), u.Profile.ID, u.Profile.ID, u.Admin, startDate, endDate)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[[]dto.WorkoutRecordResponse]{
		Results: dto.NewWorkoutRecordsResponse(records),
	}

	return c.JSON(http.StatusOK, resp)
}

// SearchProfiles searches followable profiles by username, display name, or exact ActivityPub handle
// @Summary      Search user profiles
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        q  query     string  false  "Search query or ActivityPub handle"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.ActivityPubProfileSummaryResponse]
// @Failure      403  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /user-profile/search [get]
func (uc *userController) SearchProfiles(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	var req dto.ProfileSearchRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	query := strings.TrimSpace(req.Query)
	resp := dto.Response[[]dto.ActivityPubProfileSummaryResponse]{
		Results: []dto.ActivityPubProfileSummaryResponse{},
	}
	if query == "" {
		return c.JSON(http.StatusOK, resp)
	}

	results := make([]dto.ActivityPubProfileSummaryResponse, 0, 20)
	seenHandles := make(map[string]struct{})
	localQuery := query

	if username, host, parsedAsRemote, err := uc.parseHandleWithHost(c, query); err == nil {
		localQuery = username

		if parsedAsRemote {
			if summary, _, err := uc.buildRemoteProfileSummary(c, viewer, username, host); err == nil {
				results, seenHandles = appendUniqueProfileSummary(results, seenHandles, summary)
			}
		} else if targetUser, err := uc.userRepo.GetByHandle(c.Request().Context(), query, uc.localHost(c)); err == nil {
			if viewer.ID != targetUser.ID && targetUser.ActivityPubEnabled() {
				summary, err := uc.buildLocalProfileSummary(c, viewer, targetUser)
				if err != nil {
					return renderApiError(c, http.StatusInternalServerError, err)
				}

				results, seenHandles = appendUniqueProfileSummary(results, seenHandles, summary)
			}
		}
	}

	localUsers, err := uc.userRepo.SearchProfiles(c.Request().Context(), localQuery)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	for _, targetUser := range localUsers {
		if viewer.ID == targetUser.ID {
			continue
		}

		summary, err := uc.buildLocalProfileSummary(c, viewer, targetUser)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}

		results, seenHandles = appendUniqueProfileSummary(results, seenHandles, summary)
	}

	resp.Results = results

	return c.JSON(http.StatusOK, resp)
}

// GetUserProfileByHandle returns profile header data and social stats for an ActivityPub-enabled user
// @Summary      Get user profile by ActivityPub handle
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        handle  query     string  false  "ActivityPub handle"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.ActivityPubProfileSummaryResponse]
// @Failure      404  {object}  dto.Response[string]
// @Router       /user-profile [get]
func (uc *userController) GetUserProfileByHandle(c *echo.Context) error {
	var req dto.UserHandleRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	handle := strings.TrimSpace(req.Handle)
	if handle != "" {
		username, host, parsedAsRemote, err := uc.parseHandleWithHost(c, handle)
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}

		if parsedAsRemote {
			return uc.getRemoteProfileSummary(c, username, host)
		}
	}

	viewer := currentUser(c)
	targetUser := viewer
	if handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusNotFound, dto.ErrNotAuthorized)
	}

	if viewer.ID != targetUser.ID && !targetUser.ActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, repository.ErrNotFound)
	}

	summary, err := uc.buildLocalProfileSummary(c, viewer, targetUser)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: summary,
	}

	return c.JSON(http.StatusOK, resp)
}

func (uc *userController) GetUserFollowersByHandle(c *echo.Context) error {
	return uc.listProfileSocialConnections(c, true)
}

func (uc *userController) GetUserFollowingByHandle(c *echo.Context) error {
	return uc.listProfileSocialConnections(c, false)
}

func (uc *userController) listProfileSocialConnections(c *echo.Context, followers bool) error {
	targetProfile, status, err := uc.resolveProfileForSocialList(c)
	if err != nil {
		return renderApiError(c, status, err)
	}

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	ctx := c.Request().Context()
	var (
		totalCount int64
		rows       []model.Follower
	)
	if followers {
		totalCount, err = uc.followerRepo.CountApprovedFollowers(ctx, targetProfile.ID)
		if err == nil {
			rows, err = uc.followerRepo.ListApprovedFollowersPaginated(ctx, targetProfile.ID, pagination.PerPage, pagination.GetOffset())
		}
	} else {
		totalCount, err = uc.followerRepo.CountApprovedFollowing(ctx, targetProfile.ID)
		if err == nil {
			rows, err = uc.followerRepo.ListApprovedFollowingPaginated(ctx, targetProfile.ID, pagination.PerPage, pagination.GetOffset())
		}
	}
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.UserSummaryResponse, 0, len(rows))
	for _, row := range rows {
		var p *model.Profile
		if followers {
			p = row.Profile
		} else {
			p = row.FollowingProfile
		}
		if summary := dto.NewUserSummaryResponseFromProfile(p); summary != nil {
			results = append(results, *summary)
		}
	}

	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.UserSummaryResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	})
}

func (uc *userController) resolveProfileForSocialList(c *echo.Context) (*model.Profile, int, error) {
	var req dto.UserHandleRequest
	if err := c.Bind(&req); err != nil {
		return nil, http.StatusBadRequest, err
	}
	if err := c.Validate(&req); err != nil {
		return nil, http.StatusBadRequest, err
	}

	handle := strings.TrimSpace(req.Handle)
	if handle != "" {
		username, host, parsedAsRemote, err := uc.parseHandleWithHost(c, handle)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		if parsedAsRemote {
			remoteProfile, err := uc.apProfileSvc.GetByHandleOrIRI(c.Request().Context(), fmt.Sprintf("@%s@%s", username, host))
			if err != nil || remoteProfile == nil {
				return nil, http.StatusNotFound, repository.ErrNotFound
			}
			return remoteProfile, http.StatusOK, nil
		}
	}

	viewer := currentUser(c)
	targetUser := viewer
	if handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return nil, http.StatusNotFound, err
		}
	} else if viewer.IsAnonymous() {
		return nil, http.StatusNotFound, dto.ErrNotAuthorized
	}

	if viewer.ID != targetUser.ID && !targetUser.ActivityPubEnabled() {
		return nil, http.StatusNotFound, repository.ErrNotFound
	}

	return &targetUser.Profile, http.StatusOK, nil
}

// FollowUserByHandle follows an ActivityPub-enabled local user
// @Summary      Follow user by ActivityPub handle
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        handle  query     string  true  "ActivityPub handle"
// @Produce      json
func validateFollowEligibility(viewer, targetUser *model.User) error {
	if viewer.ID == targetUser.ID {
		return errors.New("cannot follow yourself")
	}
	if !viewer.ActivityPubEnabled() {
		return errors.New("activitypub must be enabled to follow users")
	}
	if !targetUser.ActivityPubEnabled() {
		return errors.New("target user does not have activitypub enabled")
	}
	return nil
}

func (uc *userController) resolveTargetUserForFollow(c *echo.Context, handle string, viewer *model.User) (*model.User, error) {
	if handle != "" {
		return uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
	}
	if viewer.IsAnonymous() {
		return nil, dto.ErrNotAuthorized
	}
	return viewer, nil
}

func (uc *userController) buildFollowSummaryResponse(c *echo.Context, targetUser *model.User, isFollowing bool) (dto.ActivityPubProfileSummaryResponse, error) {
	followersCount, err := uc.followerRepo.CountApprovedFollowers(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, err
	}

	followingCount, err := uc.followerRepo.CountApprovedFollowing(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, err
	}

	return dto.ActivityPubProfileSummaryResponse{
		ID:             targetUser.ID,
		Username:       targetUser.Profile.Username,
		Name:           targetUser.Profile.DisplayName,
		Handle:         uc.renderHandle(c, targetUser.Profile.Username),
		ActorURL:       uc.localActorIRI(c, targetUser),
		IconURL:        "",
		IsExternal:     false,
		IsOwn:          false,
		IsFollowing:    isFollowing,
		FollowersCount: followersCount,
		FollowingCount: followingCount,
		MemberSince:    targetUser.CreatedAt,
	}, nil
}

func bindHandleParam(c *echo.Context) (string, error) {
	var req dto.UserHandleRequest
	if err := c.Bind(&req); err != nil {
		return "", err
	}
	if err := c.Validate(&req); err != nil {
		return "", err
	}
	handle := strings.TrimSpace(req.Handle)
	if handle == "" {
		handle = strings.TrimSpace(c.QueryParam("handle"))
	}
	return handle, nil
}

// @Success      200  {object}  dto.Response[dto.ActivityPubProfileSummaryResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /user-profile/follow [post]
//
//nolint:gocyclo // handles local and remote ActivityPub follow requests and response summary assembly
func (uc *userController) FollowUserByHandle(c *echo.Context) error {
	handle, err := bindHandleParam(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if handle != "" {
		if _, _, parsedAsRemote, err := uc.parseHandleWithHost(c, handle); err == nil && parsedAsRemote {
			return uc.followRemoteUserByHandle(c, handle)
		}
	}

	viewer := currentUser(c)
	targetUser, err := uc.resolveTargetUserForFollow(c, handle, viewer)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := validateFollowEligibility(viewer, targetUser); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	following, err := uc.followerRepo.UpsertFollowingRequest(c.Request().Context(), viewer.Profile.ID, &targetUser.Profile)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	followStatus := model.FollowerStatePending
	if !targetUser.ManuallyApprovesFollowers && !following.Approved {
		if approved, aErr := uc.followerRepo.ApproveFollowerRequest(c.Request().Context(), targetUser.Profile.ID, following.ID); aErr == nil && approved != nil {
			following = approved
		}
	}
	if following.Approved {
		followStatus = model.FollowerStateApproved
	}

	summary, err := uc.buildFollowSummaryResponse(c, targetUser, following.Approved)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	summary.FollowStatus = followStatus

	if targetUser != nil && !following.Approved {
		if err := uc.notify.Send(c.Request().Context(), targetUser, notification.NewFollowRequest(viewer.Profile.DisplayName)); err != nil {
			uc.logger.Error("Failed to send notification", "error", err)
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: summary,
	})
}

// UnfollowUserByHandle unfollows an ActivityPub-enabled local user
// @Summary      Unfollow user by ActivityPub handle
// @Tags         user
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        handle  query     string  true  "ActivityPub handle"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.ActivityPubProfileSummaryResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /user-profile/unfollow [post]
func (uc *userController) UnfollowUserByHandle(c *echo.Context) error {
	handle, err := bindHandleParam(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if handle != "" {
		if _, _, parsedAsRemote, err := uc.parseHandleWithHost(c, handle); err == nil && parsedAsRemote {
			return uc.unfollowRemoteUserByHandle(c, handle)
		}
	}

	viewer := currentUser(c)
	targetUser := viewer
	if handle != "" {
		var err error
		targetUser, err = uc.userRepo.GetByHandle(c.Request().Context(), handle, uc.localHost(c))
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer.IsAnonymous() {
		return renderApiError(c, http.StatusNotFound, dto.ErrNotAuthorized)
	}

	if viewer.ID == targetUser.ID {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot unfollow yourself"))
	}

	targetActorIRI := uc.localActorIRI(c, targetUser)
	if err := uc.followerRepo.DeleteFollowing(c.Request().Context(), viewer.Profile.ID, targetUser.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	followersCount, err := uc.followerRepo.CountApprovedFollowers(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	followingCount, err := uc.followerRepo.CountApprovedFollowing(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: dto.ActivityPubProfileSummaryResponse{
			ID:             targetUser.ID,
			Username:       targetUser.Profile.Username,
			Name:           targetUser.Profile.DisplayName,
			Handle:         uc.renderHandle(c, targetUser.Profile.Username),
			ActorURL:       targetActorIRI,
			IconURL:        "",
			IsExternal:     false,
			IsOwn:          false,
			IsFollowing:    false,
			FollowersCount: followersCount,
			FollowingCount: followingCount,
			MemberSince:    targetUser.CreatedAt,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

func (uc *userController) parseHandleWithHost(c *echo.Context, handle string) (string, string, bool, error) {
	username, host, err := activitypub.ParseActorHandle(handle)
	if err != nil {
		return "", "", false, repository.ErrNotFound
	}

	return username, host, host != "" && !uc.isLocalHost(c, host), nil
}

func (uc *userController) getRemoteProfileSummary(c *echo.Context, username, host string) error {
	summary, status, err := uc.buildRemoteProfileSummary(c, currentUser(c), username, host)
	if err != nil {
		return renderApiError(c, status, err)
	}

	resp := dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: summary,
	}

	return c.JSON(http.StatusOK, resp)
}

func (uc *userController) buildRemoteProfileSummary(
	c *echo.Context,
	viewer *model.User,
	username, host string,
) (dto.ActivityPubProfileSummaryResponse, int, error) {
	ctx := c.Request().Context()
	remoteProfile, err := uc.apProfileSvc.GetByHandleOrIRI(ctx, fmt.Sprintf("@%s@%s", username, host))
	if err != nil || remoteProfile == nil {
		return dto.ActivityPubProfileSummaryResponse{}, http.StatusNotFound, err
	}

	actorURL := remoteProfile.ActorURL()
	var viewerProfileID uint64
	viewerIsAdmin := false
	if viewer != nil {
		viewerProfileID = viewer.Profile.ID
		viewerIsAdmin = viewer.Admin
	}
	postsCount, _ := uc.statsRepo.CountVisibleWorkouts(ctx, remoteProfile.ID, viewerProfileID, viewerIsAdmin)
	followersCount, _ := uc.followerRepo.CountApprovedFollowers(ctx, remoteProfile.ID)
	followingCount, _ := uc.followerRepo.CountApprovedFollowing(ctx, remoteProfile.ID)

	name := strings.TrimSpace(remoteProfile.DisplayName)
	if name == "" {
		name = username
	}
	memberSince := remoteProfile.CreatedAt
	iconURL := ""
	if remoteProfile.AvatarRemoteURL != nil {
		iconURL = *remoteProfile.AvatarRemoteURL
	}

	isFollowing := false
	followStatus := "none"
	if viewer != nil && !viewer.IsAnonymous() {
		approved, aErr := uc.followerRepo.IsFollowingApproved(ctx, viewer.Profile.ID, remoteProfile.ID)
		if aErr != nil {
			return dto.ActivityPubProfileSummaryResponse{}, http.StatusInternalServerError, aErr
		}
		if approved {
			isFollowing = true
			followStatus = model.FollowerStateApproved
		} else if active, actErr := uc.followerRepo.IsFollowingActive(ctx, viewer.Profile.ID, remoteProfile.ID); actErr == nil && active {
			isFollowing = true
			followStatus = model.FollowerStatePending
		}
	}

	bio := remoteProfile.Summary
	remoteURL := actorURL
	if remoteProfile.URL != nil && *remoteProfile.URL != "" {
		remoteURL = *remoteProfile.URL
	}
	isBlocked, isMuted := uc.viewerBlockStatus(ctx, viewer, remoteProfile.ID)

	return dto.ActivityPubProfileSummaryResponse{
		ID:                        remoteProfile.ID,
		Username:                  username,
		Name:                      name,
		Handle:                    fmt.Sprintf("@%s@%s", username, host),
		ActorURL:                  actorURL,
		ActorIRI:                  actorURL,
		RemoteURL:                 remoteURL,
		Bio:                       bio,
		IconURL:                   iconURL,
		IsExternal:                true,
		IsOwn:                     false,
		IsFollowing:               isFollowing,
		FollowStatus:              followStatus,
		IsBlocked:                 isBlocked,
		IsMuted:                   isMuted,
		ManuallyApprovesFollowers: remoteProfile.ManuallyApprovesFollowers,
		PostsCount:                postsCount,
		FollowersCount:            followersCount,
		FollowingCount:            followingCount,
		MemberSince:               memberSince,
	}, http.StatusOK, nil
}

func (uc *userController) followRemoteUserByHandle(c *echo.Context, handle string) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if !viewer.ActivityPubEnabled() {
		return renderApiError(c, http.StatusBadRequest, errors.New("activitypub must be enabled to follow users"))
	}

	ctx := c.Request().Context()
	remoteProfile, err := uc.apProfileSvc.GetByHandleOrIRI(ctx, handle)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actorIRI := remoteProfile.ActorURL()
	if actorIRI == "" || remoteProfile.InboxURL == nil || strings.TrimSpace(*remoteProfile.InboxURL) == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("remote actor inbox not found"))
	}

	oc := activitypub.OriginConfig{
		Host:           uc.cfg.Host,
		WebRoot:        uc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: "https",
	}
	viewerActorIRI := oc.LocalActorIRI(viewer.Profile.Username)
	if strings.EqualFold(actorIRI, viewerActorIRI) {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot follow yourself"))
	}

	followActivityID := oc.Origin() + "/ap/activities/" + uuid.NewString()
	if _, err := uc.followerRepo.UpsertFollowingRequestWithActivity(ctx, viewer.Profile.ID, remoteProfile, followActivityID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if uc.deliverySvc != nil {
		followDoc := activitypub.NewFollowActivity(followActivityID, viewerActorIRI, actorIRI)
		if raw, mErr := json.Marshal(followDoc); mErr == nil {
			pid := remoteProfile.ID
			if err := uc.deliverySvc.EnqueueDirectActivity(ctx, viewer, &pid, *remoteProfile.InboxURL, raw); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
		}
	}

	domain := ""
	if remoteProfile.Domain != nil {
		domain = *remoteProfile.Domain
	}
	iconURL := ""
	if remoteProfile.AvatarRemoteURL != nil {
		iconURL = *remoteProfile.AvatarRemoteURL
	}

	return c.JSON(http.StatusOK, dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: dto.ActivityPubProfileSummaryResponse{
			ID:           remoteProfile.ID,
			Username:     remoteProfile.Username,
			Name:         remoteProfile.DisplayName,
			Handle:       fmt.Sprintf("@%s@%s", remoteProfile.Username, domain),
			ActorURL:     actorIRI,
			IconURL:      iconURL,
			IsExternal:   true,
			IsOwn:        false,
			IsFollowing:  true,
			FollowStatus: model.FollowerStatePending,
		},
	})
}

func (uc *userController) unfollowRemoteUserByHandle(c *echo.Context, handle string) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if !viewer.ActivityPubEnabled() {
		return renderApiError(c, http.StatusBadRequest, errors.New("activitypub must be enabled to unfollow users"))
	}

	ctx := c.Request().Context()
	remoteProfile, err := uc.apProfileSvc.GetByHandleOrIRI(ctx, handle)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	// Delete local follow row first so dead/unreachable servers can always be unfollowed.
	if err := uc.followerRepo.DeleteFollowing(ctx, viewer.Profile.ID, remoteProfile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if uc.deliverySvc != nil && remoteProfile.InboxURL != nil && strings.TrimSpace(*remoteProfile.InboxURL) != "" {
		oc := activitypub.OriginConfig{
			Host:           uc.cfg.Host,
			WebRoot:        uc.cfg.WebRoot,
			FallbackHost:   c.Request().Host,
			FallbackScheme: "https",
		}
		viewerActorIRI := oc.LocalActorIRI(viewer.Profile.Username)
		undoDoc := activitypub.NewUndoFollowActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			viewerActorIRI,
			"",
			remoteProfile.ActorURL(),
		)
		if raw, mErr := json.Marshal(undoDoc); mErr == nil {
			pid := remoteProfile.ID
			_ = uc.deliverySvc.EnqueueDirectActivity(ctx, viewer, &pid, *remoteProfile.InboxURL, raw)
		}
	}

	domain := ""
	if remoteProfile.Domain != nil {
		domain = *remoteProfile.Domain
	}
	iconURL := ""
	if remoteProfile.AvatarRemoteURL != nil {
		iconURL = *remoteProfile.AvatarRemoteURL
	}

	return c.JSON(http.StatusOK, dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: dto.ActivityPubProfileSummaryResponse{
			ID:           remoteProfile.ID,
			Username:     remoteProfile.Username,
			Name:         remoteProfile.DisplayName,
			Handle:       fmt.Sprintf("@%s@%s", remoteProfile.Username, domain),
			ActorURL:     remoteProfile.ActorURL(),
			IconURL:      iconURL,
			IsExternal:   true,
			IsOwn:        false,
			IsFollowing:  false,
			FollowStatus: "none",
		},
	})
}

func (uc *userController) isLocalHost(c *echo.Context, host string) bool {
	return strings.EqualFold(strings.TrimSpace(host), strings.TrimSpace(uc.localHost(c)))
}

func (uc *userController) buildLocalProfileSummary(
	c *echo.Context,
	viewer, targetUser *model.User,
) (dto.ActivityPubProfileSummaryResponse, error) {
	postsCount, err := uc.statsRepo.CountVisibleWorkouts(c.Request().Context(), targetUser.Profile.ID, viewer.Profile.ID, viewer.Admin)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, err
	}

	followersCount, err := uc.followerRepo.CountApprovedFollowers(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, err
	}

	targetActorIRI := uc.localActorIRI(c, targetUser)
	followingCount, err := uc.followerRepo.CountApprovedFollowing(c.Request().Context(), targetUser.Profile.ID)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, err
	}

	isFollowing := false
	followStatus := "none"
	if viewer.ID != targetUser.ID {
		isFollowing, err = uc.followerRepo.IsFollowingApproved(c.Request().Context(), viewer.Profile.ID, targetUser.Profile.ID)
		if err != nil {
			return dto.ActivityPubProfileSummaryResponse{}, err
		}
		if isFollowing {
			followStatus = model.FollowerStateApproved
		} else if active, actErr := uc.followerRepo.IsFollowingActive(c.Request().Context(), viewer.Profile.ID, targetUser.Profile.ID); actErr == nil && active {
			isFollowing = true
			followStatus = model.FollowerStatePending
		}
	}
	isBlocked, isMuted := uc.viewerBlockStatus(c.Request().Context(), viewer, targetUser.Profile.ID)
	bio := targetUser.Bio
	if bio == "" {
		bio = targetUser.Profile.Summary
	}

	return dto.ActivityPubProfileSummaryResponse{
		ID:                        targetUser.ID,
		Username:                  targetUser.Profile.Username,
		Name:                      targetUser.Profile.DisplayName,
		Handle:                    uc.renderHandle(c, targetUser.Profile.Username),
		ActorURL:                  targetActorIRI,
		ActorIRI:                  targetActorIRI,
		Bio:                       bio,
		IconURL:                   targetUser.Profile.EffectiveAvatarURL(),
		IsExternal:                false,
		IsOwn:                     viewer.ID == targetUser.ID,
		IsFollowing:               isFollowing,
		FollowStatus:              followStatus,
		IsBlocked:                 isBlocked,
		IsMuted:                   isMuted,
		ManuallyApprovesFollowers: targetUser.ManuallyApprovesFollowers,
		PostsCount:                postsCount,
		FollowersCount:            followersCount,
		FollowingCount:            followingCount,
		MemberSince:               targetUser.CreatedAt.UTC(),
	}, nil
}

func (uc *userController) viewerBlockStatus(ctx context.Context, viewer *model.User, targetProfileID uint64) (isBlocked, isMuted bool) {
	if uc.modRepo == nil || viewer == nil || viewer.IsAnonymous() || viewer.Profile.ID == 0 || targetProfileID == 0 {
		return false, false
	}
	blocks, err := uc.modRepo.ListUserBlocks(ctx, viewer.Profile.ID, "")
	if err != nil {
		return false, false
	}
	for _, b := range blocks {
		if b.BlockedProfileID != targetProfileID {
			continue
		}
		if b.BlockType == model.APUserBlockTypeMute {
			isMuted = true
		} else {
			isBlocked = true
		}
	}
	return isBlocked, isMuted
}

func appendUniqueProfileSummary(
	results []dto.ActivityPubProfileSummaryResponse,
	seenHandles map[string]struct{},
	summary dto.ActivityPubProfileSummaryResponse,
) ([]dto.ActivityPubProfileSummaryResponse, map[string]struct{}) {
	if _, exists := seenHandles[summary.Handle]; exists {
		return results, seenHandles
	}

	seenHandles[summary.Handle] = struct{}{}

	return append(results, summary), seenHandles
}

func (uc *userController) localActorIRI(c *echo.Context, user *model.User) string {
	if user == nil {
		return ""
	}

	return activitypub.OriginConfig{
		Host:           uc.cfg.Host,
		WebRoot:        uc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}.LocalActorIRI(user.Profile.Username)
}

func (uc *userController) renderHandle(c *echo.Context, username string) string {
	return fmt.Sprintf("@%s@%s", username, uc.localHost(c))
}

func (uc *userController) localHost(c *echo.Context) string {
	if uc.cfg.Host != "" {
		return uc.cfg.Host
	}

	return c.Request().Host
}

func (uc *userController) getVisibleRecords(ctx context.Context, targetUser, viewer *model.User, viewerProfileID uint64, startDate, endDate *time.Time) ([]*model.WorkoutPersonalRecord, error) {
	if targetUser.IsAnonymous() {
		return nil, model.ErrAnonymousUser
	}

	viewerIsAdmin := viewer != nil && viewer.Admin
	return uc.statsRepo.GetAllPersonalRecords(ctx, targetUser.Profile.ID, viewerProfileID, viewerIsAdmin, startDate, endDate)
}

func (uc *userController) getVisibleDistanceRanking(
	ctx context.Context,
	targetUser, viewer *model.User,
	t model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]model.DistanceRecord, int64, error) {
	var viewerProfileID uint64
	viewerIsAdmin := false
	if viewer != nil {
		viewerProfileID = viewer.Profile.ID
		viewerIsAdmin = viewer.Admin
	}

	rows, totalCount, err := uc.statsRepo.GetDistanceRecordRanking(ctx, targetUser.Profile.ID, viewerProfileID, viewerIsAdmin, t, label, startDate, endDate, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	result := make([]model.DistanceRecord, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.DistanceRecord{
			Label:          row.Label,
			TargetDistance: row.TargetDistance,
			Distance:       row.Distance,
			Duration:       time.Duration(row.DurationSeconds * float64(time.Second)),
			AverageSpeed:   row.Average,
			WorkoutID:      row.WorkoutID,
			Date:           row.WorkoutDate,
			Active:         true,
		})
	}
	return result, totalCount, nil
}

func (uc *userController) getVisiblePowerRanking(
	ctx context.Context,
	targetUser, viewer *model.User,
	t model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]model.PowerRecord, int64, error) {
	var viewerProfileID uint64
	viewerIsAdmin := false
	if viewer != nil {
		viewerProfileID = viewer.Profile.ID
		viewerIsAdmin = viewer.Admin
	}

	rows, totalCount, err := uc.statsRepo.GetPowerRecordRanking(ctx, targetUser.Profile.ID, viewerProfileID, viewerIsAdmin, t, label, startDate, endDate, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	result := make([]model.PowerRecord, 0, len(rows))
	for _, row := range rows {
		speed := 0.0
		if row.DurationSeconds > 0 {
			speed = row.Distance / row.DurationSeconds
		}
		result = append(result, model.PowerRecord{
			Label:          row.Label,
			TargetDuration: row.TargetDistance,
			Distance:       row.Distance,
			Duration:       time.Duration(row.DurationSeconds * float64(time.Second)),
			AveragePower:   row.Average,
			AverageSpeed:   speed,
			WorkoutID:      row.WorkoutID,
			Date:           row.WorkoutDate,
			Active:         true,
		})
	}
	return result, totalCount, nil
}

func (uc *userController) getVisibleClimbRanking(
	ctx context.Context,
	targetUser, viewer *model.User,
	t model.WorkoutType,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]model.ClimbRecord, int64, error) {
	if !t.IsDistance() {
		return nil, 0, fmt.Errorf("climb ranking is only supported for distance workout types: %s", t)
	}

	var viewerProfileID uint64
	viewerIsAdmin := false
	if viewer != nil {
		viewerProfileID = viewer.Profile.ID
		viewerIsAdmin = viewer.Admin
	}

	rows, totalCount, err := uc.statsRepo.GetClimbRanking(ctx, targetUser.Profile.ID, viewerProfileID, viewerIsAdmin, t, startDate, endDate, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	result := make([]model.ClimbRecord, 0, len(rows))
	for _, row := range rows {
		result = append(result, model.ClimbRecord{
			ElevationGain: row.Gain,
			Distance:      row.Length,
			AverageSlope:  row.AvgSlope,
			WorkoutID:     row.WorkoutID,
			Date:          row.WorkoutDate,
			StartIndex:    row.StartIdx,
			EndIndex:      row.EndIdx,
			Active:        true,
		})
	}
	return result, totalCount, nil
}

func parseDateRange(startStr, endStr string) (*time.Time, *time.Time, error) {
	const layout = "2006-01-02"
	var startDate *time.Time
	var endDate *time.Time

	if startStr != "" {
		s, err := time.Parse(layout, startStr)
		if err != nil {
			return nil, nil, err
		}
		startDate = &s
	}

	if endStr != "" {
		e, err := time.Parse(layout, endStr)
		if err != nil {
			return nil, nil, err
		}

		end := e.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
		endDate = &end
	}

	return startDate, endDate, nil
}

package controller

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/notification"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	vocab "github.com/go-ap/activitypub"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

type UserController interface {
	GetWhoami(c *echo.Context) error
	GetUserProfileByHandle(c *echo.Context) error
	SearchProfiles(c *echo.Context) error
	FollowUserByHandle(c *echo.Context) error
	UnfollowUserByHandle(c *echo.Context) error
	GetTotals(c *echo.Context) error
	GetRecords(c *echo.Context) error
	GetRecordsRanking(c *echo.Context) error
	GetClimbRecordsRanking(c *echo.Context) error
	GetUserByID(c *echo.Context) error
}

type userController struct {
	cfg          *config.Config
	db           *gorm.DB
	apProfileSvc service.ActivityPubProfileService
	actorService service.ActivityPubActorService
	logger       *slog.Logger
	notify       service.NotificationService
	followerRepo repository.Follower
	userRepo     repository.User
}

func NewUserController(injector do.Injector) UserController {
	return &userController{
		cfg:          do.MustInvoke[*config.Config](injector),
		db:           do.MustInvoke[*gorm.DB](injector),
		logger:       do.MustInvoke[*slog.Logger](injector),
		apProfileSvc: do.MustInvoke[service.ActivityPubProfileService](injector),
		actorService: do.MustInvoke[service.ActivityPubActorService](injector),
		notify:       do.MustInvoke[service.NotificationService](injector),
		followerRepo: do.MustInvoke[repository.Follower](injector),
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

	totalsQuery := model.ScopeVisibleWorkouts(
		uc.db.Table("workouts").
			Select(
				"count(*) as workouts",
				"max(workouts.type) as workout_type",
				"sum(total_duration) as duration",
				"sum(total_distance) as distance",
				"sum(coalesce(workout_stats.total_up, 0)) as up",
				"'all' as bucket",
			).
			Joins("left join workout_stats on workouts.stats_id = workout_stats.id").
			Joins("left join workout_geo_meta on workouts.id = workout_geo_meta.workout_id").
			Group("workouts.type"),
		targetUser.Profile.ID,
		viewer.Profile.ID,
	)

	totalsShow := targetUser.TotalsShow

	if totalsShow == model.WorkoutTypeAutoDetect {
		totalsShow = model.WorkoutTypeRunning
	}

	if totalsShow != "all" {
		totalsQuery = totalsQuery.Where("workouts.type = ?", totalsShow)
	}

	if startDate != nil {
		totalsQuery = totalsQuery.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		totalsQuery = totalsQuery.Where("workouts.date <= ?", *endDate)
	}
	rows, err := totalsQuery.Rows()
	defer rows.Close()

	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	totals := []model.Bucket{}
	for rows.Next() {
		var total model.Bucket
		err := uc.db.ScanRows(rows, &total)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		totals = append(totals, total)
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

	records, err := uc.getVisibleRecords(targetUser, viewer, viewer.Profile.ID, startDate, endDate)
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
		powerRecords, count, err := uc.getVisiblePowerRanking(targetUser, viewer.Profile.ID, wt, req.Label, startDate, endDate, req.PerPage, req.GetOffset())
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		totalCount = count
		recordResponses = dto.NewPowerRecordRankingResponses(powerRecords)
	} else {
		records, count, err := uc.getVisibleDistanceRanking(targetUser, viewer.Profile.ID, wt, req.Label, startDate, endDate, req.PerPage, req.GetOffset())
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

	records, totalCount, err := uc.getVisibleClimbRanking(targetUser, viewer.Profile.ID, wt, startDate, endDate, req.PerPage, req.GetOffset())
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

	records, err := u.GetAllPersonalRecords(startDate, endDate)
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
		return renderApiError(c, http.StatusNotFound, gorm.ErrRecordNotFound)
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

	summary, err := uc.buildFollowSummaryResponse(c, targetUser, following.Approved)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if targetUser != nil {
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
	username, host, err := aputil.ParseActorHandle(handle)
	if err != nil {
		return "", "", false, gorm.ErrRecordNotFound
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
	actorIRI, err := aputil.ResolveActorIRIFromWebFinger(c.Request().Context(), username, host)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, http.StatusNotFound, err
	}

	actor, err := aputil.LoadRemoteActor(c.Request().Context(), actorIRI)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, http.StatusNotFound, err
	}

	actorURL := actorIRI
	if actor != nil && actor.ID != "" {
		actorURL = actor.ID.String()
	}

	remoteProfile, err := uc.apProfileSvc.GetByActorIRI(c.Request().Context(), actorURL)
	if err != nil {
		return dto.ActivityPubProfileSummaryResponse{}, http.StatusNotFound, err
	}

	followersCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Followers))
	followingCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Following))
	postsCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Outbox))

	name := username
	if actor != nil && actor.Name.String() != "" {
		name = actor.Name.String()
	}

	memberSince := time.Time{}
	if actor != nil {
		memberSince = actor.Published
	}

	iconURL := actorIconURL(actor)
	if iconURL == "" && remoteProfile.AvatarRemoteURL != nil {
		iconURL = *remoteProfile.AvatarRemoteURL
	}

	isFollowing := false
	if viewer != nil && !viewer.IsAnonymous() {
		isFollowing, err = uc.followerRepo.IsFollowingActive(c.Request().Context(), viewer.Profile.ID, remoteProfile.ID)
		if err != nil {
			return dto.ActivityPubProfileSummaryResponse{}, http.StatusInternalServerError, err
		}
	}

	return dto.ActivityPubProfileSummaryResponse{
		ID:             0,
		Username:       username,
		Name:           name,
		Handle:         fmt.Sprintf("@%s@%s", username, host),
		ActorURL:       actorURL,
		IconURL:        iconURL,
		IsExternal:     true,
		IsOwn:          false,
		IsFollowing:    isFollowing,
		PostsCount:     postsCount,
		FollowersCount: followersCount,
		FollowingCount: followingCount,
		MemberSince:    memberSince,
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

	username, host, _, err := uc.parseHandleWithHost(c, handle)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actorIRI, err := aputil.ResolveActorIRIFromWebFinger(c.Request().Context(), username, host)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actor, err := aputil.LoadRemoteActor(c.Request().Context(), actorIRI)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	inbox := itemIRIString(actor.Inbox)
	if inbox == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("remote actor inbox not found"))
	}

	viewerActorIRI := uc.localActorIRI(c, viewer)
	if actorIRI == viewerActorIRI {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot follow yourself"))
	}

	remoteProfile, err := uc.apProfileSvc.GetByActorIRI(c.Request().Context(), actorIRI)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if _, err := uc.followerRepo.UpsertFollowingRequest(c.Request().Context(), viewer.Profile.ID, remoteProfile); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := uc.actorService.SendFollow(c.Request().Context(), &viewer.Profile, inbox, actorIRI); err != nil {
		return renderApiError(c, http.StatusBadGateway, err)
	}

	followersCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Followers))
	followingCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Following))
	postsCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Outbox))

	name := username
	if actor != nil && actor.Name.String() != "" {
		name = actor.Name.String()
	}

	memberSince := time.Time{}
	if actor != nil {
		memberSince = actor.Published
	}

	iconURL := actorIconURL(actor)

	resp := dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: dto.ActivityPubProfileSummaryResponse{
			ID:             0,
			Username:       username,
			Name:           name,
			Handle:         fmt.Sprintf("@%s@%s", username, host),
			ActorURL:       actorIRI,
			IconURL:        iconURL,
			IsExternal:     true,
			IsOwn:          false,
			IsFollowing:    true,
			PostsCount:     postsCount,
			FollowersCount: followersCount,
			FollowingCount: followingCount,
			MemberSince:    memberSince,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

func (uc *userController) unfollowRemoteUserByHandle(c *echo.Context, handle string) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if !viewer.ActivityPubEnabled() {
		return renderApiError(c, http.StatusBadRequest, errors.New("activitypub must be enabled to unfollow users"))
	}

	username, host, _, err := uc.parseHandleWithHost(c, handle)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actorIRI, err := aputil.ResolveActorIRIFromWebFinger(c.Request().Context(), username, host)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actor, err := aputil.LoadRemoteActor(c.Request().Context(), actorIRI)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	inbox := itemIRIString(actor.Inbox)
	if inbox == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("remote actor inbox not found"))
	}

	if err := uc.actorService.SendUndoFollow(c.Request().Context(), &viewer.Profile, inbox, actorIRI); err != nil {
		return renderApiError(c, http.StatusBadGateway, err)
	}

	remoteProfile, err := uc.apProfileSvc.GetByActorIRI(c.Request().Context(), actorIRI)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := uc.followerRepo.DeleteFollowing(c.Request().Context(), viewer.Profile.ID, remoteProfile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	followersCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Followers))
	followingCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Following))
	postsCount, _ := aputil.LoadCollectionTotalItems(c.Request().Context(), itemIRIString(actor.Outbox))

	name := username
	if actor != nil && actor.Name.String() != "" {
		name = actor.Name.String()
	}

	memberSince := time.Time{}
	if actor != nil {
		memberSince = actor.Published
	}

	iconURL := actorIconURL(actor)

	resp := dto.Response[dto.ActivityPubProfileSummaryResponse]{
		Results: dto.ActivityPubProfileSummaryResponse{
			ID:             0,
			Username:       username,
			Name:           name,
			Handle:         fmt.Sprintf("@%s@%s", username, host),
			ActorURL:       actorIRI,
			IconURL:        iconURL,
			IsExternal:     true,
			IsOwn:          false,
			IsFollowing:    false,
			PostsCount:     postsCount,
			FollowersCount: followersCount,
			FollowingCount: followingCount,
			MemberSince:    memberSince,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

func (uc *userController) isLocalHost(c *echo.Context, host string) bool {
	return strings.EqualFold(strings.TrimSpace(host), strings.TrimSpace(uc.localHost(c)))
}

func itemIRIString(it vocab.Item) string {
	if vocab.IsNil(it) {
		return ""
	}

	if vocab.IsIRI(it) {
		return it.GetLink().String()
	}

	var iri string
	_ = vocab.OnLink(it, func(link *vocab.Link) error {
		iri = link.Href.String()
		return nil
	})

	return iri
}

func actorIconURL(actor *vocab.Actor) string {
	if actor == nil || vocab.IsNil(actor.Icon) {
		return ""
	}

	if vocab.IsIRI(actor.Icon) {
		return actor.Icon.GetLink().String()
	}

	iconURL := itemIRIString(actor.Icon)
	if iconURL != "" {
		return iconURL
	}

	_ = vocab.OnObject(actor.Icon, func(object *vocab.Object) error {
		if object != nil && !vocab.IsNil(object.URL) {
			iconURL = itemIRIString(object.URL)
		}
		return nil
	})

	return iconURL
}

func (uc *userController) buildLocalProfileSummary(
	c *echo.Context,
	viewer, targetUser *model.User,
) (dto.ActivityPubProfileSummaryResponse, error) {
	postsQuery := model.ScopeVisibleWorkouts(
		uc.db.Model(&model.Workout{}),
		targetUser.Profile.ID,
		viewer.Profile.ID,
	)

	var postsCount int64
	if err := postsQuery.Count(&postsCount).Error; err != nil {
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
	if viewer.ID != targetUser.ID {
		isFollowing, err = uc.followerRepo.IsFollowingApproved(c.Request().Context(), viewer.Profile.ID, targetUser.Profile.ID)
		if err != nil {
			return dto.ActivityPubProfileSummaryResponse{}, err
		}
	}

	return dto.ActivityPubProfileSummaryResponse{
		ID:             targetUser.ID,
		Username:       targetUser.Profile.Username,
		Name:           targetUser.Profile.DisplayName,
		Handle:         uc.renderHandle(c, targetUser.Profile.Username),
		ActorURL:       targetActorIRI,
		IconURL:        "",
		IsExternal:     false,
		IsOwn:          viewer.ID == targetUser.ID,
		IsFollowing:    isFollowing,
		PostsCount:     postsCount,
		FollowersCount: followersCount,
		FollowingCount: followingCount,
		MemberSince:    targetUser.CreatedAt.UTC(),
	}, nil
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

	return aputil.LocalActorURL(aputil.LocalActorURLConfig{
		Host:           uc.cfg.Host,
		WebRoot:        uc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}, user.Profile.Username)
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

func (uc *userController) getVisibleRecords(targetUser, viewer *model.User, viewerProfileID uint64, startDate, endDate *time.Time) ([]*model.WorkoutPersonalRecord, error) {
	if targetUser.IsAnonymous() {
		return nil, model.ErrAnonymousUser
	}

	if viewer != nil && targetUser != nil && viewer.ID != 0 && viewer.ID == targetUser.ID {
		return targetUser.GetAllPersonalRecords(startDate, endDate)
	}

	rs := []*model.WorkoutPersonalRecord{}

	for _, w := range model.DistanceWorkoutTypes() {
		r, err := uc.getVisibleRecordForType(targetUser, viewerProfileID, w, startDate, endDate)
		if err != nil {
			return nil, err
		}

		if r != nil {
			rs = append(rs, r)
		}
	}

	return rs, nil
}

//nolint:gocyclo // queries gather several aggregates in one pass
func (uc *userController) getVisibleRecordForType(targetUser *model.User, viewerProfileID uint64, t model.WorkoutType, startDate, endDate *time.Time) (*model.WorkoutPersonalRecord, error) {
	if t == "" {
		t = model.WorkoutTypeRunning
		if targetUser != nil {
			t = targetUser.TotalsShow
		}
	}

	r := &model.WorkoutPersonalRecord{WorkoutType: t}

	mapping := map[*model.Float64Record]string{
		&r.Distance:            "max(total_distance)",
		&r.MaxSpeed:            "max(workout_stats.max_speed)",
		&r.TotalUp:             "max(workout_stats.total_up)",
		&r.AverageSpeed:        "max(workout_stats.average_speed)",
		&r.AverageSpeedNoPause: "max(workout_stats.average_speed_no_pause)",
	}

	for k, v := range mapping {
		query := model.ScopeExcludeRecordWorkouts(model.ScopeVisibleWorkouts(
			uc.db.Table("workouts").Joins("left join workout_stats on workouts.stats_id = workout_stats.id").Joins("left join workout_geo_meta on workouts.id = workout_geo_meta.workout_id"),
			targetUser.Profile.ID,
			viewerProfileID,
		)).
			Where("workouts.type = ?", t).
			Select("workouts.id as id", v+" as value", "workouts.date as date").
			Order(v + " DESC").
			Group("workouts.id").
			Limit(1)

		if startDate != nil {
			query = query.Where("workouts.date >= ?", *startDate)
		}

		if endDate != nil {
			query = query.Where("workouts.date <= ?", *endDate)
		}

		if err := query.Scan(k).Error; err != nil {
			return nil, err
		}
	}

	durationQuery := model.ScopeVisibleWorkouts(
		uc.db.Table("workouts").Joins("left join workout_geo_meta on workouts.id = workout_geo_meta.workout_id"),
		targetUser.Profile.ID,
		viewerProfileID,
	).Where("workouts.type = ?", t).
		Select("workouts.id as id", "max(total_duration) as value", "workouts.date as date").
		Order("max(total_duration) DESC").
		Group("workouts.id").
		Limit(1)

	if startDate != nil {
		durationQuery = durationQuery.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		durationQuery = durationQuery.Where("workouts.date <= ?", *endDate)
	}

	if err := durationQuery.Scan(&r.Duration).Error; err != nil {
		return nil, err
	}

	targets := model.DistanceRecordTargetsFor(t)
	if len(targets) > 0 {
		dr, derr := uc.getVisibleStoredDistanceRecords(targetUser, viewerProfileID, t, startDate, endDate)
		if derr != nil {
			return nil, derr
		}
		r.DistanceRecords = dr
	}

	powerTargets := model.PowerRecordTargetsFor(t)
	if len(powerTargets) > 0 {
		pr, perr := uc.getVisibleStoredPowerRecords(targetUser, viewerProfileID, t, startDate, endDate)
		if perr != nil {
			return nil, perr
		}
		r.PowerRecords = pr
	}

	r.Active = r.Distance.Value > 0 ||
		r.MaxSpeed.Value > 0 ||
		r.TotalUp.Value > 0 ||
		r.Duration.Value > 0 ||
		len(r.DistanceRecords) > 0 ||
		len(r.PowerRecords) > 0

	return r, nil
}

func (uc *userController) getVisibleStoredDistanceRecords(targetUser *model.User, viewerProfileID uint64, t model.WorkoutType, startDate, endDate *time.Time) ([]model.DistanceRecord, error) {
	targets := model.DistanceRecordTargetsFor(t)
	if len(targets) == 0 {
		return nil, nil
	}

	validLabels := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		validLabels[target.Label] = struct{}{}
	}

	rows := []struct {
		model.WorkoutIntervalBest
		Date time.Time
	}{}

	q := model.ScopeExcludeRecordWorkouts(model.ScopeVisibleWorkouts(
		uc.db.Table("workout_interval_records").
			Select("workout_interval_records.*, workouts.date as date").
			Joins("join workouts on workouts.id = workout_interval_records.workout_id"),
		targetUser.Profile.ID,
		viewerProfileID,
	)).Where("workouts.type = ?", t).
		Where("workout_interval_records.type = ?", model.WorkoutIntervalBestTypeSpeed)

	if startDate != nil {
		q = q.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		q = q.Where("workouts.date <= ?", *endDate)
	}

	q = q.Order("workout_interval_records.label asc, workout_interval_records.target_distance asc, workout_interval_records.duration_seconds asc, workout_interval_records.distance desc")

	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}

	best := map[string]model.DistanceRecord{}

	for _, r := range rows {
		if _, ok := validLabels[r.Label]; !ok {
			continue
		}

		candidate := model.DistanceRecord{
			Label:          r.Label,
			TargetDistance: r.TargetDistance,
			Distance:       r.Distance,
			Duration:       time.Duration(r.DurationSeconds * float64(time.Second)),
			AverageSpeed:   r.Average,
			WorkoutID:      r.WorkoutID,
			Date:           r.Date,
			StartIndex:     r.StartIndex,
			EndIndex:       r.EndIndex,
			Active:         true,
		}

		current, ok := best[candidate.Label]
		if !ok || (candidate.Duration < current.Duration || (candidate.Duration == current.Duration && candidate.Distance > current.Distance)) {
			best[candidate.Label] = candidate
		}
	}

	result := make([]model.DistanceRecord, 0, len(targets))
	for _, target := range targets {
		if rec, ok := best[target.Label]; ok {
			result = append(result, rec)
		}
	}

	return result, nil
}

func (uc *userController) getVisibleStoredPowerRecords(targetUser *model.User, viewerProfileID uint64, t model.WorkoutType, startDate, endDate *time.Time) ([]model.PowerRecord, error) {
	targets := model.PowerRecordTargetsFor(t)
	if len(targets) == 0 {
		return nil, nil
	}

	validLabels := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		validLabels[target.Label] = struct{}{}
	}

	rows := []struct {
		model.WorkoutIntervalBest
		Date time.Time
	}{}

	q := model.ScopeVisibleWorkouts(
		uc.db.Table("workout_interval_records").
			Select("workout_interval_records.*, workouts.date as date").
			Joins("join workouts on workouts.id = workout_interval_records.workout_id"),
		targetUser.Profile.ID,
		viewerProfileID,
	).Where("workouts.type = ?", t).
		Where("workout_interval_records.type = ?", model.WorkoutIntervalBestTypePower)

	if startDate != nil {
		q = q.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		q = q.Where("workouts.date <= ?", *endDate)
	}

	q = q.Order("workout_interval_records.label asc, workout_interval_records.target_distance asc, workout_interval_records.average desc, workout_interval_records.duration_seconds desc")

	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}

	best := map[string]model.PowerRecord{}

	for _, r := range rows {
		if _, ok := validLabels[r.Label]; !ok {
			continue
		}

		speed := 0.0
		if r.DurationSeconds > 0 {
			speed = r.Distance / r.DurationSeconds
		}

		candidate := model.PowerRecord{
			Label:          r.Label,
			TargetDuration: r.TargetDistance,
			Distance:       r.Distance,
			Duration:       time.Duration(r.DurationSeconds * float64(time.Second)),
			AveragePower:   r.Average,
			AverageSpeed:   speed,
			WorkoutID:      r.WorkoutID,
			Date:           r.Date,
			StartIndex:     r.StartIndex,
			EndIndex:       r.EndIndex,
			Active:         true,
		}

		current, ok := best[candidate.Label]
		if !ok || (candidate.AveragePower > current.AveragePower || (candidate.AveragePower == current.AveragePower && candidate.Duration > current.Duration)) {
			best[candidate.Label] = candidate
		}
	}

	result := make([]model.PowerRecord, 0, len(targets))
	for _, target := range targets {
		if rec, ok := best[target.Label]; ok {
			result = append(result, rec)
		}
	}

	return result, nil
}

func (uc *userController) getVisibleDistanceRanking(
	targetUser *model.User,
	viewerProfileID uint64,
	t model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]model.DistanceRecord, int64, error) {
	rows := []struct {
		model.WorkoutIntervalBest
		Date time.Time
	}{}

	base := model.ScopeExcludeRecordWorkouts(model.ScopeVisibleWorkouts(
		uc.db.Table("workout_interval_records").
			Select("workout_interval_records.*, workouts.date as date").
			Joins("join workouts on workouts.id = workout_interval_records.workout_id"),
		targetUser.Profile.ID,
		viewerProfileID,
	)).Where("workouts.type = ?", t).
		Where("workout_interval_records.type = ?", model.WorkoutIntervalBestTypeSpeed).
		Where("workout_interval_records.label = ?", label)

	if startDate != nil {
		base = base.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		base = base.Where("workouts.date <= ?", *endDate)
	}

	var totalCount int64
	if err := base.Count(&totalCount).Error; err != nil {
		return nil, 0, err
	}

	q := base
	if limit > 0 {
		q = q.Limit(limit)
	}
	if offset > 0 {
		q = q.Offset(offset)
	}

	q = q.Order("workout_interval_records.duration_seconds asc, workout_interval_records.distance desc, workouts.date asc, workout_interval_records.workout_id asc")

	if err := q.Find(&rows).Error; err != nil {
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
			Date:           row.Date,
			StartIndex:     row.StartIndex,
			EndIndex:       row.EndIndex,
			Active:         true,
		})
	}

	return result, totalCount, nil
}

func (uc *userController) getVisiblePowerRanking(
	targetUser *model.User,
	viewerProfileID uint64,
	t model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]model.PowerRecord, int64, error) {
	rows := []struct {
		model.WorkoutIntervalBest
		Date time.Time
	}{}

	base := model.ScopeVisibleWorkouts(
		uc.db.Table("workout_interval_records").
			Select("workout_interval_records.*, workouts.date as date").
			Joins("join workouts on workouts.id = workout_interval_records.workout_id"),
		targetUser.Profile.ID,
		viewerProfileID,
	).Where("workouts.type = ?", t).
		Where("workout_interval_records.type = ?", model.WorkoutIntervalBestTypePower).
		Where("workout_interval_records.label = ?", label)

	if startDate != nil {
		base = base.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		base = base.Where("workouts.date <= ?", *endDate)
	}

	var totalCount int64
	if err := base.Count(&totalCount).Error; err != nil {
		return nil, 0, err
	}

	q := base
	if limit > 0 {
		q = q.Limit(limit)
	}
	if offset > 0 {
		q = q.Offset(offset)
	}

	q = q.Order("workout_interval_records.average desc, workout_interval_records.duration_seconds desc, workouts.date asc, workout_interval_records.workout_id asc")

	if err := q.Find(&rows).Error; err != nil {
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
			Date:           row.Date,
			StartIndex:     row.StartIndex,
			EndIndex:       row.EndIndex,
			Active:         true,
		})
	}

	return result, totalCount, nil
}

func (uc *userController) getVisibleClimbRanking(targetUser *model.User, viewerProfileID uint64, t model.WorkoutType, startDate, endDate *time.Time, limit, offset int) ([]model.ClimbRecord, int64, error) {
	if !t.IsDistance() {
		return nil, 0, fmt.Errorf("climb ranking is only supported for distance workout types: %s", t)
	}

	var workouts []*model.Workout
	q := model.ScopeExcludeRecordWorkouts(model.ScopeVisibleWorkouts(
		model.PreloadWorkoutData(uc.db),
		targetUser.Profile.ID,
		viewerProfileID,
	)).Where("workouts.type = ?", t)

	if startDate != nil {
		q = q.Where("workouts.date >= ?", *startDate)
	}

	if endDate != nil {
		q = q.Where("workouts.date <= ?", *endDate)
	}

	if err := q.Find(&workouts).Error; err != nil {
		return nil, 0, err
	}

	records := make([]model.ClimbRecord, 0)
	for _, workout := range workouts {
		if workout == nil || workout.Data == nil || workout.ExcludeFromRecords() {
			continue
		}

		for _, climb := range workout.Climbs {
			if climb.Type != "climb" {
				continue
			}

			records = append(records, model.ClimbRecord{
				ElevationGain: climb.Gain,
				Distance:      climb.Length,
				AverageSlope:  climb.AvgSlope,
				WorkoutID:     workout.ID,
				Date:          workout.Date,
				StartIndex:    climb.StartIdx,
				EndIndex:      climb.EndIdx,
				Active:        true,
			})
		}
	}

	// Keep same ordering semantics as model.GetClimbRanking
	sort.SliceStable(records, func(i, j int) bool {
		a := records[i]
		b := records[j]

		if a.ElevationGain != b.ElevationGain {
			return a.ElevationGain > b.ElevationGain
		}

		if a.Distance != b.Distance {
			return a.Distance > b.Distance
		}

		if a.Date.Equal(b.Date) {
			return false
		}

		return a.Date.Before(b.Date)
	})

	totalCount := int64(len(records))
	start := offset
	if start > len(records) {
		start = len(records)
	}

	end := start + limit
	if limit <= 0 || end > len(records) {
		end = len(records)
	}

	return records[start:end], totalCount, nil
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

package controller

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/notification"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/worker"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/spf13/cast"
	"github.com/vgarvardt/gue/v6"
)

type WorkoutController interface {
	GetWorkouts(c *echo.Context) error
	GetWorkout(c *echo.Context) error
	GetWorkoutLikes(c *echo.Context) error
	GetWorkoutReplies(c *echo.Context) error
	LikeWorkout(c *echo.Context) error
	UnlikeWorkout(c *echo.Context) error
	LikeWorkoutByObject(c *echo.Context) error
	CreateReply(c *echo.Context) error
	UpdateReply(c *echo.Context) error
	DeleteReply(c *echo.Context) error
	GetWorkoutBreakdown(c *echo.Context) error
	GetWorkoutRangeStats(c *echo.Context) error
	GetWorkoutCalendar(c *echo.Context) error
	CreateWorkout(c *echo.Context) error
	PreviewWorkout(c *echo.Context) error
	GetRecentWorkouts(c *echo.Context) error
	DeleteWorkout(c *echo.Context) error
	UpdateWorkout(c *echo.Context) error
	ToggleWorkoutLock(c *echo.Context) error
	RefreshWorkout(c *echo.Context) error
	RepublishWorkout(c *echo.Context) error
	DownloadWorkout(c *echo.Context) error
	DownloadWorkoutAttachment(c *echo.Context) error
	UploadWorkoutAttachments(c *echo.Context) error
	DeleteWorkoutAttachment(c *echo.Context) error
	GetWorkoutFilterOptions(c *echo.Context) error
	DownloadWorkoutsZip(c *echo.Context) error
	AddEquipmentToWorkouts(c *echo.Context) error
}

type workoutController struct {
	apOutboxRepo         repository.APOutbox
	apStatusDeliveryRepo repository.APStatusDelivery
	apProfileService     service.ActivityPubProfileService
	cfg                  *config.Config
	client               *gue.Client
	equipmentRepo        repository.Equipment
	logger               *slog.Logger
	measurementRepo      repository.Measurement
	routeSegmentRepo     repository.RouteSegment
	statsRepo            repository.Statistics
	actorService         service.ActivityPubActorService
	apWorkoutSvc         service.ActivityPubWorkoutService
	deliverySvc          service.ActivityPubDeliveryService
	userRepo             repository.User
	workoutLikeRepo      repository.WorkoutLike
	workoutReplyRepo     repository.WorkoutReply
	workoutRepo          repository.Workout
	workoutSvc           service.WorkoutService
	notify               service.NotificationService
}

var _ WorkoutController = (*workoutController)(nil)

func NewWorkoutController(injector do.Injector) WorkoutController {
	apWorkoutSvc, _ := do.Invoke[service.ActivityPubWorkoutService](injector)
	deliverySvc, _ := do.Invoke[service.ActivityPubDeliveryService](injector)
	return &workoutController{
		apOutboxRepo:         do.MustInvoke[repository.APOutbox](injector),
		apStatusDeliveryRepo: do.MustInvoke[repository.APStatusDelivery](injector),
		apProfileService:     do.MustInvoke[service.ActivityPubProfileService](injector),
		cfg:                  do.MustInvoke[*config.Config](injector),
		client:               do.MustInvoke[*gue.Client](injector),
		equipmentRepo:        do.MustInvoke[repository.Equipment](injector),
		logger:               do.MustInvoke[*slog.Logger](injector),
		measurementRepo:      do.MustInvoke[repository.Measurement](injector),
		routeSegmentRepo:     do.MustInvoke[repository.RouteSegment](injector),
		statsRepo:            do.MustInvoke[repository.Statistics](injector),
		actorService:         do.MustInvoke[service.ActivityPubActorService](injector),
		apWorkoutSvc:         apWorkoutSvc,
		deliverySvc:          deliverySvc,
		userRepo:             do.MustInvoke[repository.User](injector),
		workoutLikeRepo:      do.MustInvoke[repository.WorkoutLike](injector),
		workoutReplyRepo:     do.MustInvoke[repository.WorkoutReply](injector),
		workoutRepo:          do.MustInvoke[repository.Workout](injector),
		workoutSvc:           do.MustInvoke[service.WorkoutService](injector),
		notify:               do.MustInvoke[service.NotificationService](injector),
	}
}

func workoutIDs(ws []*model.Workout) []uint64 {
	ids := make([]uint64, 0, len(ws))
	for _, w := range ws {
		if w == nil {
			continue
		}

		ids = append(ids, w.ID)
	}

	return ids
}

func applyPublishedFlags(results []dto.WorkoutResponse, published map[uint64]bool) {
	for i := range results {
		results[i].ActivityPubPublished = published[results[i].ID]
	}
}

func applyLikeMetadata(results []dto.WorkoutResponse, counts map[uint64]int64, liked map[uint64]bool, recentLikes map[uint64][]model.APStatusLike) {
	for i := range results {
		results[i].LikesCount = counts[results[i].ID]
		results[i].LikedByMe = liked[results[i].ID]
		if likes, ok := recentLikes[results[i].ID]; ok && len(likes) > 0 {
			items := make([]dto.WorkoutLikeResponse, 0, len(likes))
			for _, l := range likes {
				items = append(items, dto.NewWorkoutLikeResponse(&l))
			}
			results[i].RecentLikes = items
		}
	}
}

func applyReplyMetadata(results []dto.WorkoutResponse, counts map[uint64]int64) {
	for i := range results {
		results[i].RepliesCount = counts[results[i].ID]
	}
}

func (wc *workoutController) getOwnedWorkout(c *echo.Context) (*model.Workout, error) {
	id, err := cast.ToUint64E(c.Param("id"))
	if err != nil {
		return nil, err
	}

	user := currentUser(c)
	w, err := wc.workoutRepo.GetByProfileID(c.Request().Context(), user.Profile.ID, id)
	if err != nil {
		return nil, err
	}

	if w.Profile != nil {
		w.Profile.User = user
	}

	return w, nil
}

func workoutOwnerUserID(workout *model.Workout) uint64 {
	if workout == nil || workout.Profile == nil || workout.Profile.UserID == nil {
		return 0
	}

	return *workout.Profile.UserID
}

func (wc *workoutController) canReadWorkout(c *echo.Context, requester *model.User, workout *model.Workout) (bool, error) {
	if workout == nil {
		return false, nil
	}
	return wc.workoutRepo.CanRead(c.Request().Context(), requester, workout.ID)
}

func (wc *workoutController) getReadableWorkout(c *echo.Context, withDetails bool) (*model.Workout, error) {
	rawID := strings.TrimSpace(c.Param("id"))
	viewer := currentUser(c)
	ctx := c.Request().Context()

	var workout *model.Workout
	if uid, uErr := uuid.Parse(rawID); uErr == nil {
		var err error
		workout, err = wc.workoutRepo.GetByPublicUUIDForRead(ctx, uid, withDetails)
		if err != nil {
			return nil, err
		}
	} else {
		// Prevent sequential numeric ID enumeration on public/anonymous requests.
		if viewer == nil || viewer.IsAnonymous() {
			return nil, repository.ErrNotFound
		}
		id, err := cast.ToUint64E(rawID)
		if err != nil {
			return nil, err
		}
		workout, err = wc.workoutRepo.GetByIDForRead(ctx, id, withDetails)
		if err != nil {
			return nil, err
		}
	}

	allowed, err := wc.canReadWorkout(c, viewer, workout)
	if err != nil {
		return nil, err
	}

	if !allowed {
		return nil, repository.ErrNotFound
	}

	return workout, nil
}

// GetWorkouts returns a paginated list of workouts for the current user
// @Summary      List workouts
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        page      query     int    false "Page"
// @Param        per_page  query     int    false "Per page"
// @Produce      json
// @Success      200  {object}  dto.PaginatedResponse[dto.WorkoutResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts [get]
func (wc *workoutController) GetWorkouts(c *echo.Context) error {
	user := currentUser(c)

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	filters, err := bindWorkoutFilters(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	totalCount, err := wc.workoutRepo.CountByProfileAndFilters(ctx, user.Profile.ID, filters)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	workouts, err := wc.workoutRepo.ListByProfileAndFilters(ctx, user.Profile.ID, filters, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	audiences, _ := wc.workoutRepo.AudienceMap(ctx, user, workouts)
	results := dto.NewWorkoutsResponse(workouts)
	for i := range workouts {
		aud := model.WorkoutVisibilityPublic
		if audiences != nil {
			if a, ok := audiences[workouts[i].ID]; ok {
				aud = a
			}
		}
		dto.RedactWorkoutResponse(&results[i], workouts[i].EffectiveMetricPreferences(), aud)
	}
	published, err := wc.apOutboxRepo.PublishedMap(c.Request().Context(), user.ID, workoutIDs(workouts))
	if err == nil {
		applyPublishedFlags(results, published)
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts))
	if err == nil {
		liked, likedErr := wc.workoutLikeRepo.LikedMapByProfile(c.Request().Context(), workoutIDs(workouts), user.Profile.ID)
		recentLikes, _ := wc.workoutLikeRepo.RecentLikesMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts), 3)
		if likedErr == nil {
			applyLikeMetadata(results, counts, liked, recentLikes)
		}
	}

	replyCounts, err := wc.workoutReplyRepo.CountMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts))
	if err == nil {
		applyReplyMetadata(results, replyCounts)
	}

	resp := dto.PaginatedResponse[dto.WorkoutResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetWorkout returns a single workout for the current user
// @Summary      Get workout by ID
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path      int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.WorkoutDetailResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id} [get]
func (wc *workoutController) GetWorkout(c *echo.Context) error {
	workout, err := wc.getReadableWorkout(c, true)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	ctx := c.Request().Context()
	records, err := wc.statsRepo.GetIntervalRecordsWithRank(ctx, workout.ProfileID, workout.ID, workout.Type, string(model.WorkoutIntervalBestTypeSpeed))
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	powerRecords, err := wc.statsRepo.GetIntervalRecordsWithRank(ctx, workout.ProfileID, workout.ID, workout.Type, string(model.WorkoutIntervalBestTypePower))
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	user := currentUser(c)
	if len(workout.RouteSegmentMatches) > 0 {
		visibleMatches := make([]*model.RouteSegmentMatch, 0, len(workout.RouteSegmentMatches))
		for _, m := range workout.RouteSegmentMatches {
			if m != nil && m.RouteSegment != nil {
				canRead, _ := wc.routeSegmentRepo.CanRead(ctx, user, m.RouteSegment.ID)
				if canRead {
					visibleMatches = append(visibleMatches, m)
				}
			}
		}
		workout.RouteSegmentMatches = visibleMatches
	}

	var zm dto.UserZoneMetrics
	if ownerID := workoutOwnerUserID(workout); ownerID != 0 {
		if snap, snapErr := wc.measurementRepo.LatestValuesAt(ctx, ownerID, workout.Date); snapErr == nil {
			zm.MaxHR = snap.MaxHeartRate
			zm.RestHR = snap.RestingHeartRate
			zm.FTP = snap.FTP
		}
	}

	result := dto.NewWorkoutDetailResponse(workout, records, powerRecords, zm)
	audiences, _ := wc.workoutRepo.AudienceMap(ctx, user, []*model.Workout{workout})
	audience := model.WorkoutVisibilityPublic
	if a, ok := audiences[workout.ID]; ok {
		audience = a
	}
	dto.RedactWorkoutDetailResponse(&result, workout.EffectiveMetricPreferences(), audience)
	ownerUserID := workoutOwnerUserID(workout)
	published, err := wc.apOutboxRepo.PublishedMap(c.Request().Context(), ownerUserID, []uint64{workout.ID})
	if err == nil {
		result.ActivityPubPublished = published[workout.ID]
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(c.Request().Context(), []uint64{workout.ID})
	if err == nil {
		result.LikesCount = counts[workout.ID]
	}

	liked, err := wc.workoutLikeRepo.LikedMapByProfile(c.Request().Context(), []uint64{workout.ID}, currentUser(c).Profile.ID)
	if err == nil {
		result.LikedByMe = liked[workout.ID]
	}

	replyCount, err := wc.workoutReplyRepo.CountByWorkoutID(c.Request().Context(), workout.ID)
	if err == nil {
		result.RepliesCount = replyCount
	}

	resp := dto.Response[dto.WorkoutDetailResponse]{
		Results: result,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetWorkoutLikes returns all likes for a workout
// @Summary      Get workout likes
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path      int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutLikeResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/likes [get]
func (wc *workoutController) GetWorkoutLikes(c *echo.Context) error {
	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	likes, err := wc.workoutLikeRepo.ListByWorkoutID(c.Request().Context(), workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.WorkoutLikeResponse, 0, len(likes))
	for i := range likes {
		likeResponse := dto.NewWorkoutLikeResponse(&likes[i])
		if likes[i].Profile != nil && likes[i].Profile.UserID == nil {
			if actorIRI := strings.TrimSpace(likes[i].Profile.ActorURL()); actorIRI != "" {
				profile, err := wc.apProfileService.GetByActorIRI(c.Request().Context(), actorIRI)
				if err == nil && profile != nil {
					if name := strings.TrimSpace(profile.DisplayName); name != "" {
						likeResponse.ActorName = &name
					}
					if profile.AvatarRemoteURL != nil && strings.TrimSpace(*profile.AvatarRemoteURL) != "" {
						avatarURL := strings.TrimSpace(*profile.AvatarRemoteURL)
						likeResponse.AvatarURL = &avatarURL
					}
				}
			}
		}

		results = append(results, likeResponse)
	}

	resp := dto.Response[[]dto.WorkoutLikeResponse]{
		Results: results,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetWorkoutReplies returns paginated replies/comments for a workout
// @Summary      Get workout replies
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id        path      int  true  "Workout ID"
// @Param        page      query     int  false "Page"
// @Param        per_page  query     int  false "Per page"
// @Produce      json
// @Success      200  {object}  dto.PaginatedResponse[dto.WorkoutReplyResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/replies [get]
func (wc *workoutController) GetWorkoutReplies(c *echo.Context) error {
	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	var pagination dto.PaginationParams
	if err := c.Bind(&pagination); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	pagination.SetDefaults()

	totalCount, err := wc.workoutReplyRepo.CountByWorkoutID(c.Request().Context(), workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	replies, err := wc.workoutReplyRepo.ListByWorkoutID(c.Request().Context(), workout.ID, pagination.PerPage, pagination.GetOffset())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.WorkoutReplyResponse, 0, len(replies))
	for i := range replies {
		replyResponse := dto.NewWorkoutReplyResponse(&replies[i])
		if replies[i].Profile != nil && replies[i].Profile.UserID == nil {
			if actorIRI := strings.TrimSpace(replies[i].Profile.ActorURL()); actorIRI != "" {
				profile, err := wc.apProfileService.GetByActorIRI(c.Request().Context(), actorIRI)
				if err == nil && profile != nil {
					if replyResponse.ActorName == nil {
						if name := strings.TrimSpace(profile.DisplayName); name != "" {
							replyResponse.ActorName = &name
						}
					}
					if profile.AvatarRemoteURL != nil && strings.TrimSpace(*profile.AvatarRemoteURL) != "" {
						avatarURL := strings.TrimSpace(*profile.AvatarRemoteURL)
						replyResponse.AvatarURL = &avatarURL
					}
				}
			}
		}

		results = append(results, replyResponse)
	}

	resp := dto.PaginatedResponse[dto.WorkoutReplyResponse]{
		Results:    results,
		Page:       pagination.Page,
		PerPage:    pagination.PerPage,
		TotalPages: pagination.CalculateTotalPages(totalCount),
		TotalCount: totalCount,
	}

	return c.JSON(http.StatusOK, resp)
}

// LikeWorkout likes a local workout by ID
// @Summary      Like workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/like [post]
func (wc *workoutController) LikeWorkout(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if workout.ProfileID == viewer.Profile.ID {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot like your own workout"))
	}

	if err := wc.workoutLikeRepo.LikeByProfile(c.Request().Context(), workout.ID, viewer.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if ownerID := workoutOwnerUserID(workout); ownerID != 0 && ownerID != viewer.ID {
		if owner, err := wc.userRepo.GetByID(c.Request().Context(), ownerID); err == nil {
			_ = wc.notify.Send(c.Request().Context(), owner, notification.NewWorkoutLike(viewer.Profile.DisplayName, workout.ID))
		}
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(c.Request().Context(), []uint64{workout.ID})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]any]{
		Results: map[string]any{
			"workout_id":  workout.ID,
			"likes_count": counts[workout.ID],
			"liked":       true,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

func (wc *workoutController) UnlikeWorkout(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	ctx := c.Request().Context()
	likeActivityID, err := wc.workoutLikeRepo.UnlikeByProfile(ctx, workout.ID, viewer.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if workout.IsRemote && workout.Profile != nil && workout.Profile.InboxURL != nil && viewer.ActivityPubEnabled() && wc.deliverySvc != nil {
		oc := activitypub.OriginConfig{Host: wc.cfg.Host, WebRoot: wc.cfg.WebRoot, FallbackHost: c.Request().Host, FallbackScheme: "https"}
		actorIRI := oc.LocalActorIRI(viewer.Profile.Username)
		undoDoc := activitypub.NewUndoLikeActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			likeActivityID,
			workout.RemoteURL,
		)
		if raw, mErr := json.Marshal(undoDoc); mErr == nil {
			pid := workout.Profile.ID
			_ = wc.deliverySvc.EnqueueDirectActivity(ctx, viewer, &pid, *workout.Profile.InboxURL, raw)
		}
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(ctx, []uint64{workout.ID})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{
			"workout_id":  workout.ID,
			"likes_count": counts[workout.ID],
			"liked":       false,
		},
	})
}

// LikeWorkoutByObject likes an ActivityPub workout object by object IRI
// @Summary      Like ActivityPub workout object
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/like [post]
func (wc *workoutController) LikeWorkoutByObject(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	var params dto.LikeByObjectRequest
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	params.ObjectID = strings.TrimSpace(params.ObjectID)

	localWorkoutID, localErr := wc.apOutboxRepo.ResolveWorkoutIDByObjectOrActivityID(c.Request().Context(), 0, params.ObjectID)
	if localErr == nil {
		results, status, err := wc.likeLocalWorkout(c, viewer, localWorkoutID)
		if err != nil {
			return renderApiError(c, status, err)
		}

		resp := dto.Response[map[string]any]{
			Results: results,
		}

		return c.JSON(status, resp)
	}

	if !errors.Is(localErr, repository.ErrNotFound) {
		return renderApiError(c, http.StatusInternalServerError, localErr)
	}

	if !viewer.ActivityPubEnabled() {
		return renderApiError(c, http.StatusBadRequest, errors.New("activitypub must be enabled to like remote workouts"))
	}

	actorIRI, inbox, err := wc.resolveObjectActorAndInbox(c.Request().Context(), params.ObjectID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	viewerActorIRI := wc.localActorIRI(c, viewer)
	if actorIRI == viewerActorIRI {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot like your own workout"))
	}

	if err := wc.actorService.SendLike(c.Request().Context(), &viewer.Profile, inbox, params.ObjectID); err != nil {
		return renderApiError(c, http.StatusBadGateway, err)
	}

	resp := dto.Response[map[string]any]{
		Results: map[string]any{
			"object_id": params.ObjectID,
			"liked":     true,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

func (wc *workoutController) likeLocalWorkout(c *echo.Context, viewer *model.User, localWorkoutID uint64) (map[string]any, int, error) {
	workout, err := wc.workoutRepo.GetByIDForRead(c.Request().Context(), localWorkoutID, false)
	if err != nil {
		return nil, http.StatusNotFound, err
	}

	allowed, err := wc.canReadWorkout(c, viewer, workout)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}

	if !allowed {
		return nil, http.StatusNotFound, repository.ErrNotFound
	}

	if workoutOwnerUserID(workout) == viewer.ID {
		return nil, http.StatusBadRequest, errors.New("cannot like your own workout")
	}

	if err := wc.workoutLikeRepo.LikeByProfile(c.Request().Context(), localWorkoutID, viewer.Profile.ID); err != nil {
		return nil, http.StatusInternalServerError, err
	}

	if ownerID := workoutOwnerUserID(workout); ownerID != 0 && ownerID != viewer.ID {
		if owner, err := wc.userRepo.GetByID(c.Request().Context(), ownerID); err == nil {
			_ = wc.notify.Send(c.Request().Context(), owner, notification.NewWorkoutLike(viewer.Profile.DisplayName, workout.ID))
		}
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(c.Request().Context(), []uint64{localWorkoutID})
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}

	return map[string]any{
		"workout_id":  localWorkoutID,
		"likes_count": counts[localWorkoutID],
		"liked":       true,
	}, http.StatusOK, nil
}

// CreateReply creates a reply/comment on a workout
// @Summary      Create a reply on a workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        id   path  int  true  "Workout ID"
// @Param        payload body  object{content=string}  true  "Reply content"
// @Success      201  {object}  dto.Response[dto.WorkoutReplyResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/replies [post]
func (wc *workoutController) CreateReply(c *echo.Context) error {
	viewer := currentUser(c)

	workout, err := wc.getReadableWorkout(c, false)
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
	params.Content = strings.TrimSpace(params.Content)

	reply, err := wc.workoutReplyRepo.CreateLocalReply(c.Request().Context(), workout.ID, viewer.Profile.ID, params.Content)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	reply.Profile = &viewer.Profile
	reply.Profile.User = viewer

	if err := worker.PublishReplyToActivityPub(c.Request().Context(), wc.client, wc.cfg, wc.apOutboxRepo, wc.apStatusDeliveryRepo, viewer, workout, reply); err != nil {
		wc.logger.Warn("Failed to publish workout reply to ActivityPub", "reply_id", reply.ID, "error", err)
	}

	if ownerID := workoutOwnerUserID(workout); ownerID != 0 && ownerID != viewer.ID {
		if owner, err := wc.userRepo.GetByID(c.Request().Context(), ownerID); err == nil {
			_ = wc.notify.Send(c.Request().Context(), owner, notification.NewWorkoutReply(viewer.Profile.DisplayName, workout.ID))
		}
	}

	replyResponse := dto.NewWorkoutReplyResponse(reply)

	resp := dto.Response[dto.WorkoutReplyResponse]{
		Results: replyResponse,
	}

	return c.JSON(http.StatusCreated, resp)
}

func (wc *workoutController) UpdateReply(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	replyID, err := cast.ToUint64E(c.Param("replyId"))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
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

	ctx := c.Request().Context()
	reply, err := wc.workoutReplyRepo.UpdateReplyByID(ctx, replyID, viewer.Profile.ID, content)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	reply.Profile = &viewer.Profile
	reply.Profile.User = viewer

	return c.JSON(http.StatusOK, dto.Response[dto.WorkoutReplyResponse]{
		Results: dto.NewWorkoutReplyResponse(reply),
	})
}

//nolint:gocyclo // handles reply ownership checks and remote ActivityPub tombstone delivery
func (wc *workoutController) DeleteReply(c *echo.Context) error {
	viewer := currentUser(c)
	if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	replyID, err := cast.ToUint64E(c.Param("replyId"))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	reply, err := wc.workoutReplyRepo.GetByID(ctx, replyID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if reply.StatusType != model.APStatusTypeReply || reply.WorkoutID == nil || *reply.WorkoutID != workout.ID {
		return renderApiError(c, http.StatusNotFound, repository.ErrNotFound)
	}

	if (reply.ProfileID == nil || *reply.ProfileID != viewer.Profile.ID) && workout.ProfileID != viewer.Profile.ID && !viewer.Admin {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if err := wc.workoutReplyRepo.SoftDeleteReplyByID(ctx, replyID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if workout.IsRemote && workout.Profile != nil && workout.Profile.InboxURL != nil && viewer.ActivityPubEnabled() && wc.deliverySvc != nil {
		oc := activitypub.OriginConfig{Host: wc.cfg.Host, WebRoot: wc.cfg.WebRoot, FallbackHost: c.Request().Host, FallbackScheme: "https"}
		actorIRI := oc.LocalActorIRI(viewer.Profile.Username)
		delDoc := activitypub.NewDeleteTombstoneActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			reply.ObjectID,
			[]string{"https://www.w3.org/ns/activitystreams#Public", workout.Profile.ActorURL()},
			nil,
		)
		if raw, mErr := json.Marshal(delDoc); mErr == nil {
			pid := workout.Profile.ID
			_ = wc.deliverySvc.EnqueueDirectActivity(ctx, viewer, &pid, *workout.Profile.InboxURL, raw)
		}
	}

	return c.NoContent(http.StatusNoContent)
}

// GetWorkoutBreakdown returns breakdown table data or laps for a workout
// @Summary      Get workout breakdown
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id     path   int     true  "Workout ID"
// @Param        unit   query  string  false "Unit"
// @Param        count  query  number  false "Count"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.WorkoutBreakdownResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/breakdown [get]
func (wc *workoutController) GetWorkoutBreakdown(c *echo.Context) error {
	requester := currentUser(c)

	params := dto.WorkoutBreakdownRequest{
		Count: 1.0,
		Mode:  "auto",
	}

	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if params.Count <= 0 {
		params.Count = 1.0
	}

	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	resp := dto.Response[dto.WorkoutBreakdownResponse]{}

	preferLaps := (params.Mode == "" || params.Mode == "auto" || params.Mode == "laps") && len(workout.Laps) > 1

	ctx := c.Request().Context()
	audiences, _ := wc.workoutRepo.AudienceMap(ctx, requester, []*model.Workout{workout})
	audience := model.WorkoutVisibilityPublic
	if a, ok := audiences[workout.ID]; ok {
		audience = a
	}

	if preferLaps {
		items := dto.NewWorkoutBreakdownItemsFromLaps(workout.Laps, workout.Records)
		dto.RedactBreakdownItems(items, workout.EffectiveMetricPreferences(), audience)
		resp.Results = dto.WorkoutBreakdownResponse{
			Mode:  "laps",
			Items: items,
		}

		return c.JSON(http.StatusOK, resp)
	}

	if len(workout.Records) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("workout has no records"))
	}

	breakdown, err := workout.StatisticsPer(params.Count, requester.PreferredUnits.Distance())
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	items := dto.NewWorkoutBreakdownItemsFromUnit(breakdown.Items, params.Count)
	dto.RedactBreakdownItems(items, workout.EffectiveMetricPreferences(), audience)
	resp.Results = dto.WorkoutBreakdownResponse{
		Mode:  "unit",
		Items: items,
	}

	return c.JSON(http.StatusOK, resp)
}

// GetWorkoutRangeStats returns aggregate statistics for a selection of map points
// @Summary      Get workout range statistics
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id           path   int  true  "Workout ID"
// @Param        start_index  query  int  false "Start point index (inclusive)"
// @Param        end_index    query  int  false "End point index (inclusive)"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.WorkoutRangeStatsResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/stats-range [get]
func (wc *workoutController) GetWorkoutRangeStats(c *echo.Context) error {
	var params dto.WorkoutRangeStatsRequest
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if len(workout.Records) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("workout has no records"))
	}

	points := workout.Records
	startIdx := 0
	endIdx := len(points) - 1

	if params.StartIndex != nil {
		startIdx = *params.StartIndex
	}

	if params.EndIndex != nil {
		endIdx = *params.EndIndex
	}

	if startIdx < 0 || endIdx >= len(points) || startIdx > endIdx {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid range"))
	}

	stats, ok := model.StatsForRange(workout.Records, startIdx, endIdx)
	if !ok {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid range"))
	}

	audiences, _ := wc.workoutRepo.AudienceMap(c.Request().Context(), currentUser(c), []*model.Workout{workout})
	audience := model.WorkoutVisibilityPublic
	if a, ok := audiences[workout.ID]; ok {
		audience = a
	}
	dto.RedactRangeStats(&stats, workout.EffectiveMetricPreferences(), audience)

	resp := dto.Response[dto.WorkoutRangeStatsResponse]{
		Results: dto.NewWorkoutRangeStatsResponse(stats, startIdx, endIdx),
	}

	return c.JSON(http.StatusOK, resp)
}

// GetWorkoutCalendar returns calendar events of workouts for the current user
// @Summary      Get workout calendar events
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.CalendarEventResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/calendar [get]
//
//nolint:gocyclo // resolves optional handle, timezone, date range, and formats calendar events
func (wc *workoutController) GetWorkoutCalendar(c *echo.Context) error {
	viewer := currentUser(c)
	targetUser := viewer
	if handle := strings.TrimSpace(c.QueryParam("handle")); handle != "" {
		var err error
		host := wc.cfg.Host
		if host == "" {
			host = c.Request().Host
		}
		targetUser, err = wc.userRepo.GetByHandle(c.Request().Context(), handle, host)
		if err != nil {
			return renderApiError(c, http.StatusNotFound, err)
		}
	} else if viewer == nil || viewer.IsAnonymous() {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	var params dto.CalendarQueryParams
	if err := c.Bind(&params); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	tz := time.UTC
	if params.TimeZone != nil {
		location, err := time.LoadLocation(*params.TimeZone)
		if err == nil {
			tz = location
		}
	}

	const calTS = "2006-01-02T15:04:05"
	start := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	if params.Start != nil {
		if parsed, err := time.ParseInLocation(calTS, *params.Start, tz); err == nil {
			start = parsed
		}
	}
	if params.End != nil {
		if parsed, err := time.ParseInLocation(calTS, *params.End, tz); err == nil {
			end = parsed
		}
	}

	workouts, err := wc.workoutRepo.ListCalendar(c.Request().Context(), targetUser.Profile.ID, viewer.Profile.ID, viewer.Admin, start, end)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	events := make([]dto.CalendarEventResponse, len(workouts))
	for i, w := range workouts {
		title := w.Name
		if title == "" {
			title = string(w.Type)
		}

		if w.TotalDistance > 0 {
			title += " - " + formatDistance(w.TotalDistance)
		}
		if w.TotalDuration.Seconds() > 0 {
			title += " " + formatDuration(int64(w.TotalDuration.Seconds()))
		}

		events[i] = dto.CalendarEventResponse{
			Title: title,
			Start: w.GetDate().In(tz),
			End:   w.GetEnd().In(tz),
			URL:   "/workouts/" + w.PublicUUID.String(),
		}
	}

	resp := dto.Response[[]dto.CalendarEventResponse]{
		Results: events,
	}

	return c.JSON(http.StatusOK, resp)
}

func (wc *workoutController) localActorIRI(c *echo.Context, user *model.User) string {
	if user == nil {
		return ""
	}

	return activitypub.OriginConfig{
		Host:           wc.cfg.Host,
		WebRoot:        wc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}.LocalActorIRI(user.Profile.Username)
}

func (wc *workoutController) resolveObjectActorAndInbox(ctx context.Context, objectID string) (string, string, error) {
	if wc.apProfileService == nil {
		return "", "", errors.New("activitypub profile service unavailable")
	}
	client := activitypub.NewHTTPClient(wc.cfg != nil && wc.cfg.ActivityPubAllowPrivateIPs, "Aepyornis/1.0")
	raw, _, _, err := client.GetJSON(ctx, objectID, "", 1<<20, nil)
	if err != nil {
		return "", "", err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", "", err
	}
	actorIRI := ""
	if v, ok := doc["attributedTo"].(string); ok {
		actorIRI = strings.TrimSpace(v)
	}
	if actorIRI == "" {
		return "", "", errors.New("object has no attributedTo actor")
	}
	prof, err := wc.apProfileService.GetByActorIRI(ctx, actorIRI)
	if err != nil || prof == nil || prof.InboxURL == nil || strings.TrimSpace(*prof.InboxURL) == "" {
		return "", "", errors.New("could not resolve remote actor inbox")
	}
	return actorIRI, strings.TrimSpace(*prof.InboxURL), nil
}

// CreateWorkout creates a new workout (file upload or manual entry)
// @Summary      Create workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       multipart/form-data
// @Accept       json
// @Produce      json
// @Param        file        formData  file   false "Workout file(s)"
// @Param        notes       formData  string false "Notes"
// @Param        type        formData  string false "Workout type"
// @Param        visibility  formData  string false "Visibility (public, followers, private)"
// @Param        name        formData  string false "Workout name"
// @Success      201  {object}  dto.Response[dto.WorkoutResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts [post]
func (wc *workoutController) CreateWorkout(c *echo.Context) error {
	user := currentUser(c)

	if c.Request().Header.Get(echo.HeaderContentType) != "" &&
		strings.HasPrefix(c.Request().Header.Get(echo.HeaderContentType), echo.MIMEMultipartForm) {
		return wc.createWorkoutFromFile(c, user)
	}

	return wc.createWorkoutManual(c, user)
}

// PreviewWorkout godoc
// @Summary      Preview workout file(s)
// @Description  Parses uploaded workout file(s) in memory and returns metadata, stats, and downsampled route coordinates without persisting anything.
// @Tags         workouts
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file   true  "Workout file(s)"
// @Param        type  formData  string false "Workout type override"
// @Success      200   {object}  dto.Response[[]dto.WorkoutPreviewResponse]
// @Failure      400   {object}  dto.Response[string]
// @Router       /workouts/preview [post]
func (wc *workoutController) PreviewWorkout(c *echo.Context) error {
	user := currentUser(c)
	form, err := c.MultipartForm()
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	files := form.File["file"]
	if len(files) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("no file uploaded"))
	}

	workoutType := model.WorkoutType(multipartFormValue(form, c, "type"))
	if workoutType == "" {
		workoutType = model.WorkoutTypeAutoDetect
	}

	user.Profile.User = user
	previews := make([]dto.WorkoutPreviewResponse, 0, len(files))
	seenDates := make(map[int64]dto.WorkoutPreviewResponse, len(files))
	errList := []error{}

	for _, file := range files {
		content, parseErr := uploadedFile(file)
		if parseErr != nil {
			errList = append(errList, parseErr)
			continue
		}

		ws, parseErr := model.NewWorkout(&user.Profile, workoutType, "", file.Filename, content)
		if parseErr != nil {
			errList = append(errList, parseErr)
			continue
		}

		for _, w := range ws {
			if w == nil {
				continue
			}
			preview := dto.NewWorkoutPreviewResponse(w, file.Filename)
			wc.markPreviewDuplicate(c.Request().Context(), user.Profile.ID, w.Date, &preview, seenDates)
			previews = append(previews, preview)
		}
	}

	resp := dto.Response[[]dto.WorkoutPreviewResponse]{
		Results: previews,
	}
	if len(errList) > 0 {
		resp.AddContextError(c.Request().Context(), errList...)
	}

	if len(previews) == 0 && len(errList) > 0 {
		return c.JSON(http.StatusBadRequest, resp)
	}

	return c.JSON(http.StatusOK, resp)
}

func (wc *workoutController) markPreviewDuplicate(
	ctx context.Context,
	profileID uint64,
	date time.Time,
	preview *dto.WorkoutPreviewResponse,
	seenDates map[int64]dto.WorkoutPreviewResponse,
) {
	if date.IsZero() {
		return
	}

	existing, dbErr := wc.workoutRepo.GetByProfileAndDate(ctx, profileID, date)
	if dbErr == nil && existing != nil {
		preview.IsDuplicate = true
		preview.ExistingWorkoutID = existing.ID
		if existing.PublicUUID != uuid.Nil {
			preview.ExistingWorkoutUUID = existing.PublicUUID.String()
		}
		preview.ExistingWorkoutName = existing.Name
		return
	}

	if dbErr != nil && !errors.Is(dbErr, repository.ErrNotFound) {
		wc.logger.Warn("Failed to check duplicate workout during preview", "profile_id", profileID, "date", date, "error", dbErr)
		return
	}

	dateKey := date.UTC().UnixNano()
	if first, seen := seenDates[dateKey]; seen {
		preview.IsDuplicate = true
		preview.ExistingWorkoutName = first.Name
		return
	}

	seenDates[dateKey] = *preview
}

func (wc *workoutController) createWorkoutFromFile(c *echo.Context, user *model.User) error { //nolint:gocyclo
	form, err := c.MultipartForm()
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	files := form.File["file"]
	if len(files) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("no file uploaded"))
	}

	notes := multipartFormValue(form, c, "notes")
	workoutType := model.WorkoutType(multipartFormValue(form, c, "type"))
	if workoutType == "" {
		workoutType = model.WorkoutTypeAutoDetect
	}
	visibilityRaw := multipartFormValue(form, c, "visibility")
	hasVisibility := hasMultipartFormValue(form, c, "visibility")

	names := form.Value["name"]
	if len(names) == 0 {
		names = form.Value["names"]
	}

	createdWorkouts := []dto.WorkoutResponse{}
	errList := []error{}

	for i, file := range files {
		content, parseErr := uploadedFile(file)
		if parseErr != nil {
			errList = append(errList, parseErr)
			continue
		}

		user.Profile.User = user
		ws, addErr := wc.workoutSvc.AddWorkoutsFromFile(c.Request().Context(), &user.Profile, workoutType, notes, file.Filename, content)
		if len(addErr) > 0 {
			for _, e := range addErr {
				errList = append(errList, e)
			}
			continue
		}

		var customName string
		if i < len(names) {
			customName = strings.TrimSpace(names[i])
		}
		if customName == "" && len(names) == 1 && len(files) == 1 {
			customName = strings.TrimSpace(names[0])
		}

		for _, w := range ws {
			needsSave := false
			if customName != "" {
				w.Name = customName
				needsSave = true
			}
			if hasVisibility {
				if visibilityRaw == "private" {
					w.Visibility = model.WorkoutVisibilityPrivate
					needsSave = true
				} else if vis := model.WorkoutVisibility(visibilityRaw); vis.IsValid() {
					w.Visibility = vis
					needsSave = true
				}
			}
			if needsSave {
				_ = wc.workoutRepo.Save(c.Request().Context(), w)
			}
			createdWorkouts = append(createdWorkouts, dto.NewWorkoutResponse(w))

			if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), wc.client, w.ID); err != nil {
				wc.logger.Error("Failed to enqueue workout update", "workout_id", w.ID, "error", err)
			}
		}
	}

	resp := dto.Response[[]dto.WorkoutResponse]{
		Results: createdWorkouts,
	}

	if len(errList) > 0 {
		resp.AddContextError(c.Request().Context(), errList...)

		for _, err := range errList {
			if code := apiErrorCode(err); code != "" {
				resp.ErrorCodes = append(resp.ErrorCodes, code)
			}
		}
	}

	statusCode := http.StatusCreated
	if len(createdWorkouts) == 0 && len(errList) > 0 {
		statusCode = http.StatusBadRequest

		allDuplicates := true
		for _, err := range errList {
			if !errors.Is(err, model.ErrWorkoutAlreadyExists) {
				allDuplicates = false
				break
			}
		}

		if allDuplicates {
			statusCode = http.StatusConflict
		}
	}

	return c.JSON(statusCode, resp)
}

func (wc *workoutController) createWorkoutManual(c *echo.Context, user *model.User) error {
	d := &dto.ManualWorkout{Units: &user.PreferredUnits}
	if err := c.Bind(d); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	workout := &model.Workout{}
	if err := d.Update(workout); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if d.Visibility == nil {
		workout.Visibility = user.EffectiveDefaultWorkoutVisibility()
	}
	if d.StoreOriginalFile == nil {
		workout.StoreOriginalFile = user.StoreOriginalFile
	}
	if len(d.MetricPreferences) == 0 {
		workout.MetricPreferences = user.EffectiveDefaultMetricPreferences()
	}

	workout.Profile = &user.Profile
	workout.ProfileID = user.Profile.ID
	workout.Creator = "web-interface"

	equipment, err := wc.equipmentRepo.GetByProfileIDs(c.Request().Context(), user.Profile.ID, d.EquipmentIDs)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	if err := wc.workoutRepo.Save(ctx, workout); err != nil {
		if errors.Is(err, model.ErrWorkoutAlreadyExists) {
			return renderApiError(c, http.StatusConflict, err)
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	eqIDs := make([]uint64, 0, len(equipment))
	for _, eq := range equipment {
		eqIDs = append(eqIDs, eq.ID)
	}
	if err := wc.workoutRepo.ReplaceEquipment(ctx, workout.ID, eqIDs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	workout, err = wc.workoutRepo.GetDetailsByID(ctx, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), wc.client, workout.ID); err != nil {
		wc.logger.Error("Failed to enqueue workout update", "workout_id", workout.ID, "error", err)
	}

	result := dto.NewWorkoutResponse(workout)
	resp := dto.Response[dto.WorkoutResponse]{
		Results: result,
	}

	return c.JSON(http.StatusCreated, resp)
}

// GetRecentWorkouts returns recent workouts from all users
// @Summary      List recent workouts
// @Tags         workouts
// @Produce      json
// @Param        limit   query  int     false "Limit"
// @Param        offset  query  int     false "Offset"
// @Param        scope   query  string  false "Feed scope (following|global)"
// @Success      200  {object}  dto.Response[[]dto.WorkoutResponse]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/recent [get]
//

//nolint:gocyclo // feed assembly handles handle lookup, scope filtering, and metadata hydration
func (wc *workoutController) GetRecentWorkouts(c *echo.Context) error {
	requester := currentUser(c)

	var req dto.RecentWorkoutsRequest
	req.Limit = 20
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 20
	}
	if req.Offset < 0 {
		req.Offset = 0
	}
	limit := req.Limit
	offset := req.Offset
	handle := strings.TrimSpace(req.Handle)

	ctx := c.Request().Context()
	var workouts []*model.Workout
	var err error
	if handle != "" {
		host := wc.cfg.Host
		if host == "" {
			host = c.Request().Host
		}
		var targetProfileID uint64
		targetUser, userErr := wc.userRepo.GetByHandle(ctx, handle, host)
		switch {
		case userErr == nil && targetUser != nil:
			targetProfileID = targetUser.Profile.ID
		case wc.apProfileService != nil:
			remoteProfile, rErr := wc.apProfileService.GetByHandleOrIRI(ctx, handle)
			if rErr != nil || remoteProfile == nil {
				return renderApiError(c, http.StatusNotFound, userErr)
			}
			targetProfileID = remoteProfile.ID
		default:
			return renderApiError(c, http.StatusNotFound, userErr)
		}
		workouts, err = wc.workoutRepo.ListByProfileAndFilters(ctx, targetProfileID, &model.WorkoutFilters{}, limit, offset)
		if err == nil && targetProfileID != requester.Profile.ID && !requester.Admin {
			visible := make([]*model.Workout, 0, len(workouts))
			for _, w := range workouts {
				if ok, _ := wc.workoutRepo.CanRead(ctx, requester, w.ID); ok {
					visible = append(visible, w)
				}
			}
			workouts = visible
		}
	} else {
		if requester == nil || requester.IsAnonymous() {
			return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}
		scope := req.Scope
		if scope == "" {
			scope = "following"
		}
		workouts, err = wc.workoutRepo.ListRecentFeed(ctx, requester.Profile.ID, scope, limit, offset)
	}
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	audiences, _ := wc.workoutRepo.AudienceMap(ctx, requester, workouts)
	results := dto.NewWorkoutsResponse(workouts)
	for i := range workouts {
		aud := model.WorkoutVisibilityPublic
		if a, ok := audiences[workouts[i].ID]; ok {
			aud = a
		}
		dto.RedactWorkoutResponse(&results[i], workouts[i].EffectiveMetricPreferences(), aud)
	}

	counts, err := wc.workoutLikeRepo.CountMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts))
	if err == nil {
		liked, likedErr := wc.workoutLikeRepo.LikedMapByProfile(c.Request().Context(), workoutIDs(workouts), requester.Profile.ID)
		recentLikes, _ := wc.workoutLikeRepo.RecentLikesMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts), 3)
		if likedErr == nil {
			applyLikeMetadata(results, counts, liked, recentLikes)
		}
	}

	replyCounts, err := wc.workoutReplyRepo.CountMapByWorkoutIDs(c.Request().Context(), workoutIDs(workouts))
	if err == nil {
		applyReplyMetadata(results, replyCounts)
	}

	resp := dto.Response[[]dto.WorkoutResponse]{
		Results: results,
	}

	return c.JSON(http.StatusOK, resp)
}

// DeleteWorkout deletes a workout
// @Summary      Delete workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/{id} [delete]
func (wc *workoutController) DeleteWorkout(c *echo.Context) error {
	user := currentUser(c)

	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := wc.apOutboxRepo.DeleteEntryForWorkout(c.Request().Context(), user.ID, workout.ID); err != nil && !errors.Is(err, repository.ErrNotFound) {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := wc.workoutRepo.Delete(c.Request().Context(), workout.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Workout deleted successfully"},
	}

	return c.JSON(http.StatusOK, resp)
}

// UpdateWorkout updates a workout
// @Summary      Update workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.WorkoutResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id} [put]
func (wc *workoutController) UpdateWorkout(c *echo.Context) error {
	user := currentUser(c)

	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}
	if workout.IsRemote {
		return renderApiError(c, http.StatusForbidden, errors.New("remote workouts are read-only"))
	}

	d := &dto.ManualWorkout{Units: &user.PreferredUnits}
	if err := c.Bind(d); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := d.Update(workout); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	if d.EquipmentIDs != nil {
		equipment, err := wc.equipmentRepo.GetByProfileIDs(ctx, user.Profile.ID, d.EquipmentIDs)
		if err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
		eqIDs := make([]uint64, 0, len(equipment))
		for _, eq := range equipment {
			eqIDs = append(eqIDs, eq.ID)
		}
		if err := wc.workoutRepo.ReplaceEquipment(ctx, workout.ID, eqIDs); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	if err := wc.workoutRepo.Save(ctx, workout); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if d.PurgeDisabledData != nil && *d.PurgeDisabledData {
		workout.StripUnstoredMetrics()
		if err := wc.workoutRepo.PurgeDisabledData(ctx, workout, workout.EffectiveMetricPreferences()); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	workout, err = wc.workoutRepo.GetDetailsByID(ctx, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), wc.client, workout.ID); err != nil {
		wc.logger.Error("Failed to enqueue workout update", "workout_id", workout.ID, "error", err)
	}

	result := dto.NewWorkoutResponse(workout)
	resp := dto.Response[dto.WorkoutResponse]{
		Results: result,
	}

	return c.JSON(http.StatusOK, resp)
}

// ToggleWorkoutLock toggles the locked status of a workout
// @Summary      Toggle workout lock
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.WorkoutResponse]
// @Failure      404  {object}  dto.Response[string]
// @Failure      403  {object}  dto.Response[string]
// @Router       /workouts/{id}/toggle-lock [post]
func (wc *workoutController) ToggleWorkoutLock(c *echo.Context) error {
	user := currentUser(c)

	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if workout.ProfileID != user.Profile.ID {
		return renderApiError(c, http.StatusForbidden, errors.New("not authorized"))
	}

	workout.Locked = !workout.Locked

	if err := wc.workoutRepo.Save(c.Request().Context(), workout); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	result := dto.NewWorkoutResponse(workout)
	resp := dto.Response[dto.WorkoutResponse]{
		Results: result,
	}

	return c.JSON(http.StatusOK, resp)
}

// RefreshWorkout marks a workout for refresh
// @Summary      Refresh workout
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/refresh [post]
func (wc *workoutController) RefreshWorkout(c *echo.Context) error {
	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	workout.Dirty = true

	if err := wc.workoutRepo.SetDirty(c.Request().Context(), workout.ID, true); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), wc.client, workout.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Workout will be refreshed soon"},
	}

	return c.JSON(http.StatusOK, resp)
}

func (wc *workoutController) RepublishWorkout(c *echo.Context) error {
	if !wc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusForbidden, errors.New("ActivityPub is disabled on this instance"))
	}
	user := currentUser(c)
	if !user.ActivityPubEnabled() {
		return renderApiError(c, http.StatusForbidden, errors.New("ActivityPub is not enabled for your account"))
	}

	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}
	if workout.IsRemote {
		return renderApiError(c, http.StatusForbidden, errors.New("remote workouts cannot be republished"))
	}

	ctx := c.Request().Context()
	if wc.apWorkoutSvc != nil {
		if err := wc.apWorkoutSvc.SyncWorkout(ctx, workout.ID); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	} else if wc.client != nil {
		if err := worker.EnqueueWorkoutUpdate(ctx, wc.client, workout.ID); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "Workout republished to ActivityPub"},
	})
}

// DownloadWorkout downloads the original workout file
// @Summary      Download workout file
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Workout ID"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary workout file"
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/download [get]
func (wc *workoutController) DownloadWorkout(c *echo.Context) error {
	workout, err := wc.getReadableWorkout(c, true)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	audiences, _ := wc.workoutRepo.AudienceMap(c.Request().Context(), currentUser(c), []*model.Workout{workout})
	audience := model.WorkoutVisibilityPublic
	if a, ok := audiences[workout.ID]; ok {
		audience = a
	}
	if audience == model.WorkoutAudienceOwner && workout.HasFile() {
		basename := filepath.Base(workout.File.Filename)
		if basename == "" || basename == "." || basename == "/" {
			basename = "workout_" + strconv.FormatUint(workout.ID, 10) + ".gpx"
		}

		c.Response().Header().Set(echo.HeaderContentDisposition, formatContentDisposition("attachment", basename))
		return c.Blob(http.StatusOK, "application/binary", workout.File.Content)
	}

	fitBytes, err := activitypub.GenerateWorkoutFITForAudience(workout, audience)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, errors.New("workout has no file"))
	}

	basename := filepath.Base(activitypub.WorkoutFITFilename(workout))
	c.Response().Header().Set(echo.HeaderContentDisposition, formatContentDisposition("attachment", basename))
	return c.Blob(http.StatusOK, activitypub.FitMIMEType, fitBytes)
}

// DownloadWorkoutAttachment downloads a workout attachment
// @Summary      Download workout attachment
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id             path  int  true  "Workout ID"
// @Param        attachment_id  path  int  true  "Attachment ID"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary attachment file"
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/attachments/{attachment_id} [get]
func (wc *workoutController) DownloadWorkoutAttachment(c *echo.Context) error {
	workout, err := wc.getReadableWorkout(c, false)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	attachmentID, err := cast.ToUint64E(c.Param("attachment_id"))
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	attachment, err := wc.workoutRepo.GetAttachmentByID(c.Request().Context(), workout.ID, attachmentID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if workout.Visibility == model.WorkoutVisibilityPublic {
		c.Response().Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		c.Response().Header().Set("Cache-Control", "private, max-age=3600")
	}
	c.Response().Header().Set(echo.HeaderContentDisposition, formatContentDisposition("inline", filepath.Base(attachment.Filename)))
	return c.Blob(http.StatusOK, attachment.ContentType, attachment.Content)
}

// UploadWorkoutAttachments uploads one or more photo attachments for a workout
// @Summary      Upload workout photos
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  string  true  "Workout ID or UUID"
// @Accept       multipart/form-data
// @Produce      json
// @Success      201  {object}  dto.Response[[]dto.WorkoutAttachmentItem]
// @Failure      400  {object}  dto.Response[string]
// @Failure      403  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/attachments [post]
func (wc *workoutController) UploadWorkoutAttachments(c *echo.Context) error {
	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}
	if workout.IsRemote {
		return renderApiError(c, http.StatusForbidden, errors.New("cannot upload images to remote workouts"))
	}

	form, err := c.MultipartForm()
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	files := append([]*multipart.FileHeader(nil), form.File["file"]...)
	files = append(files, form.File["files"]...)
	if len(files) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("at least one image file is required"))
	}

	ctx := c.Request().Context()
	existingCount, err := wc.workoutRepo.CountImageAttachments(ctx, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if existingCount+int64(len(files)) > service.MaxWorkoutImages {
		return renderApiError(c, http.StatusBadRequest, service.ErrWorkoutImageLimit)
	}

	for _, fh := range files {
		src, openErr := fh.Open()
		if openErr != nil {
			return renderApiError(c, http.StatusBadRequest, openErr)
		}
		rawBytes, readErr := io.ReadAll(io.LimitReader(src, service.MaxWorkoutImageUploadBytes+1))
		_ = src.Close()
		if readErr != nil {
			return renderApiError(c, http.StatusBadRequest, readErr)
		}

		normalized, contentType, normErr := service.NormalizeWorkoutImage(rawBytes)
		if normErr != nil {
			return renderApiError(c, http.StatusBadRequest, normErr)
		}

		filename := sanitizeAttachmentFilename(fh.Filename, contentType)
		sum := sha256.Sum256(normalized)
		if _, addErr := wc.workoutRepo.AddImageAttachment(ctx, workout.ID, filename, contentType, normalized, sum[:]); addErr != nil {
			return renderApiError(c, http.StatusInternalServerError, addErr)
		}
	}

	wc.syncWorkoutAttachmentsToActivityPub(ctx, workout)

	updated, err := wc.workoutRepo.GetDetailsByID(ctx, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	resp := dto.NewWorkoutResponse(updated)
	return c.JSON(http.StatusCreated, dto.Response[[]dto.WorkoutAttachmentItem]{
		Results: resp.Attachments,
	})
}

// DeleteWorkoutAttachment removes a user-uploaded image attachment from a workout
// @Summary      Delete workout photo
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id             path  string  true  "Workout ID or UUID"
// @Param        attachment_id  path  int     true  "Attachment ID"
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.WorkoutAttachmentItem]
// @Failure      403  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /workouts/{id}/attachments/{attachment_id} [delete]
func (wc *workoutController) DeleteWorkoutAttachment(c *echo.Context) error {
	workout, err := wc.getOwnedWorkout(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}
	if workout.IsRemote {
		return renderApiError(c, http.StatusForbidden, errors.New("cannot delete images from remote workouts"))
	}

	attachmentID, err := cast.ToUint64E(c.Param("attachment_id"))
	if err != nil || attachmentID == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("attachment not found"))
	}

	ctx := c.Request().Context()
	if err := wc.workoutRepo.DeleteImageAttachment(ctx, workout.ID, attachmentID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, errors.New("attachment not found"))
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	wc.syncWorkoutAttachmentsToActivityPub(ctx, workout)

	updated, err := wc.workoutRepo.GetDetailsByID(ctx, workout.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	resp := dto.NewWorkoutResponse(updated)
	return c.JSON(http.StatusOK, dto.Response[[]dto.WorkoutAttachmentItem]{
		Results: resp.Attachments,
	})
}

func (wc *workoutController) syncWorkoutAttachmentsToActivityPub(ctx context.Context, workout *model.Workout) {
	if workout == nil || workout.IsRemote {
		return
	}
	if wc.client != nil {
		if err := worker.EnqueueWorkoutUpdate(ctx, wc.client, workout.ID); err != nil {
			wc.logger.Error("Failed to enqueue workout update after attachment change", "workout_id", workout.ID, "error", err)
		}
		return
	}
	if wc.apWorkoutSvc != nil && wc.cfg != nil && wc.cfg.IsActivityPubEnabled() {
		if err := wc.apWorkoutSvc.SyncWorkout(ctx, workout.ID); err != nil {
			wc.logger.Warn("Failed to sync workout ActivityPub state after attachment change", "workout_id", workout.ID, "error", err)
		}
	}
}

func sanitizeAttachmentFilename(rawName, contentType string) string {
	base := strings.TrimSpace(filepath.Base(rawName))
	if base == "" || base == "." || base == "/" {
		base = "photo"
	}
	ext := strings.TrimSuffix(base, filepath.Ext(base))
	if ext == "" {
		ext = "photo"
	}
	if contentType == "image/jpeg" {
		return ext + ".jpg"
	}
	return ext + ".png"
}

func (wc *workoutController) GetWorkoutFilterOptions(c *echo.Context) error {
	user := currentUser(c)

	opts, err := wc.workoutRepo.GetFilterOptions(c.Request().Context(), user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{
			"types":             opts.Types,
			"sub_types_by_type": opts.SubTypesByType,
		},
	})
}

// DownloadWorkoutsZip packs multiple workouts into a single ZIP file and returns it.
// @Summary      Download multiple workouts as ZIP
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        ids  query  []int  true  "Workout IDs to include"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary zip file"
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/download-zip [get]
func (wc *workoutController) DownloadWorkoutsZip(c *echo.Context) error {
	user := currentUser(c)

	var req dto.WorkoutsDownloadZipRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if len(req.IDs) > maxWorkoutsZipCount {
		return renderApiError(c, http.StatusBadRequest, errors.New("too many workouts requested for zip download"))
	}

	workouts, err := wc.workoutRepo.ListByIDsForProfile(c.Request().Context(), user.Profile.ID, req.IDs, true)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if len(workouts) == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("no workouts found"))
	}

	c.Response().Header().Set(echo.HeaderContentType, "application/zip")
	c.Response().Header().Set(echo.HeaderContentDisposition, formatContentDisposition("attachment", "workouts.zip"))
	c.Response().WriteHeader(http.StatusOK)

	zipWriter := zip.NewWriter(c.Response())
	for _, w := range workouts {
		if !w.HasFile() {
			continue
		}

		filename := filepath.Base(w.File.Filename)
		if filename == "" || filename == "." || filename == "/" {
			filename = "workout_" + strconv.FormatUint(w.ID, 10) + ".gpx"
		}

		f, err := zipWriter.Create(filename)
		if err != nil {
			_ = zipWriter.Close()
			return err
		}

		if _, err := f.Write(w.File.Content); err != nil {
			_ = zipWriter.Close()
			return err
		}
	}

	return zipWriter.Close()
}

// AddEquipmentToWorkouts links multiple equipment items to multiple workouts.
// @Summary      Bulk add equipment to workouts
// @Tags         workouts
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Param        request  body  object  true  "Workout and Equipment IDs mapping"
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /workouts/add-equipment [post]
func (wc *workoutController) AddEquipmentToWorkouts(c *echo.Context) error {
	user := currentUser(c)

	var req dto.BulkAddEquipmentRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	// Fetch equipment
	equipment, err := wc.equipmentRepo.GetByProfileIDs(c.Request().Context(), user.Profile.ID, req.EquipmentIDs)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if len(equipment) == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("no valid equipment found"))
	}

	// Fetch workouts
	ctx := c.Request().Context()
	workouts, err := wc.workoutRepo.ListByIDsForProfile(ctx, user.Profile.ID, req.WorkoutIDs, false)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	wIDs := make([]uint64, 0, len(workouts))
	for _, w := range workouts {
		wIDs = append(wIDs, w.ID)
	}
	eqIDs := make([]uint64, 0, len(equipment))
	for _, eq := range equipment {
		eqIDs = append(eqIDs, eq.ID)
	}
	if err := wc.workoutRepo.AppendEquipmentToWorkouts(ctx, wIDs, eqIDs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Equipment added to workouts successfully"},
	}
	return c.JSON(http.StatusOK, resp)
}

const (
	maxWorkoutUploadBytes = 50 << 20 // 50 MiB
	maxWorkoutsZipCount   = 500
)

func formatContentDisposition(disposition, filename string) string {
	clean := strings.TrimSpace(filepath.Base(filename))
	if clean == "" || clean == "." || clean == "/" {
		clean = "download"
	}
	formatted := mime.FormatMediaType(disposition, map[string]string{"filename": clean})
	if formatted == "" {
		return disposition
	}
	return formatted
}

func uploadedFile(file *multipart.FileHeader) ([]byte, error) {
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
		return nil, errors.New("uploaded workout file exceeds maximum allowed size")
	}

	return content, nil
}

func formatDistance(meters float64) string {
	km := meters / 1000
	if km < 10 {
		return strconv.FormatFloat(km, 'f', 2, 64) + " km"
	}
	return strconv.FormatFloat(km, 'f', 1, 64) + " km"
}

func formatDuration(seconds int64) string {
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	if hours > 0 {
		return strconv.FormatInt(hours, 10) + "h " + strconv.FormatInt(minutes, 10) + "m"
	}
	return strconv.FormatInt(minutes, 10) + "m"
}

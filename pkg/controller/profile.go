package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/AepyornisNet/aepyornis/pkg/worker"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

type ProfileController interface {
	GetProfile(c *echo.Context) error
	UpdateProfile(c *echo.Context) error
	UploadAvatar(c *echo.Context) error
	DeleteAvatar(c *echo.Context) error
	ChangePassword(c *echo.Context) error
	ResetAPIKey(c *echo.Context) error
	EnableActivityPub(c *echo.Context) error
	UpdateActivityPubSettings(c *echo.Context) error
	ListFollowRequests(c *echo.Context) error
	AcceptFollowRequest(c *echo.Context) error
	RejectFollowRequest(c *echo.Context) error
	ListFollowers(c *echo.Context) error
	RemoveFollower(c *echo.Context) error
	ListFollowing(c *echo.Context) error
	ListBlocks(c *echo.Context) error
	CreateBlock(c *echo.Context) error
	DeleteBlock(c *echo.Context) error
	RefreshWorkouts(c *echo.Context) error
	UpdateVersion(c *echo.Context) error
	ApplyMetricPreferences(c *echo.Context) error
}

var ErrCurrentPasswordIncorrect = errors.New("current password is incorrect")

type profileController struct {
	cfg          *config.Config
	userRepo     repository.User
	profileRepo  repository.Profile
	followerRepo repository.Follower
	workoutRepo  repository.Workout
	modRepo      repository.APModeration
	logger       *slog.Logger
	client       *gue.Client
	actorService service.ActivityPubActorService
	deliverySvc  service.ActivityPubDeliveryService
	apProfileSvc service.ActivityPubProfileService
	version      *version.Version
}

func NewProfileController(injector do.Injector) ProfileController {
	modRepo, _ := do.Invoke[repository.APModeration](injector)
	deliverySvc, _ := do.Invoke[service.ActivityPubDeliveryService](injector)
	apProfileSvc, _ := do.Invoke[service.ActivityPubProfileService](injector)
	return &profileController{
		cfg:          do.MustInvoke[*config.Config](injector),
		userRepo:     do.MustInvoke[repository.User](injector),
		profileRepo:  do.MustInvoke[repository.Profile](injector),
		followerRepo: do.MustInvoke[repository.Follower](injector),
		workoutRepo:  do.MustInvoke[repository.Workout](injector),
		modRepo:      modRepo,
		logger:       do.MustInvoke[*slog.Logger](injector),
		client:       do.MustInvoke[*gue.Client](injector),
		actorService: do.MustInvoke[service.ActivityPubActorService](injector),
		deliverySvc:  deliverySvc,
		apProfileSvc: apProfileSvc,
		version:      do.MustInvoke[*version.Version](injector),
	}
}

// GetProfile returns current user's full profile with settings
// @Summary      Get profile
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Router       /profile [get]
func (pc *profileController) GetProfile(c *echo.Context) error {
	user := currentUser(c)

	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	if !pc.cfg.AutoImportEnabled {
		resp.Results.Profile.AutoImportDirectory = ""
	}

	if user.APIActive {
		resp.Results.Profile.APIKey = user.APIKey
	}

	return c.JSON(http.StatusOK, resp)
}

// UpdateProfile updates current user's profile
// @Summary      Update profile
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile [put]
func (pc *profileController) UpdateProfile(c *echo.Context) error {
	user := currentUser(c)

	var updateData dto.ProfileUpdateData
	if err := c.Bind(&updateData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&updateData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if updateData.Birthdate != nil && *updateData.Birthdate != "" {
		t, err := time.Parse("2006-01-02", *updateData.Birthdate)
		if err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
		bd := model.DateFromTime(t)
		user.Profile.Birthdate = &bd
	} else {
		user.Profile.Birthdate = nil
	}

	displayName := strings.TrimSpace(updateData.Name)
	if displayName == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("display name is required"))
	}
	nameChanged := user.Profile.DisplayName != displayName
	user.Profile.DisplayName = displayName
	user.PreferredUnits = updateData.PreferredUnits
	user.Language = updateData.Language
	user.Theme = updateData.Theme
	if updateData.MapStyle != "" {
		user.MapStyle = updateData.MapStyle
	} else {
		user.MapStyle = model.DefaultProfileMapStyle
	}
	user.TotalsShow = model.WorkoutType(updateData.TotalsShow)
	user.TZ = updateData.Timezone
	user.DefaultWorkoutVisibility = updateData.DefaultWorkoutVisibility
	if updateData.StoreOriginalFile != nil {
		user.StoreOriginalFile = *updateData.StoreOriginalFile
	}
	if len(updateData.DefaultMetricPreferences) > 0 {
		user.DefaultMetricPreferences = updateData.DefaultMetricPreferences.Normalize()
	}
	if !pc.cfg.AutoImportEnabled {
		if updateData.AutoImportDirectory != "" {
			return renderApiError(c, http.StatusBadRequest, errors.New("auto import is disabled"))
		}

		user.AutoImportDirectory = ""
	} else {
		user.AutoImportDirectory = updateData.AutoImportDirectory
	}
	user.APIActive = updateData.APIActive
	user.PreferFullDate = updateData.PreferFullDate
	userID := user.ID
	user.Profile.UserID = &userID

	if err := pc.userRepo.Save(c.Request().Context(), user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if nameChanged && pc.cfg != nil && pc.cfg.IsActivityPubEnabled() && user.ActivityPubEnabled() && pc.deliverySvc != nil {
		pc.fanoutProfileUpdate(c.Request().Context(), c, user)
	}

	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	if !pc.cfg.AutoImportEnabled {
		resp.Results.Profile.AutoImportDirectory = ""
	}

	if user.APIActive {
		resp.Results.Profile.APIKey = user.APIKey
	}

	return c.JSON(http.StatusOK, resp)
}

// UploadAvatar uploads and sets the current user's profile picture
// @Summary      Upload profile avatar
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       multipart/form-data
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/avatar [post]
func (pc *profileController) UploadAvatar(c *echo.Context) error {
	user := currentUser(c)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		fileHeader, err = c.FormFile("avatar")
		if err != nil {
			return renderApiError(c, http.StatusBadRequest, errors.New("avatar image file is required"))
		}
	}

	src, err := fileHeader.Open()
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	defer func() { _ = src.Close() }()

	rawBytes, err := io.ReadAll(io.LimitReader(src, service.MaxAvatarUploadBytes+1))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	normalized, contentType, err := service.NormalizeAvatarImage(rawBytes)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	updatedAt, err := pc.profileRepo.UpsertAvatar(ctx, user.Profile.ID, normalized, contentType)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	user.Profile.AvatarUpdatedAt = &updatedAt

	if pc.cfg != nil && pc.cfg.IsActivityPubEnabled() && user.ActivityPubEnabled() && pc.deliverySvc != nil {
		pc.fanoutProfileUpdate(ctx, c, user)
	}

	return pc.renderProfileResponse(c, user)
}

// DeleteAvatar removes the current user's profile picture
// @Summary      Delete profile avatar
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/avatar [delete]
func (pc *profileController) DeleteAvatar(c *echo.Context) error {
	user := currentUser(c)
	ctx := c.Request().Context()

	if err := pc.profileRepo.DeleteAvatar(ctx, user.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	user.Profile.AvatarUpdatedAt = nil

	if pc.cfg != nil && pc.cfg.IsActivityPubEnabled() && user.ActivityPubEnabled() && pc.deliverySvc != nil {
		pc.fanoutProfileUpdate(ctx, c, user)
	}

	return pc.renderProfileResponse(c, user)
}

func (pc *profileController) renderProfileResponse(c *echo.Context, user *model.User) error {
	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	if !pc.cfg.AutoImportEnabled {
		resp.Results.Profile.AutoImportDirectory = ""
	}

	if user.APIActive {
		resp.Results.Profile.APIKey = user.APIKey
	}

	return c.JSON(http.StatusOK, resp)
}

// ChangePassword changes the current user's password
// @Summary      Change password
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      401  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/change-password [post]
func (pc *profileController) ChangePassword(c *echo.Context) error {
	user := currentUser(c)

	var changeData dto.ProfileChangePasswordData
	if err := c.Bind(&changeData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&changeData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if !user.ValidLogin(changeData.CurrentPassword) {
		return renderApiError(c, http.StatusUnauthorized, ErrCurrentPasswordIncorrect)
	}

	if err := user.SetPassword(changeData.NewPassword); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := pc.userRepo.Save(c.Request().Context(), user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{"message": "Password changed successfully"},
	}

	return c.JSON(http.StatusOK, resp)
}

// ResetAPIKey resets current user's API key
// @Summary      Reset API key
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/reset-api-key [post]
func (pc *profileController) ResetAPIKey(c *echo.Context) error {
	user := currentUser(c)

	user.GenerateAPIKey(true)

	if err := pc.userRepo.Save(c.Request().Context(), user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{
			"api_key": user.APIKey,
			"message": "API key reset successfully",
		},
	}

	return c.JSON(http.StatusOK, resp)
}

// EnableActivityPub toggles current user's ActivityPub setting and generates keys if needed
// @Summary      Toggle ActivityPub support
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/enable-activity-pub [post]
func (pc *profileController) EnableActivityPub(c *echo.Context) error {
	if !pc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusForbidden, errors.New("ActivityPub is disabled on this instance"))
	}
	ctx := c.Request().Context()
	user := currentUser(c)

	var req struct {
		Enabled                   *bool   `json:"enabled"`
		ManuallyApprovesFollowers *bool   `json:"manually_approves_followers"`
		Bio                       *string `json:"bio"`
	}
	if c.Request().Body != nil && c.Request().ContentLength > 0 {
		if err := c.Bind(&req); err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
	}

	if req.Enabled != nil {
		user.ActivityPub = *req.Enabled
	} else {
		user.ActivityPub = !user.ActivityPub
	}
	if req.ManuallyApprovesFollowers != nil {
		user.ManuallyApprovesFollowers = *req.ManuallyApprovesFollowers
	}
	if req.Bio != nil {
		user.Bio = strings.TrimSpace(*req.Bio)
	}
	user.Profile.ManuallyApprovesFollowers = user.ManuallyApprovesFollowers
	user.Profile.Summary = user.Bio

	if user.ActivityPub && (user.Profile.PublicKey == "" || user.Profile.PrivateKey == "") {
		user.Profile.User = user
		if err := user.Profile.GenerateActivityPubKeys(false); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	if err := pc.userRepo.Save(ctx, user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if user.Profile.ID != 0 {
		_ = pc.profileRepo.Save(ctx, &user.Profile)
	}

	msg := "ActivityPub setting disabled"
	if user.ActivityPub {
		msg = "ActivityPub setting enabled"
	}

	resp := dto.Response[map[string]any]{
		Results: map[string]any{
			"activity_pub":                user.ActivityPub,
			"manually_approves_followers": user.ManuallyApprovesFollowers,
			"bio":                         user.Bio,
			"message":                     msg,
		},
	}

	return c.JSON(http.StatusOK, resp)
}

//nolint:gocyclo // updates ActivityPub flags, bio, keypair generation, and follower fan-out
func (pc *profileController) UpdateActivityPubSettings(c *echo.Context) error {
	if !pc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusForbidden, errors.New("ActivityPub is disabled on this instance"))
	}
	ctx := c.Request().Context()
	user := currentUser(c)

	var req struct {
		ActivityPub               *bool   `json:"activity_pub"`
		Enabled                   *bool   `json:"enabled"`
		ManuallyApprovesFollowers *bool   `json:"manually_approves_followers"`
		Bio                       *string `json:"bio"`
	}
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if req.ActivityPub != nil {
		user.ActivityPub = *req.ActivityPub
	} else if req.Enabled != nil {
		user.ActivityPub = *req.Enabled
	}
	if req.ManuallyApprovesFollowers != nil {
		user.ManuallyApprovesFollowers = *req.ManuallyApprovesFollowers
	}
	if req.Bio != nil {
		user.Bio = strings.TrimSpace(*req.Bio)
	}
	user.Profile.ManuallyApprovesFollowers = user.ManuallyApprovesFollowers
	user.Profile.Summary = user.Bio

	if user.ActivityPub && (user.Profile.PublicKey == "" || user.Profile.PrivateKey == "") {
		user.Profile.User = user
		if err := user.Profile.GenerateActivityPubKeys(false); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	if err := pc.userRepo.Save(ctx, user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if user.Profile.ID != 0 {
		_ = pc.profileRepo.Save(ctx, &user.Profile)
	}

	if user.ActivityPub && pc.deliverySvc != nil {
		pc.fanoutProfileUpdate(ctx, c, user)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	})
}

func (pc *profileController) fanoutProfileUpdate(ctx context.Context, c *echo.Context, user *model.User) {
	oc := pc.originConfig(c)
	actorDoc := activitypub.BuildLocalActor(oc, user)
	actorIRI := oc.LocalActorIRI(user.Profile.Username)
	updateDoc := activitypub.NewUpdateActivity(
		oc.Origin()+"/ap/activities/"+uuid.NewString(),
		actorIRI,
		actorDoc,
		[]string{"https://www.w3.org/ns/activitystreams#Public", actorIRI + "/followers"},
		nil,
	)
	raw, err := json.Marshal(updateDoc)
	if err != nil {
		return
	}
	followers, fErr := pc.followerRepo.ListApprovedFollowers(ctx, user.Profile.ID)
	if fErr != nil {
		return
	}
	for _, f := range followers {
		if f.Profile == nil || f.Profile.IsLocal() || f.Profile.InboxURL == nil {
			continue
		}
		pid := f.Profile.ID
		_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *f.Profile.InboxURL, raw)
	}
}

// ListFollowRequests returns pending ActivityPub follow requests for the current user
// @Summary      List ActivityPub follow requests
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.FollowRequestResponse]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/follow-requests [get]
func (pc *profileController) ListFollowRequests(c *echo.Context) error {
	user := currentUser(c)

	requests, err := pc.followerRepo.ListFollowerRequests(c.Request().Context(), user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	results := make([]dto.FollowRequestResponse, 0, len(requests))
	for _, req := range requests {
		actorURL, _ := pc.actorService.ActorURL(req.Profile)
		results = append(results, dto.NewFollowRequestResponse(req, actorURL))
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.FollowRequestResponse]{
		Results: results,
	})
}

// AcceptFollowRequest approves a pending ActivityPub follow request and sends Accept
// @Summary      Accept ActivityPub follow request
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "Follow request ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.FollowRequestResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Failure      502  {object}  dto.Response[string]
// @Router       /profile/follow-requests/{id}/accept [post]
func (pc *profileController) AcceptFollowRequest(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	rawID := c.Param("id")
	id, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	follower, err := pc.followerRepo.ApproveFollowerRequest(ctx, user.Profile.ID, id)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if pc.deliverySvc != nil && follower.Profile != nil && !follower.Profile.IsLocal() && follower.Profile.InboxURL != nil {
		oc := pc.originConfig(c)
		actorIRI := oc.LocalActorIRI(user.Profile.Username)
		acceptDoc := activitypub.NewAcceptFollowActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			follower.FollowActivityID,
			follower.Profile.ActorURL(),
			actorIRI,
		)
		if raw, mErr := json.Marshal(acceptDoc); mErr == nil {
			pid := follower.Profile.ID
			_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *follower.Profile.InboxURL, raw)
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.FollowRequestResponse]{
		Results: dto.NewFollowRequestResponse(*follower, follower.Profile.ActorURL()),
	})
}

func (pc *profileController) RejectFollowRequest(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	follower, err := pc.followerRepo.RejectFollowerRequest(ctx, user.Profile.ID, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if pc.deliverySvc != nil && follower.Profile != nil && !follower.Profile.IsLocal() && follower.Profile.InboxURL != nil {
		oc := pc.originConfig(c)
		actorIRI := oc.LocalActorIRI(user.Profile.Username)
		rejectDoc := activitypub.NewRejectFollowActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			follower.FollowActivityID,
			follower.Profile.ActorURL(),
			actorIRI,
		)
		if raw, mErr := json.Marshal(rejectDoc); mErr == nil {
			pid := follower.Profile.ID
			_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *follower.Profile.InboxURL, raw)
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.FollowRequestResponse]{
		Results: dto.NewFollowRequestResponse(*follower, follower.Profile.ActorURL()),
	})
}

func (pc *profileController) ListFollowers(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)
	page, perPage, limit, offset := parseSocialPageParams(c)
	q := strings.ToLower(strings.TrimSpace(c.QueryParam("q")))

	var rows []model.Follower
	var err error
	var totalCount int64
	if q != "" {
		all, listErr := pc.followerRepo.ListApprovedFollowers(ctx, user.Profile.ID)
		if listErr != nil {
			return renderApiError(c, http.StatusInternalServerError, listErr)
		}
		filtered := make([]model.Follower, 0, len(all))
		for _, r := range all {
			if followerMatchesQuery(r.Profile, q) {
				filtered = append(filtered, r)
			}
		}
		totalCount = int64(len(filtered))
		rows = slicePaginatedFollowers(filtered, limit, offset)
	} else {
		totalCount, err = pc.followerRepo.CountApprovedFollowers(ctx, user.Profile.ID)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		rows, err = pc.followerRepo.ListApprovedFollowersPaginated(ctx, user.Profile.ID, limit, offset)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	out := make([]dto.FollowRequestResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, dto.NewFollowRequestResponse(r, r.Profile.ActorURL()))
	}
	return c.JSON(http.StatusOK, dto.PaginatedResponse[dto.FollowRequestResponse]{
		Results:    out,
		Page:       page,
		PerPage:    perPage,
		TotalPages: calculateTotalPages(totalCount, perPage),
		TotalCount: totalCount,
	})
}

func (pc *profileController) RemoveFollower(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	existing, err := pc.followerRepo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if existing.FollowingProfileID != user.Profile.ID {
		return renderApiError(c, http.StatusForbidden, dto.ErrNotAuthorized)
	}

	if err := pc.followerRepo.RemoveFollower(ctx, user.Profile.ID, id); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if pc.deliverySvc != nil && existing.Profile != nil && !existing.Profile.IsLocal() && existing.Profile.InboxURL != nil {
		oc := pc.originConfig(c)
		actorIRI := oc.LocalActorIRI(user.Profile.Username)
		rejectDoc := activitypub.NewRejectFollowActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			existing.FollowActivityID,
			existing.Profile.ActorURL(),
			actorIRI,
		)
		if raw, mErr := json.Marshal(rejectDoc); mErr == nil {
			pid := existing.Profile.ID
			_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *existing.Profile.InboxURL, raw)
		}
	}

	return c.NoContent(http.StatusNoContent)
}

func (pc *profileController) ListFollowing(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)
	page, perPage, limit, offset := parseSocialPageParams(c)
	q := strings.ToLower(strings.TrimSpace(c.QueryParam("q")))

	all, err := pc.followerRepo.ListFollowingAllPaginated(ctx, user.Profile.ID, 1000, 0)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	filtered := make([]model.Follower, 0, len(all))
	for _, r := range all {
		if q == "" || followerMatchesQuery(r.FollowingProfile, q) {
			filtered = append(filtered, r)
		}
	}
	totalCount := int64(len(filtered))
	rows := slicePaginatedFollowers(filtered, limit, offset)

	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var summary *dto.UserSummaryResponse
		if r.FollowingProfile != nil {
			summary = dto.NewUserSummaryResponseFromProfile(r.FollowingProfile)
		}
		out = append(out, map[string]any{
			"id":          r.ID,
			"state":       r.State,
			"approved":    r.Approved,
			"approved_at": r.ApprovedAt,
			"created_at":  r.CreatedAt,
			"profile":     summary,
		})
	}
	return c.JSON(http.StatusOK, dto.PaginatedResponse[map[string]any]{
		Results:    out,
		Page:       page,
		PerPage:    perPage,
		TotalPages: calculateTotalPages(totalCount, perPage),
		TotalCount: totalCount,
	})
}

func (pc *profileController) ListBlocks(c *echo.Context) error {
	if pc.modRepo == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("moderation repository unavailable"))
	}
	ctx := c.Request().Context()
	user := currentUser(c)
	blockType := strings.TrimSpace(c.QueryParam("block_type"))

	blocks, err := pc.modRepo.ListUserBlocks(ctx, user.Profile.ID, blockType)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	out := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		var targetSummary *dto.UserSummaryResponse
		if p, pErr := pc.profileRepo.GetByID(ctx, b.BlockedProfileID); pErr == nil && p != nil {
			targetSummary = dto.NewUserSummaryResponseFromProfile(p)
		}
		out = append(out, map[string]any{
			"id":                 b.ID,
			"created_at":         b.CreatedAt,
			"blocked_profile_id": b.BlockedProfileID,
			"block_type":         b.BlockType,
			"profile":            targetSummary,
		})
	}
	return c.JSON(http.StatusOK, dto.Response[[]map[string]any]{Results: out})
}

func (pc *profileController) CreateBlock(c *echo.Context) error {
	if pc.modRepo == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("moderation repository unavailable"))
	}
	ctx := c.Request().Context()
	user := currentUser(c)

	var req struct {
		ProfileID uint64 `json:"profile_id"`
		Handle    string `json:"handle"`
		BlockType string `json:"block_type"`
	}
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if req.BlockType == "" {
		req.BlockType = model.APUserBlockTypeBlock
	}
	if req.BlockType != model.APUserBlockTypeBlock && req.BlockType != model.APUserBlockTypeMute {
		return renderApiError(c, http.StatusBadRequest, errors.New("block_type must be 'block' or 'mute'"))
	}

	target, status, err := pc.resolveBlockTarget(ctx, req.ProfileID, req.Handle)
	if err != nil {
		return renderApiError(c, status, err)
	}

	block, err := pc.modRepo.UpsertUserBlock(ctx, user.Profile.ID, target.ID, req.BlockType)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if req.BlockType == model.APUserBlockTypeBlock {
		_ = pc.followerRepo.DeleteFollower(ctx, target.ID, user.Profile.ID)
		_ = pc.followerRepo.DeleteFollower(ctx, user.Profile.ID, target.ID)

		if pc.deliverySvc != nil && !target.IsLocal() && target.InboxURL != nil {
			oc := pc.originConfig(c)
			actorIRI := oc.LocalActorIRI(user.Profile.Username)
			pid := target.ID
			undoDoc := activitypub.NewUndoFollowActivity(oc.Origin()+"/ap/activities/"+uuid.NewString(), actorIRI, "", target.ActorURL())
			if raw, mErr := json.Marshal(undoDoc); mErr == nil {
				_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *target.InboxURL, raw)
			}
			rejectDoc := activitypub.NewRejectFollowActivity(oc.Origin()+"/ap/activities/"+uuid.NewString(), actorIRI, "", target.ActorURL(), actorIRI)
			if raw, mErr := json.Marshal(rejectDoc); mErr == nil {
				_ = pc.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *target.InboxURL, raw)
			}
		}
	}

	return c.JSON(http.StatusCreated, dto.Response[*model.APUserBlock]{Results: block})
}

func (pc *profileController) DeleteBlock(c *echo.Context) error {
	if pc.modRepo == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("moderation repository unavailable"))
	}
	ctx := c.Request().Context()
	user := currentUser(c)

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	blocks, err := pc.modRepo.ListUserBlocks(ctx, user.Profile.ID, "")
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	for _, b := range blocks {
		if b.ID == id {
			if err := pc.modRepo.DeleteUserBlock(ctx, user.Profile.ID, b.BlockedProfileID, b.BlockType); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
			return c.JSON(http.StatusOK, dto.Response[map[string]string]{
				Results: map[string]string{"message": "block removed"},
			})
		}
	}
	return renderApiError(c, http.StatusNotFound, repository.ErrNotFound)
}

func (pc *profileController) resolveBlockTarget(ctx context.Context, profileID uint64, handle string) (*model.Profile, int, error) {
	switch {
	case profileID != 0:
		target, err := pc.profileRepo.GetByID(ctx, profileID)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		return target, http.StatusOK, nil
	case strings.TrimSpace(handle) != "" && pc.apProfileSvc != nil:
		target, err := pc.apProfileSvc.GetByHandleOrIRI(ctx, handle)
		if err != nil {
			return nil, http.StatusNotFound, err
		}
		return target, http.StatusOK, nil
	default:
		return nil, http.StatusBadRequest, errors.New("profile_id or handle is required")
	}
}

func (pc *profileController) originConfig(c *echo.Context) activitypub.OriginConfig {
	return activitypub.OriginConfig{
		Host:           pc.cfg.Host,
		WebRoot:        pc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: "https",
	}
}

func parseSocialPageParams(c *echo.Context) (page, perPage, limit, offset int) {
	page = 1
	perPage = 25
	if raw := strings.TrimSpace(c.QueryParam("per_page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 200 {
			perPage = v
		}
	} else if rawLimit := strings.TrimSpace(c.QueryParam("limit")); rawLimit != "" {
		if v, err := strconv.Atoi(rawLimit); err == nil && v > 0 && v <= 200 {
			perPage = v
		}
	}
	if raw := strings.TrimSpace(c.QueryParam("page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			page = v
		}
	}
	limit = perPage
	offset = (page - 1) * perPage
	if raw := strings.TrimSpace(c.QueryParam("offset")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v >= 0 {
			offset = v
			if perPage > 0 {
				page = (offset / perPage) + 1
			}
		}
	}
	return page, perPage, limit, offset
}

func calculateTotalPages(totalCount int64, perPage int) int {
	if perPage <= 0 || totalCount <= 0 {
		return 0
	}
	return int((totalCount + int64(perPage) - 1) / int64(perPage))
}

func followerMatchesQuery(p *model.Profile, q string) bool {
	if p == nil {
		return false
	}
	if strings.Contains(strings.ToLower(p.Username), q) || strings.Contains(strings.ToLower(p.DisplayName), q) {
		return true
	}
	if p.Domain != nil && strings.Contains(strings.ToLower(*p.Domain), q) {
		return true
	}
	return false
}

func slicePaginatedFollowers(items []model.Follower, limit, offset int) []model.Follower {
	if offset >= len(items) {
		return nil
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

// RefreshWorkouts marks all workouts for refresh
// @Summary      Refresh all workouts
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /profile/refresh-workouts [post]
func (pc *profileController) RefreshWorkouts(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	workouts, err := pc.workoutRepo.ListByProfileID(ctx, user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	workoutIDs := make([]uint64, 0, len(workouts))
	for _, w := range workouts {
		workoutIDs = append(workoutIDs, w.ID)
	}

	if err := pc.profileRepo.MarkWorkoutsDirty(ctx, user.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	enqueued := 0
	failed := 0
	for _, workoutID := range workoutIDs {
		if err := worker.EnqueueWorkoutUpdate(c.Request().Context(), pc.client, workoutID); err != nil {
			failed++
			pc.logger.Error("Failed to enqueue workout update", "workout_id", workoutID, "error", err)
			continue
		}

		enqueued++
	}

	if len(workoutIDs) > 0 && failed == len(workoutIDs) {
		return renderApiError(c, http.StatusInternalServerError, errors.New("failed to enqueue workout refresh jobs"))
	}

	var message string
	switch {
	case len(workoutIDs) == 0:
		message = "No workouts found"
	case failed > 0:
		message = "All workouts marked for refresh; some workouts could not be scheduled"
	default:
		message = "Workouts will be refreshed soon"
	}

	resp := dto.Response[map[string]string]{
		Results: map[string]string{
			"message": message,
			"count":   strconv.Itoa(enqueued),
		},
	}

	return c.JSON(http.StatusOK, resp)
}

// UpdateVersion updates the user's last known app version
// @Summary      Update app version
// @Tags         profile
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {string}  string
// @Failure      500  {string}  string
// @Router       /profile/update-version [post]
func (pc *profileController) UpdateVersion(c *echo.Context) error {
	u := currentUser(c)

	v := pc.version
	if v == nil {
		return c.String(http.StatusInternalServerError, "version not configured")
	}

	u.LastVersion = v.Sha
	if err := pc.userRepo.Save(c.Request().Context(), u); err != nil {
		return c.String(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, u.LastVersion)
}

// ApplyMetricPreferences applies user default metric preferences to existing workouts,
// optionally purging disabled metrics and original files when purge_disabled_data is true.
func (pc *profileController) ApplyMetricPreferences(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	var req struct {
		PurgeDisabledData bool `json:"purge_disabled_data"`
	}
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	prefs := user.EffectiveDefaultMetricPreferences()
	workouts, err := pc.workoutRepo.ListByProfileIDWithDetails(ctx, user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	for _, w := range workouts {
		w.StoreOriginalFile = user.StoreOriginalFile
		w.MetricPreferences = prefs

		if req.PurgeDisabledData {
			w.StripUnstoredMetrics()
			if err := pc.workoutRepo.PurgeDisabledData(ctx, w, prefs); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
		} else {
			if err := pc.workoutRepo.Save(ctx, w); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
		}
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{
			"updated_workouts": len(workouts),
		},
	})
}

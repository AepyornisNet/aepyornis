package controller

import (
	"context"
	"encoding/json"
	"errors"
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

type AdminController interface {
	GetOverview(c *echo.Context) error
	GetUsers(c *echo.Context) error
	GetUser(c *echo.Context) error
	CreateUser(c *echo.Context) error
	UpdateUser(c *echo.Context) error
	RotateUserAPKey(c *echo.Context) error
	DeleteUser(c *echo.Context) error
	RevokeUserSessions(c *echo.Context) error
	RefreshUserWorkouts(c *echo.Context) error
	RefreshAllWorkouts(c *echo.Context) error
	GetOAuthClients(c *echo.Context) error
	DeleteOAuthClient(c *echo.Context) error
	CleanupFailedJobs(c *echo.Context) error
	RequeueFailedJobs(c *echo.Context) error
	GetSecurityStatus(c *echo.Context) error
	LogoutAllUsers(c *echo.Context) error
	UpdateConfig(c *echo.Context) error
}

type adminController struct {
	cfg                *config.Config
	resetConfiguration func(ctx context.Context) error
	adminRepo          repository.Admin
	configRepo         repository.Config
	sessionRepo        repository.AuthSession
	userRepo           repository.User
	profileRepo        repository.Profile
	workoutRepo        repository.Workout
	followerRepo       repository.Follower
	deliveryRepo       repository.APStatusDelivery
	deliverySvc        service.ActivityPubDeliveryService
	gueClient          *gue.Client
	logger             *slog.Logger
	version            *version.Version
}

func NewAdminController(injector do.Injector, resetConfiguration func(ctx context.Context) error) AdminController {
	profileRepo, _ := do.Invoke[repository.Profile](injector)
	workoutRepo, _ := do.Invoke[repository.Workout](injector)
	followerRepo, _ := do.Invoke[repository.Follower](injector)
	deliveryRepo, _ := do.Invoke[repository.APStatusDelivery](injector)
	deliverySvc, _ := do.Invoke[service.ActivityPubDeliveryService](injector)
	gueClient, _ := do.Invoke[*gue.Client](injector)
	logger, _ := do.Invoke[*slog.Logger](injector)
	return &adminController{
		cfg:                do.MustInvoke[*config.Config](injector),
		resetConfiguration: resetConfiguration,
		adminRepo:          do.MustInvoke[repository.Admin](injector),
		configRepo:         do.MustInvoke[repository.Config](injector),
		sessionRepo:        do.MustInvoke[repository.AuthSession](injector),
		userRepo:           do.MustInvoke[repository.User](injector),
		profileRepo:        profileRepo,
		workoutRepo:        workoutRepo,
		followerRepo:       followerRepo,
		deliveryRepo:       deliveryRepo,
		deliverySvc:        deliverySvc,
		gueClient:          gueClient,
		logger:             logger,
		version:            do.MustInvoke[*version.Version](injector),
	}
}

// GetOverview returns instance summary metrics, background job queue status, and runtime config (admin only).
func (ac *adminController) GetOverview(c *echo.Context) error {
	now := time.Now().UTC()
	out := dto.AdminOverviewResponse{
		Version:               ac.version.PrettyVersion(),
		VersionSha:            ac.version.Sha,
		Host:                  ac.cfg.Host,
		DatabaseDriver:        ac.cfg.DatabaseDriver,
		ActivityPubActive:     ac.cfg.ActivityPubActive,
		AutoImportEnabled:     ac.cfg.AutoImportEnabled,
		FediverseLoginEnabled: ac.cfg.FediverseLoginEnabled,
		RegistrationDisabled:  ac.cfg.RegistrationDisabled,
		AutoActivateUsers:     ac.cfg.AutoActivateUsers,
		NotificationProviders: ac.cfg.AvailableNotificationProviders(),
	}

	ctx := c.Request().Context()
	counts, _ := ac.adminRepo.GetOverviewCounts(ctx, now)
	out.UsersCount = counts.TotalUsers
	out.ActiveUsersCount = counts.ActiveUsers
	out.PendingUsersCount = max(out.UsersCount-out.ActiveUsersCount, 0)
	out.WorkoutsCount = counts.TotalWorkouts
	out.RouteSegmentsCount = counts.TotalRouteSegments
	out.OAuthClientsCount = counts.TotalOAuthClients
	out.ActiveSessionsCount = counts.ActiveSessions
	if ac.cfg.IsActivityPubEnabled() {
		out.ActivityPubOutboxCount = counts.TotalAPStatuses
		out.ActivityPubPendingDeliveries = counts.TotalAPDeliveries
	}
	if ac.deliveryRepo != nil {
		if _, pCnt, pErr := ac.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusPending, "", 1, 0); pErr == nil {
			out.ActivityPubPendingDeliveries = pCnt
		}
		if _, fCnt, fErr := ac.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusFailed, "", 1, 0); fErr == nil {
			out.ActivityPubFailedDeliveries = fCnt
		}
		if _, dCnt, dErr := ac.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusDeadLetter, "", 1, 0); dErr == nil {
			out.ActivityPubDeadLetterDeliveries = dCnt
		}
	}
	out.PendingJobsCount = counts.PendingJobs
	out.FailedJobsCount = counts.FailedJobs
	if counts.FailedJobs > 0 {
		if jobs, err := ac.adminRepo.ListFailedJobs(ctx, 20, 0); err == nil {
			failed := make([]dto.AdminJobError, 0, len(jobs))
			for _, job := range jobs {
				lastErr := ""
				if job.LastError != nil {
					lastErr = *job.LastError
				}
				failed = append(failed, dto.AdminJobError{
					JobType:    job.JobType,
					ErrorCount: job.ErrorCount,
					LastError:  lastErr,
					RunAt:      job.RunAt,
				})
			}
			out.FailedJobs = failed
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.AdminOverviewResponse]{Results: out})
}

// GetUsers returns all users (admin only)
// @Summary      List users (admin)
// @Tags         admin
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]dto.UserProfileResponse]
// @Failure      403  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /admin/users [get]
func (ac *adminController) GetUsers(c *echo.Context) error {
	users, err := ac.userRepo.GetAll(c.Request().Context())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	countsByUser, _ := ac.adminRepo.GetUserWorkoutCounts(c.Request().Context())

	results := make([]dto.UserProfileResponse, len(users))
	for i, u := range users {
		resp := dto.NewUserProfileResponse(u)
		resp.WorkoutsCount = countsByUser[u.ID]
		results[i] = resp
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.UserProfileResponse]{
		Results: results,
	})
}

// GetUser returns a specific user (admin only)
// @Summary      Get user (admin)
// @Tags         admin
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "User ID"
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /admin/users/{id} [get]
func (ac *adminController) GetUser(c *echo.Context) error {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	user, err := ac.userRepo.GetByID(c.Request().Context(), userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	})
}

// CreateUser creates a new user account directly (admin only).
func (ac *adminController) CreateUser(c *echo.Context) error {
	var req dto.AdminUserCreateData
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	username := strings.TrimSpace(req.Username)
	displayName := strings.TrimSpace(req.Name)
	if displayName == "" {
		displayName = username
	}

	u := &model.User{
		UserData: model.UserData{
			Admin:  req.Admin,
			Active: req.Active,
		},
		UserSecrets: model.UserSecrets{
			Email: strings.TrimSpace(req.Email),
		},
	}
	u.ResetDefaults()
	u.Profile.Username = username
	u.Profile.DisplayName = displayName

	if req.Password != "" {
		if err := u.SetPassword(req.Password); err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
	}

	if ac.cfg.ActivityPubActive {
		u.ActivityPub = true
		u.DefaultWorkoutVisibility = model.WorkoutVisibilityFollowers
		u.Profile.User = u
		if err := u.Profile.GenerateActivityPubKeys(false); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	if err := ac.userRepo.Create(c.Request().Context(), u); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusCreated, dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(u),
	})
}

// UpdateUser updates a specific user (admin only)
// @Summary      Update user (admin)
// @Tags         admin
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "User ID"
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /admin/users/{id} [put]
//
//nolint:gocyclo // validates and persists admin updates across user, profile, password, and ActivityPub keys
func (ac *adminController) UpdateUser(c *echo.Context) error {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	user, err := ac.userRepo.GetByID(c.Request().Context(), userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	var updateData dto.AdminUserUpdateData
	if err := c.Bind(&updateData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&updateData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actingAdmin := currentUser(c)
	if actingAdmin != nil && actingAdmin.ID == user.ID && (!updateData.Admin || !updateData.Active) {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot remove your own admin or active status"))
	}

	user.Email = strings.TrimSpace(updateData.Email)
	user.Profile.DisplayName = strings.TrimSpace(updateData.Name)
	if updateData.Username != "" {
		user.Profile.Username = strings.TrimSpace(updateData.Username)
	}
	user.Admin = updateData.Admin
	user.Active = updateData.Active
	if updateData.ActivityPub != nil {
		user.ActivityPub = *updateData.ActivityPub
		if user.ActivityPub && (user.Profile.PublicKey == "" || user.Profile.PrivateKey == "") {
			user.Profile.User = user
			if err := user.Profile.GenerateActivityPubKeys(false); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
		}
	}

	if updateData.Password != "" {
		if err := user.SetPassword(updateData.Password); err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
	}

	if err := ac.userRepo.Save(c.Request().Context(), user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if (updateData.Password != "" || !user.Active) && ac.sessionRepo != nil {
		_ = ac.sessionRepo.RevokeAllForUser(c.Request().Context(), user.ID, time.Now().UTC())
	}

	return c.JSON(http.StatusOK, dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	})
}

func (ac *adminController) RotateUserAPKey(c *echo.Context) error {
	ctx := c.Request().Context()
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	user, err := ac.userRepo.GetByID(ctx, userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	user.Profile.User = user
	if err := user.Profile.GenerateActivityPubKeys(true); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	if ac.profileRepo != nil {
		if err := ac.profileRepo.Save(ctx, &user.Profile); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	} else if err := ac.userRepo.Save(ctx, user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if user.ActivityPubEnabled() && ac.deliverySvc != nil && ac.followerRepo != nil {
		oc := activitypub.OriginConfig{Host: ac.cfg.Host, WebRoot: ac.cfg.WebRoot, FallbackHost: c.Request().Host, FallbackScheme: "https"}
		actorDoc := activitypub.BuildLocalActor(oc, user)
		actorIRI := oc.LocalActorIRI(user.Profile.Username)
		updateDoc := activitypub.NewUpdateActivity(
			oc.Origin()+"/ap/activities/"+uuid.NewString(),
			actorIRI,
			actorDoc,
			[]string{"https://www.w3.org/ns/activitystreams#Public", actorIRI + "/followers"},
			nil,
		)
		if raw, mErr := json.Marshal(updateDoc); mErr == nil {
			if followers, fErr := ac.followerRepo.ListApprovedFollowers(ctx, user.Profile.ID); fErr == nil {
				for _, f := range followers {
					if f.Profile == nil || f.Profile.IsLocal() || f.Profile.InboxURL == nil {
						continue
					}
					pid := f.Profile.ID
					_ = ac.deliverySvc.EnqueueDirectActivity(ctx, user, &pid, *f.Profile.InboxURL, raw)
				}
			}
		}
	}

	return c.JSON(http.StatusOK, dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	})
}

// DeleteUser deletes a specific user (admin only)
// @Summary      Delete user (admin)
// @Tags         admin
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Param        id   path  int  true  "User ID"
// @Produce      json
// @Success      200  {object}  dto.Response[string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /admin/users/{id} [delete]
func (ac *adminController) DeleteUser(c *echo.Context) error {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actingAdmin := currentUser(c)
	if actingAdmin != nil && actingAdmin.ID == userID {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot delete your own account"))
	}

	user, err := ac.userRepo.GetByID(c.Request().Context(), userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := ac.userRepo.Delete(c.Request().Context(), user.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[any]{
		Results: map[string]string{"message": "User deleted successfully"},
	})
}

// RevokeUserSessions revokes all active sessions for the specified user (admin only).
func (ac *adminController) RevokeUserSessions(c *echo.Context) error {
	userID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	now := time.Now().UTC()
	if err := ac.sessionRepo.RevokeAllForUser(c.Request().Context(), userID, now); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "User sessions revoked"},
	})
}

// GetOAuthClients lists dynamically registered OAuth clients and their active session counts.
func (ac *adminController) GetOAuthClients(c *echo.Context) error {
	clients, err := ac.sessionRepo.ListOAuthClientsWithSessionCounts(c.Request().Context(), time.Now().UTC())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	res := make([]dto.AdminOAuthClientResponse, len(clients))
	for i, item := range clients {
		cl := item.Client
		res[i] = dto.AdminOAuthClientResponse{
			ClientID:            cl.ClientID,
			ClientName:          cl.ClientName,
			ClientURI:           cl.ClientURI,
			RedirectURIs:        cl.RedirectURIs,
			Scopes:              cl.Scopes,
			CreatedAt:           cl.CreatedAt,
			ActiveSessionsCount: item.ActiveSessions,
		}
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.AdminOAuthClientResponse]{Results: res})
}

// DeleteOAuthClient deletes an OAuth client and revokes all of its active sessions.
func (ac *adminController) DeleteOAuthClient(c *echo.Context) error {
	clientID := strings.TrimSpace(c.Param("clientId"))
	if clientID == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("client_id is required"))
	}

	if err := ac.sessionRepo.DeleteOAuthClientCascade(c.Request().Context(), clientID, time.Now().UTC()); err != nil {
		if errors.Is(err, repository.ErrOAuthClientNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "OAuth client deleted"},
	})
}

// CleanupFailedJobs deletes failed background jobs from gue_jobs (admin only).
func (ac *adminController) CleanupFailedJobs(c *echo.Context) error {
	deleted, err := ac.adminRepo.CleanupFailedJobs(c.Request().Context())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"deleted_count": deleted},
	})
}

func (ac *adminController) RequeueFailedJobs(c *echo.Context) error {
	requeued, err := ac.adminRepo.RequeueFailedJobs(c.Request().Context(), time.Now().UTC())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"requeued_count": requeued},
	})
}

// GetSecurityStatus returns active session and API key usage counts (admin only).
func (ac *adminController) GetSecurityStatus(c *echo.Context) error {
	ctx := c.Request().Context()
	now := time.Now().UTC()
	var out dto.AdminSecurityStatusResponse

	out.ActiveWebSessions, out.ActiveOAuthSessions, _ = ac.sessionRepo.CountActiveSessionsByType(ctx, now)
	out.ActiveAPIKeyUsers, _ = ac.userRepo.CountAPIActive(ctx)

	return c.JSON(http.StatusOK, dto.Response[dto.AdminSecurityStatusResponse]{Results: out})
}

// LogoutAllUsers revokes all active sessions, pending OAuth codes, and SCS sessions (admin only).
func (ac *adminController) LogoutAllUsers(c *echo.Context) error {
	ctx := c.Request().Context()
	now := time.Now().UTC()
	revoked, _ := ac.sessionRepo.CountActiveSessions(ctx, now)

	if err := ac.sessionRepo.RevokeAllAndClearCodes(ctx, now); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"revoked_sessions": revoked},
	})
}

// RefreshUserWorkouts marks and schedules all workouts for a specific user for refresh (admin only).
func (ac *adminController) RefreshUserWorkouts(c *echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	ctx := c.Request().Context()
	user, err := ac.userRepo.GetByID(ctx, id)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if ac.workoutRepo == nil || ac.profileRepo == nil || ac.gueClient == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("workout refresh dependencies not configured"))
	}

	workouts, err := ac.workoutRepo.ListByProfileID(ctx, user.Profile.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	workoutIDs := make([]uint64, 0, len(workouts))
	for _, w := range workouts {
		workoutIDs = append(workoutIDs, w.ID)
	}

	if err := ac.profileRepo.MarkWorkoutsDirty(ctx, user.Profile.ID); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return ac.enqueueAndRespondWorkoutRefresh(c, workoutIDs)
}

// RefreshAllWorkouts marks and schedules every workout across all users for refresh (admin only).
func (ac *adminController) RefreshAllWorkouts(c *echo.Context) error {
	if ac.workoutRepo == nil || ac.gueClient == nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("workout refresh dependencies not configured"))
	}

	ctx := c.Request().Context()
	workoutIDs, err := ac.workoutRepo.ListAllIDs(ctx)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	for _, workoutID := range workoutIDs {
		if err := ac.workoutRepo.SetDirty(ctx, workoutID, true); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	return ac.enqueueAndRespondWorkoutRefresh(c, workoutIDs)
}

func (ac *adminController) enqueueAndRespondWorkoutRefresh(c *echo.Context, workoutIDs []uint64) error {
	ctx := c.Request().Context()
	enqueued := 0
	failed := 0

	for _, workoutID := range workoutIDs {
		if err := worker.EnqueueWorkoutUpdate(ctx, ac.gueClient, workoutID); err != nil {
			failed++
			if ac.logger != nil {
				ac.logger.Error("Failed to enqueue workout update", "workout_id", workoutID, "error", err)
			}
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

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{
			"message": message,
			"count":   strconv.Itoa(enqueued),
		},
	})
}

// UpdateConfig updates application config (admin only)
// @Summary      Update config (admin)
// @Tags         admin
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.AppInfoResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /admin/config [put]
func (ac *adminController) UpdateConfig(c *echo.Context) error {
	var userCfg model.UserConfig

	if err := c.Bind(&userCfg); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := ac.configRepo.Save(c.Request().Context(), &model.Config{UserConfig: userCfg}); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := ac.resetConfiguration(c.Request().Context()); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	cfg := ac.cfg
	v := ac.version

	resp := dto.Response[dto.AppInfoResponse]{
		Results: dto.AppInfoResponse{
			Version:                    v.PrettyVersion(),
			VersionSha:                 v.Sha,
			RegistrationDisabled:       cfg.RegistrationDisabled,
			SocialsDisabled:            cfg.SocialsDisabled,
			AutoImportEnabled:          cfg.AutoImportEnabled,
			ActivityPubActive:          cfg.IsActivityPubEnabled(),
			ActivityPubEnabled:         cfg.ActivityPubEnabled,
			ActivityPubAuthorizedFetch: cfg.ActivityPubAuthorizedFetch,
			ActivityPubAllowlistMode:   cfg.ActivityPubAllowlistMode,
			InstanceName:               cfg.InstanceName,
			InstanceDescription:        cfg.InstanceDescription,
			FediverseLoginEnabled:      cfg.FediverseLoginEnabled,
			AutoActivateUsers:          cfg.AutoActivateUsers,
			NotificationProviders:      cfg.AvailableNotificationProviders(),
		},
	}

	if ac.cfg.VapidPublicKey != "" {
		resp.Results.WebpushPublicKey = &ac.cfg.VapidPublicKey
	}

	return c.JSON(http.StatusOK, resp)
}

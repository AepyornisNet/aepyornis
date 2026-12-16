package controller

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

type AdminController interface {
	GetOverview(c *echo.Context) error
	GetUsers(c *echo.Context) error
	GetUser(c *echo.Context) error
	CreateUser(c *echo.Context) error
	UpdateUser(c *echo.Context) error
	DeleteUser(c *echo.Context) error
	RevokeUserSessions(c *echo.Context) error
	GetOAuthClients(c *echo.Context) error
	DeleteOAuthClient(c *echo.Context) error
	CleanupFailedJobs(c *echo.Context) error
	GetSecurityStatus(c *echo.Context) error
	LogoutAllUsers(c *echo.Context) error
	UpdateConfig(c *echo.Context) error
}

type adminController struct {
	cfg                *config.Config
	db                 *gorm.DB
	resetConfiguration func(ctx context.Context) error
	configRepo         repository.Config
	sessionRepo        repository.AuthSession
	userRepo           repository.User
	version            *version.Version
}

func NewAdminController(injector do.Injector, resetConfiguration func(ctx context.Context) error) AdminController {
	return &adminController{
		cfg:                do.MustInvoke[*config.Config](injector),
		db:                 do.MustInvoke[*gorm.DB](injector),
		resetConfiguration: resetConfiguration,
		configRepo:         do.MustInvoke[repository.Config](injector),
		sessionRepo:        do.MustInvoke[repository.AuthSession](injector),
		userRepo:           do.MustInvoke[repository.User](injector),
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
	out.UsersCount, _ = ac.userRepo.Count(ctx)
	out.ActiveUsersCount, _ = ac.userRepo.CountActive(ctx)
	out.PendingUsersCount = max(out.UsersCount-out.ActiveUsersCount, 0)
	_ = ac.db.Model(&model.Workout{}).Count(&out.WorkoutsCount).Error
	_ = ac.db.Model(&model.RouteSegment{}).Count(&out.RouteSegmentsCount).Error
	out.OAuthClientsCount, _ = ac.sessionRepo.CountOAuthClients(ctx)
	out.ActiveSessionsCount, _ = ac.sessionRepo.CountActiveSessions(ctx, now)

	if ac.cfg.ActivityPubActive {
		_ = ac.db.Model(&model.APStatus{}).Count(&out.ActivityPubOutboxCount).Error
		_ = ac.db.Model(&model.APStatusDelivery{}).Where("status <> ?", "delivered").Count(&out.ActivityPubPendingDeliveries).Error
	}

	if ac.db.Migrator().HasTable("gue_jobs") {
		_ = ac.db.Table("gue_jobs").Where("error_count = 0").Count(&out.PendingJobsCount).Error
		_ = ac.db.Table("gue_jobs").Where("error_count > 0").Count(&out.FailedJobsCount).Error
		if out.FailedJobsCount > 0 {
			var failed []dto.AdminJobError
			_ = ac.db.Table("gue_jobs").
				Select("job_type, error_count, COALESCE(last_error, '') AS last_error, run_at").
				Where("error_count > 0").
				Order("run_at DESC").
				Limit(20).
				Scan(&failed).Error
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

	type workoutCountRow struct {
		ProfileID uint64
		Count     int64
	}
	var countRows []workoutCountRow
	_ = ac.db.Model(&model.Workout{}).
		Select("profile_id, COUNT(*) AS count").
		Group("profile_id").
		Scan(&countRows).Error
	countsByProfile := make(map[uint64]int64, len(countRows))
	for _, row := range countRows {
		countsByProfile[row.ProfileID] = row.Count
	}

	results := make([]dto.UserProfileResponse, len(users))
	for i, u := range users {
		resp := dto.NewUserProfileResponse(u)
		resp.WorkoutsCount = countsByProfile[u.Profile.ID]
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

	if updateData.Password != "" {
		if err := user.SetPassword(updateData.Password); err != nil {
			return renderApiError(c, http.StatusBadRequest, err)
		}
	}

	if err := ac.userRepo.Save(c.Request().Context(), user); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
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
	var deleted int64
	if ac.db.Migrator().HasTable("gue_jobs") {
		res := ac.db.Table("gue_jobs").Where("error_count > 0").Delete(nil)
		if res.Error != nil {
			return renderApiError(c, http.StatusInternalServerError, res.Error)
		}
		deleted = res.RowsAffected
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]int64]{
		Results: map[string]int64{"deleted_count": deleted},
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
	var cnf config.Config

	if err := c.Bind(&cnf); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if err := ac.configRepo.Save(c.Request().Context(), &cnf.Config); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := ac.resetConfiguration(c.Request().Context()); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	cfg := ac.cfg
	v := ac.version

	resp := dto.Response[dto.AppInfoResponse]{
		Results: dto.AppInfoResponse{
			Version:               v.PrettyVersion(),
			VersionSha:            v.Sha,
			RegistrationDisabled:  cfg.RegistrationDisabled,
			SocialsDisabled:       cfg.SocialsDisabled,
			AutoImportEnabled:     cfg.AutoImportEnabled,
			ActivityPubActive:     cfg.ActivityPubActive,
			FediverseLoginEnabled: cfg.FediverseLoginEnabled,
			AutoActivateUsers:     cfg.AutoActivateUsers,
			NotificationProviders: cfg.AvailableNotificationProviders(),
		},
	}

	if ac.cfg.VapidPublicKey != "" {
		resp.Results.WebpushPublicKey = &ac.cfg.VapidPublicKey
	}

	return c.JSON(http.StatusOK, resp)
}

package controller

import (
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
	resetConfiguration func() error
	userRepo           repository.User
	version            *version.Version
}

func NewAdminController(injector do.Injector, resetConfiguration func() error) AdminController {
	return &adminController{
		cfg:                do.MustInvoke[*config.Config](injector),
		db:                 do.MustInvoke[*gorm.DB](injector),
		resetConfiguration: resetConfiguration,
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

	_ = ac.db.Model(&model.User{}).Count(&out.UsersCount).Error
	_ = ac.db.Model(&model.User{}).Where("active = ?", true).Count(&out.ActiveUsersCount).Error
	out.PendingUsersCount = max(out.UsersCount-out.ActiveUsersCount, 0)
	_ = ac.db.Model(&model.Workout{}).Count(&out.WorkoutsCount).Error
	_ = ac.db.Model(&model.RouteSegment{}).Count(&out.RouteSegmentsCount).Error
	_ = ac.db.Model(&model.OAuthClient{}).Count(&out.OAuthClientsCount).Error
	_ = ac.db.Model(&model.AuthSession{}).Where("revoked_at IS NULL AND expires_at > ?", now).Count(&out.ActiveSessionsCount).Error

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
	users, err := ac.userRepo.GetAll()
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

	user, err := ac.userRepo.GetByID(userID)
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

	if err := u.Create(ac.db); err != nil {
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

	user, err := ac.userRepo.GetByID(userID)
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

	if err := user.Save(ac.db); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := user.Profile.Save(ac.db); err != nil {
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

	user, err := ac.userRepo.GetByID(userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := user.Delete(ac.db); err != nil {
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
	if err := ac.db.Model(&model.AuthSession{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", now).Error; err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "User sessions revoked"},
	})
}

// GetOAuthClients lists dynamically registered OAuth clients and their active session counts.
func (ac *adminController) GetOAuthClients(c *echo.Context) error {
	var clients []model.OAuthClient
	if err := ac.db.Order("created_at DESC").Find(&clients).Error; err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	type sessionCountRow struct {
		ClientID string
		Count    int64
	}
	var countRows []sessionCountRow
	_ = ac.db.Model(&model.AuthSession{}).
		Select("client_id, COUNT(*) AS count").
		Where("client_id IS NOT NULL AND revoked_at IS NULL AND expires_at > ?", time.Now().UTC()).
		Group("client_id").
		Scan(&countRows).Error
	counts := make(map[string]int64, len(countRows))
	for _, r := range countRows {
		counts[r.ClientID] = r.Count
	}

	res := make([]dto.AdminOAuthClientResponse, len(clients))
	for i, cl := range clients {
		res[i] = dto.AdminOAuthClientResponse{
			ClientID:            cl.ClientID,
			ClientName:          cl.ClientName,
			ClientURI:           cl.ClientURI,
			RedirectURIs:        []string(cl.RedirectURIs),
			Scopes:              cl.Scopes,
			CreatedAt:           cl.CreatedAt,
			ActiveSessionsCount: counts[cl.ClientID],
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

	now := time.Now().UTC()
	if err := ac.db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Model(&model.AuthSession{}).
			Where("client_id = ? AND revoked_at IS NULL", clientID).
			Update("revoked_at", now).Error
		_ = tx.Where("client_id = ?", clientID).Delete(&model.OAuthAuthorizationCode{}).Error
		res := tx.Where("client_id = ?", clientID).Delete(&model.OAuthClient{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return repository.ErrOAuthClientNotFound
		}
		return nil
	}); err != nil {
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
	now := time.Now().UTC()
	var out dto.AdminSecurityStatusResponse

	_ = ac.db.Model(&model.AuthSession{}).
		Where("client_id IS NULL AND revoked_at IS NULL AND expires_at > ?", now).
		Count(&out.ActiveWebSessions).Error
	_ = ac.db.Model(&model.AuthSession{}).
		Where("client_id IS NOT NULL AND revoked_at IS NULL AND expires_at > ?", now).
		Count(&out.ActiveOAuthSessions).Error
	_ = ac.db.Model(&model.User{}).
		Where("active = ? AND api_active = ?", true, true).
		Count(&out.ActiveAPIKeyUsers).Error

	return c.JSON(http.StatusOK, dto.Response[dto.AdminSecurityStatusResponse]{Results: out})
}

// LogoutAllUsers revokes all active sessions, pending OAuth codes, and SCS sessions (admin only).
func (ac *adminController) LogoutAllUsers(c *echo.Context) error {
	now := time.Now().UTC()
	var revoked int64

	if err := ac.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.AuthSession{}).
			Where("revoked_at IS NULL").
			Update("revoked_at", now)
		if res.Error != nil {
			return res.Error
		}
		revoked = res.RowsAffected

		if err := tx.Where("1 = 1").Delete(&model.OAuthAuthorizationCode{}).Error; err != nil {
			return err
		}

		if tx.Migrator().HasTable("sessions") {
			if err := tx.Exec(`DELETE FROM sessions`).Error; err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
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

	if err := cnf.Save(ac.db); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if err := ac.resetConfiguration(); err != nil {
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

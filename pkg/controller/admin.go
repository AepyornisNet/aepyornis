package controller

import (
	"net/http"
	"strconv"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

type AdminController interface {
	GetUsers(c *echo.Context) error
	GetUser(c *echo.Context) error
	UpdateUser(c *echo.Context) error
	DeleteUser(c *echo.Context) error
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

	results := make([]dto.UserProfileResponse, len(users))
	for i, u := range users {
		results[i] = dto.NewUserProfileResponse(u)
	}

	resp := dto.Response[[]dto.UserProfileResponse]{
		Results: results,
	}

	return c.JSON(http.StatusOK, resp)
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

	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	return c.JSON(http.StatusOK, resp)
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

	user.Email = updateData.Email
	user.Profile.DisplayName = updateData.Name
	if updateData.Username != "" {
		user.Profile.Username = updateData.Username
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

	resp := dto.Response[dto.UserProfileResponse]{
		Results: dto.NewUserProfileResponse(user),
	}

	return c.JSON(http.StatusOK, resp)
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

	user, err := ac.userRepo.GetByID(userID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	if err := user.Delete(ac.db); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	resp := dto.Response[any]{
		Results: map[string]string{"message": "User deleted successfully"},
	}

	return c.JSON(http.StatusOK, resp)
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
			FediverseLoginEnabled: !cfg.FediverseLoginDisabled,
			NotificationProviders: cfg.AvailableNotificationProviders(),
		},
	}

	if ac.cfg.VapidPublicKey != "" {
		resp.Results.WebpushPublicKey = &ac.cfg.VapidPublicKey
	}

	return c.JSON(http.StatusOK, resp)
}

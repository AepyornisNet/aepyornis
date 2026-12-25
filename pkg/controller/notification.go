package controller

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/nikoksr/notify/service/webpush"
	"github.com/samber/do/v2"
)

type NotificationController interface {
	GetNotifications(c *echo.Context) error
	MarkAsRead(c *echo.Context) error
	GetConfig(c *echo.Context) error
	UpdateConfig(c *echo.Context) error
	GetWebpushSubscriptions(c *echo.Context) error
	SubscribeWebpush(c *echo.Context) error
	UnsubscribeWebpush(c *echo.Context) error
}

type notificationController struct {
	notificationRepo   repository.Notification
	cfg                *config.Config
	validateWebpushURL func(ctx context.Context, rawURL string) error
}

func NewNotificationController(injector do.Injector) NotificationController {
	return &notificationController{
		notificationRepo: do.MustInvoke[repository.Notification](injector),
		cfg:              do.MustInvoke[*config.Config](injector),
		validateWebpushURL: func(ctx context.Context, rawURL string) error {
			_, err := activitypub.ValidatePublicURL(ctx, rawURL, false, true)
			return err
		},
	}
}

// GetNotifications returns all unread notifications of the user
// @Summary      Get user notifications
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]model.Notification]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications [get]
func (nc *notificationController) GetNotifications(c *echo.Context) error {
	user := currentUser(c)

	unread, err := nc.notificationRepo.GetUnread(c.Request().Context(), user)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("could not read notifications"))
	}

	return c.JSON(http.StatusOK, dto.Response[[]model.Notification]{
		Results: unread,
	})
}

// GetConfig returns current user's notification config
// @Summary      Get notification config
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]model.UserNotificationSettings]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/settings [get]
func (nc *notificationController) GetConfig(c *echo.Context) error {
	user := currentUser(c)

	settings, err := nc.notificationRepo.GetAllUserSettings(c.Request().Context(), user)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	settingsByMethod := make(map[string]model.UserNotificationSettings, len(settings))
	for _, item := range settings {
		settingsByMethod[item.Method] = item
	}

	results := make([]model.UserNotificationSettings, 0, len(nc.cfg.AvailableNotificationProviders()))
	for _, provider := range nc.cfg.AvailableNotificationProviders() {
		if item, ok := settingsByMethod[provider]; ok {
			results = append(results, item)
			continue
		}

		results = append(results, model.UserNotificationSettings{
			UserID:        user.ID,
			Method:        provider,
			FollowRequest: false,
			WorkoutLike:   false,
			WorkoutReply:  false,
		})
	}

	return c.JSON(http.StatusOK, dto.Response[[]model.UserNotificationSettings]{
		Results: results,
	})
}

// UpdateConfig updates current user's notification config
// @Summary      Update notification config
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[model.UserNotificationSettings]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/{type} [post]
func (nc *notificationController) UpdateConfig(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	nType := c.Param("type")
	if !slices.Contains(nc.cfg.AvailableNotificationProviders(), nType) {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid notification type"))
	}

	var updateData dto.UserNotificationSettingsData
	if err := c.Bind(&updateData); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	currentSettings, err := nc.notificationRepo.GetUserSettings(ctx, nType, user)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if currentSettings == nil {
		currentSettings = &model.UserNotificationSettings{
			UserID: user.ID,
			Method: nType,
		}
	}

	if strings.TrimSpace(updateData.MethodSettings) != "" {
		rawSettings := []byte(updateData.MethodSettings)
		if !json.Valid(rawSettings) {
			return renderApiError(c, http.StatusBadRequest, errors.New("method_settings must be valid JSON"))
		}

		if nType == "webpush" {
			var sub webpush.Subscription
			if err := json.Unmarshal(rawSettings, &sub); err != nil {
				return renderApiError(c, http.StatusBadRequest, errors.New("invalid webpush subscription JSON structure"))
			}
			if strings.TrimSpace(sub.Endpoint) == "" || strings.TrimSpace(sub.Keys.Auth) == "" || strings.TrimSpace(sub.Keys.P256dh) == "" {
				return renderApiError(c, http.StatusBadRequest, errors.New("webpush subscription must contain endpoint, auth, and p256dh keys"))
			}
			if err := nc.validateWebpushURL(ctx, sub.Endpoint); err != nil {
				return renderApiError(c, http.StatusBadRequest, errors.New("invalid or disallowed webpush endpoint URL"))
			}
			if err := nc.notificationRepo.UpsertWebpushSubscription(ctx, &model.UserWebpushSubscription{
				UserID:    user.ID,
				Endpoint:  sub.Endpoint,
				P256dh:    sub.Keys.P256dh,
				Auth:      sub.Keys.Auth,
				UserAgent: c.Request().UserAgent(),
			}); err != nil {
				return renderApiError(c, http.StatusInternalServerError, err)
			}
		}

		settings := json.RawMessage(updateData.MethodSettings)
		currentSettings.MethodSettings = &settings
	}
	currentSettings.WorkoutReply = updateData.WorkoutReply
	currentSettings.WorkoutLike = updateData.WorkoutLike
	currentSettings.FollowRequest = updateData.FollowRequest

	if err := nc.notificationRepo.UpsertUserSettings(ctx, currentSettings); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, currentSettings)
}

// MarkAsRead marks specified or all notifications as read for the user
// @Summary      Mark notifications as read
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]bool]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/read [post]
func (nc *notificationController) MarkAsRead(c *echo.Context) error {
	user := currentUser(c)
	var payload dto.MarkNotificationsAsReadRequest
	_ = c.Bind(&payload)

	if err := nc.notificationRepo.MarkAsRead(c.Request().Context(), user, payload.IDs); err != nil {
		return renderApiError(c, http.StatusInternalServerError, errors.New("could not mark notifications as read"))
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]bool]{
		Results: map[string]bool{"success": true},
	})
}

// GetWebpushSubscriptions returns current user's registered WebPush subscriptions
// @Summary      Get registered WebPush subscriptions
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Success      200  {object}  dto.Response[[]model.UserWebpushSubscription]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/webpush/subscriptions [get]
func (nc *notificationController) GetWebpushSubscriptions(c *echo.Context) error {
	user := currentUser(c)
	subs, err := nc.notificationRepo.ListWebpushSubscriptions(c.Request().Context(), user.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[[]model.UserWebpushSubscription]{
		Results: subs,
	})
}

// SubscribeWebpush registers or updates a WebPush subscription for current user
// @Summary      Subscribe WebPush endpoint
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[model.UserWebpushSubscription]
// @Failure      400  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/webpush/subscribe [post]
func (nc *notificationController) SubscribeWebpush(c *echo.Context) error {
	user := currentUser(c)

	var payload dto.WebpushSubscriptionRequest
	if err := c.Bind(&payload); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&payload); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	userAgent := strings.TrimSpace(payload.UserAgent)
	if userAgent == "" {
		userAgent = c.Request().UserAgent()
	}

	endpoint := strings.TrimSpace(payload.Endpoint)
	if err := nc.validateWebpushURL(c.Request().Context(), endpoint); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid or disallowed webpush endpoint URL"))
	}

	sub := model.UserWebpushSubscription{
		UserID:    user.ID,
		Endpoint:  endpoint,
		P256dh:    strings.TrimSpace(payload.Keys.P256dh),
		Auth:      strings.TrimSpace(payload.Keys.Auth),
		UserAgent: userAgent,
	}
	if err := nc.notificationRepo.UpsertWebpushSubscription(c.Request().Context(), &sub); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[model.UserWebpushSubscription]{
		Results: sub,
	})
}

// UnsubscribeWebpush deletes a WebPush subscription for current user
// @Summary      Unsubscribe WebPush endpoint
// @Tags         notification
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]bool]
// @Failure      500  {object}  dto.Response[string]
// @Router       /notifications/webpush/unsubscribe [post]
func (nc *notificationController) UnsubscribeWebpush(c *echo.Context) error {
	ctx := c.Request().Context()
	user := currentUser(c)

	var payload dto.WebpushUnsubscribeRequest
	_ = c.Bind(&payload)

	endpoint := strings.TrimSpace(payload.Endpoint)
	var err error
	if endpoint != "" {
		err = nc.notificationRepo.DeleteWebpushSubscription(ctx, user.ID, endpoint)
	} else {
		err = nc.notificationRepo.DeleteAllWebpushSubscriptions(ctx, user.ID)
	}
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]bool]{
		Results: map[string]bool{"success": true},
	})
}

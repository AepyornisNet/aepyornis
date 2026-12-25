package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestNotificationController(t *testing.T) (NotificationController, repository.User) {
	t.Helper()

	pool := dbpkg.TestPool(t)
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				VapidPublicKey:  "test-public-key",
				VapidPrivateKey: "test-private-key",
			},
		},
	}

	injector := do.New(repository.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	return NewNotificationController(injector), do.MustInvoke[repository.User](injector)
}

func TestUpdateConfig_Validation(t *testing.T) {
	nc, userRepo := setupTestNotificationController(t)

	user := &model.User{
		UserData: model.UserData{Active: true},
		UserSecrets: model.UserSecrets{
			Email: "test@example.com",
		},
		Profile: model.Profile{Username: "notifuser", DisplayName: "Notif User"},
	}
	require.NoError(t, user.SetPassword("validpassword123"))
	require.NoError(t, userRepo.Create(context.Background(), user))

	e := echo.New()
	e.Validator = validator.New()

	t.Run("Invalid Notification Type", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/notifications/invalid_provider", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "type", Value: "invalid_provider"}})
		c.Set("user_info", user)

		err := nc.UpdateConfig(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Garbage JSON in method_settings", func(t *testing.T) {
		body := dto.UserNotificationSettingsData{
			MethodSettings: "not valid json {",
			FollowRequest:  true,
		}
		data, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/notifications/webpush", bytes.NewReader(data))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "type", Value: "webpush"}})
		c.Set("user_info", user)

		err = nc.UpdateConfig(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Valid webpush subscription upserts settings and subscription", func(t *testing.T) {
		ctrl := nc.(*notificationController)
		origValidator := ctrl.validateWebpushURL
		ctrl.validateWebpushURL = func(context.Context, string) error { return nil }
		t.Cleanup(func() { ctrl.validateWebpushURL = origValidator })

		body := dto.UserNotificationSettingsData{
			MethodSettings: `{"endpoint":"https://push.example/sub1","keys":{"auth":"a1","p256dh":"p1"}}`,
			FollowRequest:  true,
			WorkoutLike:    true,
			WorkoutReply:   true,
		}
		data, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/notifications/webpush", bytes.NewReader(data))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "type", Value: "webpush"}})
		c.Set("user_info", user)

		require.NoError(t, nc.UpdateConfig(c))
		assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		// Verify subscription persisted in Postgres
		reqList := httptest.NewRequest(http.MethodGet, "/notifications/webpush/subscriptions", nil)
		recList := httptest.NewRecorder()
		cList := e.NewContext(reqList, recList)
		cList.Set("user_info", user)
		require.NoError(t, nc.GetWebpushSubscriptions(cList))
		assert.Equal(t, http.StatusOK, recList.Code)
		assert.Contains(t, recList.Body.String(), "https://push.example/sub1")
	})
}

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/alexedwards/scs/v2"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionMiddlewareScoping(t *testing.T) {
	sessionCalled := false
	fakeSessionMW := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			sessionCalled = true
			return next(c)
		}
	}

	e := echo.New()
	publicGroup := e.Group("")
	publicGroup.GET("/health", func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	a := &App{
		Config:         &config.Config{},
		sessionManager: scs.New(),
		injector:       do.New(repository.Package),
	}
	do.ProvideValue(a.injector, a.Config)
	do.ProvideValue(a.injector, a.sessionManager)

	// Verify /health does not trigger session middleware when scoped to auth groups only.
	authGroup := publicGroup.Group("/api/v2/auth")
	authGroup.Use(fakeSessionMW)
	authGroup.POST("/signin", func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.False(t, sessionCalled, "session middleware must not run on /health")

	req = httptest.NewRequest(http.MethodPost, "/api/v2/auth/signin", nil)
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, sessionCalled, "session middleware must run on /api/v2/auth/signin")
}

func configuredApp(t *testing.T) *App {
	t.Helper()
	dsn := dbpkg.TestPoolURL(t)

	t.Setenv("WT_DATABASE_DRIVER", "postgres")
	t.Setenv("WT_DSN", dsn)

	a := defaultApp(t)

	t.Run("should self-configure", func(t *testing.T) {
		require.NoError(t, a.Configure())
	})

	return a
}

func defaultUser(t *testing.T, a *App) *model.User {
	t.Helper()

	u := &model.User{
		UserData: model.UserData{
			Active: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "my-username@example.com",
			Password: "my-password",
		},
		Profile: model.Profile{Username: "my-username", DisplayName: "my-name"},
	}

	require.NoError(t, do.MustInvoke[repository.User](a.injector).Create(context.Background(), u))

	return u
}

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/controller"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubAuthSessionRepo struct {
	repository.AuthSession
	sessionsByRefreshHash map[string]*model.AuthSession
}

func (s *stubAuthSessionRepo) GetSessionByRefreshHash(_ context.Context, hash string) (*model.AuthSession, error) {
	if sess, ok := s.sessionsByRefreshHash[hash]; ok {
		return sess, nil
	}
	return nil, repository.ErrSessionNotFound
}

func TestOptionalCookieAuthMiddleware_Signals401ForActiveRefreshSession(t *testing.T) {
	injector := do.New()
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				JWTEncryptionKey: "test-secret-for-optional-cookie-middleware",
			},
		},
	}
	do.ProvideValue(injector, cfg)

	sessionRepo := &stubAuthSessionRepo{sessionsByRefreshHash: map[string]*model.AuthSession{}}
	do.ProvideValue[repository.AuthSession](injector, sessionRepo)

	tokenSvc, err := service.NewTokenService(injector)
	require.NoError(t, err)
	do.ProvideValue[service.TokenService](injector, tokenSvc)

	now := time.Now().UTC()
	activeRefresh := "active-refresh-token"
	revokedRefresh := "revoked-refresh-token"
	revokedAt := now.Add(-time.Minute)

	sessionRepo.sessionsByRefreshHash[tokenSvc.HashToken(activeRefresh)] = &model.AuthSession{
		ID:        "sess-active",
		UserID:    1,
		ExpiresAt: now.Add(time.Hour),
	}
	sessionRepo.sessionsByRefreshHash[tokenSvc.HashToken(revokedRefresh)] = &model.AuthSession{
		ID:        "sess-revoked",
		UserID:    1,
		ExpiresAt: now.Add(time.Hour),
		RevokedAt: &revokedAt,
	}

	a := &App{
		Config:   cfg,
		injector: injector,
	}

	e := echo.New()
	e.GET("/optional", func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}, a.OptionalCookieAuthMiddleware)

	// 1. Anonymous visitor with no cookies proceeds cleanly (200)
	req := httptest.NewRequest(http.MethodGet, "/optional", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 2. Missing access token + active refresh cookie returns 401 so client refreshes and retries
	req = httptest.NewRequest(http.MethodGet, "/optional", nil)
	req.AddCookie(testAuthCookie(controller.RefreshTokenCookieName, activeRefresh))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 3. Invalid/expired access token + active refresh cookie also returns 401
	req = httptest.NewRequest(http.MethodGet, "/optional", nil)
	req.AddCookie(testAuthCookie(controller.AccessTokenCookieName, "expired.jwt.token"))
	req.AddCookie(testAuthCookie(controller.RefreshTokenCookieName, activeRefresh))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 4. Stale/revoked refresh cookie proceeds as anonymous so public pages still load (200)
	req = httptest.NewRequest(http.MethodGet, "/optional", nil)
	req.AddCookie(testAuthCookie(controller.RefreshTokenCookieName, revokedRefresh))
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func testAuthCookie(name, value string) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/controller"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/samber/do/v2"
)

// ValidateCookieAuthMiddleware validates the wt_access_token HttpOnly cookie when no
// Authorization header or api-key query parameter is provided.
func (a *App) ValidateCookieAuthMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Header.Get("Authorization") != "" || c.Request().URL.Query().Get("api-key") != "" {
			return next(c)
		}

		cookie, err := c.Cookie(controller.AccessTokenCookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			return a.renderAPIV2Error(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}

		if !a.authenticateAccessToken(c, cookie.Value) {
			return a.renderAPIV2Error(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}

		return next(c)
	}
}

// OptionalCookieAuthMiddleware attaches user info from wt_access_token if present,
// but allows unauthenticated requests to proceed as AnonymousUser.
// If the short-lived access token is missing or expired while an active refresh session
// cookie is present, it responds with 401 Unauthorized so the SPA auth interceptor
// refreshes the access token and retries instead of receiving a misleading 404/anonymous view.
func (a *App) OptionalCookieAuthMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Header.Get("Authorization") != "" || c.Request().URL.Query().Get("api-key") != "" {
			return next(c)
		}

		if cookie, err := c.Cookie(controller.AccessTokenCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
			if a.authenticateAccessToken(c, cookie.Value) {
				return next(c)
			}
		}

		if a.hasActiveRefreshCookie(c) {
			return a.renderAPIV2Error(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}

		return next(c)
	}
}

func (a *App) hasActiveRefreshCookie(c *echo.Context) bool {
	refreshCookie, err := c.Cookie(controller.RefreshTokenCookieName)
	if err != nil || strings.TrimSpace(refreshCookie.Value) == "" {
		return false
	}

	tokenSvc := do.MustInvoke[service.TokenService](a.injector)
	sessionRepo := do.MustInvoke[repository.AuthSession](a.injector)
	sess, err := sessionRepo.GetSessionByRefreshHash(c.Request().Context(), tokenSvc.HashToken(refreshCookie.Value))
	if err != nil {
		return false
	}

	return sess.IsActive(time.Now().UTC())
}

// ValidateAPIKeyMiddleware validates the API key or JWT bearer token and attaches user info to the context.
func (a *App) ValidateAPIKeyMiddleware(c *echo.Context, key string, source middleware.ExtractorSource) (bool, error) {
	token := strings.TrimSpace(key)
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}

	if token == "" {
		return false, dto.ErrInvalidAPIKey
	}

	// 1. Try validating as revocable access JWT
	if a.authenticateAccessToken(c, token) {
		return true, nil
	}

	// 2. Fallback: validate as static per-user API key
	u, err := do.MustInvoke[repository.User](a.injector).GetByAPIKey(c.Request().Context(), token)
	if err != nil {
		return false, dto.ErrInvalidAPIKey
	}

	if !u.IsActive() || !u.APIActive {
		return false, dto.ErrInvalidAPIKey
	}

	a.setContextUser(c, u)

	return true, nil
}

func (a *App) authenticateAccessToken(c *echo.Context, rawToken string) bool {
	tokenSvc := do.MustInvoke[service.TokenService](a.injector)
	claims, session, err := tokenSvc.ValidateAccessToken(c.Request().Context(), rawToken)
	if err != nil {
		return false
	}

	userID, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || userID == 0 {
		return false
	}

	u, err := do.MustInvoke[repository.User](a.injector).GetByID(c.Request().Context(), userID)
	if err != nil || !u.IsActive() {
		return false
	}

	c.Set("auth_session_id", session.ID)
	c.Set("auth_scope", session.Scope)
	c.Set("auth_is_oauth", session.ClientID != nil && *session.ClientID != "")
	a.setContextUser(c, u)
	return true
}

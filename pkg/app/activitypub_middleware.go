package app

import (
	"errors"
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

func (a *App) ActivityPubEnabledMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !a.Config.IsActivityPubEnabled() {
			return a.renderAPIV2Error(c, http.StatusNotFound, dto.ErrNotFound)
		}
		return next(c)
	}
}

func (a *App) RequestingActorMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		resolver, err := do.Invoke[activitypub.KeyResolver](a.injector)
		if err != nil {
			return a.renderAPIV2Error(c, http.StatusInternalServerError, dto.ErrInternalServerError)
		}
		nonceStore, _ := do.Invoke[*activitypub.NonceStore](a.injector)

		authActor, err := activitypub.VerifyRequest(c.Request(), resolver, nonceStore)
		if err != nil {
			switch {
			case errors.Is(err, activitypub.ErrUnsignedRequest):
				if c.Request().Method == http.MethodGet && a.Config.ActivityPubAuthorizedFetch {
					return a.renderAPIV2Error(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
				}
				return next(c)
			case errors.Is(err, activitypub.ErrDomainSuspended):
				a.logger.Warn("rejected ActivityPub request from suspended domain", "error", err)
				return a.renderAPIV2Error(c, http.StatusForbidden, dto.ErrNotAuthorized)
			case errors.Is(err, activitypub.ErrBodyTooLarge):
				return a.renderAPIV2Error(c, http.StatusRequestEntityTooLarge, dto.ErrBadRequest)
			default:
				a.logger.Warn("invalid ActivityPub request signature", "error", err)
				return a.renderAPIV2Error(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
			}
		}

		if authActor != nil {
			c.Set(activitypub.ActorContextKey, authActor)
		}

		return next(c)
	}
}

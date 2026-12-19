package controller

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type ApInboxController interface {
	Inbox(c *echo.Context) error
	SharedInbox(c *echo.Context) error
}

type apInboxController struct {
	logger      *slog.Logger
	userRepo    repository.User
	profileRepo repository.Profile
	inboxSvc    service.ActivityPubInboxService
}

func NewApInboxController(injector do.Injector) ApInboxController {
	return &apInboxController{
		logger:      do.MustInvoke[*slog.Logger](injector),
		userRepo:    do.MustInvoke[repository.User](injector),
		profileRepo: do.MustInvoke[repository.Profile](injector),
		inboxSvc:    do.MustInvoke[service.ActivityPubInboxService](injector),
	}
}

func (ac *apInboxController) targetActivityPubUser(c *echo.Context) (*model.User, error) {
	username := c.Param("username")
	if username == "" {
		return nil, errors.New("username not found")
	}

	user, err := ac.userRepo.GetByUsername(c.Request().Context(), username)
	if err != nil || !user.ActivityPubEnabled() {
		return nil, errors.New("resource not found")
	}

	return user, nil
}

func (ac *apInboxController) authenticatedAPActor(c *echo.Context) (*activitypub.AuthenticatedActor, error) {
	if actor, ok := c.Get(activitypub.ActorContextKey).(*activitypub.AuthenticatedActor); ok && actor != nil && actor.Profile != nil {
		return actor, nil
	}
	return nil, errors.New("missing authenticated ActivityPub actor")
}

// Inbox handles incoming ActivityPub activities for a specific local user.
func (ac *apInboxController) Inbox(c *echo.Context) error {
	authActor, err := ac.authenticatedAPActor(c)
	if err != nil {
		return renderApiError(c, http.StatusUnauthorized, err)
	}

	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	rawBody, err := io.ReadAll(io.LimitReader(c.Request().Body, activitypub.MaxSignatureBodyBytes+1))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if len(rawBody) > activitypub.MaxSignatureBodyBytes {
		return renderApiError(c, http.StatusRequestEntityTooLarge, activitypub.ErrBodyTooLarge)
	}

	status, procErr := ac.inboxSvc.ProcessActivity(c.Request().Context(), authActor.Profile, targetUser, rawBody)
	if procErr != nil {
		ac.logger.Warn("activitypub inbox processing failed", "status", status, "error", procErr)
		return renderApiError(c, status, procErr)
	}
	return c.NoContent(status)
}

// SharedInbox handles incoming ActivityPub activities on /ap/inbox.
func (ac *apInboxController) SharedInbox(c *echo.Context) error {
	authActor, err := ac.authenticatedAPActor(c)
	if err != nil {
		return renderApiError(c, http.StatusUnauthorized, err)
	}

	rawBody, err := io.ReadAll(io.LimitReader(c.Request().Body, activitypub.MaxSignatureBodyBytes+1))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if len(rawBody) > activitypub.MaxSignatureBodyBytes {
		return renderApiError(c, http.StatusRequestEntityTooLarge, activitypub.ErrBodyTooLarge)
	}

	status, procErr := ac.inboxSvc.ProcessActivity(c.Request().Context(), authActor.Profile, nil, rawBody)
	if procErr != nil {
		ac.logger.Warn("activitypub shared inbox processing failed", "status", status, "error", procErr)
		return renderApiError(c, status, procErr)
	}
	return c.NoContent(status)
}

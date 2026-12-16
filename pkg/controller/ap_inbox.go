package controller

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	vocab "github.com/go-ap/activitypub"
	"github.com/go-ap/jsonld"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type ApInboxController interface {
	Inbox(c *echo.Context) error
}

type apInboxController struct {
	logger               *slog.Logger
	userRepo             repository.User
	inboxActivityHandler *aputil.InboxActivityHandler
}

func NewApInboxController(injector do.Injector) ApInboxController {
	return &apInboxController{
		logger:   do.MustInvoke[*slog.Logger](injector),
		userRepo: do.MustInvoke[repository.User](injector),
		inboxActivityHandler: aputil.NewInboxActivityHandler(
			do.MustInvoke[repository.Follower](injector),
			do.MustInvoke[repository.APOutbox](injector),
			do.MustInvoke[repository.WorkoutLike](injector),
			do.MustInvoke[repository.WorkoutReply](injector),
			do.MustInvoke[repository.APStatus](injector),
			do.MustInvoke[service.ActivityPubProfileService](injector),
		),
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

func requestingActor(c *echo.Context) (*aputil.RequestActor, error) {
	actor, ok := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)
	if ok && actor != nil {
		return actor, nil
	}

	return nil, errors.New("requesting actor invalid")
}

// Inbox handles incoming ActivityPub activities for a local user inbox
// @Summary      Post ActivityPub inbox activity
// @Tags         activity-pub
// @Param        username  path  string  true  "Username"
// @Accept       json
// @Success      202  {string}  string
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Router       /ap/users/{username}/inbox [post]
func (ac *apInboxController) Inbox(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	payload, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("failed to read request body: %w", err))
	}

	ac.logger.With("payload", string(payload)).Debug("Received ap inbox request")

	var activity vocab.Activity
	err = jsonld.Unmarshal(payload, &activity)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("failed to parse JSON-LD: %w", err))
	}

	actor, err := requestingActor(c)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	var item vocab.Item = activity
	handled := false

	err = vocab.On(item, func(act *vocab.Activity) error {
		routed, routeErr := ac.inboxActivityHandler.HandleActivity(c.Request().Context(), &actor.Actor, targetUser.ID, targetUser.Profile.ID, act)
		handled = routed
		return routeErr
	})
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if !handled {
		return c.NoContent(http.StatusNotImplemented)
	}

	return c.NoContent(http.StatusAccepted)
}

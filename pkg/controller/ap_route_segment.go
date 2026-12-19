package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type ApRouteSegmentController interface {
	GetTrail(c *echo.Context) error
	GetActivityPubTrail(c *echo.Context) error
	GetTrailFile(c *echo.Context) error
}

type apRouteSegmentController struct {
	cfg              *config.Config
	routeSegmentRepo repository.RouteSegment
	userRepo         repository.User
}

func NewApRouteSegmentController(injector do.Injector) ApRouteSegmentController {
	return &apRouteSegmentController{
		cfg:              do.MustInvoke[*config.Config](injector),
		routeSegmentRepo: do.MustInvoke[repository.RouteSegment](injector),
		userRepo:         do.MustInvoke[repository.User](injector),
	}
}

func (ac *apRouteSegmentController) originConfig(c *echo.Context) activitypub.OriginConfig {
	return activitypub.OriginConfig{
		Host:           ac.cfg.Host,
		WebRoot:        ac.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}
}

func (ac *apRouteSegmentController) loadAuthorizedSegment(c *echo.Context) (*model.RouteSegment, *model.User, error) {
	id, err := uuid.Parse(strings.TrimSpace(c.Param("uuid")))
	if err != nil {
		return nil, nil, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	ctx := c.Request().Context()
	rs, err := ac.routeSegmentRepo.GetByPublicUUID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, echo.NewHTTPError(http.StatusNotFound, "not found")
		}
		return nil, nil, echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if rs.IsRemote {
		return nil, nil, echo.NewHTTPError(http.StatusNotFound, "not found")
	}

	var viewer *model.User
	if authActor, ok := c.Get(activitypub.ActorContextKey).(*activitypub.AuthenticatedActor); ok && authActor != nil && authActor.Profile != nil {
		viewer = &model.User{Profile: *authActor.Profile}
	}
	canRead, err := ac.routeSegmentRepo.CanRead(ctx, viewer, rs.ID)
	if err != nil {
		return nil, nil, echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !canRead {
		return nil, nil, echo.NewHTTPError(http.StatusNotFound, "not found")
	}

	if rs.Profile == nil || rs.Profile.UserID == nil {
		return nil, nil, echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	owner, err := ac.userRepo.GetByID(ctx, *rs.Profile.UserID)
	if err != nil || !owner.ActivityPubEnabled() {
		return nil, nil, echo.NewHTTPError(http.StatusNotFound, "not found")
	}

	return rs, owner, nil
}

func (ac *apRouteSegmentController) serveTrailNote(c *echo.Context, rs *model.RouteSegment, owner *model.User) error {
	oc := ac.originConfig(c)
	actorIRI := oc.LocalActorIRI(owner.Profile.Username)
	to, cc := activitypub.AudienceForWorkout(actorIRI, rs.Visibility)
	note := activitypub.BuildWandererTrailNote(oc, owner, rs, to, cc)
	raw, err := json.Marshal(note)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	c.Response().Header().Set(echo.HeaderVary, echo.HeaderAccept)
	return c.Blob(http.StatusOK, "application/activity+json; charset=utf-8", raw)
}

func (ac *apRouteSegmentController) GetTrail(c *echo.Context) error {
	rs, owner, err := ac.loadAuthorizedSegment(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	accept := strings.ToLower(c.Request().Header.Get(echo.HeaderAccept))
	if strings.Contains(accept, "application/activity+json") || strings.Contains(accept, "application/ld+json") {
		return ac.serveTrailNote(c, rs, owner)
	}

	webURL := fmt.Sprintf("%s/route-segments/%d", ac.originConfig(c).Origin(), rs.ID)
	return c.Redirect(http.StatusFound, webURL)
}

func (ac *apRouteSegmentController) GetActivityPubTrail(c *echo.Context) error {
	rs, owner, err := ac.loadAuthorizedSegment(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}
	return ac.serveTrailNote(c, rs, owner)
}

func (ac *apRouteSegmentController) GetTrailFile(c *echo.Context) error {
	rs, _, err := ac.loadAuthorizedSegment(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	filename := strings.TrimSpace(c.Param("filename"))
	if strings.HasSuffix(strings.ToLower(filename), ".gpx") {
		if len(rs.Content) == 0 {
			return renderApiError(c, http.StatusNotFound, errors.New("gpx not found"))
		}
		c.Response().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		return c.Blob(http.StatusOK, activitypub.WandererGPXMimeType, rs.Content)
	}

	if len(rs.CoverImage) > 0 {
		ct := rs.CoverImageContentType
		if ct == "" {
			ct = "image/png"
		}
		return c.Blob(http.StatusOK, ct, rs.CoverImage)
	}

	return renderApiError(c, http.StatusNotFound, errors.New("file not found"))
}

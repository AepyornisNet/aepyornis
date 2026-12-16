package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type WellKnownController interface {
	WebFinger(c *echo.Context) error
	HostMeta(c *echo.Context) error
}

type wellKnownController struct {
	cfg      *config.Config
	userRepo repository.User
}

func NewWellKnownController(injector do.Injector) WellKnownController {
	return &wellKnownController{
		cfg:      do.MustInvoke[*config.Config](injector),
		userRepo: do.MustInvoke[repository.User](injector),
	}
}

// WebFinger implementation based on https://github.com/go-ap/webfinger/blob/master/handlers.go
// @Summary      Resolve ActivityPub actor via WebFinger
// @Tags         activity-pub
// @Param        resource  query  string  true   "Resource URI (for example acct:user@example.com)"
// @Param        rel       query  []string  false  "Optional relation filter"
// @Produce      json
// @Success      200  {object}  dto.WellKnownNode
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /.well-known/webfinger [get]
func (wc *wellKnownController) WebFinger(c *echo.Context) error {
	var req dto.WebFingerRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	res := req.Resource

	typ, handle := splitResourceString(res)
	if typ == "" || handle == "" {
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("invalid resource: %s", res))
	}

	var host string
	switch typ {
	case "acct":
		username, parsedHost, err := aputil.ParseActorHandle(handle)
		if err != nil || parsedHost == "" {
			return renderApiError(c, http.StatusBadRequest, fmt.Errorf("invalid resource: %s", res))
		}
		handle = username
		host = parsedHost
	case "https", "http":
		host = handle
	default:
		return renderApiError(c, http.StatusBadRequest, fmt.Errorf("unsupported resource type: %s", typ))
	}

	if host != wc.cfg.Host {
		return renderApiError(c, http.StatusNotFound, fmt.Errorf("resource not found %s", res))
	}

	user, err := wc.userRepo.GetByUsername(c.Request().Context(), handle)
	if err != nil || !user.ActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, fmt.Errorf("resource not found %s", res))
	}

	resp := dto.WellKnownNode{
		Subject: res,
		Links: []dto.WellKnownLink{
			{
				Rel:  "self",
				Type: "application/activity+json",
				Href: fmt.Sprintf("https://%s/ap/users/%s", wc.cfg.Host, user.Profile.Username),
			},
		},
	}

	if len(req.Rel) > 0 {
		allowed := make(map[string]struct{}, len(req.Rel))
		for _, rel := range req.Rel {
			allowed[rel] = struct{}{}
		}

		filtered := make([]dto.WellKnownLink, 0, len(resp.Links))
		for _, link := range resp.Links {
			if _, ok := allowed[link.Rel]; ok {
				filtered = append(filtered, link)
			}
		}
		resp.Links = filtered
	}

	c.Response().Header().Set(echo.HeaderContentType, "application/jrd+json")
	c.Response().WriteHeader(http.StatusOK)
	return json.NewEncoder(c.Response()).Encode(resp)
}

// HostMeta returns host-meta with the WebFinger LRDD template
// @Summary      Get host-meta document
// @Tags         activity-pub
// @Produce      xml
// @Success      200  {string}  string
// @Router       /.well-known/host-meta [get]
func (wc *wellKnownController) HostMeta(c *echo.Context) error {
	host := wc.cfg.Host
	template := fmt.Sprintf("https://%s/.well-known/webfinger?resource={uri}", host)

	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<XRD xmlns="http://docs.oasis-open.org/ns/xri/xrd-1.0">
  <Link rel="lrdd" type="application/jrd+json" template="%s"/>
</XRD>
`, template)

	c.Response().Header().Set(echo.HeaderContentType, "application/xrd+xml")
	return c.String(http.StatusOK, body)
}

func splitResourceString(res string) (string, string) {
	split := ":"
	if strings.Contains(res, "://") {
		split = "://"
	}
	ar := strings.SplitN(res, split, 2)
	if len(ar) != 2 {
		return "", ""
	}
	typ := ar[0]
	handle := ar[1]
	if len(handle) == 0 {
		return "", ""
	}
	if handle[0] == '@' && len(handle) > 1 {
		handle = handle[1:]
	}
	return typ, handle
}

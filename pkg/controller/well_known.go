package controller

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type WellKnownController interface {
	WebFinger(c *echo.Context) error
	HostMeta(c *echo.Context) error
	NodeInfoWellKnown(c *echo.Context) error
	NodeInfo20(c *echo.Context) error
}

type wellKnownController struct {
	cfg       *config.Config
	userRepo  repository.User
	adminRepo repository.Admin
	ver       *version.Version
}

func NewWellKnownController(injector do.Injector) WellKnownController {
	adminRepo, _ := do.Invoke[repository.Admin](injector)
	ver, _ := do.Invoke[*version.Version](injector)
	return &wellKnownController{
		cfg:       do.MustInvoke[*config.Config](injector),
		userRepo:  do.MustInvoke[repository.User](injector),
		adminRepo: adminRepo,
		ver:       ver,
	}
}

func (wc *wellKnownController) originConfig(c *echo.Context) activitypub.OriginConfig {
	return activitypub.OriginConfig{
		Host:           wc.cfg.Host,
		WebRoot:        wc.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: "https",
	}
}

func (wc *wellKnownController) configuredHost() string {
	h := strings.TrimSpace(wc.cfg.Host)
	h = strings.TrimPrefix(h, "https://")
	h = strings.TrimPrefix(h, "http://")
	h = strings.SplitN(h, "/", 2)[0]
	return strings.ToLower(strings.TrimSpace(h))
}

// WebFinger resolves ActivityPub actors via acct: or https: resource URIs.
// @Summary      Resolve ActivityPub actor via WebFinger
// @Tags         activity-pub
// @Param        resource  query  string    true   "Resource URI (for example acct:user@example.com)"
// @Param        rel       query  []string  false  "Optional relation filter"
// @Produce      json
// @Success      200  {object}  dto.WellKnownNode
// @Failure      400  {object}  dto.Response[string]
// @Failure      404  {object}  dto.Response[string]
// @Router       /.well-known/webfinger [get]
func (wc *wellKnownController) WebFinger(c *echo.Context) error {
	if !wc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, errors.New("activitypub disabled"))
	}

	var req dto.WebFingerRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	username, host, err := parseWebFingerResource(req.Resource)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	expectedHost := wc.configuredHost()
	if expectedHost == "" {
		expectedHost = strings.ToLower(strings.TrimSpace(c.Request().Host))
	}
	if !strings.EqualFold(host, expectedHost) {
		return renderApiError(c, http.StatusNotFound, fmt.Errorf("resource not found %s", req.Resource))
	}

	user, err := wc.userRepo.GetByUsername(c.Request().Context(), username)
	if err != nil || !user.ActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, fmt.Errorf("resource not found %s", req.Resource))
	}

	oc := wc.originConfig(c)
	actorIRI := oc.LocalActorIRI(user.Profile.Username)
	profileURL := oc.LocalProfileURL(user.Profile.Username)

	links := []dto.WellKnownLink{
		{
			Rel:  "self",
			Type: "application/activity+json",
			Href: actorIRI,
		},
		{
			Rel:  "http://webfinger.net/rel/profile-page",
			Type: "text/html",
			Href: profileURL,
		},
	}

	if len(req.Rel) > 0 {
		allowed := make(map[string]struct{}, len(req.Rel))
		for _, rel := range req.Rel {
			allowed[rel] = struct{}{}
		}
		filtered := make([]dto.WellKnownLink, 0, len(links))
		for _, link := range links {
			if _, ok := allowed[link.Rel]; ok {
				filtered = append(filtered, link)
			}
		}
		links = filtered
	}

	resp := struct {
		Subject string              `json:"subject"`
		Aliases []string            `json:"aliases,omitempty"`
		Links   []dto.WellKnownLink `json:"links"`
	}{
		Subject: fmt.Sprintf("acct:%s@%s", user.Profile.Username, expectedHost),
		Aliases: []string{profileURL, actorIRI},
		Links:   links,
	}

	c.Response().Header().Set(echo.HeaderContentType, "application/jrd+json")
	c.Response().WriteHeader(http.StatusOK)
	return json.NewEncoder(c.Response()).Encode(resp)
}

func parseWebFingerResource(raw string) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", errors.New("empty resource")
	}

	if strings.HasPrefix(strings.ToLower(trimmed), "acct:") {
		username, host, err := activitypub.ParseActorHandle(trimmed)
		if err != nil || username == "" || host == "" {
			return "", "", fmt.Errorf("invalid acct resource: %s", raw)
		}
		return username, host, nil
	}

	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Host == "" {
			return "", "", fmt.Errorf("invalid URL resource: %s", raw)
		}
		username, host, hErr := activitypub.ParseActorHandle(trimmed)
		if hErr != nil || username == "" || host == "" {
			return "", "", fmt.Errorf("invalid actor URL resource: %s", raw)
		}
		return username, host, nil
	}

	return "", "", fmt.Errorf("unsupported resource scheme: %s", raw)
}

// HostMeta returns host-meta with the WebFinger LRDD template
// @Summary      Get host-meta document
// @Tags         activity-pub
// @Produce      xml
// @Success      200  {string}  string
// @Router       /.well-known/host-meta [get]
func (wc *wellKnownController) HostMeta(c *echo.Context) error {
	if !wc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, errors.New("activitypub disabled"))
	}

	oc := wc.originConfig(c)
	template := oc.Origin() + "/.well-known/webfinger?resource={uri}"

	type xrdLink struct {
		XMLName  xml.Name `xml:"Link"`
		Rel      string   `xml:"rel,attr"`
		Type     string   `xml:"type,attr"`
		Template string   `xml:"template,attr"`
	}
	type xrdDoc struct {
		XMLName xml.Name `xml:"XRD"`
		XMLNS   string   `xml:"xmlns,attr"`
		Link    xrdLink
	}
	raw, err := xml.MarshalIndent(xrdDoc{
		XMLNS: "http://docs.oasis-open.org/ns/xri/xrd-1.0",
		Link: xrdLink{
			Rel:      "lrdd",
			Type:     "application/jrd+json",
			Template: template,
		},
	}, "", "  ")
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	body := xml.Header + string(raw) + "\n"

	c.Response().Header().Set(echo.HeaderContentType, "application/xrd+xml")
	return c.String(http.StatusOK, body)
}

func (wc *wellKnownController) NodeInfoWellKnown(c *echo.Context) error {
	if !wc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, errors.New("activitypub disabled"))
	}

	oc := wc.originConfig(c)
	payload := map[string]any{
		"links": []map[string]string{
			{
				"rel":  "http://nodeinfo.diaspora.software/ns/schema/2.0",
				"href": oc.Origin() + "/nodeinfo/2.0",
			},
		},
	}
	c.Response().Header().Set(echo.HeaderContentType, "application/json")
	return c.JSON(http.StatusOK, payload)
}

func (wc *wellKnownController) NodeInfo20(c *echo.Context) error {
	if !wc.cfg.IsActivityPubEnabled() {
		return renderApiError(c, http.StatusNotFound, errors.New("activitypub disabled"))
	}

	var totalUsers, activeUsers, localWorkouts int64
	if wc.adminRepo != nil {
		if stats, err := wc.adminRepo.GetOverviewCounts(c.Request().Context(), time.Now().UTC()); err == nil {
			totalUsers = stats.TotalUsers
			activeUsers = stats.ActiveUsers
			localWorkouts = stats.TotalWorkouts
		}
	}

	verStr := "dev"
	if wc.ver != nil && strings.TrimSpace(wc.ver.RefName) != "" {
		verStr = strings.TrimSpace(wc.ver.RefName)
	}

	nodeName := strings.TrimSpace(wc.cfg.InstanceName)
	if nodeName == "" {
		nodeName = "Aepyornis"
	}

	payload := map[string]any{
		"version": "2.0",
		"software": map[string]any{
			"name":    "aepyornis",
			"version": verStr,
		},
		"protocols": []string{"activitypub"},
		"services": map[string]any{
			"inbound":  []string{},
			"outbound": []string{},
		},
		"openRegistrations": !wc.cfg.RegistrationDisabled,
		"usage": map[string]any{
			"users": map[string]any{
				"total":          totalUsers,
				"activeHalfyear": activeUsers,
				"activeMonth":    activeUsers,
			},
			"localPosts": localWorkouts,
		},
		"metadata": map[string]any{
			"nodeName":        nodeName,
			"nodeDescription": wc.cfg.InstanceDescription,
		},
	}

	c.Response().Header().Set(echo.HeaderContentType, `application/json; profile="http://nodeinfo.diaspora.software/ns/schema/2.0#"`)
	return c.JSON(http.StatusOK, payload)
}

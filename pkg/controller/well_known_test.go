package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWellKnownController_WebFingerAndNodeInfo(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(repository.Package)
	dbpkg.Provide(injector, pool)

	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:              "aepy.example",
				ActivityPubActive: true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled:  &apEnabled,
				InstanceName:        "Test Aepyornis",
				InstanceDescription: "Fediverse workout instance",
			},
		},
	}
	do.ProvideValue(injector, cfg)
	do.ProvideValue(injector, &version.Version{RefName: "v1.2.3"})

	userRepo := do.MustInvoke[repository.User](injector)
	u := &model.User{
		UserData: model.UserData{
			ActivityPub: true,
			Active:      true,
		},
		UserSecrets: model.UserSecrets{
			Email: "alice@aepy.example",
		},
		Profile: model.Profile{
			Username:    "alice",
			DisplayName: "Alice",
		},
	}
	require.NoError(t, u.SetPassword("password123"))
	require.NoError(t, userRepo.Create(context.Background(), u))

	ctrl := NewWellKnownController(injector)
	e := echo.New()
	e.Validator = validator.New()

	// 1. acct: resource with uppercase host
	req := httptest.NewRequest(http.MethodGet, "/.well-known/webfinger?resource=acct:alice@AEPY.EXAMPLE", nil)
	rec := httptest.NewRecorder()
	require.NoError(t, ctrl.WebFinger(e.NewContext(req, rec)))
	assert.Equal(t, http.StatusOK, rec.Code)

	var wf struct {
		Subject string   `json:"subject"`
		Aliases []string `json:"aliases"`
		Links   []struct {
			Rel  string `json:"rel"`
			Type string `json:"type"`
			Href string `json:"href"`
		} `json:"links"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &wf))
	assert.Equal(t, "acct:alice@aepy.example", wf.Subject)
	assert.Contains(t, wf.Aliases, "https://aepy.example/ap/users/alice")
	assert.Contains(t, wf.Aliases, "https://aepy.example/profile/alice")
	require.Len(t, wf.Links, 2)

	// 2. https://.../ap/users/... resource
	req2 := httptest.NewRequest(http.MethodGet, "/.well-known/webfinger?resource=https://aepy.example/ap/users/alice", nil)
	rec2 := httptest.NewRecorder()
	require.NoError(t, ctrl.WebFinger(e.NewContext(req2, rec2)))
	assert.Equal(t, http.StatusOK, rec2.Code)

	// 3. NodeInfo well-known and 2.0
	reqNI := httptest.NewRequest(http.MethodGet, "/.well-known/nodeinfo", nil)
	recNI := httptest.NewRecorder()
	require.NoError(t, ctrl.NodeInfoWellKnown(e.NewContext(reqNI, recNI)))
	assert.Equal(t, http.StatusOK, recNI.Code)
	assert.Contains(t, recNI.Body.String(), "https://aepy.example/nodeinfo/2.0")

	reqNI2 := httptest.NewRequest(http.MethodGet, "/nodeinfo/2.0", nil)
	recNI2 := httptest.NewRecorder()
	require.NoError(t, ctrl.NodeInfo20(e.NewContext(reqNI2, recNI2)))
	assert.Equal(t, http.StatusOK, recNI2.Code)
	var ni2 map[string]any
	require.NoError(t, json.Unmarshal(recNI2.Body.Bytes(), &ni2))
	assert.Equal(t, "2.0", ni2["version"])
	assert.Equal(t, "aepyornis", ni2["software"].(map[string]any)["name"])
	assert.Equal(t, "Test Aepyornis", ni2["metadata"].(map[string]any)["nodeName"])

	// 4. Disabled AP returns 404
	disabled := false
	cfg.ActivityPubEnabled = &disabled
	reqOff := httptest.NewRequest(http.MethodGet, "/.well-known/webfinger?resource=acct:alice@aepy.example", nil)
	recOff := httptest.NewRecorder()
	require.NoError(t, ctrl.WebFinger(e.NewContext(reqOff, recOff)))
	assert.Equal(t, http.StatusNotFound, recOff.Code)
}

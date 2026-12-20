package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/fsouza/slognil"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vgarvardt/gue/v6"
)

func TestProfileController_AvatarUploadServeDelete(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:              "local.example",
				ActivityPubActive: true,
				Offline:           true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package, service.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)
	do.ProvideValue(injector, &version.Version{RefName: "test"})
	do.ProvideValue(injector, slognil.NewLogger())
	do.ProvideValue(injector, (*gue.Client)(nil))

	userRepo := do.MustInvoke[repository.User](injector)
	ctx := context.Background()

	u := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "avatarctrl@local.example"},
		Profile:     model.Profile{Username: "avatarctrl", DisplayName: "Avatar Ctrl"},
	}
	require.NoError(t, userRepo.Create(ctx, u))
	u, err := userRepo.GetByID(ctx, u.ID)
	require.NoError(t, err)

	e := echo.New()
	e.Validator = validator.New()
	pc := NewProfileController(injector)
	uc := NewUserController(injector)

	// Build a valid PNG payload
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	img.Set(0, 0, color.RGBA{G: 200, A: 255})
	var pngBuf bytes.Buffer
	require.NoError(t, png.Encode(&pngBuf, img))

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "avatar.png")
	require.NoError(t, err)
	_, err = part.Write(pngBuf.Bytes())
	require.NoError(t, err)
	require.NoError(t, mw.Close())

	reqUp := httptest.NewRequest(http.MethodPost, "/api/v2/profile/avatar", &body)
	reqUp.Header.Set(echo.HeaderContentType, mw.FormDataContentType())
	recUp := httptest.NewRecorder()
	cUp := e.NewContext(reqUp, recUp)
	cUp.Set("user_info", u)
	require.NoError(t, pc.UploadAvatar(cUp))
	assert.Equal(t, http.StatusOK, recUp.Code)

	var upResp dto.Response[dto.UserProfileResponse]
	require.NoError(t, json.Unmarshal(recUp.Body.Bytes(), &upResp))
	assert.Contains(t, upResp.Results.IconURL, "/api/v2/users/avatarctrl/avatar?v=")

	// Verify ActivityPub Person includes icon
	reloaded, err := userRepo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	actorDoc := activitypub.BuildLocalActor(activitypub.OriginConfig{Host: "local.example", FallbackScheme: "https"}, reloaded)
	icon, ok := actorDoc["icon"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "Image", icon["type"])
	assert.Equal(t, "image/png", icon["mediaType"])
	assert.Contains(t, icon["url"], "https://local.example/api/v2/users/avatarctrl/avatar?v=")

	// Serve avatar publicly
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v2/users/avatarctrl/avatar?v=1", nil)
	recGet := httptest.NewRecorder()
	cGet := e.NewContext(reqGet, recGet)
	cGet.SetPath("/api/v2/users/:username/avatar")
	cGet.SetPathValues(echo.PathValues{{Name: "username", Value: "avatarctrl"}})
	require.NoError(t, uc.GetUserAvatar(cGet))
	assert.Equal(t, http.StatusOK, recGet.Code)
	assert.Equal(t, "image/png", recGet.Header().Get(echo.HeaderContentType))
	assert.Equal(t, "public, max-age=3600", recGet.Header().Get("Cache-Control"))
	assert.NotEmpty(t, recGet.Body.Bytes())

	// Delete avatar
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v2/profile/avatar", nil)
	recDel := httptest.NewRecorder()
	cDel := e.NewContext(reqDel, recDel)
	cDel.Set("user_info", reloaded)
	require.NoError(t, pc.DeleteAvatar(cDel))
	assert.Equal(t, http.StatusOK, recDel.Code)

	var delResp dto.Response[dto.UserProfileResponse]
	require.NoError(t, json.Unmarshal(recDel.Body.Bytes(), &delResp))
	assert.Empty(t, delResp.Results.IconURL)

	// Subsequent GET returns 404
	reqMiss := httptest.NewRequest(http.MethodGet, "/api/v2/users/avatarctrl/avatar", nil)
	recMiss := httptest.NewRecorder()
	cMiss := e.NewContext(reqMiss, recMiss)
	cMiss.SetPath("/api/v2/users/:username/avatar")
	cMiss.SetPathValues(echo.PathValues{{Name: "username", Value: "avatarctrl"}})
	require.NoError(t, uc.GetUserAvatar(cMiss))
	assert.Equal(t, http.StatusNotFound, recMiss.Code)
}

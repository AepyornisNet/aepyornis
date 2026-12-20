package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/restayway/gogis"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApRouteSegmentController_WandererEndpoints(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:              "aepy.example",
				ActivityPubActive: true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package, service.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	userRepo := do.MustInvoke[repository.User](injector)
	rsRepo := do.MustInvoke[repository.RouteSegment](injector)
	ctx := context.Background()

	owner := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "trail@aepy.example"},
		Profile:     model.Profile{Username: "trailuser", DisplayName: "Trail User"},
	}
	require.NoError(t, owner.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, owner))

	pubUUID := uuid.New()
	pubSeg := &model.RouteSegment{
		ProfileID:  owner.Profile.ID,
		PublicUUID: pubUUID,
		Name:       "Public Trail",
		Category:   "hiking",
		Visibility: model.WorkoutVisibilityPublic,
		Filename:   "test.gpx",
		Content:    []byte(`<gpx version="1.1"></gpx>`),
		Checksum:   []byte{1, 2, 3, 4},
		Center:     model.MapCenter{Lat: 47.2, Lng: 11.4},
		Points:     gogis.LineString{Points: []gogis.Point{{Lat: 47.2, Lng: 11.4}}},
	}
	require.NoError(t, rsRepo.Save(ctx, pubSeg))

	folUUID := uuid.New()
	folSeg := &model.RouteSegment{
		ProfileID:  owner.Profile.ID,
		PublicUUID: folUUID,
		Name:       "Followers Trail",
		Category:   "hiking",
		Visibility: model.WorkoutVisibilityFollowers,
		Filename:   "fol.gpx",
		Content:    []byte(`<gpx version="1.1"></gpx>`),
		Checksum:   []byte{5, 6, 7, 8},
		Center:     model.MapCenter{Lat: 47.2, Lng: 11.4},
		Points:     gogis.LineString{Points: []gogis.Point{{Lat: 47.2, Lng: 11.4}}},
	}
	require.NoError(t, rsRepo.Save(ctx, folSeg))

	ctrl := NewApRouteSegmentController(injector)
	e := echo.New()

	// 1. HTML Accept -> 302 redirect
	reqHTML := httptest.NewRequest(http.MethodGet, "/api/v1/trail/"+pubUUID.String(), nil)
	reqHTML.Header.Set(echo.HeaderAccept, "text/html")
	recHTML := httptest.NewRecorder()
	cHTML := e.NewContext(reqHTML, recHTML)
	cHTML.SetPathValues(echo.PathValues{{Name: "uuid", Value: pubUUID.String()}})
	require.NoError(t, ctrl.GetTrail(cHTML))
	assert.Equal(t, http.StatusFound, recHTML.Code)

	// 2. ActivityPub Accept -> Trail Note JSON with id = /api/v1/trail/<uuid>
	reqAP := httptest.NewRequest(http.MethodGet, "/api/v1/trail/"+pubUUID.String(), nil)
	reqAP.Header.Set(echo.HeaderAccept, "application/activity+json")
	recAP := httptest.NewRecorder()
	cAP := e.NewContext(reqAP, recAP)
	cAP.SetPathValues(echo.PathValues{{Name: "uuid", Value: pubUUID.String()}})
	require.NoError(t, ctrl.GetTrail(cAP))
	assert.Equal(t, http.StatusOK, recAP.Code)
	var note map[string]any
	require.NoError(t, json.Unmarshal(recAP.Body.Bytes(), &note))
	assert.Equal(t, "https://aepy.example/api/v1/trail/"+pubUUID.String(), note["id"])

	// 3. /api/v1/activitypub/trail/:uuid always returns Trail Note
	reqAP2 := httptest.NewRequest(http.MethodGet, "/api/v1/activitypub/trail/"+pubUUID.String(), nil)
	recAP2 := httptest.NewRecorder()
	cAP2 := e.NewContext(reqAP2, recAP2)
	cAP2.SetPathValues(echo.PathValues{{Name: "uuid", Value: pubUUID.String()}})
	require.NoError(t, ctrl.GetActivityPubTrail(cAP2))
	assert.Equal(t, http.StatusOK, recAP2.Code)

	// 4. GPX download serves application/xml+gpx
	reqGPX := httptest.NewRequest(http.MethodGet, "/api/v1/files/trails/"+pubUUID.String()+"/test.gpx", nil)
	recGPX := httptest.NewRecorder()
	cGPX := e.NewContext(reqGPX, recGPX)
	cGPX.SetPathValues(echo.PathValues{{Name: "uuid", Value: pubUUID.String()}, {Name: "filename", Value: "test.gpx"}})
	require.NoError(t, ctrl.GetTrailFile(cGPX))
	assert.Equal(t, http.StatusOK, recGPX.Code)
	assert.Contains(t, recGPX.Header().Get(echo.HeaderContentType), activitypub.WandererGPXMimeType)

	// 5. Followers-only segment returns 404 to unauthenticated requests
	reqFol := httptest.NewRequest(http.MethodGet, "/api/v1/activitypub/trail/"+folUUID.String(), nil)
	recFol := httptest.NewRecorder()
	cFol := e.NewContext(reqFol, recFol)
	cFol.SetPathValues(echo.PathValues{{Name: "uuid", Value: folUUID.String()}})
	require.NoError(t, ctrl.GetActivityPubTrail(cFol))
	assert.Equal(t, http.StatusNotFound, recFol.Code)
}

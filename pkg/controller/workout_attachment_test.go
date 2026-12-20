package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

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
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vgarvardt/gue/v6"
)

func TestWorkoutController_AttachmentUploadServeDeleteAndOutbox(t *testing.T) {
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
	workoutRepo := do.MustInvoke[repository.Workout](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	ctx := context.Background()

	owner := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "photo-owner@local.example"},
		Profile:     model.Profile{Username: "photoowner", DisplayName: "Photo Owner"},
	}
	require.NoError(t, owner.Profile.GenerateActivityPubKeys(false))
	require.NoError(t, userRepo.Create(ctx, owner))
	owner, err := userRepo.GetByID(ctx, owner.ID)
	require.NoError(t, err)

	w := &model.Workout{
		ProfileID:     owner.Profile.ID,
		Profile:       &owner.Profile,
		Date:          time.Now().UTC().Add(-time.Hour),
		Name:          "Trail Photos Run",
		Type:          model.WorkoutTypeRunning,
		Visibility:    model.WorkoutVisibilityPublic,
		TotalDistance: 8000,
		TotalDuration: 40 * time.Minute,
	}
	require.NoError(t, workoutRepo.Create(ctx, w))

	// Add a route_image attachment to verify it cannot be deleted by DeleteWorkoutAttachment
	routeBytes := []byte("route-preview-bytes")
	routeSum := sha256.Sum256(routeBytes)
	routeAtt, err := workoutRepo.UpsertRouteImageAttachment(ctx, w.ID, "route.png", "image/png", routeBytes, routeSum[:])
	require.NoError(t, err)

	e := echo.New()
	e.Validator = validator.New()
	wc := NewWorkoutController(injector)
	aoc := NewApOutboxController(injector)

	// Encode a PNG and a JPEG
	img := image.NewRGBA(image.Rect(0, 0, 80, 60))
	img.Set(0, 0, color.RGBA{R: 50, G: 120, B: 220, A: 255})
	var pngBuf, jpgBuf bytes.Buffer
	require.NoError(t, png.Encode(&pngBuf, img))
	require.NoError(t, jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 85}))

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	p1, err := mw.CreateFormFile("file", "summit.png")
	require.NoError(t, err)
	_, err = p1.Write(pngBuf.Bytes())
	require.NoError(t, err)
	p2, err := mw.CreateFormFile("file", "valley.jpg")
	require.NoError(t, err)
	_, err = p2.Write(jpgBuf.Bytes())
	require.NoError(t, err)
	require.NoError(t, mw.Close())

	// Upload two photos
	reqUp := httptest.NewRequest(http.MethodPost, "/api/v2/workouts/"+strconv.FormatUint(w.ID, 10)+"/attachments", &body)
	reqUp.Header.Set(echo.HeaderContentType, mw.FormDataContentType())
	recUp := httptest.NewRecorder()
	cUp := e.NewContext(reqUp, recUp)
	cUp.SetPath("/api/v2/workouts/:id/attachments")
	cUp.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(w.ID, 10)}})
	cUp.Set("user_info", owner)
	require.NoError(t, wc.UploadWorkoutAttachments(cUp))
	assert.Equal(t, http.StatusCreated, recUp.Code)

	var upResp dto.Response[[]dto.WorkoutAttachmentItem]
	require.NoError(t, json.Unmarshal(recUp.Body.Bytes(), &upResp))
	require.Len(t, upResp.Results, 3) // 1 route_image + 2 photos
	assert.Equal(t, model.WorkoutAttachmentKindRouteImage, upResp.Results[0].Kind)
	assert.Equal(t, model.WorkoutAttachmentKindImage, upResp.Results[1].Kind)
	assert.Equal(t, model.WorkoutAttachmentKindImage, upResp.Results[2].Kind)
	assert.Contains(t, upResp.Results[1].URL, w.PublicUUID.String())

	// Download uploaded photo anonymously via public_uuid
	photoID := upResp.Results[1].ID
	reqGet := httptest.NewRequest(http.MethodGet, upResp.Results[1].URL, nil)
	recGet := httptest.NewRecorder()
	cGet := e.NewContext(reqGet, recGet)
	cGet.SetPath("/api/v2/workouts/:id/attachments/:attachment_id")
	cGet.SetPathValues(echo.PathValues{
		{Name: "id", Value: w.PublicUUID.String()},
		{Name: "attachment_id", Value: strconv.FormatUint(photoID, 10)},
	})
	require.NoError(t, wc.DownloadWorkoutAttachment(cGet))
	assert.Equal(t, http.StatusOK, recGet.Code)
	assert.Equal(t, "image/png", recGet.Header().Get(echo.HeaderContentType))

	// Verify ActivityPub outbox entry includes photo attachment and OutboxAttachment serves it
	entry, err := outboxRepo.GetEntryForWorkout(ctx, owner.ID, w.ID)
	require.NoError(t, err)
	meta, ok := activitypub.ParseRemoteWorkoutNote(entry.Payload)
	require.True(t, ok)
	assert.NotEmpty(t, meta.RouteImageURL)
	assert.Len(t, meta.ImageURLs, 2)

	reqAP := httptest.NewRequest(http.MethodGet, "/ap/users/photoowner/outbox/"+entry.PublicUUID.String()+"/attachments/"+strconv.FormatUint(photoID, 10), nil)
	recAP := httptest.NewRecorder()
	cAP := e.NewContext(reqAP, recAP)
	cAP.SetPath("/ap/users/:username/outbox/:id/attachments/:attachment_id")
	cAP.SetPathValues(echo.PathValues{
		{Name: "username", Value: "photoowner"},
		{Name: "id", Value: entry.PublicUUID.String()},
		{Name: "attachment_id", Value: strconv.FormatUint(photoID, 10)},
	})
	require.NoError(t, aoc.OutboxAttachment(cAP))
	assert.Equal(t, http.StatusOK, recAP.Code)
	assert.Equal(t, "image/png", recAP.Header().Get(echo.HeaderContentType))

	// Deleting route_image via DeleteWorkoutAttachment must return 404
	reqDelRoute := httptest.NewRequest(http.MethodDelete, "/api/v2/workouts/"+strconv.FormatUint(w.ID, 10)+"/attachments/"+strconv.FormatUint(routeAtt.ID, 10), nil)
	recDelRoute := httptest.NewRecorder()
	cDelRoute := e.NewContext(reqDelRoute, recDelRoute)
	cDelRoute.SetPath("/api/v2/workouts/:id/attachments/:attachment_id")
	cDelRoute.SetPathValues(echo.PathValues{
		{Name: "id", Value: strconv.FormatUint(w.ID, 10)},
		{Name: "attachment_id", Value: strconv.FormatUint(routeAtt.ID, 10)},
	})
	cDelRoute.Set("user_info", owner)
	require.NoError(t, wc.DeleteWorkoutAttachment(cDelRoute))
	assert.Equal(t, http.StatusNotFound, recDelRoute.Code)

	// Deleting a user photo succeeds and leaves 1 photo + route_image
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v2/workouts/"+strconv.FormatUint(w.ID, 10)+"/attachments/"+strconv.FormatUint(photoID, 10), nil)
	recDel := httptest.NewRecorder()
	cDel := e.NewContext(reqDel, recDel)
	cDel.SetPath("/api/v2/workouts/:id/attachments/:attachment_id")
	cDel.SetPathValues(echo.PathValues{
		{Name: "id", Value: strconv.FormatUint(w.ID, 10)},
		{Name: "attachment_id", Value: strconv.FormatUint(photoID, 10)},
	})
	cDel.Set("user_info", owner)
	require.NoError(t, wc.DeleteWorkoutAttachment(cDel))
	assert.Equal(t, http.StatusOK, recDel.Code)

	var delResp dto.Response[[]dto.WorkoutAttachmentItem]
	require.NoError(t, json.Unmarshal(recDel.Body.Bytes(), &delResp))
	require.Len(t, delResp.Results, 2)
	assert.NotEqual(t, uuid.Nil, w.PublicUUID)
}

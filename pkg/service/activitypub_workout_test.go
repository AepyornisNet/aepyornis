package service

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	_ "github.com/AepyornisNet/aepyornis/pkg/converters"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityPubWorkoutService_SyncAndImportRemote(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:                       "local.example",
				ActivityPubActive:          true,
				ActivityPubAllowPrivateIPs: true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package, Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	userRepo := do.MustInvoke[repository.User](injector)
	profileRepo := do.MustInvoke[repository.Profile](injector)
	workoutRepo := do.MustInvoke[repository.Workout](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	apWorkoutSvc := do.MustInvoke[ActivityPubWorkoutService](injector)
	ctx := context.Background()

	owner := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "wowner@local.example"},
		Profile:     model.Profile{Username: "wowner", DisplayName: "W Owner"},
	}
	require.NoError(t, owner.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, owner))

	w := &model.Workout{
		ProfileID:     owner.Profile.ID,
		Date:          time.Now().UTC().Add(-time.Hour).Truncate(time.Second),
		Name:          "Sync Run",
		Type:          model.WorkoutTypeRunning,
		Visibility:    model.WorkoutVisibilityPublic,
		TotalDistance: 5000,
		TotalDuration: 25 * time.Minute,
	}
	require.NoError(t, workoutRepo.Create(ctx, w))

	// 1. Create
	require.NoError(t, apWorkoutSvc.SyncWorkout(ctx, w.ID))
	entry1, err := outboxRepo.GetEntryForWorkout(ctx, owner.ID, w.ID)
	require.NoError(t, err)
	objID1 := entry1.ObjectID

	// 2. Update preserves object_id
	w.Name = "Sync Run Updated"
	require.NoError(t, workoutRepo.Save(ctx, w))
	require.NoError(t, apWorkoutSvc.SyncWorkout(ctx, w.ID))
	entry2, err := outboxRepo.GetEntryForWorkout(ctx, owner.ID, w.ID)
	require.NoError(t, err)
	assert.Equal(t, objID1, entry2.ObjectID)
	assert.Contains(t, entry2.Content, "Sync Run Updated")

	// 3. Change to Private -> unpublishes & soft-deletes
	w.Visibility = model.WorkoutVisibilityPrivate
	require.NoError(t, workoutRepo.Save(ctx, w))
	require.NoError(t, apWorkoutSvc.SyncWorkout(ctx, w.ID))
	_, err = outboxRepo.GetEntryForWorkout(ctx, owner.ID, w.ID)
	require.ErrorIs(t, err, repository.ErrNotFound)

	// 4. ImportRemoteWorkout (with FIT download from mock HTTP server)
	recTime := time.Now().UTC().Add(-2 * time.Hour)
	fitBytes, fitErr := activitypub.GenerateWorkoutFITForAudience(&model.Workout{
		Model:         model.Model{ID: 99},
		Date:          recTime,
		Name:          "Remote FIT",
		Type:          model.WorkoutTypeCycling,
		Visibility:    model.WorkoutVisibilityPublic,
		TotalDistance: 12000,
		TotalDuration: 30 * time.Minute,
		Data: &model.WorkoutGeoMeta{
			AddressString: "Vienna",
		},
		Records: []model.WorkoutRecord{
			{
				Time:          recTime,
				TotalDistance: 0,
				TotalDuration: 0,
				Elevation:     200,
				ExtraMetrics:  model.ExtraMetrics{"speed": 6.0},
			},
			{
				Time:          recTime.Add(10 * time.Second),
				TotalDistance: 60,
				TotalDuration: 10 * time.Second,
				Elevation:     205,
				ExtraMetrics:  model.ExtraMetrics{"speed": 6.0},
			},
		},
	}, model.WorkoutVisibilityPublic)
	require.NoError(t, fitErr)
	require.NotEmpty(t, fitBytes)
	directParsed, directErr := model.NewWorkout(&model.Profile{Model: model.Model{ID: 1}}, model.WorkoutTypeAutoDetect, "", "remote.fit", fitBytes)
	require.NoError(t, directErr)
	require.Len(t, directParsed, 1)
	require.Len(t, directParsed[0].Records, 2)

	photoImg := image.NewRGBA(image.Rect(0, 0, 64, 48))
	photoImg.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var photoBuf bytes.Buffer
	require.NoError(t, png.Encode(&photoBuf, photoImg))

	hitFit := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/route-image":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("fake-png-route-image"))
			return
		case "/attachments/7":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(photoBuf.Bytes())
			return
		}
		hitFit = true
		w.Header().Set("Content-Type", activitypub.FitMIMEType)
		_, _ = w.Write(fitBytes)
	}))
	defer ts.Close()

	dom := "127.0.0.1"
	remoteActorIRI := ts.URL + "/ap/users/remote"
	remoteProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "remote", Domain: &dom, URL: &remoteActorIRI,
	})
	require.NoError(t, err)

	fitURL := ts.URL + "/fit"
	routeImageURL := ts.URL + "/route-image"
	photoURL := ts.URL + "/attachments/7"
	noteObj := map[string]any{
		"id":               ts.URL + "/ap/users/remote/outbox/1",
		"type":             "Note",
		"attributedTo":     remoteActorIRI,
		"name":             "Remote Cycling",
		"content":          "<p>🏃 Running — 12.00 km</p>",
		"published":        time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339),
		"aepy:workoutType": "cycling",
		"aepy:notes":       "Scenic mountain loop",
		"workoutFitFile":   fitURL,
		"to":               []string{activitypub.PublicCollectionIRI},
		"attachment": []map[string]any{
			{"type": "Image", "mediaType": "image/png", "url": routeImageURL, "name": "Remote Cycling route preview"},
			{"type": "Image", "mediaType": "image/png", "url": photoURL, "name": "summit.png"},
			{"type": "Document", "mediaType": activitypub.FitMIMEType, "url": fitURL},
		},
	}
	noteJ, err := json.Marshal(noteObj)
	require.NoError(t, err)
	pid := remoteProf.ID
	now := time.Now().UTC()
	st := &model.APStatus{
		PublicUUID:          uuid.New(),
		ProfileID:           &pid,
		StatusType:          model.APStatusTypeWorkout,
		Origin:              "remote",
		ActivityID:          ts.URL + "/act/1",
		ObjectID:            ts.URL + "/ap/users/remote/outbox/1",
		Activity:            noteJ,
		Payload:             noteJ,
		PublishedAt:         &now,
		RemoteAttachmentURL: &fitURL,
	}
	require.NoError(t, outboxRepo.CreateEntry(ctx, st))
	require.NoError(t, apWorkoutSvc.ImportRemoteWorkout(ctx, st.ID))
	assert.True(t, hitFit, "expected ImportRemoteWorkout to fetch FIT file")

	imported, err := workoutRepo.GetByRemoteAPStatusID(ctx, st.ID)
	require.NoError(t, err)
	assert.True(t, imported.IsRemote)
	assert.Equal(t, remoteProf.ID, imported.ProfileID)
	assert.Equal(t, "Scenic mountain loop", imported.Notes)
	assert.Len(t, imported.Records, 2)
	require.Len(t, imported.Attachments, 2)
	assert.Equal(t, model.WorkoutAttachmentKindRouteImage, imported.Attachments[0].Kind)
	assert.Equal(t, model.WorkoutAttachmentKindImage, imported.Attachments[1].Kind)
}

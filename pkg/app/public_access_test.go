package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublicAccessAndEnumerationPrevention(t *testing.T) {
	a := configuredApp(t)
	ctx := context.Background()

	userRepo := do.MustInvoke[repository.User](a.injector)
	workoutRepo := do.MustInvoke[repository.Workout](a.injector)
	rsRepo := do.MustInvoke[repository.RouteSegment](a.injector)

	owner := &model.User{
		UserData: model.UserData{
			ActivityPub: true,
			Active:      true,
		},
		UserSecrets: model.UserSecrets{
			Email: "pubowner@example.com",
		},
		Profile: model.Profile{
			Username:    "pubowner",
			DisplayName: "Public Owner",
		},
	}
	require.NoError(t, owner.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, owner))

	pubWorkout := &model.Workout{
		ProfileID:  owner.Profile.ID,
		Profile:    &owner.Profile,
		Name:       "Public Run",
		Date:       time.Now().UTC().Add(-2 * time.Hour),
		Type:       model.WorkoutTypeRunning,
		Visibility: model.WorkoutVisibilityPublic,
	}
	require.NoError(t, workoutRepo.Create(ctx, pubWorkout))
	require.NotEmpty(t, pubWorkout.PublicUUID)

	privWorkout := &model.Workout{
		ProfileID:  owner.Profile.ID,
		Profile:    &owner.Profile,
		Name:       "Private Run",
		Date:       time.Now().UTC().Add(-1 * time.Hour),
		Type:       model.WorkoutTypeRunning,
		Visibility: model.WorkoutVisibilityPrivate,
	}
	require.NoError(t, workoutRepo.Create(ctx, privWorkout))

	gpx := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1"><trk><name>Public Segment</name><trkseg>
<trkpt lat="47.00" lon="11.00"><ele>1000</ele></trkpt>
<trkpt lat="47.01" lon="11.01"><ele>1100</ele></trkpt>
</trkseg></trk></gpx>`)
	rs, err := rsRepo.CreateFromContent(ctx, owner.Profile.ID, "Public loop", "pub.gpx", gpx)
	require.NoError(t, err)
	rs.Visibility = model.WorkoutVisibilityPublic
	require.NoError(t, rsRepo.Save(ctx, rs))

	doGet := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, req)
		return rec
	}

	// Anonymous user profile lookup succeeds
	recProf := doGet("/api/v2/user-profile?handle=pubowner")
	assert.Equal(t, http.StatusOK, recProf.Code)
	assert.Contains(t, recProf.Body.String(), "pubowner")

	// Anonymous recent workouts with handle returns only public workout
	recRecent := doGet("/api/v2/workouts/recent?handle=pubowner")
	assert.Equal(t, http.StatusOK, recRecent.Code)
	var recentResp dto.Response[[]dto.WorkoutResponse]
	require.NoError(t, json.Unmarshal(recRecent.Body.Bytes(), &recentResp))
	require.Len(t, recentResp.Results, 1)
	assert.Equal(t, pubWorkout.PublicUUID, recentResp.Results[0].PublicUUID)

	// Anonymous recent workouts without handle is rejected (401)
	assert.Equal(t, http.StatusUnauthorized, doGet("/api/v2/workouts/recent").Code)

	// Anonymous workout lookup by public_uuid succeeds for public, 404 for private
	recPubW := doGet("/api/v2/workouts/" + pubWorkout.PublicUUID.String())
	assert.Equal(t, http.StatusOK, recPubW.Code)
	assert.Equal(t, http.StatusNotFound, doGet("/api/v2/workouts/"+privWorkout.PublicUUID.String()).Code)

	// Anonymous workout lookup by numeric ID is rejected (404) to prevent enumeration
	assert.Equal(t, http.StatusNotFound, doGet(fmt.Sprintf("/api/v2/workouts/%d", pubWorkout.ID)).Code)

	// Anonymous route segment lookup by public_uuid succeeds, numeric ID is rejected (404)
	assert.Equal(t, http.StatusOK, doGet("/api/v2/route-segments/"+rs.PublicUUID.String()).Code)
	assert.Equal(t, http.StatusNotFound, doGet(fmt.Sprintf("/api/v2/route-segments/%d", rs.ID)).Code)

	// Anonymous user avatar lookup succeeds once uploaded
	profileRepo := do.MustInvoke[repository.Profile](a.injector)
	_, err = profileRepo.UpsertAvatar(ctx, owner.Profile.ID, []byte("png-avatar"), "image/png")
	require.NoError(t, err)
	recAvatar := doGet("/api/v2/users/pubowner/avatar?v=123")
	assert.Equal(t, http.StatusOK, recAvatar.Code)
	assert.Equal(t, "image/png", recAvatar.Header().Get("Content-Type"))
	assert.Equal(t, []byte("png-avatar"), recAvatar.Body.Bytes())
}

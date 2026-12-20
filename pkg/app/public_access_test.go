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

	// Anonymous route segments filtered by handle returns owner's public segment
	recHandleRS := doGet("/api/v2/route-segments?handle=pubowner")
	assert.Equal(t, http.StatusOK, recHandleRS.Code)
	var rsListResp dto.PaginatedResponse[dto.RouteSegmentResponse]
	require.NoError(t, json.Unmarshal(recHandleRS.Body.Bytes(), &rsListResp))
	require.Len(t, rsListResp.Results, 1)
	assert.Equal(t, rs.PublicUUID.String(), rsListResp.Results[0].PublicUUID)

	// Anonymous followers/following lookup returns approved connections and excludes pending ones
	followerRepo := do.MustInvoke[repository.Follower](a.injector)
	approvedFollower := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "approved-f@example.com"},
		Profile:     model.Profile{Username: "approvedf", DisplayName: "Approved Follower"},
	}
	require.NoError(t, approvedFollower.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, approvedFollower))

	pendingFollower := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "pending-f@example.com"},
		Profile:     model.Profile{Username: "pendingf", DisplayName: "Pending Follower"},
	}
	require.NoError(t, pendingFollower.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, pendingFollower))

	privateUser := &model.User{
		UserData:    model.UserData{ActivityPub: false, Active: true},
		UserSecrets: model.UserSecrets{Email: "private-u@example.com"},
		Profile:     model.Profile{Username: "privateu", DisplayName: "Private User"},
	}
	require.NoError(t, privateUser.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, privateUser))

	approvedReq, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, &approvedFollower.Profile)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, owner.Profile.ID, approvedReq.ID)
	require.NoError(t, err)

	_, err = followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, &pendingFollower.Profile)
	require.NoError(t, err)

	followingReq, err := followerRepo.UpsertFollowerRequest(ctx, approvedFollower.Profile.ID, &owner.Profile)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, approvedFollower.Profile.ID, followingReq.ID)
	require.NoError(t, err)

	recFollowers := doGet("/api/v2/user-profile/followers?handle=pubowner")
	assert.Equal(t, http.StatusOK, recFollowers.Code)
	var followersResp dto.PaginatedResponse[dto.UserSummaryResponse]
	require.NoError(t, json.Unmarshal(recFollowers.Body.Bytes(), &followersResp))
	require.Len(t, followersResp.Results, 1)
	assert.Equal(t, "approvedf", followersResp.Results[0].Username)

	recFollowing := doGet("/api/v2/user-profile/following?handle=pubowner")
	assert.Equal(t, http.StatusOK, recFollowing.Code)
	var followingResp dto.PaginatedResponse[dto.UserSummaryResponse]
	require.NoError(t, json.Unmarshal(recFollowing.Body.Bytes(), &followingResp))
	require.Len(t, followingResp.Results, 1)
	assert.Equal(t, "approvedf", followingResp.Results[0].Username)

	// Non-ActivityPub profiles return 404 for anonymous social lists
	assert.Equal(t, http.StatusNotFound, doGet("/api/v2/user-profile/followers?handle=privateu").Code)
	assert.Equal(t, http.StatusNotFound, doGet("/api/v2/user-profile/following?handle=privateu").Code)
}

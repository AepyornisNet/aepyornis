package controller

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/fsouza/slognil"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApInbox_AcceptFollowActivity(t *testing.T) {
	pool := createTestPool(t)

	injector := do.New(repository.Package, service.Package)
	provideTestDB(injector, pool)
	do.ProvideValue(injector, slognil.NewLogger())
	ctrl := NewApInboxController(injector)

	localUser := &model.User{
		UserData: model.UserData{
			Active:      true,
			ActivityPub: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "admin@example.com",
			Password: "pass",
		},
		Profile: model.Profile{Username: "admin", DisplayName: "Admin"},
	}
	createTestUser(t, injector, localUser)

	remoteActorIRI := "https://wt-ap2.test/ap/users/admin"
	remoteProfile := &model.Profile{
		Username:    "admin",
		DisplayName: "Admin",
		Domain:      func() *string { d := "wt-ap2.test"; return &d }(),
		URL:         func() *string { u := remoteActorIRI; return &u }(),
		InboxURL:    func() *string { u := remoteActorIRI + "/inbox"; return &u }(),
	}
	_, err := do.MustInvoke[repository.Follower](injector).UpsertFollowingRequest(context.Background(), localUser.Profile.ID, remoteProfile)
	require.NoError(t, err)

	payload := []byte(`{
		"@context":"https://www.w3.org/ns/activitystreams",
		"id":"https://wt-ap2.test/ap/users/admin#accept-follow-1",
		"type":"Accept",
		"actor":"https://wt-ap2.test/ap/users/admin",
		"object":{
			"type":"Follow",
			"actor":"https://wt-ap1.test/ap/users/admin",
			"object":"https://wt-ap2.test/ap/users/admin"
		}
	}`)

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/ap/users/admin/inbox", bytes.NewReader(payload))
	req.Header.Set(echo.HeaderContentType, "application/activity+json")

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPath("/ap/users/:username/inbox")
	c.SetPathValues(echo.PathValues{{Name: "username", Value: "admin"}})
	c.Set(activitypub.ActorContextKey, &activitypub.AuthenticatedActor{ActorIRI: remoteActorIRI, Profile: remoteProfile})

	err = ctrl.Inbox(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, rec.Code)

	savedRemoteProfile, err := do.MustInvoke[repository.Profile](injector).UpsertRemote(context.Background(), remoteProfile)
	require.NoError(t, err)
	approved, err := do.MustInvoke[repository.Follower](injector).IsFollowingApproved(context.Background(), localUser.Profile.ID, savedRemoteProfile.ID)
	require.NoError(t, err)
	assert.True(t, approved)
}

func TestApInbox_CreateRemoteWorkoutActivity(t *testing.T) {
	pool := createTestPool(t)

	injector := do.New(repository.Package, service.Package)
	provideTestDB(injector, pool)
	do.ProvideValue(injector, slognil.NewLogger())
	ctrl := NewApInboxController(injector)

	localUser := &model.User{
		UserData: model.UserData{
			Active:      true,
			ActivityPub: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "admin@example.com",
			Password: "pass",
		},
		Profile: model.Profile{Username: "admin", DisplayName: "Admin"},
	}
	createTestUser(t, injector, localUser)

	remoteActorIRI := "https://wt-ap2.test/ap/users/admin"
	remoteDomain := "wt-ap2.test"
	remoteProfile, pErr := do.MustInvoke[repository.Profile](injector).UpsertRemote(context.Background(), &model.Profile{
		Username: "admin",
		Domain:   &remoteDomain,
		URL:      &remoteActorIRI,
	})
	require.NoError(t, pErr)
	payload := []byte(`{
		"@context":"https://www.w3.org/ns/activitystreams",
		"id":"https://wt-ap2.test/ap/users/admin#create-workout-1",
		"type":"Create",
		"actor":"https://wt-ap2.test/ap/users/admin",
		"object":{
			"id":"https://wt-ap2.test/ap/users/admin/outbox/abc#object",
			"type":"Note",
			"content":"Morning run",
			"workoutFitFile":"https://wt-ap2.test/ap/users/admin/outbox/abc/fit"
		}
	}`)

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/ap/users/admin/inbox", bytes.NewReader(payload))
	req.Header.Set(echo.HeaderContentType, "application/activity+json")

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPath("/ap/users/:username/inbox")
	c.SetPathValues(echo.PathValues{{Name: "username", Value: "admin"}})
	c.Set(activitypub.ActorContextKey, &activitypub.AuthenticatedActor{ActorIRI: remoteActorIRI, Profile: remoteProfile})

	err := ctrl.Inbox(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, rec.Code)

	var statusType, origin, actorURL string
	err = do.MustInvoke[*pgxpool.Pool](injector).QueryRow(
		context.Background(),
		`SELECT s.status_type, s.origin, p.url
		 FROM ap_statuses s
		 JOIN profiles p ON p.id = s.profile_id
		 WHERE s.object_id = $1`,
		"https://wt-ap2.test/ap/users/admin/outbox/abc#object",
	).Scan(&statusType, &origin, &actorURL)
	require.NoError(t, err)
	assert.Equal(t, model.APStatusTypeWorkout, statusType)
	assert.Equal(t, "remote", origin)
	assert.Equal(t, remoteActorIRI, actorURL)
}

package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityPubProfileService_GetByActorIRIReturnsExistingProfile(t *testing.T) {
	injector, profileRepo := createActivityPubProfileTestInjector(t)

	actorURL := "https://remote.example/ap/users/alice"
	avatarURL := actorURL + "/avatar.png"
	profile, err := profileRepo.UpsertRemote(context.Background(), &model.Profile{
		Username:        "alice",
		DisplayName:     "Alice",
		URL:             &actorURL,
		AvatarRemoteURL: &avatarURL,
	})
	require.NoError(t, err)

	svc, err := NewActivityPubProfileService(injector)
	require.NoError(t, err)
	resolved, err := svc.GetByActorIRI(context.Background(), actorURL)

	require.NoError(t, err)
	require.NotNil(t, resolved)
	assert.Equal(t, profile.ID, resolved.ID)
	assert.Equal(t, "Alice", resolved.DisplayName)
	require.NotNil(t, resolved.AvatarRemoteURL)
	assert.Equal(t, avatarURL, *resolved.AvatarRemoteURL)
}

func TestActivityPubProfileService_GetByActorIRIFetchesAndPersistsProfile(t *testing.T) {
	injector, profileRepo := createActivityPubProfileTestInjector(t)

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ap/users/alice" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/activity+json")
		_, _ = w.Write([]byte(`{
			"@context": "https://www.w3.org/ns/activitystreams",
			"id": "` + server.URL + `/ap/users/alice",
			"type": "Person",
			"preferredUsername": "alice",
			"name": "Alice Remote",
			"inbox": "` + server.URL + `/ap/users/alice/inbox",
			"outbox": "` + server.URL + `/ap/users/alice/outbox",
			"followers": "` + server.URL + `/ap/users/alice/followers",
			"icon": {
				"type": "Image",
				"url": "` + server.URL + `/media/alice.png"
			}
		}`))
	}))
	defer server.Close()

	svc, err := NewActivityPubProfileService(injector)
	require.NoError(t, err)
	actorURL := server.URL + "/ap/users/alice"
	resolved, err := svc.GetByActorIRI(context.Background(), actorURL)

	require.NoError(t, err)
	require.NotNil(t, resolved)
	assert.Equal(t, "alice", resolved.Username)
	assert.Equal(t, "Alice Remote", resolved.DisplayName)
	require.NotNil(t, resolved.AvatarRemoteURL)
	assert.Equal(t, server.URL+"/media/alice.png", *resolved.AvatarRemoteURL)

	stored, err := profileRepo.GetByURL(context.Background(), actorURL)
	require.NoError(t, err)
	assert.Equal(t, resolved.ID, stored.ID)
}

func createActivityPubProfileTestInjector(t *testing.T) (do.Injector, repository.Profile) {
	t.Helper()

	pool := dbpkg.TestPool(t)
	injector := do.New(Package, repository.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, &config.Config{Config: model.Config{EnvConfig: model.EnvConfig{ActivityPubAllowPrivateIPs: true}}})
	do.ProvideValue(injector, echo.New())

	return injector, do.MustInvoke[repository.Profile](injector)
}

package repository

import (
	"context"
	"testing"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProfileRepository_UpsertRemoteAndGet(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	repo := do.MustInvoke[Profile](injector)
	ctx := context.Background()

	actorURL := "https://remote.example/ap/users/carol"
	domain := "remote.example"
	inbox := actorURL + "/inbox"
	p, err := repo.UpsertRemote(ctx, &model.Profile{
		Username:    "carol",
		DisplayName: "Carol",
		Domain:      &domain,
		URL:         &actorURL,
		InboxURL:    &inbox,
	})
	require.NoError(t, err)
	require.NotZero(t, p.ID)

	byURL, err := repo.GetByURL(ctx, actorURL)
	require.NoError(t, err)
	assert.Equal(t, p.ID, byURL.ID)

	byName, err := repo.GetByUsername(ctx, "carol", domain)
	require.NoError(t, err)
	assert.Equal(t, p.ID, byName.ID)

	// Upsert updates existing row without creating duplicate
	updated, err := repo.UpsertRemote(ctx, &model.Profile{
		Username:    "carol",
		DisplayName: "Carol Updated",
		Domain:      &domain,
		URL:         &actorURL,
		InboxURL:    &inbox,
	})
	require.NoError(t, err)
	assert.Equal(t, p.ID, updated.ID)
	assert.Equal(t, "Carol Updated", updated.DisplayName)
}

func TestProfileRepository_UpsertRemotePersistsKeyAndSharedInbox(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	repo := do.MustInvoke[Profile](injector)
	ctx := context.Background()

	actorURL := "https://wanderer.example/api/v1/user/alice"
	domain := "wanderer.example"
	inbox := "https://wanderer.example/api/v1/user/alice/inbox"
	initial, err := repo.UpsertRemote(ctx, &model.Profile{
		Username:    "alice",
		DisplayName: "Alice",
		Domain:      &domain,
		URL:         &actorURL,
		InboxURL:    &inbox,
	})
	require.NoError(t, err)

	sharedInbox := "https://wanderer.example/inbox"
	keyID := actorURL + "#main-key"
	updated, err := repo.UpsertRemote(ctx, &model.Profile{
		Model:          model.Model{ID: initial.ID}, // even if caller passes existing ID, remote fields must update
		Username:       "alice",
		DisplayName:    "Alice Updated",
		Domain:         &domain,
		URL:            &actorURL,
		InboxURL:       &inbox,
		SharedInboxURL: &sharedInbox,
		PublicKey:      "-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A\n-----END PUBLIC KEY-----",
		KeyID:          &keyID,
		Summary:        "Trail runner",
	})
	require.NoError(t, err)
	assert.Equal(t, initial.ID, updated.ID)
	require.NotNil(t, updated.SharedInboxURL)
	assert.Equal(t, sharedInbox, *updated.SharedInboxURL)
	assert.Contains(t, updated.PublicKey, "BEGIN PUBLIC KEY")
	require.NotNil(t, updated.KeyID)
	assert.Equal(t, keyID, *updated.KeyID)
	assert.Equal(t, "Trail runner", updated.Summary)
}

func TestProfileRepository_NoEmptyUsernameCollision(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	repo := do.MustInvoke[Profile](injector)
	ctx := context.Background()

	u1 := "https://fed.example/users/one"
	u2 := "https://fed.example/users/two"
	p1, err := repo.UpsertRemote(ctx, &model.Profile{URL: &u1})
	require.NoError(t, err)
	p2, err := repo.UpsertRemote(ctx, &model.Profile{URL: &u2})
	require.NoError(t, err)

	assert.NotEqual(t, p1.ID, p2.ID)
	assert.Equal(t, "one", p1.Username)
	assert.Equal(t, "two", p2.Username)
}

func TestProfileRepository_AvatarLifecycle(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	profileRepo := do.MustInvoke[Profile](injector)
	ctx := context.Background()

	u := &model.User{
		UserData:    model.UserData{Active: true},
		UserSecrets: model.UserSecrets{Email: "avatar-repo@local.example"},
		Profile:     model.Profile{Username: "avatarrepo", DisplayName: "Avatar Repo"},
	}
	require.NoError(t, userRepo.Create(ctx, u))

	ts, err := profileRepo.UpsertAvatar(ctx, u.Profile.ID, []byte("png-bytes"), "image/png")
	require.NoError(t, err)
	assert.False(t, ts.IsZero())

	loaded, err := profileRepo.GetByID(ctx, u.Profile.ID)
	require.NoError(t, err)
	require.NotNil(t, loaded.AvatarUpdatedAt)
	assert.Contains(t, loaded.EffectiveAvatarURL(), "/api/v2/users/avatarrepo/avatar?v=")

	content, ct, updatedAt, err := profileRepo.GetAvatarByUsername(ctx, "AvatarRepo")
	require.NoError(t, err)
	assert.Equal(t, []byte("png-bytes"), content)
	assert.Equal(t, "image/png", ct)
	assert.False(t, updatedAt.IsZero())

	require.NoError(t, profileRepo.DeleteAvatar(ctx, u.Profile.ID))

	afterDelete, err := profileRepo.GetByID(ctx, u.Profile.ID)
	require.NoError(t, err)
	assert.Nil(t, afterDelete.AvatarUpdatedAt)
	assert.Empty(t, afterDelete.EffectiveAvatarURL())

	missingContent, _, _, err := profileRepo.GetAvatarByUsername(ctx, "avatarrepo")
	assert.Empty(t, missingContent)
	require.ErrorIs(t, err, ErrNotFound)
}

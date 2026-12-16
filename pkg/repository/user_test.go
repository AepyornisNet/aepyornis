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

func createTestUserRepo(t *testing.T) User {
	t.Helper()

	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	return do.MustInvoke[User](injector)
}

func createRepositoryUser(t *testing.T, repo User, username, name, apiKey string) *model.User {
	t.Helper()

	u := &model.User{
		UserData: model.UserData{
			Active: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    username + "@example.com",
			Password: "my-password",
			APIKey:   apiKey,
		},
		Profile: model.Profile{Username: username, DisplayName: name},
	}

	require.NoError(t, repo.Create(context.Background(), u))

	return u
}

func TestUserRepository_GetByUsername(t *testing.T) {
	repo := createTestUserRepo(t)
	created := createRepositoryUser(t, repo, "repo-user", "Repo User", "repo-api-key")

	loaded, err := repo.GetByUsername(context.Background(), created.Profile.Username)

	require.NoError(t, err)
	assert.Equal(t, created.ID, loaded.ID)
	assert.Equal(t, created.Profile.Username, loaded.Profile.Username)
	assert.Equal(t, created.Profile.DisplayName, loaded.Profile.DisplayName)
}

func TestUserRepository_GetByHandle(t *testing.T) {
	repo := createTestUserRepo(t)
	created := createRepositoryUser(t, repo, "repo-handle-user", "Repo Handle User", "repo-handle-key")

	t.Run("plain username", func(t *testing.T) {
		loaded, err := repo.GetByHandle(context.Background(), created.Profile.Username, "example.com")
		require.NoError(t, err)
		assert.Equal(t, created.ID, loaded.ID)
	})

	t.Run("acct handle", func(t *testing.T) {
		loaded, err := repo.GetByHandle(context.Background(), "@"+created.Profile.Username+"@example.com", "example.com")
		require.NoError(t, err)
		assert.Equal(t, created.ID, loaded.ID)
	})

	t.Run("actor url", func(t *testing.T) {
		loaded, err := repo.GetByHandle(context.Background(), "https://example.com/ap/users/"+created.Profile.Username, "example.com")
		require.NoError(t, err)
		assert.Equal(t, created.ID, loaded.ID)
	})

	t.Run("remote host rejected", func(t *testing.T) {
		_, err := repo.GetByHandle(context.Background(), "@"+created.Profile.Username+"@remote.example", "example.com")
		require.ErrorIs(t, err, ErrNotFound)
	})
}

func TestUserRepository_GetByID(t *testing.T) {
	repo := createTestUserRepo(t)
	created := createRepositoryUser(t, repo, "repo-id-user", "Repo ID User", "repo-id-key")

	loaded, err := repo.GetByID(context.Background(), created.ID)

	require.NoError(t, err)
	assert.Equal(t, created.ID, loaded.ID)
	assert.Equal(t, created.Profile.Username, loaded.Profile.Username)
	assert.Equal(t, created.Profile.DisplayName, loaded.Profile.DisplayName)
	assert.NotEmpty(t, loaded.PreferredUnits.Distance())
}

func TestUserRepository_GetByAPIKey(t *testing.T) {
	repo := createTestUserRepo(t)
	created := createRepositoryUser(t, repo, "repo-key-user", "Repo Key User", "repo-key")

	loaded, err := repo.GetByAPIKey(context.Background(), created.APIKey)

	require.NoError(t, err)
	assert.Equal(t, created.ID, loaded.ID)
	assert.Equal(t, created.Profile.Username, loaded.Profile.Username)
	assert.Equal(t, created.APIKey, loaded.APIKey)
}

func TestUserRepository_GetAll(t *testing.T) {
	repo := createTestUserRepo(t)
	createRepositoryUser(t, repo, "repo-list-1", "Repo List 1", "repo-list-key-1")
	createRepositoryUser(t, repo, "repo-list-2", "Repo List 2", "repo-list-key-2")

	users, err := repo.GetAll(context.Background())

	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(users), 2)
}

func TestUserRepository_SearchProfiles(t *testing.T) {
	repo := createTestUserRepo(t)
	ctx := context.Background()
	matchByUsername := createRepositoryUser(t, repo, "runner-one", "Alice Runner", "repo-search-key-1")
	matchByDisplayName := createRepositoryUser(t, repo, "rider-two", "Bob Search", "repo-search-key-2")
	notActivityPub := createRepositoryUser(t, repo, "private-user", "Charlie Search", "repo-search-key-3")
	matchByUsername.ActivityPub = true
	matchByDisplayName.ActivityPub = true
	require.NoError(t, repo.Save(ctx, matchByUsername))
	require.NoError(t, repo.Save(ctx, matchByDisplayName))
	notActivityPub.ActivityPub = false
	require.NoError(t, repo.Save(ctx, notActivityPub))

	t.Run("matches username and display name", func(t *testing.T) {
		users, err := repo.SearchProfiles(ctx, "search")
		require.NoError(t, err)

		usernames := make([]string, 0, len(users))
		for _, user := range users {
			usernames = append(usernames, user.Profile.Username)
		}

		assert.Contains(t, usernames, matchByDisplayName.Profile.Username)
		assert.NotContains(t, usernames, notActivityPub.Profile.Username)
	})

	t.Run("matches partial username", func(t *testing.T) {
		users, err := repo.SearchProfiles(ctx, "runner")
		require.NoError(t, err)
		require.Len(t, users, 1)
		assert.Equal(t, matchByUsername.Profile.Username, users[0].Profile.Username)
	})
}

func TestUserRepository_CreateUpdateDelete(t *testing.T) {
	repo := createTestUserRepo(t)
	ctx := context.Background()

	u := createRepositoryUser(t, repo, "crud-user", "CRUD User", "crud-api-key")
	assert.NotZero(t, u.ID)
	assert.NotZero(t, u.Profile.ID)
	assert.NotEmpty(t, u.Salt)

	// Duplicate username returns ErrConflict
	dup := &model.User{
		UserData:    model.UserData{Active: true},
		UserSecrets: model.UserSecrets{Email: "dup@example.com", Password: "pw"},
		Profile:     model.Profile{Username: "crud-user", DisplayName: "Dup"},
	}
	require.ErrorIs(t, repo.Create(ctx, dup), ErrConflict)

	u.Profile.DisplayName = "Updated CRUD"
	require.NoError(t, repo.Save(ctx, u))

	loaded, err := repo.GetByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "Updated CRUD", loaded.Profile.DisplayName)

	require.NoError(t, repo.Delete(ctx, u.ID))
	_, err = repo.GetByID(ctx, u.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

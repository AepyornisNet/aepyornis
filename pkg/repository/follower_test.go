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

func TestFollowerRepository_Lifecycle(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[Follower](injector)
	ctx := context.Background()

	alice := createRepositoryUser(t, userRepo, "f-alice", "Alice", "f-alice-key")
	bob := createRepositoryUser(t, userRepo, "f-bob", "Bob", "f-bob-key")

	req, err := repo.UpsertFollowerRequest(ctx, alice.Profile.ID, &bob.Profile)
	require.NoError(t, err)
	assert.False(t, req.Approved)

	requests, err := repo.ListFollowerRequests(ctx, alice.Profile.ID)
	require.NoError(t, err)
	require.Len(t, requests, 1)
	require.NotNil(t, requests[0].Profile)
	assert.Equal(t, bob.Profile.ID, requests[0].Profile.ID)

	active, err := repo.IsFollowingActive(ctx, bob.Profile.ID, alice.Profile.ID)
	require.NoError(t, err)
	assert.True(t, active)

	approved, err := repo.IsFollowingApproved(ctx, bob.Profile.ID, alice.Profile.ID)
	require.NoError(t, err)
	assert.False(t, approved)

	_, err = repo.ApproveFollowerRequest(ctx, alice.Profile.ID, req.ID)
	require.NoError(t, err)

	approved, err = repo.IsFollowingApproved(ctx, bob.Profile.ID, alice.Profile.ID)
	require.NoError(t, err)
	assert.True(t, approved)

	fCount, err := repo.CountApprovedFollowers(ctx, alice.Profile.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 1, fCount)

	followingCount, err := repo.CountApprovedFollowing(ctx, bob.Profile.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 1, followingCount)

	require.NoError(t, repo.DeleteFollowing(ctx, bob.Profile.ID, alice.Profile.ID))
	fCount, err = repo.CountApprovedFollowers(ctx, alice.Profile.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 0, fCount)

	// Remote profile helper
	actorURL := "https://remote.example/ap/users/f-remote"
	_, err = repo.UpsertFollowingRequest(ctx, alice.Profile.ID, &model.Profile{
		Username: "f-remote",
		URL:      &actorURL,
	})
	require.NoError(t, err)

	_, err = repo.MarkFollowingApprovedByURL(ctx, alice.Profile.ID, actorURL)
	require.NoError(t, err)
	ok, err := repo.IsFollowingActiveByURL(ctx, alice.Profile.ID, actorURL)
	require.NoError(t, err)
	assert.True(t, ok)

	_, err = repo.MarkFollowingRejectedByURL(ctx, alice.Profile.ID, actorURL)
	require.NoError(t, err)
	ok, err = repo.IsFollowingActiveByURL(ctx, alice.Profile.ID, actorURL)
	require.NoError(t, err)
	assert.False(t, ok)
}

package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminAndAPOutboxSQLC(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	adminRepo := do.MustInvoke[Admin](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	owner := createRepositoryUser(t, userRepo, "ap-owner", "AP Owner", "ap-owner-key")
	follower := createRepositoryUser(t, userRepo, "ap-follower", "AP Follower", "ap-follower-key")
	stranger := createRepositoryUser(t, userRepo, "ap-stranger", "AP Stranger", "ap-stranger-key")

	// Approved follower relationship
	approved := true
	_, err := queries.UpsertFollower(ctx, sqlc.UpsertFollowerParams{
		CreatedAt: &now, UpdatedAt: &now,
		ProfileID:          uint64ToInt64(follower.Profile.ID),
		FollowingProfileID: uint64ToInt64(owner.Profile.ID),
		Approved:           &approved,
		ApprovedAt:         &now,
	})
	require.NoError(t, err)

	// Followers-only AP status entry using JSONB array
	ownerFollowersURL := "https://example.com/ap/users/ap-owner/followers"
	toJSON := json.RawMessage(`["` + ownerFollowersURL + `"]`)
	ownerProfID := uint64ToInt64(owner.Profile.ID)
	status, err := queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt: &now, UpdatedAt: &now,
		PublicUuid: uuid.New(), ProfileID: &ownerProfID,
		StatusType: "workout", Origin: "local",
		ActivityID: "https://example.com/act/1", ObjectID: "https://example.com/obj/1",
		Activity: json.RawMessage(`{"type":"Create"}`),
		To:       toJSON, PublishedAt: &now,
	})
	require.NoError(t, err)
	assert.NotZero(t, status.ID)

	// Verify fixed followers visibility filter: follower sees 1, stranger sees 0
	followerCount, err := queries.CountOutboxEntriesByProfile(ctx, sqlc.CountOutboxEntriesByProfileParams{
		OwnerProfileID:    &ownerProfID,
		ViewerProfileID:   uint64ToInt64(follower.Profile.ID),
		OwnerFollowersUrl: &ownerFollowersURL,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 1, followerCount)

	strangerCount, err := queries.CountOutboxEntriesByProfile(ctx, sqlc.CountOutboxEntriesByProfileParams{
		OwnerProfileID:    &ownerProfID,
		ViewerProfileID:   uint64ToInt64(stranger.Profile.ID),
		OwnerFollowersUrl: &ownerFollowersURL,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 0, strangerCount)

	// Verify admin overview counts
	counts, err := adminRepo.GetOverviewCounts(ctx, now)
	require.NoError(t, err)
	assert.EqualValues(t, 3, counts.TotalUsers)
	assert.EqualValues(t, 1, counts.TotalAPStatuses)

	// Verify notifications & webpush upsert
	method := "webpush"
	tVal := true
	_, err = queries.UpsertUserNotificationSettings(ctx, sqlc.UpsertUserNotificationSettingsParams{
		CreatedAt: &now, UpdatedAt: &now, UserID: uint64ToInt64(owner.ID),
		Method: &method, FollowRequest: &tVal, WorkoutLike: &tVal, WorkoutReply: &tVal,
	})
	require.NoError(t, err)

	_, err = queries.UpsertWebpushSubscription(ctx, sqlc.UpsertWebpushSubscriptionParams{
		UserID: uint64ToInt64(owner.ID), Endpoint: "https://push.example/sub1",
		P256dh: "key1", Auth: "auth1", CreatedAt: &now, UpdatedAt: &now,
	})
	require.NoError(t, err)
	_, err = queries.UpsertWebpushSubscription(ctx, sqlc.UpsertWebpushSubscriptionParams{
		UserID: uint64ToInt64(owner.ID), Endpoint: "https://push.example/sub1",
		P256dh: "key2", Auth: "auth2", CreatedAt: &now, UpdatedAt: &now,
	})
	require.NoError(t, err)
	subs, err := queries.ListWebpushSubscriptionsByUserID(ctx, uint64ToInt64(owner.ID))
	require.NoError(t, err)
	require.Len(t, subs, 1)
	assert.Equal(t, "key2", subs[0].P256dh)
}

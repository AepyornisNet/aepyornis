package repository

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPStatusDeliveryRepository_RecordAndListPending(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	profileRepo := do.MustInvoke[Profile](injector)
	deliveryRepo := do.MustInvoke[APStatusDelivery](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	owner := createRepositoryUser(t, userRepo, "del-owner", "Del Owner", "del-owner-key")
	actorIRI := "https://remote.example/ap/users/follower1"
	inboxURL := actorIRI + "/inbox"
	domain := "remote.example"
	remote, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "follower1",
		Domain:   &domain,
		URL:      &actorIRI,
		InboxURL: &inboxURL,
	})
	require.NoError(t, err)

	approved := true
	_, err = queries.UpsertFollower(ctx, sqlc.UpsertFollowerParams{
		CreatedAt: &now, UpdatedAt: &now,
		ProfileID:          uint64ToInt64(remote.ID),
		FollowingProfileID: uint64ToInt64(owner.Profile.ID),
		Approved:           &approved,
		ApprovedAt:         &now,
	})
	require.NoError(t, err)

	ownerProfID := uint64ToInt64(owner.Profile.ID)
	status, err := queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt: &now, UpdatedAt: &now,
		PublicUuid: uuid.New(), ProfileID: &ownerProfID,
		StatusType: "workout", Origin: "local",
		ActivityID: "https://example.com/act/del-1", ObjectID: "https://example.com/obj/del-1",
		Activity: json.RawMessage(`{"type":"Create"}`), PublishedAt: &now,
	})
	require.NoError(t, err)

	pending, err := deliveryRepo.ListPendingDeliveriesForEntry(ctx, int64ToUint64(status.ID))
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, actorIRI, pending[0].ActorIRI)
	assert.Equal(t, inboxURL, pending[0].ActorInbox)

	// RecordDelivery is idempotent
	require.NoError(t, deliveryRepo.RecordDelivery(ctx, int64ToUint64(status.ID), actorIRI))
	require.NoError(t, deliveryRepo.RecordDelivery(ctx, int64ToUint64(status.ID), actorIRI))

	pendingAfter, err := deliveryRepo.ListPendingDeliveriesForEntry(ctx, int64ToUint64(status.ID))
	require.NoError(t, err)
	assert.Empty(t, pendingAfter)
}

func TestAPStatusDeliveryRepository_SharedInboxDedupAndLifecycle(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	profileRepo := do.MustInvoke[Profile](injector)
	followerRepo := do.MustInvoke[Follower](injector)
	deliveryRepo := do.MustInvoke[APStatusDelivery](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)

	owner := createRepositoryUser(t, userRepo, "shared-owner", "Shared Owner", "shared-owner-key")
	sharedInbox := "https://shared.example/inbox"
	domain := "shared.example"

	u1 := "https://shared.example/users/a"
	in1 := u1 + "/inbox"
	p1, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "a", Domain: &domain, URL: &u1, InboxURL: &in1, SharedInboxURL: &sharedInbox,
	})
	require.NoError(t, err)

	u2 := "https://shared.example/users/b"
	in2 := u2 + "/inbox"
	p2, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "b", Domain: &domain, URL: &u2, InboxURL: &in2, SharedInboxURL: &sharedInbox,
	})
	require.NoError(t, err)

	req1, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, p1)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, owner.Profile.ID, req1.ID)
	require.NoError(t, err)

	req2, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, p2)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, owner.Profile.ID, req2.ID)
	require.NoError(t, err)

	ownerProfID := uint64ToInt64(owner.Profile.ID)
	status, err := queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt: &now, UpdatedAt: &now,
		PublicUuid: uuid.New(), ProfileID: &ownerProfID,
		StatusType: "workout", Origin: "local",
		ActivityID: "https://example.com/act/shared-1", ObjectID: "https://example.com/obj/shared-1",
		Activity: json.RawMessage(`{"type":"Create"}`), PublishedAt: &now,
	})
	require.NoError(t, err)

	enqueued, err := deliveryRepo.EnqueueDeliveryTargets(ctx, int64ToUint64(status.ID), owner.Profile.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, enqueued, "two followers sharing one sharedInbox must produce 1 delivery row")

	due, err := deliveryRepo.ListPendingDue(ctx, time.Now().UTC().Add(time.Second), 10)
	require.NoError(t, err)
	require.Len(t, due, 1)
	assert.Equal(t, sharedInbox, due[0].TargetInboxURL)

	// Transition: pending -> failed -> retry -> delivered
	http502 := 502
	retryAt := now.Add(time.Minute)
	require.NoError(t, deliveryRepo.MarkFailed(ctx, due[0].ID, model.APDeliveryStatusFailed, &http502, "bad gateway", now, &retryAt))

	retried, err := deliveryRepo.RetryAllFailed(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), retried)

	require.NoError(t, deliveryRepo.MarkDelivered(ctx, due[0].ID, 202, now.Add(2*time.Second)))

	items, total, err := deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusDelivered, "shared.example", 20, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	assert.Equal(t, model.APDeliveryStatusDelivered, items[0].Status)
}

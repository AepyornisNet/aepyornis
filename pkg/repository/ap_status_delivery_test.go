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

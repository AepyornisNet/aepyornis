package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPModerationRepository_DomainBlocksUserBlocksAndInboxEvents(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	modRepo := do.MustInvoke[APModeration](injector)
	userRepo := do.MustInvoke[User](injector)
	profileRepo := do.MustInvoke[Profile](injector)
	ctx := context.Background()

	// Domain block policies + allowlist mode
	policy, err := modRepo.GetEffectiveDomainPolicy(ctx, "unknown.example", false)
	require.NoError(t, err)
	assert.Equal(t, model.APDomainPolicyAllow, policy)

	policyAllowlist, err := modRepo.GetEffectiveDomainPolicy(ctx, "unknown.example", true)
	require.NoError(t, err)
	assert.Equal(t, model.APDomainPolicySuspend, policyAllowlist)

	block, err := modRepo.UpsertDomainBlock(ctx, &model.APDomainBlock{
		Domain:         "Evil.Example",
		Policy:         model.APDomainPolicySuspend,
		PublicComment:  "spam",
		PrivateComment: "notes",
	})
	require.NoError(t, err)
	assert.Equal(t, "evil.example", block.Domain)

	policy, err = modRepo.GetEffectiveDomainPolicy(ctx, "evil.example", false)
	require.NoError(t, err)
	assert.Equal(t, model.APDomainPolicySuspend, policy)

	blocks, err := modRepo.ListDomainBlocks(ctx)
	require.NoError(t, err)
	require.Len(t, blocks, 1)

	require.NoError(t, modRepo.DeleteDomainBlock(ctx, block.ID))

	// User blocks & mutes
	u1 := createRepositoryUser(t, userRepo, "blocker", "Blocker", "blocker-key")
	dom := "remote.example"
	remoteURL := "https://remote.example/users/troll"
	remote, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "troll",
		Domain:   &dom,
		URL:      &remoteURL,
	})
	require.NoError(t, err)

	_, err = modRepo.UpsertUserBlock(ctx, u1.Profile.ID, remote.ID, model.APUserBlockTypeBlock)
	require.NoError(t, err)

	blocked, err := modRepo.IsBlockedOrMuted(ctx, u1.Profile.ID, remote.ID)
	require.NoError(t, err)
	assert.True(t, blocked)

	list, err := modRepo.ListUserBlocks(ctx, u1.Profile.ID, model.APUserBlockTypeBlock)
	require.NoError(t, err)
	require.Len(t, list, 1)

	require.NoError(t, modRepo.DeleteUserBlock(ctx, u1.Profile.ID, remote.ID, model.APUserBlockTypeBlock))
	blocked, err = modRepo.IsBlockedOrMuted(ctx, u1.Profile.ID, remote.ID)
	require.NoError(t, err)
	assert.False(t, blocked)

	// Atomic TryRecordInboxEvent deduplication
	inserted, evtID, err := modRepo.TryRecordInboxEvent(ctx, model.APInboxEvent{
		ReceivedAt:   time.Now().UTC(),
		ActivityID:   "https://remote.example/activities/1",
		ActorIRI:     remoteURL,
		ActorDomain:  "remote.example",
		ActivityType: "Create",
		ObjectID:     "https://remote.example/notes/1",
		Status:       model.APInboxEventProcessed,
	})
	require.NoError(t, err)
	assert.True(t, inserted)
	assert.NotZero(t, evtID)

	inserted2, _, err := modRepo.TryRecordInboxEvent(ctx, model.APInboxEvent{
		ActivityID:   "https://remote.example/activities/1",
		ActorIRI:     remoteURL,
		ActorDomain:  "remote.example",
		ActivityType: "Create",
	})
	require.NoError(t, err)
	assert.False(t, inserted2)

	events, total, err := modRepo.ListInboxEvents(ctx, model.APInboxEventProcessed, "remote.example", 20, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, events, 1)

	// Known instances aggregation
	instances, err := modRepo.ListFederatedInstances(ctx, "remote", 20, 0)
	require.NoError(t, err)
	require.Len(t, instances, 1)
	assert.Equal(t, "remote.example", instances[0].Domain)
	assert.Equal(t, int64(1), instances[0].ActorsCount)
}

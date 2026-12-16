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

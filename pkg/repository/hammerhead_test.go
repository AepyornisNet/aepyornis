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

func TestHammerheadRepository_CRUD(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[Hammerhead](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "hh-user", "HH User", "hh-key")

	conn := &model.HammerheadConnection{
		UserID:           u.ID,
		HammerheadUserID: "hh-123",
		AccessToken:      "tok-a",
		RefreshToken:     "tok-r",
		ExpiresAt:        time.Now().UTC().Add(time.Hour),
	}
	require.NoError(t, repo.Save(ctx, conn))

	loaded, err := repo.GetByUserID(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "hh-123", loaded.HammerheadUserID)

	byHH, err := repo.GetByHammerheadUserID(ctx, "hh-123")
	require.NoError(t, err)
	assert.Equal(t, u.ID, byHH.UserID)

	existsSelf, err := repo.ExistsOtherUserWithHammerheadID(ctx, "hh-123", u.ID)
	require.NoError(t, err)
	assert.False(t, existsSelf)

	existsOther, err := repo.ExistsOtherUserWithHammerheadID(ctx, "hh-123", u.ID+999)
	require.NoError(t, err)
	assert.True(t, existsOther)

	require.NoError(t, repo.DeleteByUserID(ctx, u.ID))
	_, err = repo.GetByUserID(ctx, u.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

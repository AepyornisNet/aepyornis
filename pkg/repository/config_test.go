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

func TestConfigRepository_GetAndSave(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	repo := do.MustInvoke[Config](injector)
	ctx := context.Background()

	_, err := repo.Get(ctx)
	require.ErrorIs(t, err, ErrNotFound)

	cfg := &model.Config{
		UserConfig: model.UserConfig{
			RegistrationDisabled: true,
			SocialsDisabled:      true,
		},
	}
	require.NoError(t, repo.Save(ctx, cfg))

	loaded, err := repo.Get(ctx)
	require.NoError(t, err)
	assert.True(t, loaded.RegistrationDisabled)
	assert.True(t, loaded.SocialsDisabled)

	loaded.RegistrationDisabled = false
	require.NoError(t, repo.Save(ctx, loaded))

	updated, err := repo.Get(ctx)
	require.NoError(t, err)
	assert.False(t, updated.RegistrationDisabled)
	assert.True(t, updated.SocialsDisabled)
}

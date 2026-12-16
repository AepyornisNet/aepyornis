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

func TestEquipmentRepository_CRUDAndTotals(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[Equipment](injector)
	ctx := context.Background()

	u := createRepositoryUser(t, userRepo, "equip-user", "Equip User", "equip-key")

	eq := &model.Equipment{
		Name:        "Trail Shoes",
		Description: "Daily trainers",
		DefaultFor:  []model.WorkoutType{model.WorkoutTypeRunning},
		ProfileID:   u.Profile.ID,
		Active:      true,
	}
	require.NoError(t, repo.Save(ctx, eq))
	require.NotZero(t, eq.ID)

	count, err := repo.CountByProfileID(ctx, u.Profile.ID)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)

	loaded, err := repo.GetByProfileID(ctx, u.Profile.ID, eq.ID)
	require.NoError(t, err)
	assert.Equal(t, "Trail Shoes", loaded.Name)
	assert.Equal(t, []model.WorkoutType{model.WorkoutTypeRunning}, loaded.DefaultFor)

	byIDs, err := repo.GetByProfileIDs(ctx, u.Profile.ID, []uint64{eq.ID})
	require.NoError(t, err)
	require.Len(t, byIDs, 1)

	eq.Name = "Road Shoes"
	require.NoError(t, repo.Save(ctx, eq))

	list, err := repo.ListByProfileID(ctx, u.Profile.ID, 10, 0)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "Road Shoes", list[0].Name)

	require.NoError(t, repo.Delete(ctx, eq))
	_, err = repo.GetByProfileID(ctx, u.Profile.ID, eq.ID)
	require.ErrorIs(t, err, ErrNotFound)
}

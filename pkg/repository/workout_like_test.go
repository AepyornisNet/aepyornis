package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/fsouza/slognil"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func createRepositoryDBAndPool(t *testing.T) (*gorm.DB, *pgxpool.Pool) {
	t.Helper()

	dsn := model.TestDBURL(t)
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	db, err := model.ConnectExisting("postgres", dsn, true, slognil.NewLogger())
	require.NoError(t, err)

	return db, pool
}

func createRepositoryWorkout(t *testing.T, db *gorm.DB, dbUser *model.User) *model.Workout {
	t.Helper()

	w := &model.Workout{
		Date:      time.Now().UTC(),
		Name:      "Repository Workout",
		Type:      model.WorkoutTypeRunning,
		Creator:   "repository-test",
		Profile:   &dbUser.Profile,
		ProfileID: dbUser.Profile.ID,
		Data:      &model.WorkoutGeoMeta{},
	}

	require.NoError(t, w.Save(db))

	return w
}

func TestWorkoutLikeRepository_LikeByUserAndMaps(t *testing.T) {
	db, pool := createRepositoryDBAndPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, db)
	userRepo := do.MustInvoke[User](injector)
	owner := createRepositoryUser(t, userRepo, "likes-owner", "Likes Owner", "likes-owner-key")
	liker := createRepositoryUser(t, userRepo, "likes-liker", "Likes Liker", "likes-liker-key")
	workout := createRepositoryWorkout(t, db, owner)

	repo := do.MustInvoke[WorkoutLike](injector)

	require.NoError(t, repo.LikeByProfile(workout.ID, liker.Profile.ID))
	require.NoError(t, repo.LikeByProfile(workout.ID, liker.Profile.ID))

	likes, err := repo.ListByWorkoutID(workout.ID)
	require.NoError(t, err)
	require.Len(t, likes, 1)
	require.NotNil(t, likes[0].ProfileID)
	assert.Equal(t, liker.Profile.ID, *likes[0].ProfileID)

	counts, err := repo.CountMapByWorkoutIDs([]uint64{workout.ID})
	require.NoError(t, err)
	assert.EqualValues(t, 1, counts[workout.ID])

	likedByLiker, err := repo.LikedMapByProfile([]uint64{workout.ID}, liker.Profile.ID)
	require.NoError(t, err)
	assert.True(t, likedByLiker[workout.ID])

	likedByOwner, err := repo.LikedMapByProfile([]uint64{workout.ID}, owner.Profile.ID)
	require.NoError(t, err)
	assert.False(t, likedByOwner[workout.ID])
}

func TestWorkoutLikeRepository_LikeByActorAndUndo(t *testing.T) {
	db, pool := createRepositoryDBAndPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, db)
	userRepo := do.MustInvoke[User](injector)
	owner := createRepositoryUser(t, userRepo, "likes-owner-actor", "Likes Owner Actor", "likes-owner-actor-key")
	workout := createRepositoryWorkout(t, db, owner)

	repo := do.MustInvoke[WorkoutLike](injector)
	actorIRI := "https://remote.example/users/runner"

	require.NoError(t, repo.LikeByActorIRI(context.Background(), workout.ID, actorIRI))
	require.NoError(t, repo.LikeByActorIRI(context.Background(), workout.ID, actorIRI))

	likes, err := repo.ListByWorkoutID(workout.ID)
	require.NoError(t, err)
	require.Len(t, likes, 1)
	require.NotNil(t, likes[0].Profile)
	assert.Equal(t, actorIRI, likes[0].Profile.ActorURL())

	counts, err := repo.CountMapByWorkoutIDs([]uint64{workout.ID})
	require.NoError(t, err)
	assert.EqualValues(t, 1, counts[workout.ID])

	require.NoError(t, repo.UnlikeByActorIRI(workout.ID, actorIRI))

	counts, err = repo.CountMapByWorkoutIDs([]uint64{workout.ID})
	require.NoError(t, err)
	assert.EqualValues(t, 0, counts[workout.ID])
}

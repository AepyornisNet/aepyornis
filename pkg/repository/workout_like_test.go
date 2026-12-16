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

func createWorkoutWithAPStatus(t *testing.T, queries *sqlc.Queries, owner *model.User) uint64 {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	wt := string(model.WorkoutTypeRunning)
	vis := string(model.WorkoutVisibilityPublic)

	w, err := queries.CreateWorkout(ctx, sqlc.CreateWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now,
		ProfileID:  uint64ToInt64(owner.Profile.ID),
		Date:       now,
		Visibility: &vis,
		Name:       "Liked Workout",
		Type:       &wt,
	})
	require.NoError(t, err)

	profID := uint64ToInt64(owner.Profile.ID)
	ow, err := queries.CreateAPStatusWorkout(ctx, sqlc.CreateAPStatusWorkoutParams{
		CreatedAt: &now, UpdatedAt: &now,
		ProfileID:      &profID,
		WorkoutID:      w.ID,
		FitFilename:    "workout.fit",
		FitContent:     []byte("fit"),
		FitChecksum:    []byte("chk-" + uuid.NewString()),
		FitContentType: "application/vnd.ant.fit",
	})
	require.NoError(t, err)

	_, err = queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt: &now, UpdatedAt: &now,
		PublicUuid:        uuid.New(),
		ProfileID:         &profID,
		ApStatusWorkoutID: &ow.ID,
		StatusType:        "workout",
		Origin:            "local",
		ActivityID:        "https://example.com/act/" + uuid.NewString(),
		ObjectID:          "https://example.com/obj/" + uuid.NewString(),
		Activity:          json.RawMessage(`{"type":"Create"}`),
		PublishedAt:       &now,
	})
	require.NoError(t, err)

	return int64ToUint64(w.ID)
}

func TestWorkoutLikeRepository_LikeByUserAndMaps(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[WorkoutLike](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()

	owner := createRepositoryUser(t, userRepo, "likes-owner", "Likes Owner", "likes-owner-key")
	liker := createRepositoryUser(t, userRepo, "likes-liker", "Likes Liker", "likes-liker-key")
	workoutID := createWorkoutWithAPStatus(t, queries, owner)

	require.NoError(t, repo.LikeByProfile(ctx, workoutID, liker.Profile.ID))
	require.NoError(t, repo.LikeByProfile(ctx, workoutID, liker.Profile.ID))

	likes, err := repo.ListByWorkoutID(ctx, workoutID)
	require.NoError(t, err)
	require.Len(t, likes, 1)
	require.NotNil(t, likes[0].ProfileID)
	assert.Equal(t, liker.Profile.ID, *likes[0].ProfileID)

	counts, err := repo.CountMapByWorkoutIDs(ctx, []uint64{workoutID})
	require.NoError(t, err)
	assert.EqualValues(t, 1, counts[workoutID])

	likedByLiker, err := repo.LikedMapByProfile(ctx, []uint64{workoutID}, liker.Profile.ID)
	require.NoError(t, err)
	assert.True(t, likedByLiker[workoutID])

	likedByOwner, err := repo.LikedMapByProfile(ctx, []uint64{workoutID}, owner.Profile.ID)
	require.NoError(t, err)
	assert.False(t, likedByOwner[workoutID])

	recent, err := repo.RecentLikesMapByWorkoutIDs(ctx, []uint64{workoutID}, 3)
	require.NoError(t, err)
	require.Len(t, recent[workoutID], 1)
}

func TestWorkoutLikeRepository_LikeByActorAndUndo(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[WorkoutLike](injector)
	queries := do.MustInvoke[*sqlc.Queries](injector)
	ctx := context.Background()

	owner := createRepositoryUser(t, userRepo, "likes-owner-actor", "Likes Owner Actor", "likes-owner-actor-key")
	workoutID := createWorkoutWithAPStatus(t, queries, owner)

	actorIRI := "https://remote.example/users/runner"
	require.NoError(t, repo.LikeByActorIRI(ctx, workoutID, actorIRI))
	require.NoError(t, repo.LikeByActorIRI(ctx, workoutID, actorIRI))

	likes, err := repo.ListByWorkoutID(ctx, workoutID)
	require.NoError(t, err)
	require.Len(t, likes, 1)
	require.NotNil(t, likes[0].Profile)
	assert.Equal(t, actorIRI, likes[0].Profile.ActorURL())

	require.NoError(t, repo.UnlikeByActorIRI(ctx, workoutID, actorIRI))
	counts, err := repo.CountMapByWorkoutIDs(ctx, []uint64{workoutID})
	require.NoError(t, err)
	assert.EqualValues(t, 0, counts[workoutID])
}

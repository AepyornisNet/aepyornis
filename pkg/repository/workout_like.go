package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type WorkoutLike interface {
	LikeByProfile(ctx context.Context, workoutID uint64, profileID uint64) error
	LikeByProfileWithActivity(ctx context.Context, workoutID uint64, profileID uint64, activityID string) error
	UnlikeByProfile(ctx context.Context, workoutID uint64, profileID uint64) (string, error)
	LikeByActorIRI(ctx context.Context, workoutID uint64, actorIRI string) error
	LikeByActorIRIWithActivity(ctx context.Context, workoutID uint64, actorIRI, activityID string) error
	UnlikeByActorIRI(ctx context.Context, workoutID uint64, actorIRI string) error
	ListByWorkoutID(ctx context.Context, workoutID uint64) ([]model.APStatusLike, error)
	CountMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64) (map[uint64]int64, error)
	LikedMapByProfile(ctx context.Context, workoutIDs []uint64, profileID uint64) (map[uint64]bool, error)
	RecentLikesMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64, limit int) (map[uint64][]model.APStatusLike, error)
}

type workoutLikeRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewWorkoutLike(injector do.Injector) (WorkoutLike, error) {
	return &workoutLikeRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *workoutLikeRepository) LikeByProfile(ctx context.Context, workoutID uint64, profileID uint64) error {
	return r.LikeByProfileWithActivity(ctx, workoutID, profileID, "")
}

func (r *workoutLikeRepository) LikeByProfileWithActivity(ctx context.Context, workoutID uint64, profileID uint64, activityID string) error {
	if workoutID == 0 || profileID == 0 {
		return errors.New("workout id and profile id are required")
	}

	status, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return mapDBError(err)
	}

	now := time.Now().UTC()
	profID := uint64ToInt64(profileID)
	var actPtr *string
	if strings.TrimSpace(activityID) != "" {
		a := strings.TrimSpace(activityID)
		actPtr = &a
	}
	return mapDBError(r.queries.InsertAPStatusLike(ctx, sqlc.InsertAPStatusLikeParams{
		CreatedAt:  &now,
		UpdatedAt:  &now,
		StatusID:   status.ID,
		ProfileID:  &profID,
		ActivityID: actPtr,
	}))
}

func (r *workoutLikeRepository) UnlikeByProfile(ctx context.Context, workoutID uint64, profileID uint64) (string, error) {
	if workoutID == 0 || profileID == 0 {
		return "", nil
	}
	profID := uint64ToInt64(profileID)
	wid := uint64ToInt64(workoutID)
	existing, err := r.queries.GetAPStatusLikeByWorkoutAndProfile(ctx, sqlc.GetAPStatusLikeByWorkoutAndProfileParams{
		WorkoutID: &wid,
		ProfileID: &profID,
	})
	var actID string
	if err == nil {
		actID = derefString(existing.ActivityID)
	}
	_, delErr := r.queries.DeleteAPStatusLikeByWorkoutAndProfile(ctx, sqlc.DeleteAPStatusLikeByWorkoutAndProfileParams{
		WorkoutID: &wid,
		ProfileID: &profID,
	})
	return actID, mapDBError(delErr)
}

func (r *workoutLikeRepository) LikeByActorIRI(ctx context.Context, workoutID uint64, actorIRI string) error {
	return r.LikeByActorIRIWithActivity(ctx, workoutID, actorIRI, "")
}

func (r *workoutLikeRepository) LikeByActorIRIWithActivity(ctx context.Context, workoutID uint64, actorIRI, activityID string) error {
	if workoutID == 0 || strings.TrimSpace(actorIRI) == "" {
		return errors.New("workout id and actor iri are required")
	}

	profileURL := strings.TrimSpace(actorIRI)
	profile, err := r.profileRepo.UpsertRemote(ctx, &model.Profile{URL: &profileURL})
	if err != nil {
		return err
	}

	return r.LikeByProfileWithActivity(ctx, workoutID, profile.ID, activityID)
}

func (r *workoutLikeRepository) UnlikeByActorIRI(ctx context.Context, workoutID uint64, actorIRI string) error {
	if workoutID == 0 || strings.TrimSpace(actorIRI) == "" {
		return nil
	}

	profile, err := r.profileRepo.GetByURL(ctx, strings.TrimSpace(actorIRI))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}

	status, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil
		}
		return mapDBError(err)
	}

	profID := uint64ToInt64(profile.ID)
	_, err = r.queries.DeleteAPStatusLike(ctx, sqlc.DeleteAPStatusLikeParams{
		StatusID:  status.ID,
		ProfileID: &profID,
	})
	return mapDBError(err)
}

func (r *workoutLikeRepository) ListByWorkoutID(ctx context.Context, workoutID uint64) ([]model.APStatusLike, error) {
	if workoutID == 0 {
		return []model.APStatusLike{}, nil
	}

	rows, err := r.queries.ListWorkoutLikesByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.APStatusLike, 0, len(rows))
	for _, row := range rows {
		like := model.APStatusLike{
			Model: model.Model{
				ID:        int64ToUint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			StatusID:   int64ToUint64(row.StatusID),
			ProfileID:  int64PtrToUint64Ptr(row.ProfileID),
			ActivityID: derefString(row.ActivityID),
		}
		if like.ProfileID != nil {
			if p, pErr := r.profileRepo.GetByID(ctx, *like.ProfileID); pErr == nil {
				like.Profile = p
			}
		}
		out = append(out, like)
	}
	return out, nil
}

func (r *workoutLikeRepository) CountMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64) (map[uint64]int64, error) {
	out := make(map[uint64]int64, len(workoutIDs))
	if len(workoutIDs) == 0 {
		return out, nil
	}

	rows, err := r.queries.CountWorkoutLikesMap(ctx, uint64SliceToInt64(workoutIDs))
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, row := range rows {
		out[int64ToUint64(row.WorkoutID)] = row.LikeCount
	}
	return out, nil
}

func (r *workoutLikeRepository) LikedMapByProfile(ctx context.Context, workoutIDs []uint64, profileID uint64) (map[uint64]bool, error) {
	out := make(map[uint64]bool, len(workoutIDs))
	if len(workoutIDs) == 0 || profileID == 0 {
		return out, nil
	}

	profID := uint64ToInt64(profileID)
	ids, err := r.queries.LikedWorkoutMapByProfile(ctx, sqlc.LikedWorkoutMapByProfileParams{
		WorkoutIds: uint64SliceToInt64(workoutIDs),
		ProfileID:  &profID,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, id := range ids {
		out[int64ToUint64(id)] = true
	}
	return out, nil
}

func (r *workoutLikeRepository) RecentLikesMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64, limit int) (map[uint64][]model.APStatusLike, error) {
	out := make(map[uint64][]model.APStatusLike, len(workoutIDs))
	if len(workoutIDs) == 0 || limit <= 0 {
		return out, nil
	}

	rows, err := r.queries.ListRecentWorkoutLikesByWorkoutIDs(ctx, sqlc.ListRecentWorkoutLikesByWorkoutIDsParams{
		WorkoutIds:      uint64SliceToInt64(workoutIDs),
		LimitPerWorkout: int32(limit),
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	profileCache := make(map[uint64]*model.Profile)
	for _, row := range rows {
		wid := int64ToUint64(row.WorkoutID)
		like := model.APStatusLike{
			Model: model.Model{
				ID:        int64ToUint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			StatusID:   int64ToUint64(row.StatusID),
			ProfileID:  int64PtrToUint64Ptr(row.ProfileID),
			ActivityID: derefString(row.ActivityID),
		}
		if like.ProfileID != nil {
			pid := *like.ProfileID
			if cached, ok := profileCache[pid]; ok {
				like.Profile = cached
			} else if p, pErr := r.profileRepo.GetByID(ctx, pid); pErr == nil {
				profileCache[pid] = p
				like.Profile = p
			}
		}
		out[wid] = append(out[wid], like)
	}
	return out, nil
}

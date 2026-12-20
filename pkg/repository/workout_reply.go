package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/templatehelpers"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
)

type WorkoutReply interface {
	ReplyByActorIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error
	UpdateReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error
	CreateLocalReply(ctx context.Context, workoutID, profileID uint64, content string) (*model.APStatus, error)
	GetByID(ctx context.Context, replyID uint64) (*model.APStatus, error)
	UpdateReplyByID(ctx context.Context, replyID, profileID uint64, content string) (*model.APStatus, error)
	SoftDeleteReplyByID(ctx context.Context, replyID uint64) error
	DeleteReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI string) error
	ResolveWorkoutIDByObjectIRI(ctx context.Context, objectIRI string) (uint64, error)
	CountMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64) (map[uint64]int64, error)
	CountByWorkoutID(ctx context.Context, workoutID uint64) (int64, error)
	ListByWorkoutID(ctx context.Context, workoutID uint64, limit int, offset int) ([]model.APStatus, error)
}

type workoutReplyRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewWorkoutReply(injector do.Injector) (WorkoutReply, error) {
	return &workoutReplyRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *workoutReplyRepository) ReplyByActorIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error {
	if workoutID == 0 || objectIRI == "" || actorIRI == "" || content == "" {
		return ErrInvalidInput
	}

	content = templatehelpers.SanitizeReplyHTML(content)
	parent, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return mapDBError(err)
	}

	profileURL := strings.TrimSpace(actorIRI)
	profile, err := r.profileRepo.UpsertRemote(ctx, &model.Profile{
		DisplayName: strings.TrimSpace(actorName),
		URL:         &profileURL,
	})
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	profID := uint64ToInt64(profile.ID)
	_, err = r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:         &now,
		UpdatedAt:         &now,
		PublicUuid:        uuid.New(),
		ProfileID:         &profID,
		WorkoutID:         parent.WorkoutID,
		ApStatusWorkoutID: parent.ApStatusWorkoutID,
		StatusType:        model.APStatusTypeReply,
		Origin:            "remote",
		ActivityID:        objectIRI,
		ObjectID:          objectIRI,
		InReplyToObjectID: &parent.ObjectID,
		Activity:          json.RawMessage(`{}`),
		Content:           &content,
		PublishedAt:       &now,
	})
	if errors.Is(mapDBError(err), ErrConflict) {
		return nil
	}
	return mapDBError(err)
}

func (r *workoutReplyRepository) UpdateReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error {
	if workoutID == 0 || objectIRI == "" || actorIRI == "" || content == "" {
		return ErrInvalidInput
	}

	content = templatehelpers.SanitizeReplyHTML(content)
	if _, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID)); err != nil {
		return mapDBError(err)
	}

	profileURL := strings.TrimSpace(actorIRI)
	prof, err := r.profileRepo.UpsertRemote(ctx, &model.Profile{
		DisplayName: strings.TrimSpace(actorName),
		URL:         &profileURL,
	})
	if err != nil {
		return err
	}

	profID := uint64ToInt64(prof.ID)
	rows, err := r.queries.UpdateReplyContentByObjectID(ctx, sqlc.UpdateReplyContentByObjectIDParams{
		ObjectID:  objectIRI,
		Content:   &content,
		UpdatedAt: ptrTime(time.Now().UTC()),
		ProfileID: &profID,
	})
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *workoutReplyRepository) CreateLocalReply(ctx context.Context, workoutID, profileID uint64, content string) (*model.APStatus, error) {
	if workoutID == 0 || profileID == 0 || strings.TrimSpace(content) == "" {
		return nil, ErrInvalidInput
	}

	parent, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return nil, mapDBError(err)
	}

	sanitized := templatehelpers.SanitizeReplyHTML(content)
	now := time.Now().UTC()
	id := uuid.New()
	objectID := "local-reply:" + id.String()
	profID := uint64ToInt64(profileID)
	row, err := r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:         &now,
		UpdatedAt:         &now,
		PublicUuid:        id,
		ProfileID:         &profID,
		WorkoutID:         parent.WorkoutID,
		ApStatusWorkoutID: parent.ApStatusWorkoutID,
		StatusType:        model.APStatusTypeReply,
		Origin:            "local",
		ActivityID:        objectID,
		ObjectID:          objectID,
		InReplyToObjectID: &parent.ObjectID,
		Activity:          json.RawMessage(`{}`),
		Content:           &sanitized,
		PublishedAt:       &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	status := mapAPStatusFromSQLC(row)
	if p, pErr := r.profileRepo.GetByID(ctx, profileID); pErr == nil {
		status.Profile = p
	}
	return &status, nil
}

func (r *workoutReplyRepository) GetByID(ctx context.Context, replyID uint64) (*model.APStatus, error) {
	if replyID == 0 {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetAPStatusByID(ctx, uint64ToInt64(replyID))
	if err != nil {
		return nil, mapDBError(err)
	}
	if row.DeletedAt != nil || row.StatusType != model.APStatusTypeReply {
		return nil, ErrNotFound
	}
	s := mapAPStatusFromSQLC(row)
	if s.ProfileID != nil {
		if p, pErr := r.profileRepo.GetByID(ctx, *s.ProfileID); pErr == nil {
			s.Profile = p
		}
	}
	return &s, nil
}

func (r *workoutReplyRepository) UpdateReplyByID(ctx context.Context, replyID, profileID uint64, content string) (*model.APStatus, error) {
	existing, err := r.GetByID(ctx, replyID)
	if err != nil {
		return nil, err
	}
	if existing.ProfileID == nil || *existing.ProfileID != profileID {
		return nil, ErrNotFound
	}
	sanitized := templatehelpers.SanitizeReplyHTML(content)
	now := time.Now().UTC()
	profID := uint64ToInt64(profileID)
	rows, err := r.queries.UpdateReplyContentByObjectID(ctx, sqlc.UpdateReplyContentByObjectIDParams{
		ObjectID:  existing.ObjectID,
		Content:   &sanitized,
		UpdatedAt: &now,
		ProfileID: &profID,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	if rows == 0 {
		return nil, ErrNotFound
	}
	return r.GetByID(ctx, replyID)
}

func (r *workoutReplyRepository) SoftDeleteReplyByID(ctx context.Context, replyID uint64) error {
	if replyID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	return mapDBError(r.queries.SoftDeleteAPStatusByID(ctx, sqlc.SoftDeleteAPStatusByIDParams{
		ID:        uint64ToInt64(replyID),
		DeletedAt: &now,
	}))
}

func (r *workoutReplyRepository) DeleteReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI string) error {
	if workoutID == 0 || objectIRI == "" {
		return nil
	}
	_, err := r.queries.DeleteAPStatusByObjectID(ctx, objectIRI)
	return mapDBError(err)
}

func (r *workoutReplyRepository) ResolveWorkoutIDByObjectIRI(ctx context.Context, objectIRI string) (uint64, error) {
	wid, err := r.queries.ResolveWorkoutIDFromReplyObjectID(ctx, objectIRI)
	if err != nil {
		return 0, mapDBError(err)
	}
	return int64ToUint64(wid), nil
}

func (r *workoutReplyRepository) CountMapByWorkoutIDs(ctx context.Context, workoutIDs []uint64) (map[uint64]int64, error) {
	out := make(map[uint64]int64, len(workoutIDs))
	if len(workoutIDs) == 0 {
		return out, nil
	}
	rows, err := r.queries.CountRepliesMapByWorkoutIDs(ctx, uint64SliceToInt64(workoutIDs))
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, row := range rows {
		out[int64ToUint64(row.WorkoutID)] = row.ReplyCount
	}
	return out, nil
}

func (r *workoutReplyRepository) CountByWorkoutID(ctx context.Context, workoutID uint64) (int64, error) {
	if workoutID == 0 {
		return 0, nil
	}
	count, err := r.queries.CountRepliesByWorkoutID(ctx, uint64ToInt64(workoutID))
	return count, mapDBError(err)
}

func (r *workoutReplyRepository) ListByWorkoutID(ctx context.Context, workoutID uint64, limit int, offset int) ([]model.APStatus, error) {
	if workoutID == 0 {
		return []model.APStatus{}, nil
	}
	rows, err := r.queries.ListRepliesByWorkoutID(ctx, sqlc.ListRepliesByWorkoutIDParams{
		WorkoutID: uint64ToInt64(workoutID),
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	profileCache := make(map[uint64]*model.Profile)
	out := make([]model.APStatus, 0, len(rows))
	for _, row := range rows {
		s := mapAPStatusFromSQLC(row)
		if s.ProfileID != nil {
			pid := *s.ProfileID
			if cached, ok := profileCache[pid]; ok {
				s.Profile = cached
			} else if p, pErr := r.profileRepo.GetByID(ctx, pid); pErr == nil {
				profileCache[pid] = p
				s.Profile = p
			}
		}
		out = append(out, s)
	}
	return out, nil
}

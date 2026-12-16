package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
)

type APOutbox interface {
	CreateWorkout(ctx context.Context, outboxWorkout *model.APStatusWorkout) error
	UpdateWorkoutContent(ctx context.Context, id uint64, filename string, content []byte, contentType string) error
	CreateEntry(ctx context.Context, entry *model.APStatus) error
	UpdateEntryActivity(ctx context.Context, id uint64, activityJSON, payloadJSON []byte) error
	PublishReply(ctx context.Context, id, profileID uint64, activityID, objectID string, activityJSON, payloadJSON []byte, publishedAt time.Time) error
	CountEntriesByUser(ctx context.Context, actor *aputil.RequestActor, userID uint64) (int64, error)
	GetEntriesByUser(ctx context.Context, actor *aputil.RequestActor, userID uint64, limit int, offset int) ([]model.APStatus, error)
	GetEntryByUUIDAndUser(ctx context.Context, actor *aputil.RequestActor, userID uint64, outboxID uuid.UUID) (*model.APStatus, error)
	GetEntryForWorkout(ctx context.Context, userID uint64, workoutID uint64) (*model.APStatus, error)
	ResolveWorkoutIDByObjectOrActivityID(ctx context.Context, userID uint64, objectOrActivityID string) (uint64, error)
	DeleteEntryForWorkout(ctx context.Context, userID uint64, workoutID uint64) error
	PublishedMap(ctx context.Context, userID uint64, workoutIDs []uint64) (map[uint64]bool, error)
}

type apOutboxRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewAPOutbox(injector do.Injector) (APOutbox, error) {
	return &apOutboxRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *apOutboxRepository) CreateWorkout(ctx context.Context, outboxWorkout *model.APStatusWorkout) error {
	if outboxWorkout == nil || outboxWorkout.ProfileID == nil || *outboxWorkout.ProfileID == 0 || outboxWorkout.WorkoutID == 0 || len(outboxWorkout.FitContent) == 0 {
		return ErrInvalidInput
	}
	outboxWorkout.PrepareForCreate()
	now := time.Now().UTC()
	profID := uint64ToInt64(*outboxWorkout.ProfileID)
	row, err := r.queries.CreateAPStatusWorkout(ctx, sqlc.CreateAPStatusWorkoutParams{
		CreatedAt:      &now,
		UpdatedAt:      &now,
		ProfileID:      &profID,
		WorkoutID:      uint64ToInt64(outboxWorkout.WorkoutID),
		FitFilename:    outboxWorkout.FitFilename,
		FitContent:     outboxWorkout.FitContent,
		FitChecksum:    outboxWorkout.FitChecksum,
		FitContentType: outboxWorkout.FitContentType,
	})
	if err != nil {
		return mapDBError(err)
	}
	outboxWorkout.ID = int64ToUint64(row.ID)
	outboxWorkout.CreatedAt = derefTime(row.CreatedAt)
	outboxWorkout.UpdatedAt = derefTime(row.UpdatedAt)
	return nil
}

func (r *apOutboxRepository) UpdateWorkoutContent(ctx context.Context, id uint64, filename string, content []byte, contentType string) error {
	tmp := &model.APStatusWorkout{FitFilename: filename, FitContent: content, FitContentType: contentType}
	tmp.PrepareForCreate()
	now := time.Now().UTC()
	_, err := r.queries.UpdateAPStatusWorkoutContent(ctx, sqlc.UpdateAPStatusWorkoutContentParams{
		ID:             uint64ToInt64(id),
		UpdatedAt:      &now,
		FitFilename:    tmp.FitFilename,
		FitContent:     tmp.FitContent,
		FitChecksum:    tmp.FitChecksum,
		FitContentType: tmp.FitContentType,
	})
	return mapDBError(err)
}

func (r *apOutboxRepository) CreateEntry(ctx context.Context, entry *model.APStatus) error {
	if entry == nil || entry.ActivityID == "" || entry.ObjectID == "" {
		return ErrInvalidInput
	}
	entry.PrepareForCreate()
	now := time.Now().UTC()
	if len(entry.Activity) == 0 {
		entry.Activity = json.RawMessage(`{}`)
	}
	var contentPtr *string
	if entry.Content != "" {
		c := entry.Content
		contentPtr = &c
	}
	row, err := r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:         &now,
		UpdatedAt:         &now,
		PublicUuid:        entry.PublicUUID,
		ProfileID:         uint64PtrToInt64Ptr(entry.ProfileID),
		ApStatusWorkoutID: uint64PtrToInt64Ptr(entry.APStatusWorkoutID),
		RouteSegmentID:    uint64PtrToInt64Ptr(entry.RouteSegmentID),
		StatusType:        entry.StatusType,
		Origin:            entry.Origin,
		ActivityID:        entry.ActivityID,
		ObjectID:          entry.ObjectID,
		InReplyToObjectID: entry.InReplyToObjectID,
		Activity:          entry.Activity,
		Payload:           entry.Payload,
		Content:           contentPtr,
		Summary:           entry.Summary,
		To:                entry.To,
		Cc:                entry.CC,
		Bcc:               entry.BCC,
		PublishedAt:       entry.PublishedAt,
	})
	if err != nil {
		return mapDBError(err)
	}
	*entry = mapAPStatusFromSQLC(row)
	return nil
}

func (r *apOutboxRepository) UpdateEntryActivity(ctx context.Context, id uint64, activityJSON, payloadJSON []byte) error {
	now := time.Now().UTC()
	return mapDBError(r.queries.UpdateAPStatusActivityJSON(ctx, sqlc.UpdateAPStatusActivityJSONParams{
		ID:        uint64ToInt64(id),
		Activity:  json.RawMessage(activityJSON),
		Payload:   json.RawMessage(payloadJSON),
		UpdatedAt: &now,
	}))
}

func (r *apOutboxRepository) PublishReply(ctx context.Context, id, profileID uint64, activityID, objectID string, activityJSON, payloadJSON []byte, publishedAt time.Time) error {
	profID := uint64ToInt64(profileID)
	return mapDBError(r.queries.PublishAPStatusReply(ctx, sqlc.PublishAPStatusReplyParams{
		ID:          uint64ToInt64(id),
		ActivityID:  activityID,
		ObjectID:    objectID,
		Activity:    json.RawMessage(activityJSON),
		Payload:     json.RawMessage(payloadJSON),
		PublishedAt: &publishedAt,
		ProfileID:   &profID,
	}))
}

func (r *apOutboxRepository) resolveViewerContext(ctx context.Context, actor *aputil.RequestActor, ownerProfile *model.Profile) (int64, *string, *string) {
	var viewerProfileID int64
	var viewerActorURL *string
	var ownerFollowersURL *string
	if ownerProfile != nil && ownerProfile.URL != nil && strings.TrimSpace(*ownerProfile.URL) != "" {
		f := strings.TrimRight(strings.TrimSpace(*ownerProfile.URL), "/") + "/followers"
		ownerFollowersURL = &f
	}
	if actor != nil {
		iri := strings.TrimSpace(actor.ID.String())
		if iri != "" {
			viewerActorURL = &iri
			if p, err := r.profileRepo.GetByURL(ctx, iri); err == nil {
				viewerProfileID = uint64ToInt64(p.ID)
			}
		}
	}
	return viewerProfileID, viewerActorURL, ownerFollowersURL
}

func (r *apOutboxRepository) CountEntriesByUser(ctx context.Context, actor *aputil.RequestActor, userID uint64) (int64, error) {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return 0, err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	viewerID, viewerURL, followersURL := r.resolveViewerContext(ctx, actor, owner)
	count, err := r.queries.CountOutboxEntriesByProfile(ctx, sqlc.CountOutboxEntriesByProfileParams{
		OwnerProfileID:    &ownerProfID,
		ViewerProfileID:   viewerID,
		ViewerActorUrl:    viewerURL,
		OwnerFollowersUrl: followersURL,
	})
	return count, mapDBError(err)
}

func (r *apOutboxRepository) GetEntriesByUser(ctx context.Context, actor *aputil.RequestActor, userID uint64, limit int, offset int) ([]model.APStatus, error) {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	viewerID, viewerURL, followersURL := r.resolveViewerContext(ctx, actor, owner)
	rows, err := r.queries.ListOutboxEntriesByProfile(ctx, sqlc.ListOutboxEntriesByProfileParams{
		OwnerProfileID:    &ownerProfID,
		ViewerProfileID:   viewerID,
		ViewerActorUrl:    viewerURL,
		OwnerFollowersUrl: followersURL,
		LimitRows:         int32(limit),
		OffsetRows:        int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.APStatus, 0, len(rows))
	for _, row := range rows {
		s := mapAPStatusFromSQLC(row)
		r.hydrateAPStatusWorkout(ctx, &s)
		out = append(out, s)
	}
	return out, nil
}

func (r *apOutboxRepository) GetEntryByUUIDAndUser(ctx context.Context, _ *aputil.RequestActor, userID uint64, outboxID uuid.UUID) (*model.APStatus, error) {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	row, err := r.queries.GetOutboxEntryByUUIDAndProfile(ctx, sqlc.GetOutboxEntryByUUIDAndProfileParams{
		PublicUuid: outboxID,
		ProfileID:  &ownerProfID,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	s := mapAPStatusFromSQLC(row)
	r.hydrateAPStatusWorkout(ctx, &s)
	return &s, nil
}

func (r *apOutboxRepository) GetEntryForWorkout(ctx context.Context, _ uint64, workoutID uint64) (*model.APStatus, error) {
	row, err := r.queries.GetOutboxEntryForWorkout(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return nil, mapDBError(err)
	}
	s := mapAPStatusFromSQLC(row)
	r.hydrateAPStatusWorkout(ctx, &s)
	return &s, nil
}

func (r *apOutboxRepository) ResolveWorkoutIDByObjectOrActivityID(ctx context.Context, _ uint64, objectOrActivityID string) (uint64, error) {
	wid, err := r.queries.ResolveWorkoutIDByObjectOrActivityID(ctx, objectOrActivityID)
	if err != nil {
		return 0, mapDBError(err)
	}
	return int64ToUint64(wid), nil
}

func (r *apOutboxRepository) DeleteEntryForWorkout(ctx context.Context, userID uint64, workoutID uint64) error {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	rows, err := r.queries.DeleteAPStatusWorkoutByProfileAndWorkout(ctx, sqlc.DeleteAPStatusWorkoutByProfileAndWorkoutParams{
		ProfileID: &ownerProfID,
		WorkoutID: uint64ToInt64(workoutID),
	})
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *apOutboxRepository) PublishedMap(ctx context.Context, userID uint64, workoutIDs []uint64) (map[uint64]bool, error) {
	out := make(map[uint64]bool, len(workoutIDs))
	if len(workoutIDs) == 0 || userID == 0 {
		return out, nil
	}
	uid := uint64ToInt64(userID)
	ids, err := r.queries.GetPublishedWorkoutsMap(ctx, sqlc.GetPublishedWorkoutsMapParams{
		UserID:  &uid,
		Column2: uint64SliceToInt64(workoutIDs),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	for _, id := range ids {
		out[int64ToUint64(id)] = true
	}
	return out, nil
}

func (r *apOutboxRepository) hydrateAPStatusWorkout(ctx context.Context, s *model.APStatus) {
	if s == nil || s.APStatusWorkoutID == nil {
		return
	}
	row, err := r.queries.GetAPStatusWorkoutByID(ctx, uint64ToInt64(*s.APStatusWorkoutID))
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return
		}
		return
	}
	s.APStatusWorkout = &model.APStatusWorkout{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		ProfileID:      int64PtrToUint64Ptr(row.ProfileID),
		WorkoutID:      int64ToUint64(row.WorkoutID),
		FitFilename:    row.FitFilename,
		FitContent:     row.FitContent,
		FitChecksum:    row.FitChecksum,
		FitContentType: row.FitContentType,
	}
}

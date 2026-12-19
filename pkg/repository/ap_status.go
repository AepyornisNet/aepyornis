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

type APStatus interface {
	ResolveWorkoutIDByObjectOrActivityID(ctx context.Context, userID uint64, objectOrActivityID string) (uint64, error)
	ResolveWorkoutIDByObjectIRI(ctx context.Context, objectIRI string) (uint64, error)
	ReplyByActorIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error
	UpdateReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error
	DeleteReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI string) error
	UpsertRemoteWorkoutStatus(ctx context.Context, actorIRI, actorName, activityID, objectID, content string, activityJSON, payloadJSON []byte) error
}

type apStatusRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewAPStatus(injector do.Injector) (APStatus, error) {
	return &apStatusRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *apStatusRepository) ResolveWorkoutIDByObjectOrActivityID(ctx context.Context, _ uint64, objectOrActivityID string) (uint64, error) {
	wid, err := r.queries.ResolveWorkoutIDByObjectOrActivityID(ctx, objectOrActivityID)
	if err != nil {
		return 0, mapDBError(err)
	}
	return int64ToUint64(wid), nil
}

func (r *apStatusRepository) ResolveWorkoutIDByObjectIRI(ctx context.Context, objectIRI string) (uint64, error) {
	wid, err := r.queries.ResolveWorkoutIDFromReplyObjectID(ctx, objectIRI)
	if err != nil {
		return 0, mapDBError(err)
	}
	return int64ToUint64(wid), nil
}

func (r *apStatusRepository) ReplyByActorIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error {
	if workoutID == 0 || objectIRI == "" || actorIRI == "" || content == "" {
		return ErrInvalidInput
	}

	sanitized := templatehelpers.SanitizeReplyHTML(content)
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
		Content:           &sanitized,
		PublishedAt:       &now,
	})
	if errors.Is(mapDBError(err), ErrConflict) {
		return nil
	}
	return mapDBError(err)
}

func (r *apStatusRepository) UpdateReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI, actorIRI, actorName, content string) error {
	if workoutID == 0 || objectIRI == "" || actorIRI == "" || content == "" {
		return ErrInvalidInput
	}

	sanitized := templatehelpers.SanitizeReplyHTML(content)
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
		Content:   &sanitized,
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

func (r *apStatusRepository) DeleteReplyByObjectIRI(ctx context.Context, workoutID uint64, objectIRI string) error {
	if workoutID == 0 || objectIRI == "" {
		return ErrInvalidInput
	}
	_, err := r.queries.DeleteAPStatusByObjectID(ctx, objectIRI)
	return mapDBError(err)
}

func (r *apStatusRepository) UpsertRemoteWorkoutStatus(ctx context.Context, actorIRI, actorName, activityID, objectID, content string, activityJSON, payloadJSON []byte) error {
	if actorIRI == "" || activityID == "" || objectID == "" {
		return ErrInvalidInput
	}
	if len(activityJSON) == 0 || !json.Valid(activityJSON) {
		return errors.New("activity payload is invalid")
	}
	if len(payloadJSON) > 0 && !json.Valid(payloadJSON) {
		return errors.New("object payload is invalid")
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
	sanitized := templatehelpers.SanitizeReplyHTML(content)
	_, err = r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:   &now,
		UpdatedAt:   &now,
		PublicUuid:  uuid.New(),
		ProfileID:   &profID,
		StatusType:  model.APStatusTypeWorkout,
		Origin:      "remote",
		ActivityID:  activityID,
		ObjectID:    objectID,
		Activity:    json.RawMessage(activityJSON),
		Payload:     json.RawMessage(payloadJSON),
		Content:     &sanitized,
		PublishedAt: &now,
	})
	if errors.Is(mapDBError(err), ErrConflict) {
		return nil
	}
	return mapDBError(err)
}

func mapAPStatusFromSQLC(row sqlc.ApStatus) model.APStatus {
	return model.APStatus{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		PublicUUID:          row.PublicUuid,
		ProfileID:           int64PtrToUint64Ptr(row.ProfileID),
		WorkoutID:           int64PtrToUint64Ptr(row.WorkoutID),
		APStatusWorkoutID:   int64PtrToUint64Ptr(row.ApStatusWorkoutID),
		RouteSegmentID:      int64PtrToUint64Ptr(row.RouteSegmentID),
		StatusType:          row.StatusType,
		Origin:              row.Origin,
		ActivityID:          row.ActivityID,
		ObjectID:            row.ObjectID,
		InReplyToObjectID:   row.InReplyToObjectID,
		Activity:            row.Activity,
		Payload:             row.Payload,
		Content:             derefString(row.Content),
		Summary:             row.Summary,
		To:                  row.To,
		CC:                  row.Cc,
		BCC:                 row.Bcc,
		PublishedAt:         row.PublishedAt,
		DeletedAt:           row.DeletedAt,
		RemoteAttachmentURL: row.RemoteAttachmentUrl,
	}
}

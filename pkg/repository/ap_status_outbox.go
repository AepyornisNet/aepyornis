package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
)

type APOutbox interface {
	GetByID(ctx context.Context, id uint64) (*model.APStatus, error)
	GetByObjectID(ctx context.Context, objectID string) (*model.APStatus, error)
	CreateWorkout(ctx context.Context, outboxWorkout *model.APStatusWorkout) error
	UpdateWorkoutContent(ctx context.Context, id uint64, filename string, content []byte, contentType string) error
	CreateEntry(ctx context.Context, entry *model.APStatus) error
	UpdateEntryActivity(ctx context.Context, id uint64, activityJSON, payloadJSON []byte) error
	UpdateEntryFull(ctx context.Context, entry *model.APStatus) error
	SoftDeleteEntry(ctx context.Context, id uint64) error
	SetWorkoutID(ctx context.Context, apStatusID, workoutID uint64) error
	SetRouteSegmentID(ctx context.Context, apStatusID, routeSegmentID uint64) error
	UpgradeLocalWorkoutStatus(ctx context.Context, entry *model.APStatus) error
	EnsureLocalWorkoutStatus(ctx context.Context, workoutID, ownerProfileID uint64) (*model.APStatus, error)
	PublishReply(ctx context.Context, id, profileID uint64, activityID, objectID string, activityJSON, payloadJSON []byte, publishedAt time.Time) error
	CountEntriesByUser(ctx context.Context, actorIRI string, userID uint64) (int64, error)
	GetEntriesByUser(ctx context.Context, actorIRI string, userID uint64, limit int, offset int) ([]model.APStatus, error)
	GetEntryByUUIDAndUser(ctx context.Context, actorIRI string, userID uint64, outboxID uuid.UUID) (*model.APStatus, error)
	GetEntryForWorkout(ctx context.Context, userID uint64, workoutID uint64) (*model.APStatus, error)
	ResolveWorkoutIDByObjectOrActivityID(ctx context.Context, userID uint64, objectOrActivityID string) (uint64, error)
	DeleteEntryForWorkout(ctx context.Context, userID uint64, workoutID uint64) error
	PublishedMap(ctx context.Context, userID uint64, workoutIDs []uint64) (map[uint64]bool, error)
}

type apOutboxRepository struct {
	cfg         *config.Config
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewAPOutbox(injector do.Injector) (APOutbox, error) {
	cfg, _ := do.Invoke[*config.Config](injector)
	return &apOutboxRepository{
		cfg:         cfg,
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *apOutboxRepository) GetByID(ctx context.Context, id uint64) (*model.APStatus, error) {
	row, err := r.queries.GetAPStatusByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	s := mapAPStatusFromSQLC(row)
	r.hydrateAPStatusWorkout(ctx, &s)
	return &s, nil
}

func (r *apOutboxRepository) GetByObjectID(ctx context.Context, objectID string) (*model.APStatus, error) {
	row, err := r.queries.GetAPStatusByObjectID(ctx, strings.TrimSpace(objectID))
	if err != nil {
		return nil, mapDBError(err)
	}
	if row.DeletedAt != nil {
		return nil, ErrNotFound
	}
	s := mapAPStatusFromSQLC(row)
	r.hydrateAPStatusWorkout(ctx, &s)
	return &s, nil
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
		CreatedAt:           &now,
		UpdatedAt:           &now,
		PublicUuid:          entry.PublicUUID,
		ProfileID:           uint64PtrToInt64Ptr(entry.ProfileID),
		WorkoutID:           uint64PtrToInt64Ptr(entry.WorkoutID),
		ApStatusWorkoutID:   uint64PtrToInt64Ptr(entry.APStatusWorkoutID),
		RouteSegmentID:      uint64PtrToInt64Ptr(entry.RouteSegmentID),
		StatusType:          entry.StatusType,
		Origin:              entry.Origin,
		ActivityID:          entry.ActivityID,
		ObjectID:            entry.ObjectID,
		InReplyToObjectID:   entry.InReplyToObjectID,
		Activity:            entry.Activity,
		Payload:             entry.Payload,
		Content:             contentPtr,
		Summary:             entry.Summary,
		To:                  entry.To,
		Cc:                  entry.CC,
		Bcc:                 entry.BCC,
		PublishedAt:         entry.PublishedAt,
		RemoteAttachmentUrl: entry.RemoteAttachmentURL,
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
		PublicUuid:  uuid.New(),
		ActivityID:  activityID,
		ObjectID:    objectID,
		Activity:    json.RawMessage(activityJSON),
		Payload:     json.RawMessage(payloadJSON),
		PublishedAt: &publishedAt,
		ProfileID:   &profID,
	}))
}

func (r *apOutboxRepository) UpdateEntryFull(ctx context.Context, entry *model.APStatus) error {
	if entry == nil || entry.ID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	var contentPtr *string
	if entry.Content != "" {
		c := entry.Content
		contentPtr = &c
	}
	return mapDBError(r.queries.UpdateAPStatusFull(ctx, sqlc.UpdateAPStatusFullParams{
		ID:        uint64ToInt64(entry.ID),
		Activity:  entry.Activity,
		Payload:   entry.Payload,
		Content:   contentPtr,
		Summary:   entry.Summary,
		To:        entry.To,
		Cc:        entry.CC,
		UpdatedAt: &now,
	}))
}

func (r *apOutboxRepository) SoftDeleteEntry(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	return mapDBError(r.queries.SoftDeleteAPStatusByID(ctx, sqlc.SoftDeleteAPStatusByIDParams{
		ID:        uint64ToInt64(id),
		DeletedAt: &now,
	}))
}

func (r *apOutboxRepository) SetWorkoutID(ctx context.Context, apStatusID, workoutID uint64) error {
	if apStatusID == 0 || workoutID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	wid := uint64ToInt64(workoutID)
	return mapDBError(r.queries.UpdateAPStatusWorkoutLink(ctx, sqlc.UpdateAPStatusWorkoutLinkParams{
		ID:        uint64ToInt64(apStatusID),
		WorkoutID: &wid,
		UpdatedAt: &now,
	}))
}

func (r *apOutboxRepository) SetRouteSegmentID(ctx context.Context, apStatusID, routeSegmentID uint64) error {
	if apStatusID == 0 || routeSegmentID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	rsID := uint64ToInt64(routeSegmentID)
	return mapDBError(r.queries.UpdateAPStatusRouteSegmentLink(ctx, sqlc.UpdateAPStatusRouteSegmentLinkParams{
		ID:             uint64ToInt64(apStatusID),
		RouteSegmentID: &rsID,
		UpdatedAt:      &now,
	}))
}

func (r *apOutboxRepository) UpgradeLocalWorkoutStatus(ctx context.Context, entry *model.APStatus) error {
	if entry == nil || entry.ID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	var contentPtr *string
	if entry.Content != "" {
		c := entry.Content
		contentPtr = &c
	}
	return mapDBError(r.queries.UpgradeLocalWorkoutStatus(ctx, sqlc.UpgradeLocalWorkoutStatusParams{
		ID:                uint64ToInt64(entry.ID),
		PublicUuid:        entry.PublicUUID,
		ApStatusWorkoutID: uint64PtrToInt64Ptr(entry.APStatusWorkoutID),
		ActivityID:        entry.ActivityID,
		ObjectID:          entry.ObjectID,
		Activity:          entry.Activity,
		Payload:           entry.Payload,
		Content:           contentPtr,
		To:                entry.To,
		Cc:                entry.CC,
		PublishedAt:       &now,
	}))
}

func (r *apOutboxRepository) EnsureLocalWorkoutStatus(ctx context.Context, workoutID, ownerProfileID uint64) (*model.APStatus, error) {
	if workoutID == 0 {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetAPStatusByWorkoutID(ctx, uint64ToInt64(workoutID))
	if err == nil {
		s := mapAPStatusFromSQLC(row)
		return &s, nil
	}
	if !errors.Is(mapDBError(err), ErrNotFound) {
		return nil, mapDBError(err)
	}
	if ownerProfileID == 0 {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	id := uuid.New()
	localIRI := "local-workout:" + id.String()
	wid := uint64ToInt64(workoutID)
	pid := uint64ToInt64(ownerProfileID)
	created, err := r.queries.CreateAPStatus(ctx, sqlc.CreateAPStatusParams{
		CreatedAt:   &now,
		UpdatedAt:   &now,
		PublicUuid:  id,
		ProfileID:   &pid,
		WorkoutID:   &wid,
		StatusType:  model.APStatusTypeWorkout,
		Origin:      "local",
		ActivityID:  localIRI,
		ObjectID:    localIRI,
		Activity:    json.RawMessage(`{}`),
		PublishedAt: &now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	s := mapAPStatusFromSQLC(created)
	return &s, nil
}

func (r *apOutboxRepository) resolveViewerContext(ctx context.Context, actorIRI string, ownerProfile *model.Profile) (int64, *string, *string) {
	var viewerProfileID int64
	var viewerActorURL *string
	var ownerFollowersURL *string
	if ownerProfile != nil {
		if ownerProfile.URL != nil && strings.TrimSpace(*ownerProfile.URL) != "" {
			f := strings.TrimRight(strings.TrimSpace(*ownerProfile.URL), "/") + "/followers"
			ownerFollowersURL = &f
		} else if ownerProfile.Username != "" && r.cfg != nil && strings.TrimSpace(r.cfg.Host) != "" {
			host := strings.TrimRight(strings.TrimSpace(r.cfg.Host), "/")
			if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
				host = "https://" + host
			}
			if wr := strings.Trim(strings.TrimSpace(r.cfg.WebRoot), "/"); wr != "" {
				host += "/" + wr
			}
			f := host + "/ap/users/" + strings.TrimSpace(ownerProfile.Username) + "/followers"
			ownerFollowersURL = &f
		}
	}
	iri := strings.TrimSpace(actorIRI)
	if iri != "" {
		viewerActorURL = &iri
		if p, err := r.profileRepo.GetByURL(ctx, iri); err == nil {
			viewerProfileID = uint64ToInt64(p.ID)
		}
	}
	return viewerProfileID, viewerActorURL, ownerFollowersURL
}

func (r *apOutboxRepository) CountEntriesByUser(ctx context.Context, actorIRI string, userID uint64) (int64, error) {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return 0, err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	viewerID, viewerURL, followersURL := r.resolveViewerContext(ctx, actorIRI, owner)
	count, err := r.queries.CountOutboxEntriesByProfile(ctx, sqlc.CountOutboxEntriesByProfileParams{
		OwnerProfileID:    &ownerProfID,
		ViewerProfileID:   viewerID,
		ViewerActorUrl:    viewerURL,
		OwnerFollowersUrl: followersURL,
	})
	return count, mapDBError(err)
}

func (r *apOutboxRepository) GetEntriesByUser(ctx context.Context, actorIRI string, userID uint64, limit int, offset int) ([]model.APStatus, error) {
	owner, err := r.profileRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ownerProfID := uint64ToInt64(owner.ID)
	viewerID, viewerURL, followersURL := r.resolveViewerContext(ctx, actorIRI, owner)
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

func (r *apOutboxRepository) GetEntryByUUIDAndUser(ctx context.Context, _ string, userID uint64, outboxID uuid.UUID) (*model.APStatus, error) {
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

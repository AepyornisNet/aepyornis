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

type APPendingDelivery struct {
	model.APStatusDelivery
	SenderProfileID uint64
	Activity        []byte
}

type APStatusDelivery interface {
	RecordDelivery(ctx context.Context, outboxEntryID uint64, actorIRI string) error
	ListPendingDeliveriesForEntry(ctx context.Context, entryID uint64) ([]model.APPendingStatusDelivery, error)

	EnqueueDeliveryTargets(ctx context.Context, apStatusID uint64, ownerProfileID uint64) (int, error)
	EnqueueSingleTarget(ctx context.Context, apStatusID uint64, profileID *uint64, targetInboxURL, targetDomain string) (*model.APStatusDelivery, error)
	MarkDelivered(ctx context.Context, deliveryID uint64, httpStatus int, deliveredAt time.Time) error
	MarkFailed(ctx context.Context, deliveryID uint64, status string, httpStatus *int, errMsg string, attemptedAt time.Time, nextRetryAt *time.Time) error
	ListPendingDue(ctx context.Context, now time.Time, limit int) ([]APPendingDelivery, error)
	ListAdmin(ctx context.Context, status, targetDomain string, limit, offset int) ([]model.APStatusDelivery, int64, error)
	GetByID(ctx context.Context, id uint64) (*model.APStatusDelivery, error)
	RetryByID(ctx context.Context, id uint64) error
	RetryAllFailed(ctx context.Context) (int64, error)
	PurgeDeadLetter(ctx context.Context) (int64, error)
}

type apOutboxDeliveryRepository struct {
	queries     *sqlc.Queries
	profileRepo Profile
}

func NewAPStatusDelivery(injector do.Injector) (APStatusDelivery, error) {
	return &apOutboxDeliveryRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *apOutboxDeliveryRepository) RecordDelivery(ctx context.Context, outboxEntryID uint64, actorIRI string) error {
	if outboxEntryID == 0 {
		return errors.New("outbox entry id is required")
	}
	if actorIRI == "" {
		return errors.New("actor IRI is required")
	}

	profileURL := strings.TrimSpace(actorIRI)
	profile, err := r.profileRepo.UpsertRemote(ctx, &model.Profile{URL: &profileURL})
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	profID := uint64ToInt64(profile.ID)
	targetInbox := derefString(profile.SharedInboxURL)
	if targetInbox == "" {
		targetInbox = derefString(profile.InboxURL)
	}
	dom := derefString(profile.Domain)
	return mapDBError(r.queries.InsertAPStatusDelivery(ctx, sqlc.InsertAPStatusDeliveryParams{
		CreatedAt:    &now,
		UpdatedAt:    &now,
		ApStatusID:   uint64ToInt64(outboxEntryID),
		ProfileID:    &profID,
		Column3:      targetInbox,
		TargetDomain: &dom,
		DeliveredAt:  &now,
	}))
}

func (r *apOutboxDeliveryRepository) ListPendingDeliveriesForEntry(ctx context.Context, entryID uint64) ([]model.APPendingStatusDelivery, error) {
	rows, err := r.queries.ListPendingDeliveriesForEntry(ctx, uint64ToInt64(entryID))
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.APPendingStatusDelivery, 0, len(rows))
	for _, row := range rows {
		out = append(out, model.APPendingStatusDelivery{
			EntryID:    int64ToUint64(row.EntryID),
			UserID:     int64ToUint64(row.UserID),
			Activity:   row.Activity,
			ActorIRI:   row.ActorIri,
			ActorInbox: row.ActorInbox,
		})
	}
	return out, nil
}

func (r *apOutboxDeliveryRepository) EnqueueDeliveryTargets(ctx context.Context, apStatusID uint64, ownerProfileID uint64) (int, error) {
	if apStatusID == 0 || ownerProfileID == 0 {
		return 0, ErrInvalidInput
	}
	targets, err := r.queries.ListDeliveryTargetsForStatus(ctx, uint64ToInt64(ownerProfileID))
	if err != nil {
		return 0, mapDBError(err)
	}
	now := time.Now().UTC()
	enqueued := 0
	for _, t := range targets {
		profID := t.ProfileID
		_, err := r.queries.UpsertDeliveryTarget(ctx, sqlc.UpsertDeliveryTargetParams{
			CreatedAt:      &now,
			ApStatusID:     uint64ToInt64(apStatusID),
			ProfileID:      &profID,
			TargetInboxUrl: t.TargetInboxUrl,
			TargetDomain:   &t.TargetDomain,
		})
		if err != nil {
			mapped := mapDBError(err)
			if errors.Is(mapped, ErrNotFound) {
				continue
			}
			return enqueued, mapped
		}
		enqueued++
	}
	return enqueued, nil
}

func (r *apOutboxDeliveryRepository) EnqueueSingleTarget(ctx context.Context, apStatusID uint64, profileID *uint64, targetInboxURL, targetDomain string) (*model.APStatusDelivery, error) {
	if apStatusID == 0 || strings.TrimSpace(targetInboxURL) == "" {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	dom := strings.ToLower(strings.TrimSpace(targetDomain))
	row, err := r.queries.UpsertDeliveryTarget(ctx, sqlc.UpsertDeliveryTargetParams{
		CreatedAt:      &now,
		ApStatusID:     uint64ToInt64(apStatusID),
		ProfileID:      uint64PtrToInt64Ptr(profileID),
		TargetInboxUrl: strings.TrimSpace(targetInboxURL),
		TargetDomain:   &dom,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	res := mapDeliveryFromSQLC(row)
	return &res, nil
}

func (r *apOutboxDeliveryRepository) MarkDelivered(ctx context.Context, deliveryID uint64, httpStatus int, deliveredAt time.Time) error {
	st := int32(httpStatus)
	return mapDBError(r.queries.MarkDeliverySucceeded(ctx, sqlc.MarkDeliverySucceededParams{
		ID:          uint64ToInt64(deliveryID),
		DeliveredAt: &deliveredAt,
		HttpStatus:  &st,
	}))
}

func (r *apOutboxDeliveryRepository) MarkFailed(ctx context.Context, deliveryID uint64, status string, httpStatus *int, errMsg string, attemptedAt time.Time, nextRetryAt *time.Time) error {
	var httpSt *int32
	if httpStatus != nil {
		v := int32(*httpStatus)
		httpSt = &v
	}
	return mapDBError(r.queries.MarkDeliveryFailed(ctx, sqlc.MarkDeliveryFailedParams{
		ID:            uint64ToInt64(deliveryID),
		Status:        status,
		HttpStatus:    httpSt,
		LastError:     &errMsg,
		LastAttemptAt: &attemptedAt,
		NextRetryAt:   nextRetryAt,
	}))
}

func (r *apOutboxDeliveryRepository) ListPendingDue(ctx context.Context, now time.Time, limit int) ([]APPendingDelivery, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.queries.ListPendingDeliveriesDue(ctx, sqlc.ListPendingDeliveriesDueParams{
		NextRetryAt: &now,
		Limit:       int32(limit),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]APPendingDelivery, 0, len(rows))
	for _, row := range rows {
		var senderID uint64
		if row.SenderProfileID != nil {
			senderID = int64ToUint64(*row.SenderProfileID)
		}
		var httpSt *int
		if row.HttpStatus != nil {
			v := int(*row.HttpStatus)
			httpSt = &v
		}
		out = append(out, APPendingDelivery{
			APStatusDelivery: model.APStatusDelivery{
				Model: model.Model{
					ID:        int64ToUint64(row.ID),
					CreatedAt: derefTime(row.CreatedAt),
					UpdatedAt: derefTime(row.UpdatedAt),
				},
				APStatusID:     int64ToUint64(row.ApStatusID),
				ProfileID:      int64PtrToUint64Ptr(row.ProfileID),
				TargetInboxURL: row.TargetInboxUrl,
				TargetDomain:   derefString(row.TargetDomain),
				Status:         row.Status,
				Attempts:       int(row.Attempts),
				HTTPStatus:     httpSt,
				LastError:      row.LastError,
				LastAttemptAt:  row.LastAttemptAt,
				NextRetryAt:    row.NextRetryAt,
				DeliveredAt:    row.DeliveredAt,
			},
			SenderProfileID: senderID,
			Activity:        row.Activity,
		})
	}
	return out, nil
}

func (r *apOutboxDeliveryRepository) ListAdmin(ctx context.Context, status, targetDomain string, limit, offset int) ([]model.APStatusDelivery, int64, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var stPtr, domPtr *string
	if strings.TrimSpace(status) != "" {
		s := strings.TrimSpace(status)
		stPtr = &s
	}
	if strings.TrimSpace(targetDomain) != "" {
		d := strings.ToLower(strings.TrimSpace(targetDomain))
		domPtr = &d
	}
	total, err := r.queries.CountDeliveriesAdmin(ctx, sqlc.CountDeliveriesAdminParams{
		Status:       stPtr,
		TargetDomain: domPtr,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	rows, err := r.queries.ListDeliveriesAdmin(ctx, sqlc.ListDeliveriesAdminParams{
		Status:       stPtr,
		TargetDomain: domPtr,
		LimitRows:    int32(limit),
		OffsetRows:   int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}
	out := make([]model.APStatusDelivery, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapDeliveryFromSQLC(row))
	}
	return out, total, nil
}

func (r *apOutboxDeliveryRepository) GetByID(ctx context.Context, id uint64) (*model.APStatusDelivery, error) {
	row, err := r.queries.GetDeliveryByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	res := mapDeliveryFromSQLC(row)
	return &res, nil
}

func (r *apOutboxDeliveryRepository) RetryByID(ctx context.Context, id uint64) error {
	now := time.Now().UTC()
	return mapDBError(r.queries.ResetDeliveryForRetry(ctx, sqlc.ResetDeliveryForRetryParams{
		ID:          uint64ToInt64(id),
		NextRetryAt: &now,
	}))
}

func (r *apOutboxDeliveryRepository) RetryAllFailed(ctx context.Context) (int64, error) {
	now := time.Now().UTC()
	n, err := r.queries.ResetAllFailedDeliveries(ctx, &now)
	return n, mapDBError(err)
}

func (r *apOutboxDeliveryRepository) PurgeDeadLetter(ctx context.Context) (int64, error) {
	n, err := r.queries.DeleteDeadLetterDeliveries(ctx)
	return n, mapDBError(err)
}

func mapDeliveryFromSQLC(row sqlc.ApOutboxDelivery) model.APStatusDelivery {
	var httpSt *int
	if row.HttpStatus != nil {
		v := int(*row.HttpStatus)
		httpSt = &v
	}
	return model.APStatusDelivery{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		APStatusID:     int64ToUint64(row.ApStatusID),
		ProfileID:      int64PtrToUint64Ptr(row.ProfileID),
		TargetInboxURL: row.TargetInboxUrl,
		TargetDomain:   derefString(row.TargetDomain),
		Status:         row.Status,
		Attempts:       int(row.Attempts),
		HTTPStatus:     httpSt,
		LastError:      row.LastError,
		LastAttemptAt:  row.LastAttemptAt,
		NextRetryAt:    row.NextRetryAt,
		DeliveredAt:    row.DeliveredAt,
	}
}

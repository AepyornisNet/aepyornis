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

type APStatusDelivery interface {
	RecordDelivery(ctx context.Context, outboxEntryID uint64, actorIRI string) error
	ListPendingDeliveriesForEntry(ctx context.Context, entryID uint64) ([]model.APPendingStatusDelivery, error)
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
	return mapDBError(r.queries.InsertAPStatusDelivery(ctx, sqlc.InsertAPStatusDeliveryParams{
		CreatedAt:   &now,
		UpdatedAt:   &now,
		ApStatusID:  uint64ToInt64(outboxEntryID),
		ProfileID:   &profID,
		DeliveredAt: now,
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

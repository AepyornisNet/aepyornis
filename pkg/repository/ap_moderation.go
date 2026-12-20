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

type APModeration interface {
	ListDomainBlocks(ctx context.Context) ([]model.APDomainBlock, error)
	GetDomainBlockByDomain(ctx context.Context, domain string) (*model.APDomainBlock, error)
	GetDomainBlockByID(ctx context.Context, id uint64) (*model.APDomainBlock, error)
	UpsertDomainBlock(ctx context.Context, block *model.APDomainBlock) (*model.APDomainBlock, error)
	DeleteDomainBlock(ctx context.Context, id uint64) error
	GetEffectiveDomainPolicy(ctx context.Context, domain string, allowlistMode bool) (string, error)

	ListUserBlocks(ctx context.Context, blockerProfileID uint64, blockType string) ([]model.APUserBlock, error)
	UpsertUserBlock(ctx context.Context, blockerProfileID, blockedProfileID uint64, blockType string) (*model.APUserBlock, error)
	DeleteUserBlock(ctx context.Context, blockerProfileID, blockedProfileID uint64, blockType string) error
	IsBlockedOrMuted(ctx context.Context, blockerProfileID, targetProfileID uint64) (bool, error)

	TryRecordInboxEvent(ctx context.Context, evt model.APInboxEvent) (inserted bool, id uint64, err error)
	UpdateInboxEventStatus(ctx context.Context, id uint64, status, errMsg string) error
	ListInboxEvents(ctx context.Context, status, actorDomain string, limit, offset int) ([]model.APInboxEvent, int64, error)

	ListFederatedInstances(ctx context.Context, search string, limit, offset int) ([]model.FederatedInstanceSummary, error)
}

type apModerationRepository struct {
	queries *sqlc.Queries
}

func NewAPModeration(injector do.Injector) (APModeration, error) {
	return &apModerationRepository{
		queries: do.MustInvoke[*sqlc.Queries](injector),
	}, nil
}

func normalizeDomainKey(domain string) string {
	return strings.ToLower(strings.TrimSpace(domain))
}

func (r *apModerationRepository) ListDomainBlocks(ctx context.Context) ([]model.APDomainBlock, error) {
	rows, err := r.queries.ListDomainBlocks(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.APDomainBlock, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapDomainBlockFromSQLC(row))
	}
	return out, nil
}

func (r *apModerationRepository) GetDomainBlockByDomain(ctx context.Context, domain string) (*model.APDomainBlock, error) {
	row, err := r.queries.GetDomainBlockByDomain(ctx, normalizeDomainKey(domain))
	if err != nil {
		return nil, mapDBError(err)
	}
	b := mapDomainBlockFromSQLC(row)
	return &b, nil
}

func (r *apModerationRepository) GetDomainBlockByID(ctx context.Context, id uint64) (*model.APDomainBlock, error) {
	row, err := r.queries.GetDomainBlockByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	b := mapDomainBlockFromSQLC(row)
	return &b, nil
}

func (r *apModerationRepository) UpsertDomainBlock(ctx context.Context, block *model.APDomainBlock) (*model.APDomainBlock, error) {
	if block == nil || normalizeDomainKey(block.Domain) == "" || strings.TrimSpace(block.Policy) == "" {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	row, err := r.queries.UpsertDomainBlock(ctx, sqlc.UpsertDomainBlockParams{
		CreatedAt:       now,
		Domain:          normalizeDomainKey(block.Domain),
		Policy:          strings.TrimSpace(block.Policy),
		PublicComment:   block.PublicComment,
		PrivateComment:  block.PrivateComment,
		CreatedByUserID: uint64PtrToInt64Ptr(block.CreatedByUserID),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	res := mapDomainBlockFromSQLC(row)
	return &res, nil
}

func (r *apModerationRepository) DeleteDomainBlock(ctx context.Context, id uint64) error {
	rows, err := r.queries.DeleteDomainBlock(ctx, uint64ToInt64(id))
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *apModerationRepository) GetEffectiveDomainPolicy(ctx context.Context, domain string, allowlistMode bool) (string, error) {
	norm := normalizeDomainKey(domain)
	if norm == "" {
		return "", ErrInvalidInput
	}
	block, err := r.GetDomainBlockByDomain(ctx, norm)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			if allowlistMode {
				return model.APDomainPolicySuspend, nil
			}
			return model.APDomainPolicyAllow, nil
		}
		return "", err
	}
	return block.Policy, nil
}

func (r *apModerationRepository) ListUserBlocks(ctx context.Context, blockerProfileID uint64, blockType string) ([]model.APUserBlock, error) {
	if blockerProfileID == 0 {
		return nil, ErrInvalidInput
	}
	var btPtr *string
	if strings.TrimSpace(blockType) != "" {
		bt := strings.TrimSpace(blockType)
		btPtr = &bt
	}
	rows, err := r.queries.ListUserBlocks(ctx, sqlc.ListUserBlocksParams{
		BlockerProfileID: uint64ToInt64(blockerProfileID),
		BlockType:        btPtr,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.APUserBlock, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapUserBlockFromSQLC(row))
	}
	return out, nil
}

func (r *apModerationRepository) UpsertUserBlock(ctx context.Context, blockerProfileID, blockedProfileID uint64, blockType string) (*model.APUserBlock, error) {
	if blockerProfileID == 0 || blockedProfileID == 0 || blockerProfileID == blockedProfileID {
		return nil, ErrInvalidInput
	}
	if blockType == "" {
		blockType = model.APUserBlockTypeBlock
	}
	row, err := r.queries.UpsertUserBlock(ctx, sqlc.UpsertUserBlockParams{
		CreatedAt:        time.Now().UTC(),
		BlockerProfileID: uint64ToInt64(blockerProfileID),
		BlockedProfileID: uint64ToInt64(blockedProfileID),
		BlockType:        blockType,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	res := mapUserBlockFromSQLC(row)
	return &res, nil
}

func (r *apModerationRepository) DeleteUserBlock(ctx context.Context, blockerProfileID, blockedProfileID uint64, blockType string) error {
	if blockerProfileID == 0 || blockedProfileID == 0 {
		return ErrInvalidInput
	}
	var btPtr *string
	if strings.TrimSpace(blockType) != "" {
		bt := strings.TrimSpace(blockType)
		btPtr = &bt
	}
	_, err := r.queries.DeleteUserBlock(ctx, sqlc.DeleteUserBlockParams{
		BlockerProfileID: uint64ToInt64(blockerProfileID),
		BlockedProfileID: uint64ToInt64(blockedProfileID),
		BlockType:        btPtr,
	})
	return mapDBError(err)
}

func (r *apModerationRepository) IsBlockedOrMuted(ctx context.Context, blockerProfileID, targetProfileID uint64) (bool, error) {
	if blockerProfileID == 0 || targetProfileID == 0 {
		return false, nil
	}
	ok, err := r.queries.IsUserBlockedOrMuted(ctx, sqlc.IsUserBlockedOrMutedParams{
		BlockerProfileID: uint64ToInt64(blockerProfileID),
		BlockedProfileID: uint64ToInt64(targetProfileID),
	})
	return ok, mapDBError(err)
}

func (r *apModerationRepository) TryRecordInboxEvent(ctx context.Context, evt model.APInboxEvent) (bool, uint64, error) {
	if strings.TrimSpace(evt.ActivityID) == "" || strings.TrimSpace(evt.ActorIRI) == "" {
		return false, 0, ErrInvalidInput
	}
	if evt.ReceivedAt.IsZero() {
		evt.ReceivedAt = time.Now().UTC()
	}
	if evt.Status == "" {
		evt.Status = model.APInboxEventProcessed
	}
	id, err := r.queries.InsertInboxEvent(ctx, sqlc.InsertInboxEventParams{
		ReceivedAt:   evt.ReceivedAt,
		ActivityID:   strings.TrimSpace(evt.ActivityID),
		ActorIri:     strings.TrimSpace(evt.ActorIRI),
		ActorDomain:  normalizeDomainKey(evt.ActorDomain),
		ActivityType: strings.TrimSpace(evt.ActivityType),
		ObjectID:     strings.TrimSpace(evt.ObjectID),
		Status:       evt.Status,
		ErrorMessage: evt.ErrorMessage,
	})
	if err != nil {
		mapped := mapDBError(err)
		if errors.Is(mapped, ErrNotFound) {
			return false, 0, nil
		}
		return false, 0, mapped
	}
	return true, int64ToUint64(id), nil
}

func (r *apModerationRepository) UpdateInboxEventStatus(ctx context.Context, id uint64, status, errMsg string) error {
	if id == 0 {
		return ErrInvalidInput
	}
	return mapDBError(r.queries.UpdateInboxEventStatus(ctx, sqlc.UpdateInboxEventStatusParams{
		ID:           uint64ToInt64(id),
		Status:       status,
		ErrorMessage: errMsg,
	}))
}

func (r *apModerationRepository) ListInboxEvents(ctx context.Context, status, actorDomain string, limit, offset int) ([]model.APInboxEvent, int64, error) {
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
	if normalizeDomainKey(actorDomain) != "" {
		d := normalizeDomainKey(actorDomain)
		domPtr = &d
	}

	total, err := r.queries.CountInboxEvents(ctx, sqlc.CountInboxEventsParams{
		Status:      stPtr,
		ActorDomain: domPtr,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := r.queries.ListInboxEvents(ctx, sqlc.ListInboxEventsParams{
		Status:      stPtr,
		ActorDomain: domPtr,
		LimitRows:   int32(limit),
		OffsetRows:  int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	out := make([]model.APInboxEvent, 0, len(rows))
	for _, row := range rows {
		out = append(out, model.APInboxEvent{
			ID:           int64ToUint64(row.ID),
			ReceivedAt:   row.ReceivedAt,
			ActivityID:   row.ActivityID,
			ActorIRI:     row.ActorIri,
			ActorDomain:  row.ActorDomain,
			ActivityType: row.ActivityType,
			ObjectID:     row.ObjectID,
			Status:       row.Status,
			ErrorMessage: row.ErrorMessage,
		})
	}
	return out, total, nil
}

func (r *apModerationRepository) ListFederatedInstances(ctx context.Context, search string, limit, offset int) ([]model.FederatedInstanceSummary, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var searchPtr *string
	if strings.TrimSpace(search) != "" {
		s := strings.TrimSpace(search)
		searchPtr = &s
	}
	rows, err := r.queries.ListFederatedInstances(ctx, sqlc.ListFederatedInstancesParams{
		Search:     searchPtr,
		LimitRows:  int32(limit),
		OffsetRows: int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]model.FederatedInstanceSummary, 0, len(rows))
	for _, row := range rows {
		var lastSeen *time.Time
		if !row.LastSeenAt.IsZero() {
			t := row.LastSeenAt
			lastSeen = &t
		}
		out = append(out, model.FederatedInstanceSummary{
			Domain:         row.Domain,
			ActorsCount:    row.ActorsCount,
			LastSeenAt:     lastSeen,
			Policy:         row.Policy,
			DomainBlockID:  int64ToUint64(row.DomainBlockID),
			DeliveredCount: row.DeliveredCount,
			FailedCount:    row.FailedCount,
		})
	}
	return out, nil
}

func mapDomainBlockFromSQLC(row sqlc.ApDomainBlock) model.APDomainBlock {
	return model.APDomainBlock{
		ID:              int64ToUint64(row.ID),
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
		Domain:          row.Domain,
		Policy:          row.Policy,
		PublicComment:   row.PublicComment,
		PrivateComment:  row.PrivateComment,
		CreatedByUserID: int64PtrToUint64Ptr(row.CreatedByUserID),
	}
}

func mapUserBlockFromSQLC(row sqlc.ApUserBlock) model.APUserBlock {
	return model.APUserBlock{
		ID:               int64ToUint64(row.ID),
		CreatedAt:        row.CreatedAt,
		BlockerProfileID: int64ToUint64(row.BlockerProfileID),
		BlockedProfileID: int64ToUint64(row.BlockedProfileID),
		BlockType:        row.BlockType,
	}
}

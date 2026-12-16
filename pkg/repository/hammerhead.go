package repository

import (
	"context"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Hammerhead interface {
	GetByUserID(ctx context.Context, userID uint64) (*model.HammerheadConnection, error)
	GetByHammerheadUserID(ctx context.Context, hhUserID string) (*model.HammerheadConnection, error)
	ExistsOtherUserWithHammerheadID(ctx context.Context, hhUserID string, excludeUserID uint64) (bool, error)
	Save(ctx context.Context, conn *model.HammerheadConnection) error
	DeleteByUserID(ctx context.Context, userID uint64) error
}

type hammerheadRepository struct {
	queries *sqlc.Queries
}

func NewHammerhead(injector do.Injector) (Hammerhead, error) {
	return &hammerheadRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *hammerheadRepository) GetByUserID(ctx context.Context, userID uint64) (*model.HammerheadConnection, error) {
	row, err := r.queries.GetHammerheadByUserID(ctx, uint64ToInt64(userID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapHammerheadFromSQLC(row), nil
}

func (r *hammerheadRepository) GetByHammerheadUserID(ctx context.Context, hhUserID string) (*model.HammerheadConnection, error) {
	row, err := r.queries.GetHammerheadByHammerheadUserID(ctx, hhUserID)
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapHammerheadFromSQLC(row), nil
}

func (r *hammerheadRepository) ExistsOtherUserWithHammerheadID(ctx context.Context, hhUserID string, excludeUserID uint64) (bool, error) {
	exists, err := r.queries.ExistsOtherUserWithHammerheadID(ctx, sqlc.ExistsOtherUserWithHammerheadIDParams{
		HammerheadUserID: hhUserID,
		UserID:           uint64ToInt64(excludeUserID),
	})
	if err != nil {
		return false, mapDBError(err)
	}
	return exists, nil
}

func (r *hammerheadRepository) Save(ctx context.Context, conn *model.HammerheadConnection) error {
	if conn == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	row, err := r.queries.UpsertHammerheadConnection(ctx, sqlc.UpsertHammerheadConnectionParams{
		CreatedAt:        &now,
		UpdatedAt:        &now,
		UserID:           uint64ToInt64(conn.UserID),
		HammerheadUserID: conn.HammerheadUserID,
		AccessToken:      conn.AccessToken,
		RefreshToken:     conn.RefreshToken,
		Scope:            conn.Scope,
		ExpiresAt:        conn.ExpiresAt,
	})
	if err != nil {
		return mapDBError(err)
	}

	*conn = *mapHammerheadFromSQLC(row)
	return nil
}

func (r *hammerheadRepository) DeleteByUserID(ctx context.Context, userID uint64) error {
	return mapDBError(r.queries.DeleteHammerheadByUserID(ctx, uint64ToInt64(userID)))
}

func mapHammerheadFromSQLC(row sqlc.HammerheadConnection) *model.HammerheadConnection {
	return &model.HammerheadConnection{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		UserID:           uint64(row.UserID),
		HammerheadUserID: row.HammerheadUserID,
		AccessToken:      row.AccessToken,
		RefreshToken:     row.RefreshToken,
		Scope:            row.Scope,
		ExpiresAt:        row.ExpiresAt,
	}
}

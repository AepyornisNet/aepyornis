package repository

import (
	"context"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Config interface {
	Get(ctx context.Context) (*model.Config, error)
	Save(ctx context.Context, cfg *model.Config) error
}

type configRepository struct {
	queries *sqlc.Queries
}

func NewConfig(injector do.Injector) (Config, error) {
	return &configRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *configRepository) Get(ctx context.Context) (*model.Config, error) {
	row, err := r.queries.GetConfig(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}

	return mapConfigFromSQLC(row), nil
}

func (r *configRepository) Save(ctx context.Context, cfg *model.Config) error {
	if cfg == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	existing, err := r.queries.GetConfig(ctx)
	if err != nil && !errors.Is(mapDBError(err), ErrNotFound) {
		return mapDBError(err)
	}

	if err != nil {
		row, insertErr := r.queries.InsertConfig(ctx, sqlc.InsertConfigParams{
			CreatedAt:                  &now,
			UpdatedAt:                  &now,
			RegistrationDisabled:       ptrBool(cfg.RegistrationDisabled),
			SocialsDisabled:            ptrBool(cfg.SocialsDisabled),
			FediverseLoginEnabled:      ptrBool(cfg.FediverseLoginEnabled),
			AutoActivateUsers:          ptrBool(cfg.AutoActivateUsers),
			ActivityPubEnabled:         cfg.ActivityPubEnabled,
			ActivityPubAuthorizedFetch: cfg.ActivityPubAuthorizedFetch,
			ActivityPubAllowlistMode:   cfg.ActivityPubAllowlistMode,
			InstanceName:               cfg.InstanceName,
			InstanceDescription:        cfg.InstanceDescription,
		})
		if insertErr != nil {
			return mapDBError(insertErr)
		}

		cfg.ID = uint64(row.ID)
		cfg.CreatedAt = derefTime(row.CreatedAt)
		cfg.UpdatedAt = derefTime(row.UpdatedAt)
		return nil
	}

	row, updateErr := r.queries.UpdateConfig(ctx, sqlc.UpdateConfigParams{
		ID:                         existing.ID,
		UpdatedAt:                  &now,
		RegistrationDisabled:       ptrBool(cfg.RegistrationDisabled),
		SocialsDisabled:            ptrBool(cfg.SocialsDisabled),
		FediverseLoginEnabled:      ptrBool(cfg.FediverseLoginEnabled),
		AutoActivateUsers:          ptrBool(cfg.AutoActivateUsers),
		ActivityPubEnabled:         cfg.ActivityPubEnabled,
		ActivityPubAuthorizedFetch: cfg.ActivityPubAuthorizedFetch,
		ActivityPubAllowlistMode:   cfg.ActivityPubAllowlistMode,
		InstanceName:               cfg.InstanceName,
		InstanceDescription:        cfg.InstanceDescription,
	})
	if updateErr != nil {
		return mapDBError(updateErr)
	}

	cfg.ID = uint64(row.ID)
	cfg.CreatedAt = derefTime(row.CreatedAt)
	cfg.UpdatedAt = derefTime(row.UpdatedAt)
	return nil
}

func mapConfigFromSQLC(row sqlc.Config) *model.Config {
	return &model.Config{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		UserConfig: model.UserConfig{
			RegistrationDisabled:       derefBool(row.RegistrationDisabled),
			SocialsDisabled:            derefBool(row.SocialsDisabled),
			FediverseLoginEnabled:      derefBool(row.FediverseLoginEnabled),
			AutoActivateUsers:          derefBool(row.AutoActivateUsers),
			ActivityPubEnabled:         row.ActivityPubEnabled,
			ActivityPubAuthorizedFetch: row.ActivityPubAuthorizedFetch,
			ActivityPubAllowlistMode:   row.ActivityPubAllowlistMode,
			InstanceName:               row.InstanceName,
			InstanceDescription:        row.InstanceDescription,
		},
	}
}

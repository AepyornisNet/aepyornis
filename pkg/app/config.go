package app

import (
	"context"
	"errors"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
)

func (a *App) ResetConfiguration(ctx context.Context) error {
	if a.Config == nil {
		cfg, err := config.NewConfig()
		if err != nil {
			return err
		}

		a.Config = cfg
	}

	if err := a.Config.Reset(); err != nil {
		return err
	}

	if a.injector == nil {
		return nil
	}

	dbCfg, err := do.MustInvoke[repository.Config](a.injector).Get(ctx)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}

	a.Config.ApplyUserConfig(dbCfg)
	return nil
}

package app

import (
	"log/slog"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

func newInjector(
	pool *pgxpool.Pool,
	cfg *config.Config,
	v *version.Version,
	sessionManager *scs.SessionManager,
	logger *slog.Logger,
	gueClient *gue.Client,
) do.Injector {
	injector := do.New(repository.Package, service.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)
	do.ProvideValue(injector, v)
	do.ProvideValue(injector, sessionManager)
	do.ProvideValue(injector, logger)
	do.ProvideValue(injector, gueClient)

	apClient := activitypub.NewHTTPClient(cfg.ActivityPubAllowPrivateIPs, "Aepyornis/1.0")
	do.ProvideValue(injector, apClient)
	do.ProvideValue(injector, activitypub.NewNonceStore())
	do.Provide(injector, func(i do.Injector) (activitypub.KeyResolver, error) {
		return activitypub.NewKeyResolver(
			apClient,
			do.MustInvoke[repository.Profile](i),
			do.MustInvoke[repository.APModeration](i),
			func() bool { return cfg.ActivityPubAllowlistMode },
		), nil
	})

	return injector
}

package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/geocoder"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/AepyornisNet/aepyornis/pkg/worker"
	"github.com/alexedwards/scs/v2"
	"github.com/fsouza/slognil"
	"github.com/invopop/ctxi18n/i18n"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

type App struct {
	Assets       fs.FS
	AssetDir     string
	Translations fs.FS

	echo           *echo.Echo
	logger         *slog.Logger
	rawLogger      *slog.Logger
	pool           *pgxpool.Pool
	db             *gorm.DB
	sessionManager *scs.SessionManager
	sessionStore   *dbpkg.SCSSessionStore
	translator     *i18n.Locale
	Version        version.Version
	Config         *config.Config
	injector       do.Injector
}

func (a *App) Serve() error {
	w, err := worker.New(a.injector)
	if err != nil {
		return err
	}

	if a.sessionStore != nil {
		a.sessionStore.StartCleanup(context.Background(), 5*time.Minute)
	}

	go w.Start(context.Background())

	a.logger.Info("Starting web server on " + a.Config.Bind)

	sc := echo.StartConfig{
		Address:    a.Config.Bind,
		HideBanner: true,
		HidePort:   true,
	}
	return sc.Start(context.Background(), a.echo)
}

func (a *App) Configure() error {
	cfg, err := config.NewConfig()
	if err != nil {
		return err
	}

	a.Config = cfg

	if err := a.ConfigureLocalizer(); err != nil {
		return err
	}

	a.ConfigureLogger()

	if err := a.ConfigureDatabase(); err != nil {
		return err
	}

	a.ConfigureGeocoder()

	if err := model.InitTZFinder(); err != nil {
		return err
	}

	if err := a.loadDatabaseConfig(context.Background()); err != nil {
		return err
	}

	if err := a.ConfigureWebserver(); err != nil {
		return err
	}

	return nil
}

func (a *App) ConfigureGeocoder() {
	if a.Config.Offline {
		geocoder.ForceOffline()
		return
	}

	geocoder.SetClient(a.logger, a.Version.UserAgent())
}

func (a *App) ConfigureDatabase() error {
	a.Config.SetDSN(a.logger)

	a.logger.Info("Connecting to the database '" + a.Config.DatabaseDriver + "': " + a.Config.DSN)

	pool, err := dbpkg.Connect(context.Background(), a.Config.DatabaseDriver, a.Config.DSN, a.Config.Debug, a.rawLogger)
	if err != nil {
		return err
	}

	db, err := model.ConnectExisting(a.Config.DatabaseDriver, a.Config.DSN, a.Config.Debug, a.rawLogger)
	if err != nil {
		pool.Close()
		return err
	}

	if a.Config.Debug {
		db = db.Debug()
	}

	a.pool = pool
	a.db = db

	bootstrapInjector := do.New(repository.Package)
	dbpkg.Provide(bootstrapInjector, a.pool)
	do.ProvideValue(bootstrapInjector, a.db)

	userRepo := do.MustInvoke[repository.User](bootstrapInjector)
	ctx := context.Background()

	if err := userRepo.EnsureAPIKeys(ctx); err != nil {
		return err
	}

	exists, err := userRepo.ExistsAny(ctx)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	return a.createAdminUser(ctx, userRepo)
}

func (a *App) loadDatabaseConfig(ctx context.Context) error {
	bootstrapInjector := do.New(repository.Package)
	dbpkg.Provide(bootstrapInjector, a.pool)

	dbCfg, err := do.MustInvoke[repository.Config](bootstrapInjector).Get(ctx)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}

	a.Config.ApplyUserConfig(dbCfg)
	return nil
}

func newLogger(enabled bool) *slog.Logger {
	if !enabled {
		return slognil.NewLogger()
	}

	return slog.New(newLogHandler())
}

func newLogHandler() slog.Handler {
	w := os.Stderr
	if isatty.IsTerminal(w.Fd()) {
		return tint.NewTextHandler(os.Stderr, &tint.Options{
			Level:      slog.LevelDebug,
			TimeFormat: time.Kitchen,
		})
	}

	return slog.NewJSONHandler(w, nil)
}

func (a *App) ConfigureLogger() {
	logger := newLogger(a.Config.Logging).
		With("app", "workout-tracker").
		With("version", a.Version.RefName).
		With("sha", a.Version.Sha)

	a.rawLogger = logger
	a.logger = logger.With("module", "app")
}

func NewApp(v version.Version) *App {
	return &App{
		Version:   v,
		Config:    &config.Config{},
		logger:    newLogger(false),
		rawLogger: newLogger(false),
	}
}

func (a *App) createAdminUser(ctx context.Context, userRepo repository.User) error {
	u := &model.User{
		UserData: model.UserData{
			Active: true,
			Admin:  true,
		},
		UserSecrets: model.UserSecrets{Email: "admin@localhost"},
	}
	u.Profile.Username = "admin"
	u.Profile.DisplayName = "Administrator"
	u.Profile.Local = true

	if err := u.SetPassword("admin"); err != nil {
		return err
	}

	a.logger.Warn("Creating admin user '" + u.Email + "', with password 'admin'")

	u.ResetDefaults()
	if a.Config.ActivityPubActive {
		u.ActivityPub = true
		u.DefaultWorkoutVisibility = model.WorkoutVisibilityFollowers
		u.Profile.User = u

		if err := u.Profile.GenerateActivityPubKeys(false); err != nil {
			return err
		}
	}
	u.Profile.User = u

	return userRepo.Create(ctx, u)
}

func (a *App) DB() *gorm.DB {
	return a.db
}

func (a *App) Pool() *pgxpool.Pool {
	return a.pool
}

func (a *App) Logger() *slog.Logger {
	return a.logger
}

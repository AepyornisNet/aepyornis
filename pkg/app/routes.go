package app

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/geocoder"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/labstack/gommon/log"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"

	session "github.com/IMilja/echo-scs-session"
)

func (a *App) WebRoot() string {
	root := path.Join("/", a.Config.WebRoot)
	return strings.TrimSuffix(root, "/")
}

func newEcho(logger *slog.Logger) *echo.Echo {
	e := echo.New()
	e.Validator = validator.New()

	webLogger := logger.With("module", "webserver")
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		Skipper: func(c *echo.Context) bool {
			return strings.HasSuffix(c.Request().URL.Path, "/health")
		},
		LogLatency:       true,
		LogHost:          true,
		LogMethod:        true,
		LogURI:           true,
		LogRequestID:     true,
		LogStatus:        true,
		LogContentLength: true,
		LogResponseSize:  true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("host", v.Host),
				slog.String("bytes_in", v.ContentLength),
				slog.Int64("bytes_out", v.ResponseSize),
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}
			webLogger.LogAttrs(c.Request().Context(), slog.LevelInfo, "REQUEST", attrs...)
			return nil
		},
	}))
	e.Use(middleware.Recover())
	e.Use(middleware.Secure())
	e.Use(middleware.CORS("*"))
	e.Use(middleware.Gzip())
	e.Pre(middleware.RemoveTrailingSlash())
	e.Pre(middleware.MethodOverrideWithConfig(middleware.MethodOverrideConfig{
		Getter: middleware.MethodFromHeader(echo.HeaderXHTTPMethodOverride),
	}))

	return e
}

func (a *App) ConfigureWebserver() error {
	e := newEcho(a.rawLogger)
	e.HTTPErrorHandler = echo.DefaultHTTPErrorHandler(a.Config.Debug)

	a.sessionManager = scs.New()
	a.sessionManager.Cookie.Path = "/"
	a.sessionManager.Cookie.HttpOnly = true
	a.sessionManager.Lifetime = 24 * time.Hour

	a.sessionStore = dbpkg.NewSCSSessionStore(a.pool, a.logger.With("module", "session"))
	a.sessionManager.Store = a.sessionStore

	sqlDB := stdlib.OpenDBFromPool(a.pool)

	gc, err := gue.NewClient(sqlDB, gue.WithClientLogger(a.logger.With("module", "worker")))
	if err != nil {
		return fmt.Errorf("configure webserver: creating gue client: %w", err)
	}

	a.injector = newInjector(a.pool, a.Config, &a.Version, a.sessionManager, a.logger, gc)

	sessionMiddleware := session.LoadAndSave(a.sessionManager)
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		wrapped := sessionMiddleware(next)
		return func(c *echo.Context) error {
			p := c.Request().URL.Path
			if strings.HasPrefix(p, "/.well-known/") || strings.HasPrefix(p, "/nodeinfo/") ||
				strings.Contains(p, "/ap/") || strings.HasPrefix(p, "/api/v1/trail/") ||
				strings.HasPrefix(p, "/api/v1/activitypub/") || strings.HasPrefix(p, "/api/v1/files/trails/") {
				return next(c)
			}
			return wrapped(c)
		}
	})
	e.Use(func(handlerFunc echo.HandlerFunc) echo.HandlerFunc {
		return func(context *echo.Context) error {
			a.setContext(context)
			return handlerFunc(context)
		}
	})

	a.registerWellKnownController(e)

	publicGroup := e.Group(a.WebRoot())
	publicGroup.GET("/health", func(c *echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})
	a.apiV2Routes(publicGroup)
	a.registerActivityPubController(publicGroup)

	publicGroup.GET("/*", a.serveClientAppHandler)

	a.echo = e

	return nil
}

func (a *App) ValidateAdminMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) error {
		u := a.getCurrentUser(ctx)
		if u.IsAnonymous() || !u.IsActive() {
			log.Warn("User is not found")
			return a.renderAPIV2Error(ctx, http.StatusForbidden, dto.ErrNotAuthorized)
		}

		if !u.Admin {
			log.Warn("User is not an admin")
			return a.renderAPIV2Error(ctx, http.StatusForbidden, dto.ErrNotAuthorized)
		}

		return next(ctx)
	}
}

func (a *App) ValidateAuthenticatedUserMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) error {
		u := a.getCurrentUser(ctx)
		if u.IsAnonymous() || !u.IsActive() {
			log.Warn("User is not found")
			return a.renderAPIV2Error(ctx, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}

		return next(ctx)
	}
}

// @title           Workout Tracker API
// @version         2.0
// @description     Workout Tracker HTTP API (v2).
// @BasePath        /api/v2
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization
// @securityDefinitions.apikey ApiKeyQuery
// @in query
// @name api-key
// @securityDefinitions.apikey CookieAuth
// @in header
// @name Cookie
func (a *App) apiV2Routes(e *echo.Group) {
	// Public routes
	apiGroupPublic := e.Group("/api/v2")
	apiGroupPublic.GET("/app-info", a.apiV2AppInfoHandler)
	apiGroupPublic.GET("/legal/notice/:lang", a.getLegalNoticeHandler)
	apiGroupPublic.GET("/legal/privacy/:lang", a.getPrivacyHandler)
	a.registerHammerheadPublicController(apiGroupPublic)

	apiGroupOptional := e.Group("/api/v2")
	apiGroupOptional.Use(a.OptionalCookieAuthMiddleware)
	apiGroupOptional.Use(middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
		Validator: a.ValidateAPIKeyMiddleware,
		KeyLookup: "query:api-key",
		Skipper: func(ctx *echo.Context) bool {
			return ctx.Request().URL.Query().Get("api-key") == ""
		},
	}))
	apiGroupOptional.Use(middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
		Validator: a.ValidateAPIKeyMiddleware,
		Skipper: func(ctx *echo.Context) bool {
			return ctx.Request().Header.Get("Authorization") == ""
		},
	}))

	apiGroup := e.Group("/api/v2")
	apiGroup.Use(a.ValidateCookieAuthMiddleware)

	apiGroup.Use(middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
		Validator: a.ValidateAPIKeyMiddleware,
		KeyLookup: "query:api-key",
		Skipper: func(ctx *echo.Context) bool {
			return ctx.Request().URL.Query().Get("api-key") == ""
		},
	}))
	apiGroup.Use(middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
		Validator: a.ValidateAPIKeyMiddleware,
		Skipper: func(ctx *echo.Context) bool {
			return ctx.Request().Header.Get("Authorization") == ""
		},
	}))

	apiGroup.Use(a.ValidateAuthenticatedUserMiddleware)

	a.registerAuthController(apiGroupPublic, apiGroup)
	a.registerOAuthController(e, apiGroup)
	a.registerUserController(apiGroupPublic, apiGroupOptional, apiGroup)
	a.registerNotificationController(apiGroup)
	a.registerWorkoutController(apiGroupOptional, apiGroup)
	a.registerHeatmapController(apiGroup)
	a.registerRouteSegmentController(apiGroupOptional, apiGroup)
	a.registerMeasurementController(apiGroup)
	a.registerEquipmentController(apiGroup)
	a.registerStatisticsController(apiGroup)
	a.registerProfileController(apiGroup)
	a.registerAdminController(apiGroup)

	apiGroup.POST("/lookup-address", a.apiV2LookupAddressHandler)
}

// apiV2LookupAddressHandler searches an address
// @Summary      Lookup address
// @Tags         lookup
// @Security     ApiKeyAuth
// @Security     ApiKeyQuery
// @Security     CookieAuth
// @Produce      json
// @Param        location  query  string true "Free text address"
// @Success      200  {object}  dto.Response[[]string]
// @Failure      400  {object}  dto.Response[any]
// @Router       /lookup-address [post]
func (a *App) apiV2LookupAddressHandler(c *echo.Context) error {
	q := c.Param("location")

	results, err := geocoder.Search(q)
	if err != nil {
		return a.renderAPIV2Error(c, http.StatusBadRequest, err)
	}

	return c.JSON(http.StatusOK, dto.Response[[]string]{
		Results: results,
	})
}

// apiV2AppInfoHandler returns application information
// @Summary      Get application info
// @Tags         meta
// @Produce      json
// @Success      200  {object}  dto.Response[dto.AppInfoResponse]
// @Router       /app-info [get]
func (a *App) apiV2AppInfoHandler(c *echo.Context) error {
	resp := dto.Response[dto.AppInfoResponse]{
		Results: dto.AppInfoResponse{
			Version:                    a.Version.PrettyVersion(),
			VersionSha:                 a.Version.Sha,
			RegistrationDisabled:       a.Config.RegistrationDisabled,
			SocialsDisabled:            a.Config.SocialsDisabled,
			AutoImportEnabled:          a.Config.AutoImportEnabled,
			ActivityPubActive:          a.Config.IsActivityPubEnabled(),
			ActivityPubEnabled:         a.Config.ActivityPubEnabled,
			ActivityPubAuthorizedFetch: a.Config.ActivityPubAuthorizedFetch,
			ActivityPubAllowlistMode:   a.Config.ActivityPubAllowlistMode,
			InstanceName:               a.Config.InstanceName,
			InstanceDescription:        a.Config.InstanceDescription,
			FediverseLoginEnabled:      a.Config.FediverseLoginEnabled,
			AutoActivateUsers:          a.Config.AutoActivateUsers,
			OAuthIssuer:                do.MustInvoke[service.TokenService](a.injector).Issuer(),
			NotificationProviders:      a.Config.AvailableNotificationProviders(),
			LegalNoticeLanguages:       getAvailableLanguages(a.Config.LegalNoticePath),
			PrivacyLanguages:           getAvailableLanguages(a.Config.PrivacyPath),
		},
	}

	if a.Config.VapidPublicKey != "" {
		resp.Results.WebpushPublicKey = &a.Config.VapidPublicKey
	}

	return c.JSON(http.StatusOK, resp)
}

// renderAPIV2Error renders an API v2 error response
func (a *App) renderAPIV2Error(c *echo.Context, status int, err error) error {
	resp := dto.Response[any]{}
	resp.AddContextError(c.Request().Context(), err)
	return c.JSON(status, resp)
}

func getAvailableLanguages(dirPath string) []string {
	if dirPath == "" {
		return nil
	}
	files, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
	var langs []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(strings.ToLower(f.Name()), ".html") {
			lang := strings.TrimSuffix(strings.ToLower(f.Name()), ".html")
			if lang != "" {
				langs = append(langs, lang)
			}
		}
	}
	return langs
}

func (a *App) getLegalDocument(dirPath string, requestedLang string) (string, error) {
	if dirPath == "" {
		return "", errors.New("document path not configured")
	}

	requestedLang = strings.ToLower(strings.TrimSpace(requestedLang))
	if requestedLang == "" {
		requestedLang = "en"
	}

	// Sanitize language code to prevent path traversal
	var cleanLang strings.Builder
	for _, r := range requestedLang {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			cleanLang.WriteRune(r)
		}
	}
	lang := cleanLang.String()
	if lang == "" {
		lang = "en"
	}

	return a.getLegalDocumentFile(dirPath, lang)
}

func (a *App) getLegalDocumentFile(dirPath string, lang string) (string, error) {
	// 1. Try requested language
	filePath := filepath.Join(dirPath, lang+".html")
	data, err := os.ReadFile(filePath)
	if err == nil {
		return string(data), nil
	}

	// 2. Try 'en' fallback
	if lang != "en" {
		filePath = filepath.Join(dirPath, "en.html")
		data, err = os.ReadFile(filePath)
		if err == nil {
			return string(data), nil
		}
	}

	// 3. Fallback to first available file in the folder
	files, err := os.ReadDir(dirPath)
	if err == nil {
		for _, f := range files {
			if !f.IsDir() && strings.HasSuffix(strings.ToLower(f.Name()), ".html") {
				data, err = os.ReadFile(filepath.Join(dirPath, f.Name()))
				if err == nil {
					return string(data), nil
				}
			}
		}
	}

	return "", errors.New("document not found")
}

func (a *App) getLegalNoticeHandler(c *echo.Context) error {
	lang := c.Param("lang")
	content, err := a.getLegalDocument(a.Config.LegalNoticePath, lang)
	if err != nil {
		return a.renderAPIV2Error(c, http.StatusNotFound, err)
	}
	return c.HTML(http.StatusOK, content)
}

func (a *App) getPrivacyHandler(c *echo.Context) error {
	lang := c.Param("lang")
	content, err := a.getLegalDocument(a.Config.PrivacyPath, lang)
	if err != nil {
		return a.renderAPIV2Error(c, http.StatusNotFound, err)
	}
	return c.HTML(http.StatusOK, content)
}

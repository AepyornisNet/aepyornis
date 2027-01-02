package app

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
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

const (
	defaultBodyLimitBytes = 2 << 20  // 2 MiB for standard JSON/API requests
	uploadBodyLimitBytes  = 55 << 20 // 55 MiB for workout/route/image multipart uploads
	inboxBodyLimitBytes   = 1 << 20  // 1 MiB for ActivityPub inboxes and webhooks
	defaultCSPHeader      = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: https:; font-src 'self' data: https:; connect-src 'self' https:; " +
		"worker-src 'self' blob:; frame-ancestors 'self'; base-uri 'self'; form-action 'self'; object-src 'none'"
	permissionsPolicyValue = "camera=(), microphone=(), geolocation=()"
)

func (a *App) WebRoot() string {
	root := path.Join("/", a.Config.WebRoot)
	return strings.TrimSuffix(root, "/")
}

func isUploadPath(p string) bool {
	return strings.HasSuffix(p, "/api/v2/workouts") ||
		strings.HasSuffix(p, "/api/v2/route-segments") ||
		strings.HasSuffix(p, "/api/v2/profile/avatar") ||
		strings.Contains(p, "/api/v2/workouts/") && strings.HasSuffix(p, "/attachments")
}

func isInboxOrWebhookPath(p string) bool {
	return strings.HasSuffix(p, "/ap/inbox") ||
		strings.HasSuffix(p, "/inbox") && strings.Contains(p, "/ap/users/") ||
		strings.Contains(p, "/api/v2/webhooks/")
}

func bodyLimitMiddleware() echo.MiddlewareFunc {
	defaultLimit := middleware.BodyLimit(defaultBodyLimitBytes)
	uploadLimit := middleware.BodyLimit(uploadBodyLimitBytes)
	inboxLimit := middleware.BodyLimit(inboxBodyLimitBytes)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			p := c.Request().URL.Path
			switch {
			case isUploadPath(p):
				return uploadLimit(next)(c)
			case isInboxOrWebhookPath(p):
				return inboxLimit(next)(c)
			default:
				return defaultLimit(next)(c)
			}
		}
	}
}

func (a *App) csrfProtectionMiddleware() echo.MiddlewareFunc {
	cop := http.NewCrossOriginProtection()
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			// Skip CSRF checks for non-cookie API clients authenticating via header or query key.
			if c.Request().Header.Get("Authorization") != "" || c.Request().URL.Query().Get("api-key") != "" {
				return next(c)
			}
			if err := cop.Check(c.Request()); err != nil {
				return a.renderAPIV2Error(c, http.StatusForbidden, errors.New("cross-origin request blocked"))
			}
			return next(c)
		}
	}
}

func newRateLimiter(rps float64, burst int) echo.MiddlewareFunc {
	store := middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
		Rate:      rps,
		Burst:     burst,
		ExpiresIn: 3 * time.Minute,
	})
	return middleware.RateLimiter(store)
}

func newEcho(logger *slog.Logger, dev bool) *echo.Echo {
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
		LogRequestID:     true,
		LogStatus:        true,
		LogContentLength: true,
		LogResponseSize:  true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			// Log URL path without query string to avoid leaking api-key, OAuth code, or state tokens.
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("path", c.Request().URL.Path),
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
	secureCfg := middleware.SecureConfig{
		XSSProtection:         "1; mode=block",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "SAMEORIGIN",
		ReferrerPolicy:        "strict-origin-when-cross-origin",
		ContentSecurityPolicy: defaultCSPHeader,
	}
	if !dev {
		secureCfg.HSTSMaxAge = 31536000
	}
	e.Use(middleware.SecureWithConfig(secureCfg))
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("Permissions-Policy", permissionsPolicyValue)
			return next(c)
		}
	})
	e.Use(bodyLimitMiddleware())
	e.Use(middleware.Gzip())
	e.Pre(middleware.RemoveTrailingSlash())

	return e
}

func (a *App) ConfigureWebserver() error {
	e := newEcho(a.rawLogger, a.Config.Dev)
	e.HTTPErrorHandler = echo.DefaultHTTPErrorHandler(a.Config.Debug)

	a.sessionManager = scs.New()
	a.sessionManager.Cookie.Path = "/"
	a.sessionManager.Cookie.HttpOnly = true
	a.sessionManager.Cookie.Secure = !a.Config.Dev
	a.sessionManager.Cookie.SameSite = http.SameSiteLaxMode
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
	a.apiV2Routes(publicGroup, sessionMiddleware)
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

		if isOAuth, _ := ctx.Get("auth_is_oauth").(bool); isOAuth {
			log.Warn("OAuth client token attempted to access admin endpoint")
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

		method := ctx.Request().Method
		if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
			if scope, ok := ctx.Get("auth_scope").(string); ok && strings.TrimSpace(scope) != "" {
				if !slices.Contains(strings.Fields(scope), "write") {
					return a.renderAPIV2Error(ctx, http.StatusForbidden, errors.New("insufficient token scope: write permission required"))
				}
			}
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
func (a *App) apiV2Routes(e *echo.Group, sessionMiddleware echo.MiddlewareFunc) {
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
	apiGroup.Use(a.csrfProtectionMiddleware())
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

	a.registerAuthController(apiGroupPublic, apiGroup, sessionMiddleware)
	a.registerOAuthController(e, apiGroup)
	a.registerUserController(apiGroupPublic, apiGroupOptional, apiGroup)
	a.registerNotificationController(apiGroup)
	a.registerWorkoutController(apiGroupOptional, apiGroup)
	a.registerHeatmapController(apiGroup)
	a.registerRouteSegmentController(apiGroupOptional, apiGroup)
	a.registerMeasurementController(apiGroup)
	a.registerEquipmentController(apiGroup)
	a.registerStatisticsController(apiGroup)
	a.registerTourController(apiGroup)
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

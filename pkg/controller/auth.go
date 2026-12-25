package controller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/alexedwards/scs/v2"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"golang.org/x/oauth2"
)

const (
	AccessTokenCookieName  = "wt_access_token"
	RefreshTokenCookieName = "wt_refresh_token"
	LegacyTokenCookieName  = "token"

	fediverseSessionStateKey     = "fediverse_oauth_state"
	fediverseSessionVerifierKey  = "fediverse_oauth_verifier"
	fediverseSessionInstanceKey  = "fediverse_oauth_instance"
	fediverseSessionReturnURLKey = "fediverse_oauth_return_url"
	fediverseSessionLinkUserKey  = "fediverse_oauth_link_user_id"
)

var (
	ErrLoginFailed     = errors.New("email or password incorrect")
	ErrInvalidJWTToken = errors.New("invalid JWT token")
)

type AuthController interface {
	SignIn(c *echo.Context) error
	Refresh(c *echo.Context) error
	SignOut(c *echo.Context) error
	Register(c *echo.Context) error
	ListSessions(c *echo.Context) error
	RevokeSession(c *echo.Context) error
	FediverseStart(c *echo.Context) error
	FediverseCallback(c *echo.Context) error
	UnlinkIdentity(c *echo.Context) error
}

type authController struct {
	cfg                  *config.Config
	txm                  db.TxManager
	sessionManager       *scs.SessionManager
	userRepo             repository.User
	sessionRepo          repository.AuthSession
	tokenService         service.TokenService
	fediverseAuthService service.FediverseAuthService
	notificationService  service.NotificationService
}

func NewAuthController(injector do.Injector) AuthController {
	return &authController{
		cfg:                  do.MustInvoke[*config.Config](injector),
		txm:                  do.MustInvoke[db.TxManager](injector),
		sessionManager:       do.MustInvoke[*scs.SessionManager](injector),
		userRepo:             do.MustInvoke[repository.User](injector),
		sessionRepo:          do.MustInvoke[repository.AuthSession](injector),
		tokenService:         do.MustInvoke[service.TokenService](injector),
		fediverseAuthService: do.MustInvoke[service.FediverseAuthService](injector),
		notificationService:  do.MustInvoke[service.NotificationService](injector),
	}
}

// SignIn authenticates user credentials and sets revocable auth cookies
// @Summary      Sign in
// @Tags         auth
// @Accept       json
// @Produce      json
// @Success      200  {object}  dto.Response[dto.UserProfileResponse]
// @Failure      400  {object}  dto.Response[string]
// @Failure      401  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /auth/signin [post]
func (ac *authController) SignIn(c *echo.Context) error {
	var req dto.SigninRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	storedUser, err := ac.userRepo.GetByEmail(c.Request().Context(), req.Email)
	if err != nil || !storedUser.ValidLogin(req.Password) {
		return renderApiError(c, http.StatusUnauthorized, ErrLoginFailed)
	}

	if err := ac.issueWebSession(c, storedUser); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	userResp := dto.NewUserProfileResponse(storedUser)

	return c.JSON(http.StatusOK, dto.Response[dto.UserProfileResponse]{
		Results: userResp,
	})
}

// Refresh rotates the refresh token cookie and issues a fresh access token cookie
// @Summary      Refresh session tokens
// @Tags         auth
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      401  {object}  dto.Response[string]
// @Router       /auth/refresh [post]
func (ac *authController) Refresh(c *echo.Context) error {
	refreshCookie, err := c.Cookie(RefreshTokenCookieName)
	if err != nil || strings.TrimSpace(refreshCookie.Value) == "" {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	pair, session, err := ac.tokenService.RefreshTokens(c.Request().Context(), refreshCookie.Value)
	if err != nil {
		ac.clearAuthCookies(c)
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	user, err := ac.userRepo.GetByID(c.Request().Context(), session.UserID)
	if err != nil || !user.IsActive() {
		_ = ac.sessionRepo.RevokeSessionByID(c.Request().Context(), session.UserID, session.ID, time.Now().UTC())
		ac.clearAuthCookies(c)
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	ac.setAuthCookies(c, pair)

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "refreshed"},
	})
}

// SignOut revokes the current session and removes authentication cookies
// @Summary      Sign out
// @Tags         auth
// @Produce      json
// @Success      200  {object}  dto.Response[map[string]string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /auth/signout [post]
func (ac *authController) SignOut(c *echo.Context) error {
	if refreshCookie, err := c.Cookie(RefreshTokenCookieName); err == nil && strings.TrimSpace(refreshCookie.Value) != "" {
		_ = ac.tokenService.RevokeByRefreshToken(c.Request().Context(), refreshCookie.Value)
	}

	if sid, ok := c.Get("auth_session_id").(string); ok && sid != "" {
		u := currentUser(c)
		if !u.IsAnonymous() {
			_ = ac.sessionRepo.RevokeSessionByID(c.Request().Context(), u.ID, sid, time.Now().UTC())
		}
	}

	ac.clearAuthCookies(c)

	if err := ac.sessionManager.Destroy(c.Request().Context()); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "signed out"},
	})
}

// Register creates a new inactive user account
// @Summary      Register account
// @Tags         auth
// @Accept       json
// @Produce      json
// @Success      201  {object}  dto.Response[map[string]string]
// @Failure      400  {object}  dto.Response[string]
// @Failure      403  {object}  dto.Response[string]
// @Failure      500  {object}  dto.Response[string]
// @Router       /auth/register [post]
func (ac *authController) Register(c *echo.Context) error {
	if ac.cfg.RegistrationDisabled {
		return renderApiError(c, http.StatusForbidden, errors.New("registration is disabled"))
	}

	var req dto.RegisterRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	email := strings.TrimSpace(req.Email)
	username := strings.TrimSpace(req.Username)
	displayName := strings.TrimSpace(req.Name)

	if displayName == "" {
		displayName = username
	}

	language := req.Language
	if language == "" {
		language = model.DefaultProfileLanguage
	}

	u := &model.User{
		UserData: model.UserData{
			Admin:  false,
			Active: ac.cfg.AutoActivateUsers,
		},
		UserSecrets: model.UserSecrets{Email: email},
	}

	u.ResetDefaults()
	u.Language = language

	u.Profile.Username = username
	u.Profile.DisplayName = displayName

	if err := u.SetPassword(req.Password); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	if ac.cfg.ActivityPubActive {
		u.ActivityPub = true
		u.DefaultWorkoutVisibility = model.WorkoutVisibilityFollowers
		u.Profile.User = u

		if err := u.Profile.GenerateActivityPubKeys(false); err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	if err := ac.userRepo.Create(c.Request().Context(), u); err != nil {
		if errors.Is(err, repository.ErrConflict) {
			return renderApiError(c, http.StatusConflict, errors.New("account could not be created with the provided details"))
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if !u.Active && ac.cfg.AdminEmail != "" {
		subject := "New user registration requires activation"
		msg := fmt.Sprintf("A new user %s (%s) has registered and requires account activation.", u.Profile.Username, u.Email)
		_ = ac.notificationService.SendAdminEmail(c.Request().Context(), subject, msg)
	}

	if u.Active {
		return c.JSON(http.StatusCreated, dto.Response[map[string]string]{
			Results: map[string]string{
				"message": "Your account has been created and is ready to sign in",
			},
		})
	}

	return c.JSON(http.StatusCreated, dto.Response[map[string]string]{
		Results: map[string]string{
			"message": "Your account has been created but needs to be activated",
		},
	})
}

// ListSessions returns active sessions and connected OAuth apps for the current user.
func (ac *authController) ListSessions(c *echo.Context) error {
	u := currentUser(c)
	if u.IsAnonymous() {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	sessions, err := ac.sessionRepo.ListActiveSessionsByUser(c.Request().Context(), u.ID, time.Now().UTC())
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	currentSID, _ := c.Get("auth_session_id").(string)
	res := make([]dto.AuthSessionResponse, 0, len(sessions))
	for _, s := range sessions {
		res = append(res, dto.AuthSessionResponse{
			ID:         s.ID,
			ClientID:   s.ClientID,
			ClientName: s.ClientName,
			DeviceName: s.DeviceName,
			UserAgent:  s.UserAgent,
			IPAddress:  s.IPAddress,
			Scope:      s.Scope,
			LastUsedAt: s.LastUsedAt,
			ExpiresAt:  s.ExpiresAt,
			CreatedAt:  s.CreatedAt,
			IsCurrent:  currentSID != "" && s.ID == currentSID,
		})
	}

	return c.JSON(http.StatusOK, dto.Response[[]dto.AuthSessionResponse]{Results: res})
}

// RevokeSession revokes an active session belonging to the current user.
func (ac *authController) RevokeSession(c *echo.Context) error {
	u := currentUser(c)
	if u.IsAnonymous() {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	sessionID := strings.TrimSpace(c.Param("id"))
	if sessionID == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("session id is required"))
	}

	if err := ac.sessionRepo.RevokeSessionByID(c.Request().Context(), u.ID, sessionID, time.Now().UTC()); err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "session revoked"},
	})
}

// FediverseStart initiates a Fediverse OAuth 2.0 login, registration, or account link flow.
func (ac *authController) FediverseStart(c *echo.Context) error {
	if !ac.cfg.FediverseLoginEnabled {
		return renderApiError(c, http.StatusForbidden, service.ErrFediverseDisabled)
	}

	var req dto.FediverseStartRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	instanceURL, err := ac.fediverseAuthService.NormalizeInstance(c.Request().Context(), req.HandleOrDomain)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	state, err := ac.tokenService.GenerateOpaqueToken(24)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}
	codeVerifier := oauth2.GenerateVerifier()

	redirectURI := ac.fediverseCallbackURI(c)
	authorizeURL, err := ac.fediverseAuthService.BuildAuthorizeURL(
		c.Request().Context(),
		instanceURL,
		redirectURI,
		state,
		codeVerifier,
	)
	if err != nil {
		return renderApiError(c, http.StatusBadGateway, err)
	}

	ctx := c.Request().Context()
	ac.sessionManager.Put(ctx, fediverseSessionStateKey, state)
	ac.sessionManager.Put(ctx, fediverseSessionVerifierKey, codeVerifier)
	ac.sessionManager.Put(ctx, fediverseSessionInstanceKey, instanceURL)
	ac.sessionManager.Put(ctx, fediverseSessionReturnURLKey, sanitizeReturnURL(req.ReturnURL, "/feed"))

	if req.LinkAccount {
		u := currentUser(c)
		if u.IsAnonymous() || !u.IsActive() {
			return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
		}
		ac.sessionManager.Put(ctx, fediverseSessionLinkUserKey, u.ID)
	} else {
		ac.sessionManager.Remove(ctx, fediverseSessionLinkUserKey)
	}

	return c.JSON(http.StatusOK, dto.Response[dto.FediverseStartResponse]{
		Results: dto.FediverseStartResponse{
			AuthorizeURL: authorizeURL,
		},
	})
}

// FediverseCallback completes Fediverse OAuth 2.0 login, registration, or linking.
//
//nolint:gocyclo // handles OAuth validation, user lookup/creation, and session setup
func (ac *authController) FediverseCallback(c *echo.Context) error {
	ctx := c.Request().Context()

	if errParam := strings.TrimSpace(c.QueryParam("error")); errParam != "" {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect(errParam))
	}

	expectedState := ac.sessionManager.GetString(ctx, fediverseSessionStateKey)
	codeVerifier := ac.sessionManager.GetString(ctx, fediverseSessionVerifierKey)
	instanceURL := ac.sessionManager.GetString(ctx, fediverseSessionInstanceKey)
	returnURL := sanitizeReturnURL(ac.sessionManager.GetString(ctx, fediverseSessionReturnURLKey), "/feed")
	linkUserID, _ := ac.sessionManager.Get(ctx, fediverseSessionLinkUserKey).(uint64)

	ac.clearFediverseSession(c)

	state := strings.TrimSpace(c.QueryParam("state"))
	code := strings.TrimSpace(c.QueryParam("code"))
	if expectedState == "" || state != expectedState || code == "" || instanceURL == "" || codeVerifier == "" {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Invalid or expired Fediverse login state"))
	}

	acct, err := ac.fediverseAuthService.ExchangeAndVerify(
		ctx,
		instanceURL,
		ac.fediverseCallbackURI(c),
		code,
		codeVerifier,
	)
	if err != nil {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Failed to verify Fediverse account"))
	}

	parsedInstance, _ := url.Parse(instanceURL)
	instanceHost := strings.ToLower(parsedInstance.Host)

	if linkUserID > 0 {
		return ac.handleFediverseLink(c, linkUserID, instanceHost, acct)
	}

	existingUser, err := ac.userRepo.GetByIdentity(ctx, "fediverse", instanceHost, acct.ID)
	if err == nil && existingUser != nil {
		if !existingUser.IsActive() {
			return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Your account is not active yet"))
		}
		if err := ac.issueWebSession(c, existingUser); err != nil {
			return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Failed to create session"))
		}
		return c.Redirect(http.StatusFound, returnURL)
	}

	if ac.cfg.RegistrationDisabled {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Registration is disabled"))
	}

	newUser, err := ac.registerFediverseUser(ctx, instanceHost, acct)
	if err != nil {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Failed to create account from Fediverse"))
	}

	if !newUser.Active && ac.cfg.AdminEmail != "" {
		subject := "New Fediverse user registration requires activation"
		msg := fmt.Sprintf("A new user %s (@%s@%s) has registered via Fediverse and requires account activation.", newUser.Profile.Username, acct.Username, instanceHost)
		_ = ac.notificationService.SendAdminEmail(ctx, subject, msg)
	}

	if newUser.Active {
		if err := ac.issueWebSession(c, newUser); err != nil {
			return c.Redirect(http.StatusFound, ac.loginErrorRedirect("Failed to create session"))
		}
		return c.Redirect(http.StatusFound, returnURL)
	}

	return c.Redirect(http.StatusFound, ac.webPath("/login?registered=pending"))
}

// UnlinkIdentity removes a linked external identity from the current user.
func (ac *authController) UnlinkIdentity(c *echo.Context) error {
	u := currentUser(c)
	if u.IsAnonymous() {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid identity id"))
	}

	if u.Password == "" && len(u.Identities) <= 1 {
		return renderApiError(c, http.StatusBadRequest, errors.New("cannot unlink last authentication method without setting a password"))
	}

	if err := ac.sessionRepo.DeleteUserIdentity(c.Request().Context(), u.ID, id); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]string]{
		Results: map[string]string{"message": "identity unlinked"},
	})
}

func (ac *authController) handleFediverseLink(c *echo.Context, userID uint64, instanceHost string, acct *service.FediverseAccount) error {
	ctx := c.Request().Context()
	user, err := ac.userRepo.GetByID(ctx, userID)
	if err != nil || !user.IsActive() {
		return c.Redirect(http.StatusFound, ac.loginErrorRedirect("User account not found or inactive"))
	}

	if existing, err := ac.sessionRepo.GetUserIdentity(ctx, "fediverse", instanceHost, acct.ID); err == nil && existing != nil {
		if existing.UserID != user.ID {
			return c.Redirect(http.StatusFound, ac.webPath("/profile?error="+url.QueryEscape("Fediverse account is already linked to another user")))
		}
		return c.Redirect(http.StatusFound, ac.webPath("/profile?fediverse_linked=1"))
	}

	identity := &model.UserIdentity{
		UserID:          user.ID,
		Provider:        "fediverse",
		Instance:        instanceHost,
		ProviderSubject: acct.ID,
		Username:        acct.Username,
		DisplayName:     acct.DisplayName,
		AvatarURL:       acct.Avatar,
		ProfileURL:      acct.URL,
	}
	if err := ac.sessionRepo.CreateUserIdentity(ctx, identity); err != nil {
		return c.Redirect(http.StatusFound, ac.webPath("/profile?error="+url.QueryEscape("Failed to link Fediverse account")))
	}

	return c.Redirect(http.StatusFound, ac.webPath("/profile?fediverse_linked=1"))
}

func (ac *authController) registerFediverseUser(ctx context.Context, instanceHost string, acct *service.FediverseAccount) (*model.User, error) {
	username := ac.uniqueUsername(ctx, acct.Username)
	displayName := strings.TrimSpace(acct.DisplayName)
	if displayName == "" {
		displayName = username
	}

	u := &model.User{
		UserData: model.UserData{
			Admin:  false,
			Active: ac.cfg.AutoActivateUsers,
		},
	}
	u.ResetDefaults()
	u.Profile.Username = username
	u.Profile.DisplayName = displayName

	if ac.cfg.ActivityPubActive {
		u.ActivityPub = true
		u.DefaultWorkoutVisibility = model.WorkoutVisibilityFollowers
		u.Profile.User = u
		if err := u.Profile.GenerateActivityPubKeys(false); err != nil {
			return nil, err
		}
	}

	err := ac.txm.WithTx(ctx, func(txCtx context.Context, _ *sqlc.Queries) error {
		if err := ac.userRepo.Create(txCtx, u); err != nil {
			return err
		}
		identity := &model.UserIdentity{
			UserID:          u.ID,
			Provider:        "fediverse",
			Instance:        instanceHost,
			ProviderSubject: acct.ID,
			Username:        acct.Username,
			DisplayName:     displayName,
			AvatarURL:       acct.Avatar,
			ProfileURL:      acct.URL,
		}
		return ac.sessionRepo.CreateUserIdentity(txCtx, identity)
	})
	if err != nil {
		return nil, err
	}

	return u, nil
}

func (ac *authController) uniqueUsername(ctx context.Context, base string) string {
	clean := strings.TrimSpace(base)
	if clean == "" {
		clean = "user"
	}
	if _, err := ac.userRepo.GetByUsername(ctx, clean); err != nil {
		return clean
	}
	for range 5 {
		buf := make([]byte, 2)
		_, _ = rand.Read(buf)
		candidate := clean + "_" + hex.EncodeToString(buf)
		if _, err := ac.userRepo.GetByUsername(ctx, candidate); err != nil {
			return candidate
		}
	}
	return clean + "_" + strconv.FormatInt(time.Now().Unix(), 10)
}

func (ac *authController) issueWebSession(c *echo.Context, user *model.User) error {
	pair, err := ac.tokenService.CreateSessionAndTokens(c.Request().Context(), user, service.CreateSessionOptions{
		ClientName: "Web Browser",
		UserAgent:  c.Request().UserAgent(),
		IPAddress:  c.RealIP(),
		Scope:      "read write",
	})
	if err != nil {
		return err
	}

	ac.setAuthCookies(c, pair)
	ac.sessionManager.Put(c.Request().Context(), "user_id", user.ID)

	return nil
}

func (ac *authController) setAuthCookies(c *echo.Context, pair *service.SessionTokenPair) {
	secure := ac.isSecureRequest(c)
	c.SetCookie(&http.Cookie{ // #nosec G124 -- Secure is set dynamically based on TLS/HTTPS request state
		Name:     AccessTokenCookieName,
		Value:    pair.AccessToken,
		Path:     "/",
		Expires:  pair.AccessExpiresAt,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
	c.SetCookie(&http.Cookie{ // #nosec G124 -- Secure is set dynamically based on TLS/HTTPS request state
		Name:     RefreshTokenCookieName,
		Value:    pair.RefreshToken,
		Path:     "/",
		Expires:  pair.RefreshExpiresAt,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (ac *authController) clearAuthCookies(c *echo.Context) {
	secure := ac.isSecureRequest(c)
	past := time.Unix(0, 0).UTC()
	for _, name := range []string{AccessTokenCookieName, RefreshTokenCookieName, LegacyTokenCookieName} {
		c.SetCookie(&http.Cookie{ // #nosec G124 -- Secure is set dynamically based on TLS/HTTPS request state
			Name:     name,
			Value:    "",
			Path:     "/",
			Expires:  past,
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func (ac *authController) isSecureRequest(c *echo.Context) bool {
	if ac.cfg.Dev {
		return false
	}
	if c.Request().TLS != nil {
		return true
	}
	return strings.EqualFold(c.Request().Header.Get("X-Forwarded-Proto"), "https")
}

func (ac *authController) clearFediverseSession(c *echo.Context) {
	ctx := c.Request().Context()
	ac.sessionManager.Remove(ctx, fediverseSessionStateKey)
	ac.sessionManager.Remove(ctx, fediverseSessionVerifierKey)
	ac.sessionManager.Remove(ctx, fediverseSessionInstanceKey)
	ac.sessionManager.Remove(ctx, fediverseSessionReturnURLKey)
	ac.sessionManager.Remove(ctx, fediverseSessionLinkUserKey)
}

func (ac *authController) fediverseCallbackURI(c *echo.Context) string {
	base := strings.TrimRight(ac.tokenService.Issuer(), "/")
	if base == "aepyornis" {
		scheme := "http"
		if ac.isSecureRequest(c) {
			scheme = "https"
		}
		base = scheme + "://" + c.Request().Host
	}
	return base + ac.webPath("/api/v2/auth/fediverse/callback")
}

func (ac *authController) webPath(p string) string {
	root := strings.TrimSuffix("/"+strings.TrimPrefix(ac.cfg.WebRoot, "/"), "/")
	if root == "" {
		return p
	}
	return root + p
}

func (ac *authController) loginErrorRedirect(msg string) string {
	return ac.webPath("/login?error=" + url.QueryEscape(msg))
}

func sanitizeReturnURL(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n\t") {
		return fallback
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(parsed.Path, "//") {
		return fallback
	}
	return raw
}

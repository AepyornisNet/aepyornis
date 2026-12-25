package controller

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

const oauthCodeTTL = 5 * time.Minute

type OAuthController interface {
	AuthorizationServerMetadata(c *echo.Context) error
	RegisterClient(c *echo.Context) error
	GetClientInfo(c *echo.Context) error
	AuthorizeGet(c *echo.Context) error
	AuthorizeApprove(c *echo.Context) error
	Token(c *echo.Context) error
	Revoke(c *echo.Context) error
}

type oauthController struct {
	cfg          *config.Config
	userRepo     repository.User
	sessionRepo  repository.AuthSession
	tokenService service.TokenService
}

func NewOAuthController(injector do.Injector) OAuthController {
	return &oauthController{
		cfg:          do.MustInvoke[*config.Config](injector),
		userRepo:     do.MustInvoke[repository.User](injector),
		sessionRepo:  do.MustInvoke[repository.AuthSession](injector),
		tokenService: do.MustInvoke[service.TokenService](injector),
	}
}

// AuthorizationServerMetadata serves RFC 8414 OAuth 2.0 Authorization Server Metadata.
func (oc *oauthController) AuthorizationServerMetadata(c *echo.Context) error {
	base := oc.baseURL(c)
	return c.JSON(http.StatusOK, dto.OAuthServerMetadata{
		Issuer:                            oc.tokenService.Issuer(),
		AuthorizationEndpoint:             base + oc.webPath("/oauth/authorize"),
		TokenEndpoint:                     base + oc.webPath("/oauth/token"),
		RegistrationEndpoint:              base + oc.webPath("/oauth/register"),
		RevocationEndpoint:                base + oc.webPath("/oauth/revoke"),
		ResponseTypesSupported:            []string{"code"},
		GrantTypesSupported:               []string{"authorization_code", "refresh_token"},
		CodeChallengeMethodsSupported:     []string{"S256"},
		TokenEndpointAuthMethodsSupported: []string{"none"},
		ScopesSupported:                   []string{"read", "write"},
	})
}

// RegisterClient implements RFC 7591 Dynamic Client Registration for public PKCE clients.
func (oc *oauthController) RegisterClient(c *echo.Context) error {
	var req dto.OAuthRegisterRequest
	if err := c.Bind(&req); err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_client_metadata", err.Error())
	}
	if err := c.Validate(&req); err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_client_metadata", err.Error())
	}

	cleanURIs := make([]string, 0, len(req.RedirectURIs))
	for _, rawURI := range req.RedirectURIs {
		trimmed := strings.TrimSpace(rawURI)
		if !isValidOAuthRedirectURI(trimmed) {
			return oc.oauthError(c, http.StatusBadRequest, "invalid_redirect_uri", "unsupported or unsafe redirect_uri: "+trimmed)
		}
		cleanURIs = append(cleanURIs, trimmed)
	}

	clientURI := strings.TrimSpace(req.ClientURI)
	if clientURI != "" && !isValidOAuthClientURI(clientURI) {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_client_metadata", "unsupported or unsafe client_uri")
	}

	scopes, err := normalizeOAuthScopes(req.Scope, "read write")
	if err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_client_metadata", err.Error())
	}

	clientID := "app_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	client := &model.OAuthClient{
		ClientID:     clientID,
		ClientName:   strings.TrimSpace(req.ClientName),
		ClientURI:    clientURI,
		RedirectURIs: cleanURIs,
		Scopes:       scopes,
		IsPublic:     true,
	}
	if err := oc.sessionRepo.CreateOAuthClient(c.Request().Context(), client); err != nil {
		return oc.oauthError(c, http.StatusInternalServerError, "server_error", "failed to register client")
	}

	return c.JSON(http.StatusCreated, dto.OAuthRegisterResponse{
		ClientID:                client.ClientID,
		ClientName:              client.ClientName,
		ClientURI:               client.ClientURI,
		RedirectURIs:            cleanURIs,
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		Scope:                   client.Scopes,
		TokenEndpointAuthMethod: "none",
		ClientIDIssuedAt:        time.Now().UTC().Unix(),
	})
}

// GetClientInfo returns public metadata about a registered OAuth client for the consent UI.
func (oc *oauthController) GetClientInfo(c *echo.Context) error {
	clientID := strings.TrimSpace(c.QueryParam("client_id"))
	if clientID == "" {
		return renderApiError(c, http.StatusBadRequest, errors.New("client_id is required"))
	}

	client, err := oc.sessionRepo.GetOAuthClientByID(c.Request().Context(), clientID)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, errors.New("oauth client not found"))
	}

	return c.JSON(http.StatusOK, dto.Response[map[string]any]{
		Results: map[string]any{
			"client_id":     client.ClientID,
			"client_name":   client.ClientName,
			"client_uri":    client.ClientURI,
			"redirect_uris": client.RedirectURIs,
			"scopes":        client.Scopes,
		},
	})
}

// AuthorizeGet validates the OAuth 2.0 authorization request and routes the user
// to either the login screen or the Angular consent screen.
func (oc *oauthController) AuthorizeGet(c *echo.Context) error {
	clientID := strings.TrimSpace(c.QueryParam("client_id"))
	redirectURI := strings.TrimSpace(c.QueryParam("redirect_uri"))
	responseType := strings.TrimSpace(c.QueryParam("response_type"))
	codeChallenge := strings.TrimSpace(c.QueryParam("code_challenge"))
	codeChallengeMethod := strings.TrimSpace(c.QueryParam("code_challenge_method"))
	scope := strings.TrimSpace(c.QueryParam("scope"))
	state := strings.TrimSpace(c.QueryParam("state"))

	client, err := oc.validateAuthorizeParams(c.Request().Context(), clientID, redirectURI, responseType, codeChallenge, codeChallengeMethod)
	if err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}

	scope, err = normalizeOAuthScopes(scope, client.Scopes)
	if err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}

	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", responseType)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", codeChallengeMethod)
	q.Set("scope", scope)
	if state != "" {
		q.Set("state", state)
	}

	// Check if user has a valid access or refresh cookie; if not, redirect to /login with returnUrl.
	if !oc.hasAuthenticatedCookie(c) {
		returnURL := oc.webPath("/oauth/authorize?") + q.Encode()
		return c.Redirect(http.StatusFound, oc.webPath("/login?returnUrl="+url.QueryEscape(returnURL)))
	}

	return c.Redirect(http.StatusFound, oc.webPath("/oauth/consent?"+q.Encode()))
}

// AuthorizeApprove issues a single-use PKCE authorization code for an authenticated user.
func (oc *oauthController) AuthorizeApprove(c *echo.Context) error {
	u := currentUser(c)
	if u.IsAnonymous() || !u.IsActive() {
		return renderApiError(c, http.StatusUnauthorized, dto.ErrNotAuthorized)
	}

	var req dto.OAuthAuthorizeApproveRequest
	if err := c.Bind(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}
	if err := c.Validate(&req); err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	client, err := oc.validateAuthorizeParams(c.Request().Context(), req.ClientID, req.RedirectURI, "code", req.CodeChallenge, req.CodeChallengeMethod)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	scope, err := normalizeOAuthScopes(req.Scope, client.Scopes)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	rawCode, err := oc.tokenService.GenerateOpaqueToken(32)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	authCode := &model.OAuthAuthorizationCode{
		CodeHash:            oc.tokenService.HashToken(rawCode),
		ClientID:            client.ClientID,
		UserID:              u.ID,
		RedirectURI:         req.RedirectURI,
		Scope:               scope,
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: req.CodeChallengeMethod,
		ExpiresAt:           time.Now().UTC().Add(oauthCodeTTL),
	}
	if err := oc.sessionRepo.CreateAuthCode(c.Request().Context(), authCode); err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	redirectParsed, err := url.Parse(req.RedirectURI)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid redirect_uri"))
	}
	q := redirectParsed.Query()
	q.Set("code", rawCode)
	if req.State != "" {
		q.Set("state", req.State)
	}
	redirectParsed.RawQuery = q.Encode()

	return c.JSON(http.StatusOK, dto.Response[dto.OAuthAuthorizeApproveResponse]{
		Results: dto.OAuthAuthorizeApproveResponse{
			RedirectTo: redirectParsed.String(),
		},
	})
}

// Token implements RFC 6749 token exchange for authorization_code (with PKCE) and refresh_token.
func (oc *oauthController) Token(c *echo.Context) error {
	var req dto.OAuthTokenRequest
	if err := c.Bind(&req); err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_request", err.Error())
	}

	switch req.GrantType {
	case "authorization_code":
		return oc.handleAuthorizationCodeGrant(c, &req)
	case "refresh_token":
		return oc.handleRefreshTokenGrant(c, &req)
	default:
		return oc.oauthError(c, http.StatusBadRequest, "unsupported_grant_type", "unsupported grant_type")
	}
}

// Revoke implements RFC 7009 token revocation.
func (oc *oauthController) Revoke(c *echo.Context) error {
	var req dto.OAuthRevokeRequest
	if err := c.Bind(&req); err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	if strings.TrimSpace(req.Token) == "" {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_request", "token is required")
	}

	_ = oc.tokenService.RevokeByRefreshToken(c.Request().Context(), req.Token)
	return c.NoContent(http.StatusOK)
}

func (oc *oauthController) handleAuthorizationCodeGrant(c *echo.Context, req *dto.OAuthTokenRequest) error {
	if req.Code == "" || req.ClientID == "" || req.RedirectURI == "" || req.CodeVerifier == "" {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_request", "missing required authorization_code parameters")
	}

	client, err := oc.sessionRepo.GetOAuthClientByID(c.Request().Context(), req.ClientID)
	if err != nil {
		return oc.oauthError(c, http.StatusUnauthorized, "invalid_client", "unknown client_id")
	}

	authCode, err := oc.sessionRepo.ConsumeAuthCode(c.Request().Context(), oc.tokenService.HashToken(req.Code), time.Now().UTC())
	if err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
	}

	if authCode.ClientID != client.ClientID || authCode.RedirectURI != req.RedirectURI {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "client_id or redirect_uri mismatch")
	}

	if !oc.tokenService.VerifyPKCE(req.CodeVerifier, authCode.CodeChallenge, authCode.CodeChallengeMethod) {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "PKCE verification failed")
	}

	user, err := oc.userRepo.GetByID(c.Request().Context(), authCode.UserID)
	if err != nil || !user.IsActive() {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "user account is inactive")
	}

	clientID := client.ClientID
	pair, err := oc.tokenService.CreateSessionAndTokens(c.Request().Context(), user, service.CreateSessionOptions{
		ClientID:   &clientID,
		ClientName: client.ClientName,
		UserAgent:  c.Request().UserAgent(),
		IPAddress:  c.RealIP(),
		Scope:      authCode.Scope,
	})
	if err != nil {
		return oc.oauthError(c, http.StatusInternalServerError, "server_error", "failed to issue tokens")
	}

	return c.JSON(http.StatusOK, dto.OAuthTokenResponse{
		AccessToken:  pair.AccessToken,
		TokenType:    "Bearer",
		ExpiresIn:    pair.ExpiresIn,
		RefreshToken: pair.RefreshToken,
		Scope:        pair.Scope,
	})
}

func (oc *oauthController) handleRefreshTokenGrant(c *echo.Context, req *dto.OAuthTokenRequest) error {
	if strings.TrimSpace(req.RefreshToken) == "" {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_request", "refresh_token is required")
	}

	pair, session, err := oc.tokenService.RefreshTokens(c.Request().Context(), req.RefreshToken)
	if err != nil {
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "refresh_token is invalid or revoked")
	}

	if session.ClientID != nil && *session.ClientID != "" {
		if strings.TrimSpace(req.ClientID) == "" || *session.ClientID != strings.TrimSpace(req.ClientID) {
			_ = oc.sessionRepo.RevokeSessionByID(c.Request().Context(), session.UserID, session.ID, time.Now().UTC())
			return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "client_id mismatch")
		}
	}

	user, err := oc.userRepo.GetByID(c.Request().Context(), session.UserID)
	if err != nil || !user.IsActive() {
		_ = oc.sessionRepo.RevokeSessionByID(c.Request().Context(), session.UserID, session.ID, time.Now().UTC())
		return oc.oauthError(c, http.StatusBadRequest, "invalid_grant", "user account is inactive")
	}

	return c.JSON(http.StatusOK, dto.OAuthTokenResponse{
		AccessToken:  pair.AccessToken,
		TokenType:    "Bearer",
		ExpiresIn:    pair.ExpiresIn,
		RefreshToken: pair.RefreshToken,
		Scope:        pair.Scope,
	})
}

func (oc *oauthController) validateAuthorizeParams(ctx context.Context, clientID, redirectURI, responseType, codeChallenge, method string) (*model.OAuthClient, error) {
	if clientID == "" {
		return nil, errors.New("client_id is required")
	}
	if responseType != "code" {
		return nil, errors.New("response_type must be code")
	}
	if codeChallenge == "" || method != "S256" {
		return nil, errors.New("PKCE code_challenge with S256 method is required")
	}

	client, err := oc.sessionRepo.GetOAuthClientByID(ctx, clientID)
	if err != nil {
		return nil, errors.New("unknown client_id")
	}

	if !slices.Contains(client.RedirectURIs, redirectURI) {
		return nil, errors.New("redirect_uri is not registered for this client")
	}

	return client, nil
}

func (oc *oauthController) hasAuthenticatedCookie(c *echo.Context) bool {
	if accessCookie, err := c.Cookie(AccessTokenCookieName); err == nil && strings.TrimSpace(accessCookie.Value) != "" {
		if _, _, err := oc.tokenService.ValidateAccessToken(c.Request().Context(), accessCookie.Value); err == nil {
			return true
		}
	}
	if refreshCookie, err := c.Cookie(RefreshTokenCookieName); err == nil && strings.TrimSpace(refreshCookie.Value) != "" {
		if sess, err := oc.sessionRepo.GetSessionByRefreshHash(c.Request().Context(), oc.tokenService.HashToken(refreshCookie.Value)); err == nil && sess.IsActive(time.Now().UTC()) {
			return true
		}
	}
	return false
}

func (oc *oauthController) oauthError(c *echo.Context, status int, code, desc string) error {
	return c.JSON(status, map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func (oc *oauthController) baseURL(c *echo.Context) string {
	issuer := oc.tokenService.Issuer()
	if issuer != "aepyornis" {
		return strings.TrimRight(issuer, "/")
	}
	scheme := "http"
	if c.Request().TLS != nil || strings.EqualFold(c.Request().Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + c.Request().Host
}

func (oc *oauthController) webPath(p string) string {
	root := strings.TrimSuffix("/"+strings.TrimPrefix(oc.cfg.WebRoot, "/"), "/")
	if root == "" {
		return p
	}
	return root + p
}

func isValidOAuthClientURI(raw string) bool {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return true
	case "http":
		host := strings.ToLower(u.Hostname())
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		return false
	}
}

func normalizeOAuthScopes(requested, allowed string) (string, error) {
	supported := map[string]bool{"read": true, "write": true}

	allowedSet := make(map[string]bool)
	for _, s := range strings.Fields(allowed) {
		if supported[s] {
			allowedSet[s] = true
		}
	}
	if len(allowedSet) == 0 {
		allowedSet["read"] = true
		allowedSet["write"] = true
	}

	reqFields := strings.Fields(requested)
	if len(reqFields) == 0 {
		out := make([]string, 0, 2)
		for _, s := range []string{"read", "write"} {
			if allowedSet[s] {
				out = append(out, s)
			}
		}
		return strings.Join(out, " "), nil
	}

	seen := make(map[string]bool, len(reqFields))
	out := make([]string, 0, len(reqFields))
	for _, s := range reqFields {
		if !supported[s] || !allowedSet[s] {
			return "", errors.New("requested scope is unsupported or exceeds client permissions")
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return strings.Join(out, " "), nil
}

func isValidOAuthRedirectURI(raw string) bool {
	if raw == "" || strings.Contains(raw, "*") || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "javascript", "data", "vbscript", "file":
		return false
	case "https":
		return u.Host != ""
	case "http":
		host := strings.ToLower(u.Hostname())
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		// Native mobile custom URL scheme (e.g., aepyornis://callback)
		return u.Host != "" || u.Path != ""
	}
}

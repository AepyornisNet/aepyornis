package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
	"golang.org/x/oauth2"
)

const fediverseProviderName = "fediverse"

var (
	ErrFediverseDisabled        = errors.New("fediverse login is disabled")
	ErrInvalidFediverseInstance = errors.New("invalid fediverse instance or handle")
	ErrBlockedFediverseInstance = errors.New("fediverse instance resolves to a disallowed address")
)

type FediverseAccount struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Acct        string `json:"acct"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar"`
	URL         string `json:"url"`
}

type fediverseOAuthMetadata struct {
	AuthURL              string
	TokenURL             string
	RegistrationEndpoint string
}

type FediverseAuthService interface {
	NormalizeInstance(ctx context.Context, handleOrDomain string) (string, error)
	BuildAuthorizeURL(ctx context.Context, instance, redirectURI, state, codeVerifier string) (string, error)
	ExchangeAndVerify(ctx context.Context, instance, redirectURI, code, codeVerifier string) (*FediverseAccount, error)
}

type fediverseAuthService struct {
	cfg         *config.Config
	sessionRepo repository.AuthSession
	httpClient  *http.Client
	allowLocal  bool
}

func NewFediverseAuthService(injector do.Injector) (FediverseAuthService, error) {
	return &fediverseAuthService{
		cfg:         do.MustInvoke[*config.Config](injector),
		sessionRepo: do.MustInvoke[repository.AuthSession](injector),
		httpClient:  activitypub.NewHTTPClient(false, "Aepyornis/1.0").StandardClient(),
	}, nil
}

// NewFediverseAuthServiceWithClient constructs a FediverseAuthService for testing.
func NewFediverseAuthServiceWithClient(cfg *config.Config, sessionRepo repository.AuthSession, httpClient *http.Client, allowLocal bool) FediverseAuthService {
	return &fediverseAuthService{
		cfg:         cfg,
		sessionRepo: sessionRepo,
		httpClient:  httpClient,
		allowLocal:  allowLocal,
	}
}

func (s *fediverseAuthService) NormalizeInstance(ctx context.Context, handleOrDomain string) (string, error) {
	raw := strings.TrimSpace(handleOrDomain)
	if raw == "" {
		return "", ErrInvalidFediverseInstance
	}

	var acctHandle string
	if strings.Contains(raw, "@") && !strings.Contains(raw, "://") {
		clean := strings.TrimPrefix(raw, "@")
		parts := strings.Split(clean, "@")
		if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
			return "", ErrInvalidFediverseInstance
		}
		acctHandle = clean
		raw = parts[1]
	}

	baseURL, err := s.validateAndNormalizeURL(raw)
	if err != nil {
		return "", err
	}

	// Best-effort WebFinger resolution if a full @user@domain handle was provided,
	// so delegated domains resolve to their canonical Fediverse instance.
	if acctHandle != "" {
		if resolved := s.resolveWebFingerInstance(ctx, baseURL, acctHandle); resolved != "" {
			if validated, valErr := s.validateAndNormalizeURL(resolved); valErr == nil {
				return validated, nil
			}
		}
	}

	return baseURL, nil
}

func (s *fediverseAuthService) validateAndNormalizeURL(raw string) (string, error) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", ErrInvalidFediverseInstance
	}

	if u.Scheme != "https" && !(s.allowLocal && u.Scheme == "http") {
		return "", ErrInvalidFediverseInstance
	}

	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", ErrInvalidFediverseInstance
	}

	if !s.allowLocal {
		if err := validatePublicHost(host); err != nil {
			return "", err
		}
	}

	if u.Port() != "" {
		return u.Scheme + "://" + host + ":" + u.Port(), nil
	}
	return u.Scheme + "://" + host, nil
}

func (s *fediverseAuthService) resolveWebFingerInstance(ctx context.Context, baseURL, acctHandle string) string {
	wfURL := baseURL + "/.well-known/webfinger?resource=" + url.QueryEscape("acct:"+acctHandle)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wfURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/jrd+json, application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}

	var jrd struct {
		Links []struct {
			Rel  string `json:"rel"`
			Href string `json:"href"`
		} `json:"links"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&jrd); err != nil {
		return ""
	}

	for _, l := range jrd.Links {
		if l.Rel == "self" && l.Href != "" {
			if u, err := url.Parse(l.Href); err == nil && u.Host != "" {
				return u.Scheme + "://" + u.Host
			}
		}
	}
	return ""
}

func validatePublicHost(host string) error {
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return ErrBlockedFediverseInstance
	}

	if ip := net.ParseIP(host); ip != nil {
		if isPrivateOrLoopback(ip) {
			return ErrBlockedFediverseInstance
		}
		return nil
	}

	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return ErrInvalidFediverseInstance
	}
	for _, ip := range ips {
		if isPrivateOrLoopback(ip) {
			return ErrBlockedFediverseInstance
		}
	}
	return nil
}

func isPrivateOrLoopback(ip net.IP) bool {
	return activitypub.IsBlockedIP(ip)
}

func (s *fediverseAuthService) validateMetadataEndpoint(instanceBaseURL, rawEndpoint string) (string, bool) {
	trimmed := strings.TrimSpace(rawEndpoint)
	if trimmed == "" {
		return "", false
	}
	baseURL, err := url.Parse(instanceBaseURL)
	if err != nil || baseURL.Host == "" {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(s.allowLocal && scheme == "http") {
		return "", false
	}
	if !strings.EqualFold(u.Host, baseURL.Host) {
		return "", false
	}
	if !s.allowLocal {
		if err := validatePublicHost(strings.ToLower(u.Hostname())); err != nil {
			return "", false
		}
	}
	return u.String(), true
}

func (s *fediverseAuthService) discoverOAuthMetadata(ctx context.Context, instanceBaseURL string) fediverseOAuthMetadata {
	meta := fediverseOAuthMetadata{
		AuthURL:  instanceBaseURL + "/oauth/authorize",
		TokenURL: instanceBaseURL + "/oauth/token",
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, instanceBaseURL+"/.well-known/oauth-authorization-server", nil)
	if err != nil {
		return meta
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return meta
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return meta
	}

	var doc struct {
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		RegistrationEndpoint  string `json:"registration_endpoint"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&doc); err != nil {
		return meta
	}

	if valid, ok := s.validateMetadataEndpoint(instanceBaseURL, doc.AuthorizationEndpoint); ok {
		meta.AuthURL = valid
	}
	if valid, ok := s.validateMetadataEndpoint(instanceBaseURL, doc.TokenEndpoint); ok {
		meta.TokenURL = valid
	}
	if valid, ok := s.validateMetadataEndpoint(instanceBaseURL, doc.RegistrationEndpoint); ok {
		meta.RegistrationEndpoint = valid
	}
	return meta
}

func (s *fediverseAuthService) getOrRegisterApp(ctx context.Context, instanceBaseURL, redirectURI string, meta fediverseOAuthMetadata) (*model.FederatedProviderApp, error) {
	u, err := url.Parse(instanceBaseURL)
	if err != nil {
		return nil, ErrInvalidFediverseInstance
	}
	instanceKey := strings.ToLower(u.Host)

	existing, err := s.sessionRepo.GetFederatedProviderApp(ctx, fediverseProviderName, instanceKey)
	if err == nil && existing != nil && existing.RedirectURI == redirectURI {
		return existing, nil
	}

	// Prefer Mastodon-compatible /api/v1/apps registration; if RFC 8414 registration_endpoint
	// is advertised and /api/v1/apps fails, fall back to RFC 7591 JSON registration.
	clientID, clientSecret, err := s.registerMastodonStyleApp(ctx, instanceBaseURL, redirectURI)
	if err != nil && meta.RegistrationEndpoint != "" {
		clientID, clientSecret, err = s.registerRFC7591App(ctx, meta.RegistrationEndpoint, redirectURI)
	}
	if err != nil {
		return nil, err
	}

	app := &model.FederatedProviderApp{
		Provider:     fediverseProviderName,
		Instance:     instanceKey,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURI:  redirectURI,
	}
	if err := s.sessionRepo.CreateFederatedProviderApp(ctx, app); err != nil {
		if loaded, loadErr := s.sessionRepo.GetFederatedProviderApp(ctx, fediverseProviderName, instanceKey); loadErr == nil {
			return loaded, nil
		}
		return nil, err
	}
	return app, nil
}

func (s *fediverseAuthService) registerMastodonStyleApp(ctx context.Context, instanceBaseURL, redirectURI string) (string, string, error) {
	form := url.Values{}
	form.Set("client_name", "Aepyornis Workout Tracker")
	form.Set("redirect_uris", redirectURI)
	form.Set("scopes", "read:accounts")
	if host := strings.TrimSpace(s.cfg.Host); host != "" {
		form.Set("website", "https://"+strings.TrimRight(host, "/"))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, instanceBaseURL+"/api/v1/apps", strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("register fediverse app: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("fediverse app registration failed (%d)", resp.StatusCode)
	}

	var appResp struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(body, &appResp); err != nil {
		return "", "", err
	}
	if appResp.ClientID == "" {
		return "", "", errors.New("fediverse app registration returned empty client_id")
	}
	return appResp.ClientID, appResp.ClientSecret, nil
}

func (s *fediverseAuthService) registerRFC7591App(ctx context.Context, registrationEndpoint, redirectURI string) (string, string, error) {
	payload, err := json.Marshal(map[string]any{
		"client_name":                "Aepyornis Workout Tracker",
		"redirect_uris":              []string{redirectURI},
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
		"scope":                      "read",
	})
	if err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registrationEndpoint, strings.NewReader(string(payload)))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("register oauth app: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("oauth app registration failed (%d)", resp.StatusCode)
	}

	var appResp struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(body, &appResp); err != nil {
		return "", "", err
	}
	if appResp.ClientID == "" {
		return "", "", errors.New("oauth app registration returned empty client_id")
	}
	return appResp.ClientID, appResp.ClientSecret, nil
}

func (s *fediverseAuthService) oauth2Config(app *model.FederatedProviderApp, redirectURI string, meta fediverseOAuthMetadata) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     app.ClientID,
		ClientSecret: app.ClientSecret,
		RedirectURL:  redirectURI,
		Scopes:       []string{"read:accounts"},
		Endpoint: oauth2.Endpoint{
			AuthURL:  meta.AuthURL,
			TokenURL: meta.TokenURL,
		},
	}
}

func (s *fediverseAuthService) BuildAuthorizeURL(ctx context.Context, instanceBaseURL, redirectURI, state, codeVerifier string) (string, error) {
	if !s.cfg.FediverseLoginEnabled {
		return "", ErrFediverseDisabled
	}

	meta := s.discoverOAuthMetadata(ctx, instanceBaseURL)
	app, err := s.getOrRegisterApp(ctx, instanceBaseURL, redirectURI, meta)
	if err != nil {
		return "", err
	}

	oauthCfg := s.oauth2Config(app, redirectURI, meta)
	return oauthCfg.AuthCodeURL(state, oauth2.S256ChallengeOption(codeVerifier)), nil
}

func (s *fediverseAuthService) ExchangeAndVerify(ctx context.Context, instanceBaseURL, redirectURI, code, codeVerifier string) (*FediverseAccount, error) {
	u, err := url.Parse(instanceBaseURL)
	if err != nil {
		return nil, ErrInvalidFediverseInstance
	}
	instanceKey := strings.ToLower(u.Host)

	app, err := s.sessionRepo.GetFederatedProviderApp(ctx, fediverseProviderName, instanceKey)
	if err != nil {
		return nil, fmt.Errorf("load fediverse app: %w", err)
	}

	meta := s.discoverOAuthMetadata(ctx, instanceBaseURL)
	oauthCfg := s.oauth2Config(app, redirectURI, meta)

	oauthCtx := context.WithValue(ctx, oauth2.HTTPClient, s.httpClient)
	tok, err := oauthCfg.Exchange(oauthCtx, code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return nil, fmt.Errorf("exchange fediverse code: %w", err)
	}

	client := oauthCfg.Client(oauthCtx, tok)
	verifyResp, err := client.Get(instanceBaseURL + "/api/v1/accounts/verify_credentials")
	if err != nil {
		return nil, fmt.Errorf("verify fediverse credentials: %w", err)
	}
	defer verifyResp.Body.Close()

	verifyBody, err := io.ReadAll(io.LimitReader(verifyResp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if verifyResp.StatusCode < 200 || verifyResp.StatusCode >= 300 {
		return nil, fmt.Errorf("fediverse verify_credentials failed (%d)", verifyResp.StatusCode)
	}

	var acct FediverseAccount
	if err := json.Unmarshal(verifyBody, &acct); err != nil {
		return nil, err
	}
	if acct.ID == "" || acct.Username == "" {
		return nil, errors.New("fediverse account payload missing id or username")
	}

	return &acct, nil
}

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

type memoryFederatedRepo struct {
	*memoryAuthSessionRepo
	apps map[string]*model.FederatedProviderApp
}

func newMemoryFederatedRepo() *memoryFederatedRepo {
	return &memoryFederatedRepo{
		memoryAuthSessionRepo: newMemoryAuthSessionRepo(),
		apps:                  make(map[string]*model.FederatedProviderApp),
	}
}

func (m *memoryFederatedRepo) GetFederatedProviderApp(_ context.Context, provider, instance string) (*model.FederatedProviderApp, error) {
	app, ok := m.apps[provider+":"+instance]
	if !ok {
		return nil, assert.AnError
	}
	return app, nil
}

func (m *memoryFederatedRepo) CreateFederatedProviderApp(_ context.Context, app *model.FederatedProviderApp) error {
	m.apps[app.Provider+":"+app.Instance] = app
	return nil
}

func TestFediverseAuthService_NormalizeInstanceAndSSRF(t *testing.T) {
	cfg := &config.Config{}
	svc := NewFediverseAuthServiceWithClient(cfg, newMemoryFederatedRepo(), http.DefaultClient, false)

	_, err := svc.NormalizeInstance(context.Background(), "http://localhost:3000")
	require.ErrorIs(t, err, ErrInvalidFediverseInstance)

	_, err = svc.NormalizeInstance(context.Background(), "https://127.0.0.1")
	require.ErrorIs(t, err, ErrBlockedFediverseInstance)

	_, err = svc.NormalizeInstance(context.Background(), "https://10.0.0.1")
	require.ErrorIs(t, err, ErrBlockedFediverseInstance)

	_, err = svc.NormalizeInstance(context.Background(), "alice@localhost")
	require.ErrorIs(t, err, ErrBlockedFediverseInstance)
}

func TestFediverseAuthService_DynamicAppAndOAuth2Exchange(t *testing.T) {
	var appRegisterCalls atomic.Int32
	var srvURL string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{
				"authorization_endpoint": srvURL + "/oauth/authorize",
				"token_endpoint":         srvURL + "/oauth/token",
			}))
		case "/api/v1/apps":
			appRegisterCalls.Add(1)
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{
				"client_id":     "fedi-cid",
				"client_secret": "fedi-csecret",
			}))
		case "/oauth/token":
			w.Header().Set("Content-Type", "application/json")
			assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{
				"access_token": "fedi-access-tok",
				"token_type":   "Bearer",
				"expires_in":   3600,
			}))
		case "/api/v1/accounts/verify_credentials":
			assert.Equal(t, "Bearer fedi-access-tok", r.Header.Get("Authorization"))
			assert.NoError(t, json.NewEncoder(w).Encode(FediverseAccount{
				ID:          "1099",
				Username:    "runner",
				Acct:        "runner",
				DisplayName: "Trail Runner",
				URL:         srvURL + "/@runner",
			}))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host: "tracker.example.com",
			},
			UserConfig: model.UserConfig{
				FediverseLoginEnabled: true,
			},
		},
	}
	repo := newMemoryFederatedRepo()
	svc := NewFediverseAuthServiceWithClient(cfg, repo, srv.Client(), true)

	disabledSvc := NewFediverseAuthServiceWithClient(&config.Config{}, repo, srv.Client(), true)
	_, err := disabledSvc.BuildAuthorizeURL(context.Background(), srv.URL, "https://tracker.example.com/api/v2/auth/fediverse/callback", "s", "v")
	require.ErrorIs(t, err, ErrFediverseDisabled)

	instance, err := svc.NormalizeInstance(context.Background(), srv.URL)
	require.NoError(t, err)

	verifier := oauth2.GenerateVerifier()
	redirectURI := "https://tracker.example.com/api/v2/auth/fediverse/callback"
	authURL, err := svc.BuildAuthorizeURL(context.Background(), instance, redirectURI, "state-123", verifier)
	require.NoError(t, err)
	assert.Contains(t, authURL, "/oauth/authorize?")
	assert.Contains(t, authURL, "client_id=fedi-cid")
	assert.Contains(t, authURL, "code_challenge_method=S256")
	assert.Equal(t, int32(1), appRegisterCalls.Load())

	// Second call uses cached app registration
	_, err = svc.BuildAuthorizeURL(context.Background(), instance, redirectURI, "state-456", verifier)
	require.NoError(t, err)
	assert.Equal(t, int32(1), appRegisterCalls.Load())

	acct, err := svc.ExchangeAndVerify(context.Background(), instance, redirectURI, "code-abc", verifier)
	require.NoError(t, err)
	assert.Equal(t, "1099", acct.ID)
	assert.Equal(t, "runner", acct.Username)
	assert.Equal(t, "Trail Runner", acct.DisplayName)
}

func TestFediverseAuthService_RejectsMaliciousOAuthMetadataEndpoints(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			metaDoc := map[string]string{ //nolint:gosec // test fixture OAuth metadata fields
				"authorization_endpoint": "javascript:alert(1)",
				"token_endpoint":         "http://169.254.169.254/latest/meta-data/",
				"registration_endpoint":  "http://127.0.0.1:6379/",
			}
			assert.NoError(t, json.NewEncoder(w).Encode(metaDoc))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	svc := &fediverseAuthService{
		cfg:         &config.Config{},
		sessionRepo: newMemoryFederatedRepo(),
		httpClient:  srv.Client(),
		allowLocal:  true,
	}

	meta := svc.discoverOAuthMetadata(context.Background(), srv.URL)
	assert.Equal(t, srv.URL+"/oauth/authorize", meta.AuthURL)
	assert.Equal(t, srv.URL+"/oauth/token", meta.TokenURL)
	assert.Empty(t, meta.RegistrationEndpoint)
}

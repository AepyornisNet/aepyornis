package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memoryAuthSessionRepo struct {
	sessions map[string]*model.AuthSession
	byHash   map[string]string
}

func newMemoryAuthSessionRepo() *memoryAuthSessionRepo {
	return &memoryAuthSessionRepo{
		sessions: make(map[string]*model.AuthSession),
		byHash:   make(map[string]string),
	}
}

func (m *memoryAuthSessionRepo) CreateSession(_ context.Context, s *model.AuthSession) error {
	cp := *s
	m.sessions[s.ID] = &cp
	m.byHash[s.RefreshTokenHash] = s.ID
	return nil
}

func (m *memoryAuthSessionRepo) GetSessionByID(_ context.Context, id string) (*model.AuthSession, error) {
	s, ok := m.sessions[id]
	if !ok {
		return nil, repository.ErrSessionNotFound
	}
	cp := *s
	return &cp, nil
}

func (m *memoryAuthSessionRepo) GetSessionByRefreshHash(ctx context.Context, hash string) (*model.AuthSession, error) {
	id, ok := m.byHash[hash]
	if !ok {
		return nil, repository.ErrSessionNotFound
	}
	return m.GetSessionByID(ctx, id)
}

func (m *memoryAuthSessionRepo) RotateSessionRefreshToken(_ context.Context, oldHash, newHash string, newExpiresAt, now time.Time) (*model.AuthSession, error) {
	id, ok := m.byHash[oldHash]
	if !ok {
		return nil, repository.ErrSessionNotFound
	}
	s := m.sessions[id]
	if !s.IsActive(now) {
		return nil, repository.ErrRefreshTokenReused
	}
	delete(m.byHash, oldHash)
	s.RefreshTokenHash = newHash
	s.LastUsedAt = now
	s.ExpiresAt = newExpiresAt
	m.byHash[newHash] = id
	cp := *s
	return &cp, nil
}

func (m *memoryAuthSessionRepo) RevokeSessionByID(_ context.Context, userID uint64, sessionID string, now time.Time) error {
	s, ok := m.sessions[sessionID]
	if !ok || s.UserID != userID {
		return repository.ErrSessionNotFound
	}
	s.RevokedAt = &now
	return nil
}

func (m *memoryAuthSessionRepo) RevokeSessionByRefreshHash(_ context.Context, hash string, now time.Time) error {
	id, ok := m.byHash[hash]
	if !ok {
		return nil
	}
	m.sessions[id].RevokedAt = &now
	return nil
}

func (m *memoryAuthSessionRepo) ListActiveSessionsByUser(_ context.Context, userID uint64, now time.Time) ([]*model.AuthSession, error) {
	var out []*model.AuthSession
	for _, s := range m.sessions {
		if s.UserID == userID && s.IsActive(now) {
			cp := *s
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (m *memoryAuthSessionRepo) CreateOAuthClient(context.Context, *model.OAuthClient) error {
	return nil
}

func (m *memoryAuthSessionRepo) GetOAuthClientByID(context.Context, string) (*model.OAuthClient, error) {
	return nil, errors.New("not implemented")
}

func (m *memoryAuthSessionRepo) CountOAuthClients(context.Context) (int64, error) {
	return 0, nil
}

func (m *memoryAuthSessionRepo) ListOAuthClientsWithSessionCounts(context.Context, time.Time) ([]repository.OAuthClientWithStats, error) {
	return nil, nil
}

func (m *memoryAuthSessionRepo) DeleteOAuthClientCascade(context.Context, string, time.Time) error {
	return nil
}

func (m *memoryAuthSessionRepo) CreateAuthCode(context.Context, *model.OAuthAuthorizationCode) error {
	return nil
}

func (m *memoryAuthSessionRepo) ConsumeAuthCode(context.Context, string, time.Time) (*model.OAuthAuthorizationCode, error) {
	return nil, errors.New("not implemented")
}

func (m *memoryAuthSessionRepo) RevokeAllForUser(context.Context, uint64, time.Time) error {
	return nil
}

func (m *memoryAuthSessionRepo) RevokeAllAndClearCodes(context.Context, time.Time) error {
	return nil
}

func (m *memoryAuthSessionRepo) CountActiveSessions(context.Context, time.Time) (int64, error) {
	return 0, nil
}

func (m *memoryAuthSessionRepo) CountActiveSessionsByType(context.Context, time.Time) (int64, int64, error) {
	return 0, 0, nil
}

func (m *memoryAuthSessionRepo) GetUserIdentity(context.Context, string, string, string) (*model.UserIdentity, error) {
	return nil, errors.New("not found")
}

func (m *memoryAuthSessionRepo) CreateUserIdentity(context.Context, *model.UserIdentity) error {
	return nil
}

func (m *memoryAuthSessionRepo) DeleteUserIdentity(context.Context, uint64, uint64) error {
	return nil
}

func (m *memoryAuthSessionRepo) GetFederatedProviderApp(context.Context, string, string) (*model.FederatedProviderApp, error) {
	return nil, errors.New("not found")
}

func (m *memoryAuthSessionRepo) CreateFederatedProviderApp(context.Context, *model.FederatedProviderApp) error {
	return nil
}

func newTestTokenService(repo repository.AuthSession) TokenService {
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:                  "tracker.example.com",
				JWTEncryptionKey:      "test-secret-key-at-least-32-bytes-long",
				AccessTokenTTLMinutes: 15,
				RefreshTokenTTLDays:   90,
			},
		},
	}
	return &tokenService{cfg: cfg, sessionRepo: repo}
}

func TestTokenService_CreateValidateRotateAndRevoke(t *testing.T) {
	repo := newMemoryAuthSessionRepo()
	svc := newTestTokenService(repo)

	u := &model.User{UserData: model.UserData{Model: model.Model{ID: 42}, Active: true}}
	pair, err := svc.CreateSessionAndTokens(context.Background(), u, CreateSessionOptions{
		ClientName: "Aepyornis Mobile",
		Scope:      "read write",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, pair.AccessToken)
	assert.NotEmpty(t, pair.RefreshToken)
	assert.Equal(t, int64(900), pair.ExpiresIn)

	claims, sess, err := svc.ValidateAccessToken(context.Background(), pair.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "42", claims.Subject)
	assert.Equal(t, pair.SessionID, sess.ID)

	// Rotate refresh token
	rotated, sess2, err := svc.RefreshTokens(context.Background(), pair.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, sess.ID, sess2.ID)
	assert.NotEqual(t, pair.RefreshToken, rotated.RefreshToken)

	// Old refresh token is no longer valid
	_, _, err = svc.RefreshTokens(context.Background(), pair.RefreshToken)
	require.Error(t, err)

	// Revoke via new refresh token -> access token validation fails immediately
	require.NoError(t, svc.RevokeByRefreshToken(context.Background(), rotated.RefreshToken))
	_, _, err = svc.ValidateAccessToken(context.Background(), rotated.AccessToken)
	require.ErrorIs(t, err, ErrSessionInactive)
}

func TestTokenService_VerifyPKCE(t *testing.T) {
	svc := newTestTokenService(newMemoryAuthSessionRepo())

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	assert.True(t, svc.VerifyPKCE(verifier, challenge, "S256"))
	assert.False(t, svc.VerifyPKCE(verifier+"wrong", challenge, "S256"))
	assert.False(t, svc.VerifyPKCE(verifier, challenge, "plain"))
	assert.False(t, svc.VerifyPKCE("short", challenge, "S256"))
}

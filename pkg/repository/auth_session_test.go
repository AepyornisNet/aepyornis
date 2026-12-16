package repository

import (
	"context"
	"testing"
	"time"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthSessionRepository_SessionsAndOAuthClients(t *testing.T) {
	pool := dbpkg.TestPool(t)
	injector := do.New(Package)
	dbpkg.Provide(injector, pool)
	userRepo := do.MustInvoke[User](injector)
	repo := do.MustInvoke[AuthSession](injector)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)

	u := createRepositoryUser(t, userRepo, "auth-user", "Auth User", "auth-key")

	client := &model.OAuthClient{
		ClientID:     "client-1",
		ClientName:   "Test App",
		RedirectURIs: []string{"https://app.example/cb"},
	}
	require.NoError(t, repo.CreateOAuthClient(ctx, client))

	clientCount, err := repo.CountOAuthClients(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 1, clientCount)

	sess := &model.AuthSession{
		ID:               "sess-1",
		UserID:           u.ID,
		ClientID:         &client.ClientID,
		ClientName:       "Test App",
		Scope:            "read",
		RefreshTokenHash: "hash-1",
		ExpiresAt:        now.Add(time.Hour),
		LastUsedAt:       now,
	}
	require.NoError(t, repo.CreateSession(ctx, sess))

	active, err := repo.CountActiveSessions(ctx, now)
	require.NoError(t, err)
	assert.EqualValues(t, 1, active)

	web, oauth, err := repo.CountActiveSessionsByType(ctx, now)
	require.NoError(t, err)
	assert.EqualValues(t, 0, web)
	assert.EqualValues(t, 1, oauth)

	rotated, err := repo.RotateSessionRefreshToken(ctx, "hash-1", "hash-2", now.Add(2*time.Hour), now)
	require.NoError(t, err)
	assert.Equal(t, "hash-2", rotated.RefreshTokenHash)

	summaries, err := repo.ListOAuthClientsWithSessionCounts(ctx, now)
	require.NoError(t, err)
	require.Len(t, summaries, 1)
	assert.EqualValues(t, 1, summaries[0].ActiveSessions)

	require.NoError(t, repo.DeleteOAuthClientCascade(ctx, "client-1", now))
	_, err = repo.GetOAuthClientByID(ctx, "client-1")
	require.ErrorIs(t, err, ErrOAuthClientNotFound)

	activeAfter, err := repo.CountActiveSessions(ctx, now)
	require.NoError(t, err)
	assert.EqualValues(t, 0, activeAfter)
}

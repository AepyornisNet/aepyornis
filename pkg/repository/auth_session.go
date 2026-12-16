package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

var (
	ErrSessionNotFound     = fmt.Errorf("auth session not found: %w", ErrNotFound)
	ErrSessionRevoked      = errors.New("auth session revoked or expired")
	ErrRefreshTokenReused  = errors.New("refresh token reuse detected")
	ErrAuthCodeInvalid     = errors.New("authorization code invalid or expired")
	ErrOAuthClientNotFound = fmt.Errorf("oauth client not found: %w", ErrNotFound)
)

// OAuthClientWithStats pairs an OAuthClient with its active session count.
type OAuthClientWithStats struct {
	Client         model.OAuthClient
	ActiveSessions int64
}

type AuthSession interface {
	CreateSession(ctx context.Context, session *model.AuthSession) error
	GetSessionByID(ctx context.Context, id string) (*model.AuthSession, error)
	GetSessionByRefreshHash(ctx context.Context, hash string) (*model.AuthSession, error)
	RotateSessionRefreshToken(ctx context.Context, oldHash, newHash string, newExpiresAt, now time.Time) (*model.AuthSession, error)
	RevokeSessionByID(ctx context.Context, userID uint64, sessionID string, now time.Time) error
	RevokeSessionByRefreshHash(ctx context.Context, hash string, now time.Time) error
	RevokeAllForUser(ctx context.Context, userID uint64, now time.Time) error
	RevokeAllAndClearCodes(ctx context.Context, now time.Time) error
	ListActiveSessionsByUser(ctx context.Context, userID uint64, now time.Time) ([]*model.AuthSession, error)
	CountActiveSessions(ctx context.Context, now time.Time) (int64, error)
	CountActiveSessionsByType(ctx context.Context, now time.Time) (webSessions int64, oauthSessions int64, err error)

	CreateOAuthClient(ctx context.Context, client *model.OAuthClient) error
	GetOAuthClientByID(ctx context.Context, clientID string) (*model.OAuthClient, error)
	CountOAuthClients(ctx context.Context) (int64, error)
	ListOAuthClientsWithSessionCounts(ctx context.Context, now time.Time) ([]OAuthClientWithStats, error)
	DeleteOAuthClientCascade(ctx context.Context, clientID string, now time.Time) error

	CreateAuthCode(ctx context.Context, code *model.OAuthAuthorizationCode) error
	ConsumeAuthCode(ctx context.Context, codeHash string, now time.Time) (*model.OAuthAuthorizationCode, error)

	GetUserIdentity(ctx context.Context, provider, instance, subject string) (*model.UserIdentity, error)
	CreateUserIdentity(ctx context.Context, identity *model.UserIdentity) error
	DeleteUserIdentity(ctx context.Context, userID, identityID uint64) error

	GetFederatedProviderApp(ctx context.Context, provider, instance string) (*model.FederatedProviderApp, error)
	CreateFederatedProviderApp(ctx context.Context, app *model.FederatedProviderApp) error
}

type authSessionRepository struct {
	queries *sqlc.Queries
	txm     db.TxManager
}

func NewAuthSession(injector do.Injector) (AuthSession, error) {
	return &authSessionRepository{
		queries: do.MustInvoke[*sqlc.Queries](injector),
		txm:     do.MustInvoke[db.TxManager](injector),
	}, nil
}

func (r *authSessionRepository) CreateSession(ctx context.Context, session *model.AuthSession) error {
	if session == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	row, err := r.queries.CreateAuthSession(ctx, sqlc.CreateAuthSessionParams{
		ID:                 session.ID,
		CreatedAt:          &now,
		UpdatedAt:          &now,
		UserID:             uint64ToInt64(session.UserID),
		ClientID:           session.ClientID,
		ClientName:         ptrString(session.ClientName),
		DeviceName:         ptrString(session.DeviceName),
		UserAgent:          ptrString(session.UserAgent),
		IpAddress:          ptrString(session.IPAddress),
		RefreshTokenHash:   session.RefreshTokenHash,
		RefreshTokenFamily: session.RefreshTokenFamily,
		Scope:              session.Scope,
		LastUsedAt:         session.LastUsedAt,
		ExpiresAt:          session.ExpiresAt,
		RevokedAt:          session.RevokedAt,
	})
	if err != nil {
		return mapDBError(err)
	}

	*session = *mapAuthSessionFromSQLC(row)
	return nil
}

func (r *authSessionRepository) GetSessionByID(ctx context.Context, id string) (*model.AuthSession, error) {
	row, err := r.queries.GetAuthSessionByID(ctx, id)
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, mapDBError(err)
	}
	return mapAuthSessionFromSQLC(row), nil
}

func (r *authSessionRepository) GetSessionByRefreshHash(ctx context.Context, hash string) (*model.AuthSession, error) {
	row, err := r.queries.GetAuthSessionByRefreshHash(ctx, hash)
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, mapDBError(err)
	}
	return mapAuthSessionFromSQLC(row), nil
}

func (r *authSessionRepository) RotateSessionRefreshToken(ctx context.Context, oldHash, newHash string, newExpiresAt, now time.Time) (*model.AuthSession, error) {
	var rotated *model.AuthSession
	var familyToRevoke string
	var sentinelErr error

	err := r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		row, err := q.GetAuthSessionByRefreshHashForUpdate(txCtx, oldHash)
		if err != nil {
			if errors.Is(mapDBError(err), ErrNotFound) {
				return ErrSessionNotFound
			}
			return mapDBError(err)
		}

		session := mapAuthSessionFromSQLC(row)
		if !session.IsActive(now) {
			// If a revoked session's token is presented, revoke the entire family as a precaution.
			if session.RevokedAt != nil && session.RefreshTokenFamily != "" {
				familyToRevoke = session.RefreshTokenFamily
				sentinelErr = ErrRefreshTokenReused
				return nil
			}
			return ErrSessionRevoked
		}

		affected, err := q.RotateAuthSessionRefreshToken(txCtx, sqlc.RotateAuthSessionRefreshTokenParams{
			ID:                 session.ID,
			RefreshTokenHash:   oldHash,
			RefreshTokenHash_2: newHash,
			LastUsedAt:         now,
			ExpiresAt:          newExpiresAt,
		})
		if err != nil {
			return mapDBError(err)
		}
		if affected == 0 {
			if session.RefreshTokenFamily != "" {
				familyToRevoke = session.RefreshTokenFamily
			}
			sentinelErr = ErrRefreshTokenReused
			return nil
		}

		session.RefreshTokenHash = newHash
		session.LastUsedAt = now
		session.ExpiresAt = newExpiresAt
		session.UpdatedAt = now
		rotated = session
		return nil
	})
	if err != nil {
		return nil, err
	}

	if familyToRevoke != "" {
		_ = r.queries.RevokeAuthSessionByFamily(ctx, sqlc.RevokeAuthSessionByFamilyParams{
			RefreshTokenFamily: familyToRevoke,
			RevokedAt:          &now,
		})
	}
	if sentinelErr != nil {
		return nil, sentinelErr
	}

	return rotated, nil
}

func (r *authSessionRepository) RevokeSessionByID(ctx context.Context, userID uint64, sessionID string, now time.Time) error {
	affected, err := r.queries.RevokeAuthSessionByID(ctx, sqlc.RevokeAuthSessionByIDParams{
		ID:        sessionID,
		UserID:    uint64ToInt64(userID),
		RevokedAt: &now,
	})
	if err != nil {
		return mapDBError(err)
	}
	if affected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *authSessionRepository) RevokeSessionByRefreshHash(ctx context.Context, hash string, now time.Time) error {
	return mapDBError(r.queries.RevokeAuthSessionByRefreshHash(ctx, sqlc.RevokeAuthSessionByRefreshHashParams{
		RefreshTokenHash: hash,
		RevokedAt:        &now,
	}))
}

func (r *authSessionRepository) RevokeAllForUser(ctx context.Context, userID uint64, now time.Time) error {
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.RevokeAllAuthSessionsForUser(txCtx, sqlc.RevokeAllAuthSessionsForUserParams{
			UserID:    uint64ToInt64(userID),
			RevokedAt: &now,
		}); err != nil {
			return mapDBError(err)
		}
		return mapDBError(q.DeleteAuthCodesByUserID(txCtx, uint64ToInt64(userID)))
	})
}

func (r *authSessionRepository) RevokeAllAndClearCodes(ctx context.Context, now time.Time) error {
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.RevokeAllAuthSessions(txCtx, &now); err != nil {
			return mapDBError(err)
		}
		if err := q.DeleteAllAuthCodes(txCtx); err != nil {
			return mapDBError(err)
		}
		return mapDBError(q.DeleteAllSessions(txCtx))
	})
}

func (r *authSessionRepository) ListActiveSessionsByUser(ctx context.Context, userID uint64, now time.Time) ([]*model.AuthSession, error) {
	rows, err := r.queries.ListActiveAuthSessionsByUser(ctx, sqlc.ListActiveAuthSessionsByUserParams{
		UserID:    uint64ToInt64(userID),
		ExpiresAt: now,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	sessions := make([]*model.AuthSession, len(rows))
	for i, row := range rows {
		sessions[i] = mapAuthSessionFromSQLC(row)
	}
	return sessions, nil
}

func (r *authSessionRepository) CountActiveSessions(ctx context.Context, now time.Time) (int64, error) {
	count, err := r.queries.CountActiveAuthSessions(ctx, now)
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *authSessionRepository) CountActiveSessionsByType(ctx context.Context, now time.Time) (int64, int64, error) {
	webCount, err := r.queries.CountActiveWebSessions(ctx, now)
	if err != nil {
		return 0, 0, mapDBError(err)
	}
	oauthCount, err := r.queries.CountActiveOAuthSessions(ctx, now)
	if err != nil {
		return 0, 0, mapDBError(err)
	}
	return webCount, oauthCount, nil
}

func (r *authSessionRepository) CreateOAuthClient(ctx context.Context, client *model.OAuthClient) error {
	if client == nil {
		return ErrInvalidInput
	}

	urisJSON, err := marshalJSON(client.RedirectURIs)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	row, err := r.queries.CreateOAuthClient(ctx, sqlc.CreateOAuthClientParams{
		CreatedAt:        &now,
		UpdatedAt:        &now,
		ClientID:         client.ClientID,
		ClientName:       client.ClientName,
		ClientUri:        ptrString(client.ClientURI),
		RedirectUris:     urisJSON,
		Scopes:           client.Scopes,
		IsPublic:         client.IsPublic,
		ClientSecretHash: ptrString(client.ClientSecretHash),
	})
	if err != nil {
		return mapDBError(err)
	}

	mapped, err := mapOAuthClientFromSQLC(row)
	if err != nil {
		return err
	}
	*client = *mapped
	return nil
}

func (r *authSessionRepository) GetOAuthClientByID(ctx context.Context, clientID string) (*model.OAuthClient, error) {
	row, err := r.queries.GetOAuthClientByClientID(ctx, clientID)
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return nil, ErrOAuthClientNotFound
		}
		return nil, mapDBError(err)
	}
	return mapOAuthClientFromSQLC(row)
}

func (r *authSessionRepository) CountOAuthClients(ctx context.Context) (int64, error) {
	count, err := r.queries.CountOAuthClients(ctx)
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *authSessionRepository) ListOAuthClientsWithSessionCounts(ctx context.Context, now time.Time) ([]OAuthClientWithStats, error) {
	rows, err := r.queries.ListOAuthClientsWithActiveSessionCounts(ctx, now)
	if err != nil {
		return nil, mapDBError(err)
	}

	result := make([]OAuthClientWithStats, len(rows))
	for i, row := range rows {
		uris, err := unmarshalJSON[[]string](row.RedirectUris)
		if err != nil {
			return nil, err
		}
		result[i] = OAuthClientWithStats{
			Client: model.OAuthClient{
				Model: model.Model{
					ID:        uint64(row.ID),
					CreatedAt: derefTime(row.CreatedAt),
					UpdatedAt: derefTime(row.UpdatedAt),
				},
				ClientID:         row.ClientID,
				ClientName:       row.ClientName,
				ClientURI:        derefString(row.ClientUri),
				RedirectURIs:     uris,
				Scopes:           row.Scopes,
				IsPublic:         row.IsPublic,
				ClientSecretHash: derefString(row.ClientSecretHash),
			},
			ActiveSessions: row.ActiveSessions,
		}
	}
	return result, nil
}

func (r *authSessionRepository) DeleteOAuthClientCascade(ctx context.Context, clientID string, now time.Time) error {
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.RevokeAuthSessionsByClientID(txCtx, sqlc.RevokeAuthSessionsByClientIDParams{
			ClientID:  &clientID,
			RevokedAt: &now,
		}); err != nil {
			return mapDBError(err)
		}
		if err := q.DeleteAuthCodesByClientID(txCtx, clientID); err != nil {
			return mapDBError(err)
		}
		affected, err := q.DeleteOAuthClientByClientID(txCtx, clientID)
		if err != nil {
			return mapDBError(err)
		}
		if affected == 0 {
			return ErrOAuthClientNotFound
		}
		return nil
	})
}

func (r *authSessionRepository) CreateAuthCode(ctx context.Context, code *model.OAuthAuthorizationCode) error {
	if code == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	row, err := r.queries.CreateAuthCode(ctx, sqlc.CreateAuthCodeParams{
		CreatedAt:           &now,
		UpdatedAt:           &now,
		CodeHash:            code.CodeHash,
		ClientID:            code.ClientID,
		UserID:              uint64ToInt64(code.UserID),
		RedirectUri:         code.RedirectURI,
		Scope:               code.Scope,
		CodeChallenge:       code.CodeChallenge,
		CodeChallengeMethod: code.CodeChallengeMethod,
		ExpiresAt:           code.ExpiresAt,
		UsedAt:              code.UsedAt,
	})
	if err != nil {
		return mapDBError(err)
	}

	*code = *mapAuthCodeFromSQLC(row)
	return nil
}

func (r *authSessionRepository) ConsumeAuthCode(ctx context.Context, codeHash string, now time.Time) (*model.OAuthAuthorizationCode, error) {
	var consumed *model.OAuthAuthorizationCode

	err := r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		row, err := q.GetAuthCodeByHashForUpdate(txCtx, codeHash)
		if err != nil {
			if errors.Is(mapDBError(err), ErrNotFound) {
				return ErrAuthCodeInvalid
			}
			return mapDBError(err)
		}

		code := mapAuthCodeFromSQLC(row)
		if code.UsedAt != nil || !now.Before(code.ExpiresAt) {
			return ErrAuthCodeInvalid
		}

		affected, err := q.ConsumeAuthCode(txCtx, sqlc.ConsumeAuthCodeParams{
			ID:     row.ID,
			UsedAt: &now,
		})
		if err != nil {
			return mapDBError(err)
		}
		if affected == 0 {
			return ErrAuthCodeInvalid
		}

		code.UsedAt = &now
		code.UpdatedAt = now
		consumed = code
		return nil
	})
	if err != nil {
		return nil, err
	}

	return consumed, nil
}

func (r *authSessionRepository) GetUserIdentity(ctx context.Context, provider, instance, subject string) (*model.UserIdentity, error) {
	row, err := r.queries.GetUserIdentity(ctx, sqlc.GetUserIdentityParams{
		Provider:        provider,
		Instance:        instance,
		ProviderSubject: subject,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapUserIdentityFromSQLC(row), nil
}

func (r *authSessionRepository) CreateUserIdentity(ctx context.Context, identity *model.UserIdentity) error {
	if identity == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	row, err := r.queries.CreateUserIdentity(ctx, sqlc.CreateUserIdentityParams{
		CreatedAt:       &now,
		UpdatedAt:       &now,
		UserID:          uint64ToInt64(identity.UserID),
		Provider:        identity.Provider,
		Instance:        identity.Instance,
		ProviderSubject: identity.ProviderSubject,
		Username:        ptrString(identity.Username),
		DisplayName:     ptrString(identity.DisplayName),
		AvatarUrl:       ptrString(identity.AvatarURL),
		ProfileUrl:      ptrString(identity.ProfileURL),
	})
	if err != nil {
		return mapDBError(err)
	}

	*identity = *mapUserIdentityFromSQLC(row)
	return nil
}

func (r *authSessionRepository) DeleteUserIdentity(ctx context.Context, userID, identityID uint64) error {
	return mapDBError(r.queries.DeleteUserIdentity(ctx, sqlc.DeleteUserIdentityParams{
		ID:     uint64ToInt64(identityID),
		UserID: uint64ToInt64(userID),
	}))
}

func (r *authSessionRepository) GetFederatedProviderApp(ctx context.Context, provider, instance string) (*model.FederatedProviderApp, error) {
	row, err := r.queries.GetFederatedProviderApp(ctx, sqlc.GetFederatedProviderAppParams{
		Provider: provider,
		Instance: instance,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapFederatedProviderAppFromSQLC(row), nil
}

func (r *authSessionRepository) CreateFederatedProviderApp(ctx context.Context, app *model.FederatedProviderApp) error {
	if app == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	row, err := r.queries.CreateFederatedProviderApp(ctx, sqlc.CreateFederatedProviderAppParams{
		CreatedAt:    &now,
		UpdatedAt:    &now,
		Provider:     app.Provider,
		Instance:     app.Instance,
		ClientID:     app.ClientID,
		ClientSecret: app.ClientSecret,
		RedirectUri:  app.RedirectURI,
	})
	if err != nil {
		return mapDBError(err)
	}

	*app = *mapFederatedProviderAppFromSQLC(row)
	return nil
}

func mapAuthSessionFromSQLC(row sqlc.AuthSession) *model.AuthSession {
	return &model.AuthSession{
		ID:                 row.ID,
		CreatedAt:          derefTime(row.CreatedAt),
		UpdatedAt:          derefTime(row.UpdatedAt),
		UserID:             uint64(row.UserID),
		ClientID:           row.ClientID,
		ClientName:         derefString(row.ClientName),
		DeviceName:         derefString(row.DeviceName),
		UserAgent:          derefString(row.UserAgent),
		IPAddress:          derefString(row.IpAddress),
		RefreshTokenHash:   row.RefreshTokenHash,
		RefreshTokenFamily: row.RefreshTokenFamily,
		Scope:              row.Scope,
		LastUsedAt:         row.LastUsedAt,
		ExpiresAt:          row.ExpiresAt,
		RevokedAt:          row.RevokedAt,
	}
}

func mapOAuthClientFromSQLC(row sqlc.OauthClient) (*model.OAuthClient, error) {
	uris, err := unmarshalJSON[[]string](row.RedirectUris)
	if err != nil {
		return nil, err
	}
	return &model.OAuthClient{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		ClientID:         row.ClientID,
		ClientName:       row.ClientName,
		ClientURI:        derefString(row.ClientUri),
		RedirectURIs:     uris,
		Scopes:           row.Scopes,
		IsPublic:         row.IsPublic,
		ClientSecretHash: derefString(row.ClientSecretHash),
	}, nil
}

func mapAuthCodeFromSQLC(row sqlc.OauthAuthorizationCode) *model.OAuthAuthorizationCode {
	return &model.OAuthAuthorizationCode{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		CodeHash:            row.CodeHash,
		ClientID:            row.ClientID,
		UserID:              uint64(row.UserID),
		RedirectURI:         row.RedirectUri,
		Scope:               row.Scope,
		CodeChallenge:       row.CodeChallenge,
		CodeChallengeMethod: row.CodeChallengeMethod,
		ExpiresAt:           row.ExpiresAt,
		UsedAt:              row.UsedAt,
	}
}

func mapUserIdentityFromSQLC(row sqlc.UserIdentity) *model.UserIdentity {
	return &model.UserIdentity{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		UserID:          uint64(row.UserID),
		Provider:        row.Provider,
		Instance:        row.Instance,
		ProviderSubject: row.ProviderSubject,
		Username:        derefString(row.Username),
		DisplayName:     derefString(row.DisplayName),
		AvatarURL:       derefString(row.AvatarUrl),
		ProfileURL:      derefString(row.ProfileUrl),
	}
}

func mapFederatedProviderAppFromSQLC(row sqlc.FederatedProviderApp) *model.FederatedProviderApp {
	return &model.FederatedProviderApp{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		Provider:     row.Provider,
		Instance:     row.Instance,
		ClientID:     row.ClientID,
		ClientSecret: row.ClientSecret,
		RedirectURI:  row.RedirectUri,
	}
}

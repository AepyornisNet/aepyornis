package repository

import (
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
	"gorm.io/gorm"
)

var (
	ErrSessionNotFound     = errors.New("auth session not found")
	ErrSessionRevoked      = errors.New("auth session revoked or expired")
	ErrRefreshTokenReused  = errors.New("refresh token reuse detected")
	ErrAuthCodeInvalid     = errors.New("authorization code invalid or expired")
	ErrOAuthClientNotFound = errors.New("oauth client not found")
)

type AuthSession interface {
	CreateSession(session *model.AuthSession) error
	GetSessionByID(id string) (*model.AuthSession, error)
	GetSessionByRefreshHash(hash string) (*model.AuthSession, error)
	RotateSessionRefreshToken(oldHash, newHash string, newExpiresAt, now time.Time) (*model.AuthSession, error)
	RevokeSessionByID(userID uint64, sessionID string, now time.Time) error
	RevokeSessionByRefreshHash(hash string, now time.Time) error
	ListActiveSessionsByUser(userID uint64, now time.Time) ([]*model.AuthSession, error)

	CreateOAuthClient(client *model.OAuthClient) error
	GetOAuthClientByID(clientID string) (*model.OAuthClient, error)

	CreateAuthCode(code *model.OAuthAuthorizationCode) error
	ConsumeAuthCode(codeHash string, now time.Time) (*model.OAuthAuthorizationCode, error)

	GetUserIdentity(provider, instance, subject string) (*model.UserIdentity, error)
	CreateUserIdentity(identity *model.UserIdentity) error
	DeleteUserIdentity(userID, identityID uint64) error

	GetFederatedProviderApp(provider, instance string) (*model.FederatedProviderApp, error)
	CreateFederatedProviderApp(app *model.FederatedProviderApp) error
}

type authSessionRepository struct {
	db *gorm.DB
}

func NewAuthSession(injector do.Injector) (AuthSession, error) {
	return &authSessionRepository{db: do.MustInvoke[*gorm.DB](injector)}, nil
}

func (r *authSessionRepository) CreateSession(session *model.AuthSession) error {
	return r.db.Create(session).Error
}

func (r *authSessionRepository) GetSessionByID(id string) (*model.AuthSession, error) {
	var session model.AuthSession
	if err := r.db.Where("id = ?", id).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return &session, nil
}

func (r *authSessionRepository) GetSessionByRefreshHash(hash string) (*model.AuthSession, error) {
	var session model.AuthSession
	if err := r.db.Where("refresh_token_hash = ?", hash).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, err
	}
	return &session, nil
}

func (r *authSessionRepository) RotateSessionRefreshToken(oldHash, newHash string, newExpiresAt, now time.Time) (*model.AuthSession, error) {
	var rotated *model.AuthSession

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var session model.AuthSession
		if err := tx.Where("refresh_token_hash = ?", oldHash).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSessionNotFound
			}
			return err
		}

		if !session.IsActive(now) {
			// If a revoked session's token is presented, revoke the entire family as a precaution.
			if session.RevokedAt != nil && session.RefreshTokenFamily != "" {
				_ = tx.Model(&model.AuthSession{}).
					Where("refresh_token_family = ? AND revoked_at IS NULL", session.RefreshTokenFamily).
					Update("revoked_at", now).Error
				return ErrRefreshTokenReused
			}
			return ErrSessionRevoked
		}

		res := tx.Model(&model.AuthSession{}).
			Where("id = ? AND refresh_token_hash = ? AND revoked_at IS NULL", session.ID, oldHash).
			Updates(map[string]any{
				"refresh_token_hash": newHash,
				"last_used_at":       now,
				"expires_at":         newExpiresAt,
				"updated_at":         now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			// Concurrent or replayed refresh token use — revoke the entire family.
			if session.RefreshTokenFamily != "" {
				_ = tx.Model(&model.AuthSession{}).
					Where("refresh_token_family = ? AND revoked_at IS NULL", session.RefreshTokenFamily).
					Update("revoked_at", now).Error
			}
			return ErrRefreshTokenReused
		}

		session.RefreshTokenHash = newHash
		session.LastUsedAt = now
		session.ExpiresAt = newExpiresAt
		rotated = &session
		return nil
	})
	if err != nil {
		return nil, err
	}

	return rotated, nil
}

func (r *authSessionRepository) RevokeSessionByID(userID uint64, sessionID string, now time.Time) error {
	res := r.db.Model(&model.AuthSession{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", sessionID, userID).
		Update("revoked_at", now)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrSessionNotFound
	}
	return nil
}

func (r *authSessionRepository) RevokeSessionByRefreshHash(hash string, now time.Time) error {
	return r.db.Model(&model.AuthSession{}).
		Where("refresh_token_hash = ? AND revoked_at IS NULL", hash).
		Update("revoked_at", now).Error
}

func (r *authSessionRepository) ListActiveSessionsByUser(userID uint64, now time.Time) ([]*model.AuthSession, error) {
	var sessions []*model.AuthSession
	if err := r.db.
		Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, now).
		Order("last_used_at DESC").
		Find(&sessions).Error; err != nil {
		return nil, err
	}
	return sessions, nil
}

func (r *authSessionRepository) CreateOAuthClient(client *model.OAuthClient) error {
	return r.db.Create(client).Error
}

func (r *authSessionRepository) GetOAuthClientByID(clientID string) (*model.OAuthClient, error) {
	var client model.OAuthClient
	if err := r.db.Where("client_id = ?", clientID).First(&client).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOAuthClientNotFound
		}
		return nil, err
	}
	return &client, nil
}

func (r *authSessionRepository) CreateAuthCode(code *model.OAuthAuthorizationCode) error {
	return r.db.Create(code).Error
}

func (r *authSessionRepository) ConsumeAuthCode(codeHash string, now time.Time) (*model.OAuthAuthorizationCode, error) {
	var consumed *model.OAuthAuthorizationCode

	err := r.db.Transaction(func(tx *gorm.DB) error {
		var code model.OAuthAuthorizationCode
		if err := tx.Where("code_hash = ?", codeHash).First(&code).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrAuthCodeInvalid
			}
			return err
		}

		if code.UsedAt != nil || !now.Before(code.ExpiresAt) {
			return ErrAuthCodeInvalid
		}

		res := tx.Model(&model.OAuthAuthorizationCode{}).
			Where("id = ? AND used_at IS NULL", code.ID).
			Update("used_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrAuthCodeInvalid
		}

		code.UsedAt = &now
		consumed = &code
		return nil
	})
	if err != nil {
		return nil, err
	}

	return consumed, nil
}

func (r *authSessionRepository) GetUserIdentity(provider, instance, subject string) (*model.UserIdentity, error) {
	var identity model.UserIdentity
	if err := r.db.Where("provider = ? AND instance = ? AND provider_subject = ?", provider, instance, subject).First(&identity).Error; err != nil {
		return nil, err
	}
	return &identity, nil
}

func (r *authSessionRepository) CreateUserIdentity(identity *model.UserIdentity) error {
	return r.db.Create(identity).Error
}

func (r *authSessionRepository) DeleteUserIdentity(userID, identityID uint64) error {
	return r.db.Where("id = ? AND user_id = ?", identityID, userID).Delete(&model.UserIdentity{}).Error
}

func (r *authSessionRepository) GetFederatedProviderApp(provider, instance string) (*model.FederatedProviderApp, error) {
	var app model.FederatedProviderApp
	if err := r.db.Where("provider = ? AND instance = ?", provider, instance).First(&app).Error; err != nil {
		return nil, err
	}
	return &app, nil
}

func (r *authSessionRepository) CreateFederatedProviderApp(app *model.FederatedProviderApp) error {
	return r.db.Create(app).Error
}

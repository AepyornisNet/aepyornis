package model

import (
	"time"

	"gorm.io/datatypes"
)

// UserIdentity links an external Fediverse / OAuth provider account to a local User.
type UserIdentity struct {
	Model
	UserID          uint64 `gorm:"not null;index:idx_user_identities_user_id" json:"user_id"`
	Provider        string `gorm:"type:varchar(64);not null;uniqueIndex:idx_user_identity_provider_subject,priority:1" json:"provider"`
	Instance        string `gorm:"type:varchar(255);not null;uniqueIndex:idx_user_identity_provider_subject,priority:2" json:"instance"`
	ProviderSubject string `gorm:"type:varchar(255);not null;uniqueIndex:idx_user_identity_provider_subject,priority:3" json:"provider_subject"`
	Username        string `gorm:"type:varchar(255)" json:"username"`
	DisplayName     string `gorm:"type:varchar(255)" json:"display_name"`
	AvatarURL       string `gorm:"type:text" json:"avatar_url"`
	ProfileURL      string `gorm:"type:text" json:"profile_url"`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

// OAuthClient represents a dynamically registered or configured OAuth 2.0 client.
type OAuthClient struct {
	Model
	ClientID         string                      `gorm:"type:varchar(128);uniqueIndex;not null" json:"client_id"`
	ClientName       string                      `gorm:"type:varchar(255);not null" json:"client_name"`
	ClientURI        string                      `gorm:"type:text" json:"client_uri"`
	RedirectURIs     datatypes.JSONSlice[string] `gorm:"not null" json:"redirect_uris"`
	Scopes           string                      `gorm:"type:text;not null" json:"scopes"`
	IsPublic         bool                        `gorm:"not null;default:true" json:"is_public"`
	ClientSecretHash string                      `gorm:"type:varchar(128)" json:"-"`
}

func (OAuthClient) TableName() string {
	return "oauth_clients"
}

// OAuthAuthorizationCode represents a short-lived single-use OAuth 2.0 authorization code with PKCE.
type OAuthAuthorizationCode struct {
	Model
	CodeHash            string     `gorm:"type:varchar(128);uniqueIndex;not null"`
	ClientID            string     `gorm:"type:varchar(128);not null;index"`
	UserID              uint64     `gorm:"not null;index"`
	RedirectURI         string     `gorm:"type:text;not null"`
	Scope               string     `gorm:"type:text;not null"`
	CodeChallenge       string     `gorm:"type:varchar(255);not null"`
	CodeChallengeMethod string     `gorm:"type:varchar(16);not null"`
	ExpiresAt           time.Time  `gorm:"not null;index"`
	UsedAt              *time.Time `gorm:""`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

func (OAuthAuthorizationCode) TableName() string {
	return "oauth_authorization_codes"
}

// AuthSession represents a revocable login session and rotating refresh token family
// shared by both the Web SPA and OAuth 2.0 mobile/native clients.
type AuthSession struct {
	ID                 string     `gorm:"type:varchar(64);primaryKey" json:"id"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
	UserID             uint64     `gorm:"not null;index" json:"user_id"`
	ClientID           *string    `gorm:"type:varchar(128);index" json:"client_id,omitempty"`
	ClientName         string     `gorm:"type:varchar(255)" json:"client_name"`
	DeviceName         string     `gorm:"type:varchar(255)" json:"device_name"`
	UserAgent          string     `gorm:"type:text" json:"user_agent"`
	IPAddress          string     `gorm:"type:varchar(64)" json:"ip_address"`
	RefreshTokenHash   string     `gorm:"type:varchar(128);uniqueIndex;not null" json:"-"`
	RefreshTokenFamily string     `gorm:"type:varchar(64);index;not null" json:"-"`
	Scope              string     `gorm:"type:text;not null" json:"scope"`
	LastUsedAt         time.Time  `gorm:"not null" json:"last_used_at"`
	ExpiresAt          time.Time  `gorm:"not null;index" json:"expires_at"`
	RevokedAt          *time.Time `gorm:"index" json:"revoked_at,omitempty"`

	User *User `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE" json:"-"`
}

// IsActive returns true if the session is neither revoked nor expired.
func (s *AuthSession) IsActive(now time.Time) bool {
	if s == nil || s.RevokedAt != nil {
		return false
	}

	return now.Before(s.ExpiresAt)
}

// FederatedProviderApp caches dynamically registered OAuth apps on remote Fediverse instances.
type FederatedProviderApp struct {
	Model
	Provider     string `gorm:"type:varchar(64);not null;uniqueIndex:idx_federated_provider_instance,priority:1"`
	Instance     string `gorm:"type:varchar(255);not null;uniqueIndex:idx_federated_provider_instance,priority:2"`
	ClientID     string `gorm:"type:text;not null"`
	ClientSecret string `gorm:"type:text;not null"`
	RedirectURI  string `gorm:"type:text;not null"`
}

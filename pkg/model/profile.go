package model

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultProfileLanguage = "browser"
	DefaultProfileTheme    = "browser"
	DefaultProfileMapStyle = "default"
)

type Profile struct {
	Model

	UserID *uint64 `json:"user_id,omitempty"`          // The ID of the user who owns this profile
	User   *User   `gorm:"foreignKey:UserID" json:"-"` // The user who owns this profile

	Local bool `json:"local"` // Whether the profile belongs to a user from this instance

	Username        string     `gorm:"not null;type:varchar(128);uniqueIndex:idx_profiles_username_domain,priority:1" json:"username"` // The user's username
	Domain          *string    `gorm:"type:varchar(255);uniqueIndex:idx_profiles_username_domain,priority:2" json:"domain,omitempty"`  // The profile domain for remote accounts
	DisplayName     string     `gorm:"type:varchar(64);not null" json:"display_name"`                                                  // The user's name
	Birthdate       *Date      `json:"birthdate,omitempty"`                                                                            // The user's birthdate
	URL             *string    `json:"url,omitempty"`
	InboxURL        *string    `json:"inbox_url,omitempty"`
	OutboxURL       *string    `json:"outbox_url,omitempty"`
	FollowersURL    *string    `json:"followers_url,omitempty"`
	SharedInboxURL  *string    `json:"shared_inbox_url,omitempty"`
	FollowingURL    *string    `json:"following_url,omitempty"`
	Summary         string     `json:"summary"`
	AvatarRemoteURL *string    `json:"avatar_remote_url,omitempty"`
	AvatarUpdatedAt *time.Time `json:"avatar_updated_at,omitempty"`

	Workouts  []Workout   `json:"-"` // The profiles's workouts
	Equipment []Equipment `json:"-"` // The profiles's equipment

	PublicKey                 string     `json:"-"` // The user's public key for ActivityPub federation
	PrivateKey                string     `json:"-"` // The user's private key for ActivityPub federation
	KeyID                     *string    `json:"key_id,omitempty"`
	ManuallyApprovesFollowers bool       `json:"manually_approves_followers"`
	LastFetchedAt             *time.Time `json:"last_fetched_at,omitempty"`
	PublicKeyFetchedAt        *time.Time `json:"public_key_fetched_at,omitempty"`
}

// Normalize normalizes locality, domain, and remote ActivityPub URLs on the profile.
func (p *Profile) Normalize() {
	if p == nil {
		return
	}
	p.normalizeLocality()
	p.normalizeDomain()
	p.normalizeRemoteFields()
}

// IsLocal reports whether the profile belongs to a local user account.
func (p *Profile) IsLocal() bool {
	if p == nil {
		return false
	}
	return p.isLocalProfile()
}

func (p *Profile) normalizeLocality() {
	p.Local = p.isLocalProfile()
}

func (p *Profile) isLocalProfile() bool {
	if p.UserID != nil || p.User != nil {
		return true
	}

	return p.Domain == nil && p.URL == nil && p.InboxURL == nil && p.OutboxURL == nil && p.FollowersURL == nil
}

func (p *Profile) normalizeDomain() {
	// Local profiles belong to a local user record and must not carry remote addressing.
	if p.isLocalProfile() {
		p.Domain = nil
		return
	}

	if p.Domain == nil && p.URL != nil {
		if parsed, err := url.Parse(strings.TrimSpace(*p.URL)); err == nil && parsed.Host != "" {
			host := parsed.Host
			p.Domain = &host
		}
	}

	if p.Domain == nil {
		return
	}

	d := strings.TrimSpace(*p.Domain)
	if d == "" {
		p.Domain = nil
		return
	}

	p.Domain = &d
}

func (p *Profile) normalizeRemoteFields() {
	if p.isLocalProfile() {
		p.URL = nil
		p.InboxURL = nil
		p.OutboxURL = nil
		p.FollowersURL = nil
		p.SharedInboxURL = nil
		p.FollowingURL = nil
		p.AvatarRemoteURL = nil
		return
	}

	p.URL = normalizeOptionalString(p.URL)
	p.InboxURL = normalizeOptionalString(p.InboxURL)
	p.OutboxURL = normalizeOptionalString(p.OutboxURL)
	p.FollowersURL = normalizeOptionalString(p.FollowersURL)
	p.SharedInboxURL = normalizeOptionalString(p.SharedInboxURL)
	p.FollowingURL = normalizeOptionalString(p.FollowingURL)
	p.AvatarRemoteURL = normalizeOptionalString(p.AvatarRemoteURL)
	p.KeyID = normalizeOptionalString(p.KeyID)
	p.Username = strings.TrimSpace(p.Username)

	if p.Username == "" && p.URL != nil {
		p.Username = deriveUsernameFromURL(*p.URL)
	}
}

func deriveUsernameFromURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	trimmedPath := strings.TrimRight(parsed.Path, "/")
	if trimmedPath == "" {
		return strings.TrimSpace(parsed.Host)
	}
	seg := strings.TrimSpace(path.Base(trimmedPath))
	seg = strings.TrimPrefix(seg, "@")
	if seg == "" || seg == "." || seg == "/" {
		return strings.TrimSpace(parsed.Host)
	}
	return seg
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}

func (p *Profile) ActorURL() string {
	if p == nil {
		return ""
	}

	if p.URL != nil && strings.TrimSpace(*p.URL) != "" {
		return strings.TrimSpace(*p.URL)
	}

	if p.Domain != nil && strings.TrimSpace(*p.Domain) != "" && strings.TrimSpace(p.Username) != "" {
		return fmt.Sprintf("https://%s/ap/users/%s", strings.TrimSpace(*p.Domain), strings.TrimSpace(p.Username))
	}

	return ""
}

// LocalAvatarPath returns the relative API path for a local profile's uploaded avatar.
func (p *Profile) LocalAvatarPath() string {
	if p == nil || !p.IsLocal() || p.AvatarUpdatedAt == nil {
		return ""
	}
	username := strings.TrimSpace(p.Username)
	if username == "" {
		return ""
	}
	return "/api/v2/users/" + url.PathEscape(username) + "/avatar?v=" + strconv.FormatInt(p.AvatarUpdatedAt.UTC().Unix(), 10)
}

// EffectiveAvatarURL returns the best available avatar URL for local or remote profiles.
func (p *Profile) EffectiveAvatarURL() string {
	if p == nil {
		return ""
	}
	if localPath := p.LocalAvatarPath(); localPath != "" {
		return localPath
	}
	if p.AvatarRemoteURL != nil {
		return strings.TrimSpace(*p.AvatarRemoteURL)
	}
	return ""
}

// ValidateRemoteUpsert validates that a remote profile has sufficient addressing information.
func (p *Profile) ValidateRemoteUpsert() error {
	if p == nil {
		return errors.New("profile is nil")
	}
	if p.URL != nil && strings.TrimSpace(*p.URL) != "" {
		return nil
	}
	if p.Domain != nil && strings.TrimSpace(*p.Domain) != "" && strings.TrimSpace(p.Username) != "" {
		return nil
	}

	return errors.New("remote profile requires url or username/domain")
}

// EnsureRemoteDisplayName populates DisplayName with Username when empty.
func (p *Profile) EnsureRemoteDisplayName() {
	if p != nil && p.DisplayName == "" {
		p.DisplayName = p.Username
	}
}

// MergeRemote updates fields on p from an incoming remote profile snapshot.
func (p *Profile) MergeRemote(incoming *Profile) {
	if p == nil || incoming == nil {
		return
	}
	mergeRemoteProfile(p, incoming)
}

func mergeRemoteProfile(existing, incoming *Profile) {
	existing.Local = false
	if strings.TrimSpace(incoming.Username) != "" {
		existing.Username = strings.TrimSpace(incoming.Username)
	}
	if strings.TrimSpace(incoming.DisplayName) != "" {
		existing.DisplayName = strings.TrimSpace(incoming.DisplayName)
	}
	if strings.TrimSpace(incoming.Summary) != "" {
		existing.Summary = incoming.Summary
	}
	if strings.TrimSpace(incoming.PublicKey) != "" {
		existing.PublicKey = incoming.PublicKey
	}
	existing.ManuallyApprovesFollowers = incoming.ManuallyApprovesFollowers
	mergeOptionalString(&existing.Domain, incoming.Domain)
	mergeOptionalString(&existing.URL, incoming.URL)
	mergeOptionalString(&existing.InboxURL, incoming.InboxURL)
	mergeOptionalString(&existing.OutboxURL, incoming.OutboxURL)
	mergeOptionalString(&existing.FollowersURL, incoming.FollowersURL)
	mergeOptionalString(&existing.SharedInboxURL, incoming.SharedInboxURL)
	mergeOptionalString(&existing.FollowingURL, incoming.FollowingURL)
	mergeOptionalString(&existing.AvatarRemoteURL, incoming.AvatarRemoteURL)
	mergeOptionalString(&existing.KeyID, incoming.KeyID)
	if incoming.LastFetchedAt != nil {
		t := *incoming.LastFetchedAt
		existing.LastFetchedAt = &t
	}
	if incoming.PublicKeyFetchedAt != nil {
		t := *incoming.PublicKeyFetchedAt
		existing.PublicKeyFetchedAt = &t
	}
}

func mergeOptionalString(dst **string, src *string) {
	if src == nil {
		return
	}

	normalized := normalizeOptionalString(src)
	if normalized == nil {
		return
	}

	*dst = normalized
}

func (p *Profile) GenerateActivityPubKeys(force bool) error {
	if !force && p.PublicKey != "" && p.PrivateKey != "" {
		return nil
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	privateKeyBytes, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return err
	}

	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: privateKeyBytes,
	})

	publicKeyBytes, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		return err
	}

	publicPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: publicKeyBytes,
	})

	p.PrivateKey = string(privatePEM)
	p.PublicKey = string(publicPEM)

	return nil
}

package dto

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
)

type UserIdentityResponse struct {
	ID          uint64    `json:"id"`
	Provider    string    `json:"provider"`
	Instance    string    `json:"instance"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	ProfileURL  string    `json:"profile_url"`
	CreatedAt   time.Time `json:"created_at"`
}

// UserProfileResponse represents user profile info in API v2 responses
type UserProfileResponse struct {
	ID                        uint64                 `json:"id"`
	Email                     string                 `json:"email"`
	Username                  string                 `json:"username"`
	Domain                    *string                `json:"domain,omitempty"`
	Name                      string                 `json:"name"`
	Birthdate                 *time.Time             `json:"birthdate,omitempty"`
	ActivityPub               bool                   `json:"activity_pub"`
	ManuallyApprovesFollowers bool                   `json:"manually_approves_followers"`
	Bio                       string                 `json:"bio"`
	IconURL                   string                 `json:"icon_url"`
	ActorIRI                  string                 `json:"actor_iri,omitempty"`
	HasAPKeys                 bool                   `json:"has_ap_keys"`
	PublicKeyFingerprint      string                 `json:"public_key_fingerprint,omitempty"`
	Active                    bool                   `json:"active"`
	Admin                     bool                   `json:"admin"`
	HasPassword               bool                   `json:"has_password"`
	WorkoutsCount             int64                  `json:"workouts_count,omitempty"`
	LastVersion               string                 `json:"last_version"`
	CreatedAt                 time.Time              `json:"created_at"`
	UpdatedAt                 time.Time              `json:"updated_at"`
	Profile                   *ProfileSettings       `json:"profile,omitempty"`
	Identities                []UserIdentityResponse `json:"identities,omitempty"`
	Token                     string                 `json:"token,omitempty"`
}

// TODO: Remove duplicate fields between UserProfileResponse and ProfileSettings

// ProfileSettings contains the user's profile
type ProfileSettings struct {
	PreferredUnits           model.UserPreferredUnits `json:"preferred_units"`
	Language                 string                   `json:"language"`
	Theme                    string                   `json:"theme"`
	MapStyle                 string                   `json:"map_style"`
	TotalsShow               string                   `json:"totals_show"`
	Timezone                 string                   `json:"timezone"`
	AutoImportDirectory      string                   `json:"auto_import_directory"`
	DefaultWorkoutVisibility model.WorkoutVisibility  `json:"default_workout_visibility"`
	StoreOriginalFile        bool                     `json:"store_original_file"`
	DefaultMetricPreferences model.MetricPreferences  `json:"default_metric_preferences"`
	APIActive                bool                     `json:"api_active"`
	APIKey                   string                   `json:"api_key,omitempty"` // #nosec G117 -- API response key is intentionally named api_key
	PreferFullDate           bool                     `json:"prefer_full_date"`
}

// AppInfoResponse represents application info in API v2 responses
type AppInfoResponse struct {
	Version                    string   `json:"version"`
	VersionSha                 string   `json:"version_sha"`
	RegistrationDisabled       bool     `json:"registration_disabled"`
	SocialsDisabled            bool     `json:"socials_disabled"`
	AutoImportEnabled          bool     `json:"auto_import_enabled"`
	ActivityPubActive          bool     `json:"activity_pub_active"`
	ActivityPubEnabled         *bool    `json:"activity_pub_enabled,omitempty"`
	ActivityPubAuthorizedFetch bool     `json:"activity_pub_authorized_fetch"`
	ActivityPubAllowlistMode   bool     `json:"activity_pub_allowlist_mode"`
	InstanceName               string   `json:"instance_name,omitempty"`
	InstanceDescription        string   `json:"instance_description,omitempty"`
	FediverseLoginEnabled      bool     `json:"fediverse_login_enabled"`
	AutoActivateUsers          bool     `json:"auto_activate_users"`
	OAuthIssuer                string   `json:"oauth_issuer,omitempty"`
	NotificationProviders      []string `json:"notification_providers"`
	WebpushPublicKey           *string  `json:"webpush_public_key,omitempty"`
	LegalNoticeLanguages       []string `json:"legal_notice_languages"`
	PrivacyLanguages           []string `json:"privacy_languages"`
}

type ActivityPubProfileSummaryResponse struct {
	ID                        uint64    `json:"id"`
	Username                  string    `json:"username"`
	Name                      string    `json:"name"`
	Handle                    string    `json:"handle"`
	ActorURL                  string    `json:"actor_url"`
	ActorIRI                  string    `json:"actor_iri,omitempty"`
	RemoteURL                 string    `json:"remote_url,omitempty"`
	Bio                       string    `json:"bio,omitempty"`
	IconURL                   string    `json:"icon_url"`
	IsExternal                bool      `json:"is_external"`
	IsOwn                     bool      `json:"is_own"`
	IsFollowing               bool      `json:"is_following"`
	FollowStatus              string    `json:"follow_status,omitempty"`
	IsBlocked                 bool      `json:"is_blocked"`
	IsMuted                   bool      `json:"is_muted"`
	ManuallyApprovesFollowers bool      `json:"manually_approves_followers"`
	PostsCount                int64     `json:"posts_count"`
	FollowersCount            int64     `json:"followers_count"`
	FollowingCount            int64     `json:"following_count"`
	MemberSince               time.Time `json:"member_since"`
}

// UserSummaryResponse represents compact public user profile info attached to workouts, likes, replies, etc.
type UserSummaryResponse struct {
	ID          uint64 `json:"id"`
	Username    string `json:"username"`
	Name        string `json:"name"`
	Handle      string `json:"handle"`
	ActorURL    string `json:"actor_url"`
	IconURL     string `json:"icon_url"`
	IsExternal  bool   `json:"is_external"`
	IsOwn       bool   `json:"is_own"`
	IsFollowing bool   `json:"is_following"`
}

// NewUserSummaryResponse converts a database User to a public UserSummaryResponse
func NewUserSummaryResponse(u *model.User) *UserSummaryResponse {
	if u == nil {
		return nil
	}
	return NewUserSummaryResponseFromProfile(&u.Profile)
}

// NewUserSummaryResponseFromProfile converts a database Profile to a public UserSummaryResponse
func NewUserSummaryResponseFromProfile(p *model.Profile) *UserSummaryResponse {
	if p == nil {
		return nil
	}

	var id uint64
	switch {
	case p.UserID != nil:
		id = *p.UserID
	case p.User != nil:
		id = p.User.ID
	default:
		id = p.ID
	}

	username := strings.TrimSpace(p.Username)
	name := strings.TrimSpace(p.DisplayName)
	var domain string
	if p.Domain != nil {
		domain = strings.TrimSpace(*p.Domain)
	}

	handle := ""
	if username != "" {
		if domain != "" {
			handle = "@" + username + "@" + domain
		} else {
			handle = "@" + username
		}
	}

	if name == "" {
		name = username
		if domain != "" {
			name = username + "@" + domain
		}
	}

	iconURL := p.EffectiveAvatarURL()

	isExternal := !p.Local || domain != ""

	return &UserSummaryResponse{
		ID:          id,
		Username:    username,
		Name:        name,
		Handle:      handle,
		ActorURL:    p.ActorURL(),
		IconURL:     iconURL,
		IsExternal:  isExternal,
		IsOwn:       false,
		IsFollowing: false,
	}
}

// NewUserProfileResponse converts a database user to API response
func NewUserProfileResponse(u *model.User) UserProfileResponse {
	username := ""
	name := ""
	var domain *string
	var birthdate *time.Time
	if u.Profile.ID != 0 {
		username = u.Profile.Username
		name = strings.TrimSpace(u.Profile.DisplayName)
		if u.Profile.Domain != nil {
			d := strings.TrimSpace(*u.Profile.Domain)
			if d != "" {
				domain = &d
			}
		}
		if name == "" {
			name = username
			if domain != nil {
				name = username + "@" + *domain
			}
		}
		if u.Profile.Birthdate != nil {
			bd := time.Time(*u.Profile.Birthdate)
			birthdate = &bd
		}
	}

	mapStyle := u.MapStyle
	if mapStyle == "" {
		mapStyle = model.DefaultProfileMapStyle
	}

	identities := make([]UserIdentityResponse, 0, len(u.Identities))
	for _, id := range u.Identities {
		identities = append(identities, UserIdentityResponse{
			ID:          id.ID,
			Provider:    id.Provider,
			Instance:    id.Instance,
			Username:    id.Username,
			DisplayName: id.DisplayName,
			AvatarURL:   id.AvatarURL,
			ProfileURL:  id.ProfileURL,
			CreatedAt:   id.CreatedAt,
		})
	}

	var actorIRI string
	if u.Profile.URL != nil {
		actorIRI = strings.TrimSpace(*u.Profile.URL)
	}
	hasAPKeys := u.Profile.PublicKey != "" && u.Profile.PrivateKey != ""
	var fingerprint string
	if u.Profile.PublicKey != "" {
		sum := sha256.Sum256([]byte(u.Profile.PublicKey))
		fingerprint = hex.EncodeToString(sum[:])
	}

	resp := UserProfileResponse{
		ID:                        u.ID,
		Email:                     u.Email,
		Username:                  username,
		Domain:                    domain,
		Name:                      name,
		Birthdate:                 birthdate,
		ActivityPub:               u.ActivityPub,
		ManuallyApprovesFollowers: u.ManuallyApprovesFollowers,
		Bio:                       u.Bio,
		IconURL:                   u.Profile.EffectiveAvatarURL(),
		ActorIRI:                  actorIRI,
		HasAPKeys:                 hasAPKeys,
		PublicKeyFingerprint:      fingerprint,
		Active:                    u.Active,
		Admin:                     u.Admin,
		HasPassword:               u.Password != "",
		LastVersion:               u.LastVersion,
		CreatedAt:                 u.CreatedAt,
		UpdatedAt:                 u.UpdatedAt,
		Identities:                identities,
		Profile: &ProfileSettings{
			PreferredUnits:           u.PreferredUnits,
			Language:                 u.Language,
			Theme:                    u.Theme,
			MapStyle:                 mapStyle,
			TotalsShow:               string(u.TotalsShow),
			Timezone:                 u.TZ,
			AutoImportDirectory:      u.AutoImportDirectory,
			DefaultWorkoutVisibility: u.EffectiveDefaultWorkoutVisibility(),
			StoreOriginalFile:        u.StoreOriginalFile,
			DefaultMetricPreferences: u.EffectiveDefaultMetricPreferences(),
			APIActive:                u.APIActive,
			PreferFullDate:           u.PreferFullDate,
		},
	}

	return resp
}

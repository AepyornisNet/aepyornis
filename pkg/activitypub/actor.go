package activitypub

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/templatehelpers"
)

const ActorContextKey = "activitypub_actor"

// AuthenticatedActor holds the verified remote actor identity attached to an inbound AP request.
type AuthenticatedActor struct {
	ActorIRI string
	KeyID    string
	Profile  *model.Profile
}

// BuildLocalActor serializes a local user into an ActivityPub Person document.
func BuildLocalActor(cfg OriginConfig, user *model.User) map[string]any {
	actorIRI := cfg.LocalActorIRI(user.Profile.Username)
	name := strings.TrimSpace(user.Profile.DisplayName)
	if name == "" {
		name = user.Profile.Username
	}
	summary := ""
	if strings.TrimSpace(user.Bio) != "" {
		summary = templatehelpers.SanitizeReplyHTML(user.Bio)
	}

	doc := map[string]any{
		"@context": []string{
			"https://www.w3.org/ns/activitystreams",
			"https://w3id.org/security/v1",
		},
		"id":                        actorIRI,
		"type":                      "Person",
		"preferredUsername":         user.Profile.Username,
		"name":                      name,
		"summary":                   summary,
		"url":                       cfg.LocalProfileURL(user.Profile.Username),
		"inbox":                     actorIRI + "/inbox",
		"outbox":                    actorIRI + "/outbox",
		"followers":                 actorIRI + "/followers",
		"following":                 actorIRI + "/following",
		"manuallyApprovesFollowers": user.ManuallyApprovesFollowers,
		"endpoints": map[string]any{
			"sharedInbox": cfg.LocalSharedInboxIRI(),
		},
		"publicKey": map[string]any{
			"id":           actorIRI + "#main-key",
			"owner":        actorIRI,
			"publicKeyPem": user.Profile.PublicKey,
		},
	}

	if localPath := user.Profile.LocalAvatarPath(); localPath != "" {
		doc["icon"] = map[string]any{
			"type":      "Image",
			"mediaType": "image/png",
			"url":       cfg.Origin() + localPath,
		}
	} else if avatar := strings.TrimSpace(derefStr(user.Profile.AvatarRemoteURL)); avatar != "" {
		doc["icon"] = map[string]any{
			"type": "Image",
			"url":  avatar,
		}
	}

	return doc
}

type rawRemoteActor struct {
	ID                        string `json:"id"`
	PreferredUsername         string `json:"preferredUsername"`
	Name                      string `json:"name"`
	Summary                   string `json:"summary"`
	Inbox                     string `json:"inbox"`
	Outbox                    string `json:"outbox"`
	Followers                 string `json:"followers"`
	Following                 string `json:"following"`
	ManuallyApprovesFollowers bool   `json:"manuallyApprovesFollowers"`
	Endpoints                 struct {
		SharedInbox string `json:"sharedInbox"`
	} `json:"endpoints"`
	Icon json.RawMessage `json:"icon"`
	Key  struct {
		ID           string `json:"id"`
		Owner        string `json:"owner"`
		PublicKeyPem string `json:"publicKeyPem"`
	} `json:"publicKey"`
}

// RemoteProfileFromActor parses a remote ActivityPub Actor JSON document into a model.Profile.
func RemoteProfileFromActor(rawJSON []byte) (*model.Profile, error) {
	var raw rawRemoteActor
	if err := json.Unmarshal(rawJSON, &raw); err != nil {
		return nil, fmt.Errorf("parse remote actor: %w", err)
	}
	actorID := strings.TrimSpace(raw.ID)
	if actorID == "" {
		return nil, errors.New("remote actor missing id")
	}
	parsedURL, err := url.Parse(actorID)
	if err != nil || parsedURL.Host == "" {
		return nil, fmt.Errorf("invalid remote actor id %q", actorID)
	}

	domain := strings.ToLower(parsedURL.Host)
	now := time.Now().UTC()

	p := &model.Profile{
		Local:                     false,
		Username:                  strings.TrimSpace(raw.PreferredUsername),
		Domain:                    &domain,
		DisplayName:               strings.TrimSpace(raw.Name),
		Summary:                   templatehelpers.SanitizeReplyHTML(raw.Summary),
		URL:                       strPtrOrNil(actorID),
		InboxURL:                  strPtrOrNil(raw.Inbox),
		OutboxURL:                 strPtrOrNil(raw.Outbox),
		FollowersURL:              strPtrOrNil(raw.Followers),
		SharedInboxURL:            strPtrOrNil(raw.Endpoints.SharedInbox),
		FollowingURL:              strPtrOrNil(raw.Following),
		ManuallyApprovesFollowers: raw.ManuallyApprovesFollowers,
		PublicKey:                 strings.TrimSpace(raw.Key.PublicKeyPem),
		KeyID:                     strPtrOrNil(raw.Key.ID),
		LastFetchedAt:             &now,
	}
	if p.PublicKey != "" {
		p.PublicKeyFetchedAt = &now
	}
	if iconURL := parseActorIconURL(raw.Icon); iconURL != "" {
		p.AvatarRemoteURL = &iconURL
	}
	p.EnsureRemoteDisplayName()
	p.Normalize()
	return p, nil
}

func parseActorIconURL(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s)
		}
		return ""
	}
	if strings.HasPrefix(trimmed, "[") {
		var arr []struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
			return strings.TrimSpace(arr[0].URL)
		}
		return ""
	}
	var obj struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.URL)
	}
	return ""
}

func strPtrOrNil(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

package activitypub

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
)

var (
	ErrDomainSuspended = errors.New("remote domain is suspended")
	ErrKeyHostMismatch = errors.New("signature key host does not match actor host")
)

// KeyResolver resolves and caches remote ActivityPub public keys.
type KeyResolver interface {
	ResolveKey(ctx context.Context, keyID string, forceRefresh bool) (crypto.PublicKey, *model.Profile, error)
}

type keyResolver struct {
	client          *HTTPClient
	profileRepo     repository.Profile
	modRepo         repository.APModeration
	allowlistModeFn func() bool
}

// NewKeyResolver constructs a KeyResolver backed by profileRepo, modRepo, and the SSRF-safe HTTPClient.
func NewKeyResolver(
	client *HTTPClient,
	profileRepo repository.Profile,
	modRepo repository.APModeration,
	allowlistModeFn func() bool,
) KeyResolver {
	return &keyResolver{
		client:          client,
		profileRepo:     profileRepo,
		modRepo:         modRepo,
		allowlistModeFn: allowlistModeFn,
	}
}

//nolint:gocyclo // resolves cached, refreshed, or fetched ActivityPub public keys with moderation checks
func (r *keyResolver) ResolveKey(ctx context.Context, keyID string, forceRefresh bool) (crypto.PublicKey, *model.Profile, error) {
	trimmed := strings.TrimSpace(keyID)
	parsedKeyURL, err := url.Parse(trimmed)
	if err != nil || parsedKeyURL.Host == "" {
		return nil, nil, fmt.Errorf("invalid keyId %q", keyID)
	}

	domain := strings.ToLower(parsedKeyURL.Hostname())
	if r.modRepo != nil {
		allowlist := false
		if r.allowlistModeFn != nil {
			allowlist = r.allowlistModeFn()
		}
		policy, pErr := r.modRepo.GetEffectiveDomainPolicy(ctx, domain, allowlist)
		if pErr == nil && policy == model.APDomainPolicySuspend {
			return nil, nil, ErrDomainSuspended
		}
	}

	actorHint := actorIRIFromKeyURL(parsedKeyURL)
	if !forceRefresh && r.profileRepo != nil {
		if prof, pErr := r.profileRepo.GetByURL(ctx, actorHint); pErr == nil && prof != nil && strings.TrimSpace(prof.PublicKey) != "" {
			if pub, kErr := parsePublicKeyPEM(prof.PublicKey); kErr == nil {
				return pub, prof, nil
			}
		}
	}

	if r.client == nil {
		return nil, nil, errors.New("http client is required to fetch remote key")
	}

	actorIRI, inlinePubPEM, err := r.fetchActorIRIForKey(ctx, trimmed, parsedKeyURL)
	if err != nil {
		return nil, nil, err
	}

	if err := verifySameHost(parsedKeyURL, actorIRI); err != nil {
		return nil, nil, err
	}

	actorBody, status, _, err := r.client.GetJSON(ctx, actorIRI, "", DefaultMaxJSONBytes, nil)
	if err != nil {
		return nil, nil, err
	}
	if status < 200 || status >= 300 {
		return nil, nil, fmt.Errorf("fetch actor %s returned status %d", actorIRI, status)
	}

	remoteProf, err := RemoteProfileFromActor(actorBody)
	if err != nil {
		return nil, nil, err
	}
	if remoteProf.PublicKey == "" && inlinePubPEM != "" {
		remoteProf.PublicKey = inlinePubPEM
		now := time.Now().UTC()
		remoteProf.PublicKeyFetchedAt = &now
	}
	if remoteProf.PublicKey == "" {
		return nil, nil, fmt.Errorf("remote actor %s has no publicKeyPem", actorIRI)
	}
	if remoteProf.KeyID == nil {
		remoteProf.KeyID = &trimmed
	}

	pub, err := parsePublicKeyPEM(remoteProf.PublicKey)
	if err != nil {
		return nil, nil, err
	}

	if r.profileRepo != nil {
		if saved, uErr := r.profileRepo.UpsertRemote(ctx, remoteProf); uErr == nil && saved != nil {
			remoteProf = saved
		}
	}

	return pub, remoteProf, nil
}

func (r *keyResolver) fetchActorIRIForKey(ctx context.Context, rawKeyID string, parsedKeyURL *url.URL) (string, string, error) {
	if parsedKeyURL.Fragment != "" {
		return actorIRIFromKeyURL(parsedKeyURL), "", nil
	}

	// Non-fragment keyId (e.g. GoToSocial /users/alice/main-key): fetch key document and read owner or id.
	body, status, _, err := r.client.GetJSON(ctx, rawKeyID, "", DefaultMaxJSONBytes, nil)
	if err != nil {
		return "", "", err
	}
	if status < 200 || status >= 300 {
		return "", "", fmt.Errorf("fetch key %s returned status %d", rawKeyID, status)
	}

	var doc struct {
		ID           string `json:"id"`
		Owner        string `json:"owner"`
		PublicKeyPem string `json:"publicKeyPem"`
		PublicKey    struct {
			Owner        string `json:"owner"`
			PublicKeyPem string `json:"publicKeyPem"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", "", err
	}
	if strings.TrimSpace(doc.Owner) != "" {
		return strings.TrimSpace(doc.Owner), strings.TrimSpace(doc.PublicKeyPem), nil
	}
	if strings.TrimSpace(doc.PublicKey.Owner) != "" {
		return strings.TrimSpace(doc.PublicKey.Owner), strings.TrimSpace(doc.PublicKey.PublicKeyPem), nil
	}
	if strings.TrimSpace(doc.ID) != "" {
		return strings.TrimSpace(doc.ID), strings.TrimSpace(doc.PublicKey.PublicKeyPem), nil
	}
	return "", "", fmt.Errorf("key document %s missing owner/id", rawKeyID)
}

func actorIRIFromKeyURL(u *url.URL) string {
	clone := *u
	clone.Fragment = ""
	return clone.String()
}

func verifySameHost(keyURL *url.URL, actorIRI string) error {
	actorURL, err := url.Parse(strings.TrimSpace(actorIRI))
	if err != nil || actorURL.Host == "" {
		return fmt.Errorf("%w: invalid actor IRI %q", ErrKeyHostMismatch, actorIRI)
	}
	if !strings.EqualFold(keyURL.Host, actorURL.Host) {
		return fmt.Errorf("%w: key host %q != actor host %q", ErrKeyHostMismatch, keyURL.Host, actorURL.Host)
	}
	return nil
}

func parsePublicKeyPEM(pemStr string) (crypto.PublicKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemStr)))
	if block == nil {
		return nil, errors.New("invalid PEM public key")
	}
	if pub, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		return pub, nil
	}
	if rsaPub, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return rsaPub, nil
	}
	return nil, errors.New("unsupported public key format")
}

package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
)

type ActivityPubProfileService interface {
	GetByActorIRI(ctx context.Context, actorIRI string) (*model.Profile, error)
	GetByHandleOrIRI(ctx context.Context, handleOrIRI string) (*model.Profile, error)
	RefreshByID(ctx context.Context, profileID uint64) (*model.Profile, error)
}

type activityPubProfileService struct {
	cfg            *config.Config
	apClient       *activitypub.HTTPClient
	profileRepo    repository.Profile
	moderationRepo repository.APModeration
}

func NewActivityPubProfileService(injector do.Injector) (ActivityPubProfileService, error) {
	cfg, _ := do.Invoke[*config.Config](injector)
	apClient, _ := do.Invoke[*activitypub.HTTPClient](injector)
	if apClient == nil {
		allowPriv := cfg != nil && cfg.ActivityPubAllowPrivateIPs
		apClient = activitypub.NewHTTPClient(allowPriv, "Aepyornis/1.0")
	}
	modRepo, _ := do.Invoke[repository.APModeration](injector)
	return &activityPubProfileService{
		cfg:            cfg,
		apClient:       apClient,
		profileRepo:    do.MustInvoke[repository.Profile](injector),
		moderationRepo: modRepo,
	}, nil
}

func (s *activityPubProfileService) GetByHandleOrIRI(ctx context.Context, handleOrIRI string) (*model.Profile, error) {
	trimmed := strings.TrimSpace(handleOrIRI)
	if trimmed == "" {
		return nil, errors.New("actor handle or iri is empty")
	}

	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		return s.GetByActorIRI(ctx, trimmed)
	}

	username, domain, err := activitypub.ParseActorHandle(trimmed)
	if err != nil || username == "" || domain == "" {
		return nil, activitypub.ErrInvalidActorHandle
	}

	if existing, pErr := s.profileRepo.GetByUsername(ctx, username, domain); pErr == nil && existing != nil {
		if existing.LastFetchedAt != nil && time.Since(*existing.LastFetchedAt) < 15*time.Minute {
			return existing, nil
		}
		if existing.URL != nil && *existing.URL != "" {
			if refreshed, fErr := s.fetchAndSaveActor(ctx, *existing.URL); fErr == nil {
				return refreshed, nil
			}
			return existing, nil
		}
	}

	if err := s.checkDomainAllowed(ctx, domain); err != nil {
		return nil, err
	}

	actorIRI, err := activitypub.FetchWebFinger(ctx, s.apClient, username, domain)
	if err != nil {
		return nil, err
	}
	return s.GetByActorIRI(ctx, actorIRI)
}

func (s *activityPubProfileService) RefreshByID(ctx context.Context, profileID uint64) (*model.Profile, error) {
	if profileID == 0 {
		return nil, errors.New("profile id is required")
	}
	existing, err := s.profileRepo.GetByID(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if existing.IsLocal() {
		return nil, errors.New("cannot refresh local profile from federation")
	}
	if existing.URL == nil || strings.TrimSpace(*existing.URL) == "" {
		return nil, errors.New("remote profile has no actor url")
	}
	return s.fetchAndSaveActor(ctx, *existing.URL)
}

func (s *activityPubProfileService) GetByActorIRI(ctx context.Context, actorIRI string) (*model.Profile, error) {
	actorIRI = strings.TrimSpace(actorIRI)
	if actorIRI == "" {
		return nil, errors.New("actor iri is empty")
	}

	parsed, err := url.Parse(actorIRI)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid actor iri %q", actorIRI)
	}
	if err := s.checkDomainAllowed(ctx, strings.ToLower(parsed.Hostname())); err != nil {
		return nil, err
	}

	existing, err := s.profileRepo.GetByURL(ctx, actorIRI)
	if err == nil && existing != nil {
		return existing, nil
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	return s.fetchAndSaveActor(ctx, actorIRI)
}

func (s *activityPubProfileService) fetchAndSaveActor(ctx context.Context, actorIRI string) (*model.Profile, error) {
	body, status, _, err := s.apClient.GetJSON(ctx, actorIRI, "", activitypub.DefaultMaxJSONBytes, nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("fetch actor %s returned status %d", actorIRI, status)
	}

	profile, err := activitypub.RemoteProfileFromActor(body)
	if err != nil {
		return nil, err
	}

	return s.profileRepo.UpsertRemote(ctx, profile)
}

func (s *activityPubProfileService) checkDomainAllowed(ctx context.Context, domain string) error {
	if s.moderationRepo == nil || domain == "" {
		return nil
	}
	allowlist := s.cfg != nil && s.cfg.ActivityPubAllowlistMode
	policy, err := s.moderationRepo.GetEffectiveDomainPolicy(ctx, domain, allowlist)
	if err == nil && policy == model.APDomainPolicySuspend {
		return activitypub.ErrDomainSuspended
	}
	return nil
}

package service

import (
	"context"
	"errors"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
)

type ActivityPubProfileService interface {
	GetByActorIRI(ctx context.Context, actorIRI string) (*model.Profile, error)
}

type activityPubProfileService struct {
	profileRepo repository.Profile
}

func NewActivityPubProfileService(injector do.Injector) (ActivityPubProfileService, error) {
	return &activityPubProfileService{
		profileRepo: do.MustInvoke[repository.Profile](injector),
	}, nil
}

func (s *activityPubProfileService) GetByActorIRI(ctx context.Context, actorIRI string) (*model.Profile, error) {
	actorIRI = strings.TrimSpace(actorIRI)
	if actorIRI == "" {
		return nil, errors.New("actor iri is empty")
	}

	existing, err := s.profileRepo.GetByURL(ctx, actorIRI)
	if err == nil && existing != nil {
		return existing, nil
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	actor, err := aputil.LoadRemoteActor(ctx, actorIRI)
	if err != nil {
		return nil, err
	}

	profile, err := aputil.RemoteProfileFromActor(actor)
	if err != nil {
		return nil, err
	}

	saved, err := s.profileRepo.UpsertRemote(ctx, profile)
	if err != nil {
		return nil, err
	}

	return saved, nil
}

package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
)

type ActivityPubRequestService interface {
	HTTPClient() *http.Client
	SendSignedActivity(ctx context.Context, keyID, privateKeyPEM, inbox string, payload []byte) error
}

type activityPubRequestService struct {
	client      *http.Client
	profileRepo repository.Profile
}

func NewActivityPubRequestService(injector do.Injector) (ActivityPubRequestService, error) {
	profileRepo, _ := do.Invoke[repository.Profile](injector)
	cfg, _ := do.Invoke[*config.Config](injector)
	allowPrivate := cfg != nil && cfg.ActivityPubAllowPrivateIPs

	return &activityPubRequestService{
		client:      activitypub.NewHTTPClient(allowPrivate, "Aepyornis/1.0").StandardClient(),
		profileRepo: profileRepo,
	}, nil
}

func (s *activityPubRequestService) HTTPClient() *http.Client {
	return s.client
}

func (s *activityPubRequestService) SendSignedActivity(ctx context.Context, keyID, privateKeyPEM, inbox string, payload []byte) error {
	if strings.TrimSpace(inbox) == "" {
		return errors.New("inbox is empty")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, inbox, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/activity+json")
	req.Header.Set("Accept", "application/activity+json")

	if err := activitypub.SignRequest(req, payload, activitypub.SignerParams{
		KeyID:         keyID,
		PrivateKeyPEM: privateKeyPEM,
	}); err != nil {
		return err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("remote inbox rejected activity: %s", resp.Status)
	}

	return nil
}

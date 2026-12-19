package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

const JobDeliverActivityPub = "deliver_activitypub"

type DeliverActivityPubArgs struct {
	DeliveryID   uint64 `json:"delivery_id"`
	SenderUserID uint64 `json:"sender_user_id"`
}

type ActivityPubDeliveryService interface {
	EnqueueStatusFanout(ctx context.Context, sender *model.User, status *model.APStatus, extraInboxes ...string) error
	EnqueueDirectActivity(ctx context.Context, sender *model.User, targetProfileID *uint64, targetInboxURL string, activityJSON []byte) error
	EnqueueDeliveryJob(ctx context.Context, deliveryID uint64) error
}

type activityPubDeliveryService struct {
	cfg            *config.Config
	gueClient      *gue.Client
	deliveryRepo   repository.APStatusDelivery
	outboxRepo     repository.APOutbox
	moderationRepo repository.APModeration
}

func NewActivityPubDeliveryService(injector do.Injector) (ActivityPubDeliveryService, error) {
	gc, _ := do.Invoke[*gue.Client](injector)
	return &activityPubDeliveryService{
		cfg:            do.MustInvoke[*config.Config](injector),
		gueClient:      gc,
		deliveryRepo:   do.MustInvoke[repository.APStatusDelivery](injector),
		outboxRepo:     do.MustInvoke[repository.APOutbox](injector),
		moderationRepo: do.MustInvoke[repository.APModeration](injector),
	}, nil
}

//nolint:gocyclo // resolves sharedInbox deduplication, domain policies, and enqueues delivery jobs
func (s *activityPubDeliveryService) EnqueueStatusFanout(ctx context.Context, sender *model.User, status *model.APStatus, extraInboxes ...string) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || s.cfg.Offline || sender == nil || status == nil {
		return nil
	}
	if status.ID == 0 || sender.Profile.ID == 0 {
		return errors.New("status ID and sender profile ID are required")
	}

	// Enqueue follower sharedInbox targets via repository (deduped + block-filtered in SQL).
	if _, err := s.deliveryRepo.EnqueueDeliveryTargets(ctx, status.ID, sender.Profile.ID); err != nil {
		return err
	}

	// Merge extraInboxes (if any) without duplicating local or already-enqueued targets.
	localHost := strings.ToLower(strings.TrimSpace(s.cfg.Host))
	seenExtra := make(map[string]struct{}, len(extraInboxes))
	for _, rawInbox := range extraInboxes {
		inbox := strings.TrimSpace(rawInbox)
		if inbox == "" {
			continue
		}
		if _, ok := seenExtra[inbox]; ok {
			continue
		}
		seenExtra[inbox] = struct{}{}

		u, err := url.Parse(inbox)
		if err != nil || u.Host == "" {
			continue
		}
		dom := strings.ToLower(u.Hostname())
		if localHost != "" && strings.EqualFold(u.Host, localHost) {
			continue
		}
		policy, pErr := s.moderationRepo.GetEffectiveDomainPolicy(ctx, dom, s.cfg.ActivityPubAllowlistMode)
		if pErr == nil && policy == model.APDomainPolicySuspend {
			continue
		}
		_, _ = s.deliveryRepo.EnqueueSingleTarget(ctx, status.ID, nil, inbox, dom)
	}

	// Enqueue gue jobs for all pending deliveries belonging to this status.
	items, _, err := s.deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusPending, "", 500, 0)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.APStatusID != status.ID {
			continue
		}
		if err := s.enqueueDeliveryJob(ctx, item.ID, sender.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *activityPubDeliveryService) EnqueueDirectActivity(
	ctx context.Context,
	sender *model.User,
	targetProfileID *uint64,
	targetInboxURL string,
	activityJSON []byte,
) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || s.cfg.Offline || sender == nil {
		return nil
	}
	inbox := strings.TrimSpace(targetInboxURL)
	if inbox == "" || len(activityJSON) == 0 {
		return nil
	}

	u, err := url.Parse(inbox)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid target inbox URL %q", targetInboxURL)
	}
	dom := strings.ToLower(u.Hostname())
	policy, pErr := s.moderationRepo.GetEffectiveDomainPolicy(ctx, dom, s.cfg.ActivityPubAllowlistMode)
	if pErr == nil && policy == model.APDomainPolicySuspend {
		return nil
	}

	var parsed struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	_ = json.Unmarshal(activityJSON, &parsed)
	actID := strings.TrimSpace(parsed.ID)
	if actID == "" {
		oc := activitypub.OriginConfig{Host: s.cfg.Host, WebRoot: s.cfg.WebRoot, FallbackScheme: "https"}
		actID = oc.Origin() + "/ap/activities/" + uuid.NewString()
	}

	profID := sender.Profile.ID
	now := time.Now().UTC()
	entry := &model.APStatus{
		PublicUUID:  uuid.New(),
		ProfileID:   &profID,
		StatusType:  "activity",
		Origin:      "local",
		ActivityID:  actID,
		ObjectID:    actID,
		Activity:    json.RawMessage(activityJSON),
		Payload:     json.RawMessage(activityJSON),
		PublishedAt: &now,
	}
	if err := s.outboxRepo.CreateEntry(ctx, entry); err != nil {
		return err
	}

	del, err := s.deliveryRepo.EnqueueSingleTarget(ctx, entry.ID, targetProfileID, inbox, dom)
	if err != nil {
		return err
	}
	return s.enqueueDeliveryJob(ctx, del.ID, sender.ID)
}

func (s *activityPubDeliveryService) EnqueueDeliveryJob(ctx context.Context, deliveryID uint64) error {
	return s.enqueueDeliveryJob(ctx, deliveryID, 0)
}

func (s *activityPubDeliveryService) enqueueDeliveryJob(ctx context.Context, deliveryID, senderUserID uint64) error {
	if s.gueClient == nil {
		return nil
	}
	raw, err := json.Marshal(DeliverActivityPubArgs{
		DeliveryID:   deliveryID,
		SenderUserID: senderUserID,
	})
	if err != nil {
		return err
	}
	return s.gueClient.Enqueue(ctx, &gue.Job{
		Type: JobDeliverActivityPub,
		Args: raw,
	})
}

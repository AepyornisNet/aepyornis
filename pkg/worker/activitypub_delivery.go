package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/vgarvardt/gue/v6"
)

const (
	JobDeliverActivityPub = service.JobDeliverActivityPub
	maxDeliveryAttempts   = 8
)

// EnqueueAPDeliveriesForEntry enqueues follower deliveries for the given status entry.
func EnqueueAPDeliveriesForEntry(ctx context.Context, client *gue.Client, deliveryRepo repository.APStatusDelivery, entryID uint64) error {
	pending, err := deliveryRepo.ListPendingDeliveriesForEntry(ctx, entryID)
	if err != nil {
		return fmt.Errorf("EnqueueAPDeliveriesForEntry: list deliveries: %w", err)
	}

	for i := range pending {
		if err := enqueueJob(ctx, client, MainQueue, JobDeliverActivityPub, pending[i]); err != nil {
			return fmt.Errorf("EnqueueAPDeliveriesForEntry: enqueue delivery for %s: %w", pending[i].ActorIRI, err)
		}
	}

	return nil
}

//nolint:gocyclo // executes signed ActivityPub HTTP delivery with backoff retry and dead-letter handling
func makeDeliverActivityPubHandler(
	cfg *config.Config,
	logger *slog.Logger,
	gc *gue.Client,
	apClient *activitypub.HTTPClient,
	deliveryRepo repository.APStatusDelivery,
	apStatusRepo repository.APOutbox,
	userRepo repository.User,
	modRepo repository.APModeration,
) gue.WorkFunc {
	return func(ctx context.Context, j *gue.Job) error {
		var args service.DeliverActivityPubArgs
		if err := json.Unmarshal(j.Args, &args); err != nil {
			return fmt.Errorf("deliver_activitypub: unmarshal args: %w", err)
		}
		if args.DeliveryID == 0 {
			return nil
		}

		if cfg == nil || !cfg.IsActivityPubEnabled() || cfg.Offline {
			return nil
		}

		delivery, err := deliveryRepo.GetByID(ctx, args.DeliveryID)
		if err != nil {
			return fmt.Errorf("deliver_activitypub: get delivery %d: %w", args.DeliveryID, err)
		}
		if delivery.Status == model.APDeliveryStatusDelivered || delivery.Status == model.APDeliveryStatusDeadLetter {
			return nil
		}

		if modRepo != nil && delivery.TargetDomain != "" {
			policy, pErr := modRepo.GetEffectiveDomainPolicy(ctx, delivery.TargetDomain, cfg.ActivityPubAllowlistMode)
			if pErr == nil && policy == model.APDomainPolicySuspend {
				zero := 0
				return deliveryRepo.MarkFailed(ctx, delivery.ID, model.APDeliveryStatusDeadLetter, &zero, "domain suspended", time.Now().UTC(), nil)
			}
		}

		statusRow, err := apStatusRepo.GetByID(ctx, delivery.APStatusID)
		if err != nil {
			return fmt.Errorf("deliver_activitypub: get status %d: %w", delivery.APStatusID, err)
		}

		u, err := userRepo.GetByID(ctx, args.SenderUserID)
		if err != nil {
			return fmt.Errorf("deliver_activitypub: get user %d: %w", args.SenderUserID, err)
		}
		if u.Profile.PrivateKey == "" {
			logger.Warn("Skipping ActivityPub delivery due to missing private key", "user_id", u.ID)
			return nil
		}

		oc := activitypub.OriginConfig{
			Host:           cfg.Host,
			WebRoot:        cfg.WebRoot,
			FallbackScheme: "https",
		}
		actorIRI := oc.LocalActorIRI(u.Profile.Username)

		deliverCtx, cancel := context.WithTimeout(ctx, activitypub.DefaultRequestTimeout)
		defer cancel()

		httpStatus, respBody, sendErr := apClient.PostSignedActivity(deliverCtx, delivery.TargetInboxURL, statusRow.Activity, activitypub.SignerParams{
			KeyID:         actorIRI + "#main-key",
			PrivateKeyPEM: u.Profile.PrivateKey,
		})

		now := time.Now().UTC()
		if sendErr == nil && httpStatus >= 200 && httpStatus < 300 {
			return deliveryRepo.MarkDelivered(ctx, delivery.ID, httpStatus, now)
		}

		errMsg := formatDeliveryError(httpStatus, respBody, sendErr)
		var httpStatusPtr *int
		if httpStatus > 0 {
			s := httpStatus
			httpStatusPtr = &s
		}

		nextAttemptCount := delivery.Attempts + 1
		if isPermanentDeliveryFailure(httpStatus) || nextAttemptCount >= maxDeliveryAttempts {
			return deliveryRepo.MarkFailed(ctx, delivery.ID, model.APDeliveryStatusDeadLetter, httpStatusPtr, errMsg, now, nil)
		}

		delay := min(time.Minute*(1<<delivery.Attempts), 6*time.Hour)
		nextRetry := now.Add(delay)
		if err := deliveryRepo.MarkFailed(ctx, delivery.ID, model.APDeliveryStatusFailed, httpStatusPtr, errMsg, now, &nextRetry); err != nil {
			return err
		}

		if gc != nil {
			if raw, mErr := json.Marshal(args); mErr == nil {
				_ = gc.Enqueue(ctx, &gue.Job{
					Type:  JobDeliverActivityPub,
					Args:  raw,
					RunAt: nextRetry,
				})
			}
		}
		return nil
	}
}

func isPermanentDeliveryFailure(status int) bool {
	switch status {
	case http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusGone,
		http.StatusUnprocessableEntity:
		return true
	default:
		return false
	}
}

func formatDeliveryError(status int, body []byte, err error) string {
	var msg string
	if err != nil {
		msg = err.Error()
	} else {
		msg = fmt.Sprintf("HTTP %d: %s", status, string(body))
	}
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}

package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	vocab "github.com/go-ap/activitypub"
	"github.com/go-ap/jsonld"
	"github.com/google/uuid"
	"github.com/vgarvardt/gue/v6"
)

func PublishReplyToActivityPub(
	ctx context.Context,
	client *gue.Client,
	cfg *config.Config,
	apOutboxRepo repository.APOutbox,
	deliveryRepo repository.APStatusDelivery,
	author *model.User,
	workout *model.Workout,
	reply *model.APStatus,
) error {
	if author == nil || workout == nil || reply == nil {
		return nil
	}

	if !author.ActivityPubEnabled() || author.Profile.PrivateKey == "" {
		return nil
	}

	if workout.Profile == nil || workout.Profile.UserID == nil {
		return nil
	}

	parentEntry, err := apOutboxRepo.GetEntryForWorkout(ctx, *workout.Profile.UserID, workout.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}

		return err
	}

	actorURL, err := localActorURL(cfg, author)
	if err != nil {
		return err
	}

	to, cc := parentActivityAudience(parentEntry.Activity, actorURL)
	publishedAt := time.Now().UTC()

	createUUID := uuid.New()
	createActivityID := fmt.Sprintf("%s/outbox/%s", actorURL, createUUID.String())
	createObjectID := createActivityID + "#object"

	note := aputil.NewWorkoutNote()
	note.ID = vocab.ID(createObjectID)
	note.AttributedTo = vocab.IRI(actorURL)
	note.Published = publishedAt
	note.Content = vocab.DefaultNaturalLanguage(reply.Content)
	note.SetInReplyTo(vocab.IRI(parentEntry.ObjectID))

	createActivity := vocab.Activity{
		ID:        vocab.ID(createActivityID),
		Type:      vocab.CreateType,
		Actor:     vocab.IRI(actorURL),
		Published: publishedAt,
		To:        to,
		CC:        cc,
		Object:    note,
	}

	createActivityJSON, err := jsonld.WithContext(aputil.WorkoutJSONLDContext()).Marshal(createActivity)
	if err != nil {
		return err
	}

	noteJSON, err := jsonld.WithContext(aputil.WorkoutJSONLDContext()).Marshal(note)
	if err != nil {
		return err
	}

	if err := apOutboxRepo.PublishReply(ctx, reply.ID, author.Profile.ID, createActivityID, createObjectID, createActivityJSON, noteJSON, publishedAt); err != nil {
		return err
	}
	reply.ActivityID = createActivityID
	reply.ObjectID = createObjectID
	reply.Activity = createActivityJSON
	reply.Payload = noteJSON
	reply.PublishedAt = &publishedAt

	if err := EnqueueAPDeliveriesForEntry(ctx, client, deliveryRepo, reply.ID); err != nil {
		return err
	}

	return nil
}

func parentActivityAudience(raw []byte, actorURL string) (vocab.ItemCollection, vocab.ItemCollection) {
	activity := vocab.Activity{}
	if err := jsonld.Unmarshal(raw, &activity); err == nil {
		if len(activity.To) > 0 || len(activity.CC) > 0 {
			return activity.To, activity.CC
		}
	}

	return vocab.ItemCollection{vocab.IRI(actorURL + "/followers")}, vocab.ItemCollection{}
}

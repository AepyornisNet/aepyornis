package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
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

	if workout.Profile == nil {
		return nil
	}

	var parentEntry *model.APStatus
	if workout.Profile.UserID != nil {
		var pErr error
		parentEntry, pErr = apOutboxRepo.GetEntryForWorkout(ctx, *workout.Profile.UserID, workout.ID)
		if pErr != nil {
			if errors.Is(pErr, repository.ErrNotFound) {
				return nil
			}
			return pErr
		}
	} else if workout.RemoteAPStatusID != nil {
		var pErr error
		parentEntry, pErr = apOutboxRepo.GetByID(ctx, *workout.RemoteAPStatusID)
		if pErr != nil {
			return pErr
		}
	} else {
		return nil
	}

	actorURL := activitypub.OriginConfig{
		Host:           cfg.Host,
		WebRoot:        cfg.WebRoot,
		FallbackHost:   cfg.Host,
		FallbackScheme: "https",
	}.LocalActorIRI(author.Profile.Username)
	if actorURL == "" {
		return errors.New("could not determine local actor URL")
	}

	to, cc := parentActivityAudience(parentEntry.Activity, actorURL)
	publishedAt := time.Now().UTC()

	replyUUID := reply.PublicUUID
	if replyUUID == uuid.Nil {
		replyUUID = uuid.New()
	}
	createActivityID := fmt.Sprintf("%s/outbox/%s#create", actorURL, replyUUID.String())
	createObjectID := fmt.Sprintf("%s/outbox/%s", actorURL, replyUUID.String())

	note := vocab.ObjectNew(vocab.NoteType)
	note.ID = vocab.ID(createObjectID)
	note.AttributedTo = vocab.IRI(actorURL)
	note.Published = publishedAt
	note.Content = vocab.DefaultNaturalLanguage(reply.Content)
	note.InReplyTo = vocab.IRI(parentEntry.ObjectID)

	createActivity := vocab.Activity{
		ID:        vocab.ID(createActivityID),
		Type:      vocab.CreateType,
		Actor:     vocab.IRI(actorURL),
		Published: publishedAt,
		To:        to,
		CC:        cc,
		Object:    note,
	}

	createActivityJSON, err := jsonld.WithContext(jsonld.IRI("https://www.w3.org/ns/activitystreams")).Marshal(createActivity)
	if err != nil {
		return err
	}

	noteJSON, err := jsonld.WithContext(jsonld.IRI("https://www.w3.org/ns/activitystreams")).Marshal(note)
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

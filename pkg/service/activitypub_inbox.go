package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/notification"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

type ActivityPubInboxService interface {
	ProcessActivity(ctx context.Context, senderProfile *model.Profile, recipientUser *model.User, rawBody []byte) (int, error)
}

type activityPubInboxService struct {
	cfg              *config.Config
	logger           *slog.Logger
	gueClient        *gue.Client
	userRepo         repository.User
	profileRepo      repository.Profile
	followerRepo     repository.Follower
	apStatusRepo     repository.APStatus
	outboxRepo       repository.APOutbox
	workoutRepo      repository.Workout
	workoutLikeRepo  repository.WorkoutLike
	workoutReplyRepo repository.WorkoutReply
	routeSegmentRepo repository.RouteSegment
	apModRepo        repository.APModeration
	apClient         *activitypub.HTTPClient
	deliverySvc      ActivityPubDeliveryService
	notifySvc        NotificationService
}

func NewActivityPubInboxService(injector do.Injector) (ActivityPubInboxService, error) {
	cfg, _ := do.Invoke[*config.Config](injector)
	logger, _ := do.Invoke[*slog.Logger](injector)
	if logger == nil {
		logger = slog.Default()
	}
	gueClient, _ := do.Invoke[*gue.Client](injector)
	outboxRepo, _ := do.Invoke[repository.APOutbox](injector)
	workoutRepo, _ := do.Invoke[repository.Workout](injector)
	workoutLikeRepo, _ := do.Invoke[repository.WorkoutLike](injector)
	workoutReplyRepo, _ := do.Invoke[repository.WorkoutReply](injector)
	routeSegmentRepo, _ := do.Invoke[repository.RouteSegment](injector)
	apClient, _ := do.Invoke[*activitypub.HTTPClient](injector)
	if apClient == nil {
		allowPriv := cfg != nil && cfg.ActivityPubAllowPrivateIPs
		apClient = activitypub.NewHTTPClient(allowPriv, "Aepyornis/1.0")
	}
	deliverySvc, _ := do.Invoke[ActivityPubDeliveryService](injector)
	notifySvc, _ := do.Invoke[NotificationService](injector)
	return &activityPubInboxService{
		cfg:              cfg,
		logger:           logger,
		gueClient:        gueClient,
		userRepo:         do.MustInvoke[repository.User](injector),
		profileRepo:      do.MustInvoke[repository.Profile](injector),
		followerRepo:     do.MustInvoke[repository.Follower](injector),
		apStatusRepo:     do.MustInvoke[repository.APStatus](injector),
		outboxRepo:       outboxRepo,
		workoutRepo:      workoutRepo,
		workoutLikeRepo:  workoutLikeRepo,
		workoutReplyRepo: workoutReplyRepo,
		routeSegmentRepo: routeSegmentRepo,
		apModRepo:        do.MustInvoke[repository.APModeration](injector),
		apClient:         apClient,
		deliverySvc:      deliverySvc,
		notifySvc:        notifySvc,
	}, nil
}

type inboundActivity struct {
	ID     string          `json:"id"`
	Type   string          `json:"type"`
	Actor  json.RawMessage `json:"actor"`
	Object json.RawMessage `json:"object"`
	To     json.RawMessage `json:"to"`
	CC     json.RawMessage `json:"cc"`
}

//nolint:gocyclo // ProcessActivity dispatches all supported ActivityPub inbox activity types with moderation and dedup checks.
func (s *activityPubInboxService) ProcessActivity(ctx context.Context, senderProfile *model.Profile, recipientUser *model.User, rawBody []byte) (int, error) {
	if senderProfile == nil || strings.TrimSpace(senderProfile.ActorURL()) == "" {
		return http.StatusUnauthorized, errors.New("missing authenticated sender profile")
	}

	var act inboundActivity
	if err := json.Unmarshal(rawBody, &act); err != nil {
		return http.StatusBadRequest, fmt.Errorf("invalid activity json: %w", err)
	}

	actID := strings.TrimSpace(act.ID)
	actType := strings.TrimSpace(act.Type)
	actorIRI := extractIRIFromRaw(act.Actor)
	if actID == "" || actType == "" || actorIRI == "" {
		return http.StatusBadRequest, errors.New("activity missing id, type, or actor")
	}

	// Anti-spoofing: authenticated HTTP Signature owner MUST match activity.actor.
	if !strings.EqualFold(strings.TrimSpace(senderProfile.ActorURL()), actorIRI) {
		return http.StatusForbidden, errors.New("activity actor does not match HTTP signature")
	}

	// Domain moderation check.
	senderDomain := extractDomainFromIRI(actorIRI)
	if s.apModRepo != nil && senderDomain != "" {
		allowlist := s.cfg != nil && s.cfg.ActivityPubAllowlistMode
		policy, pErr := s.apModRepo.GetEffectiveDomainPolicy(ctx, senderDomain, allowlist)
		if pErr == nil && policy == model.APDomainPolicySuspend {
			return http.StatusForbidden, activitypub.ErrDomainSuspended
		}
	}

	// Recipient block check (per-user inbox).
	if recipientUser != nil && s.apModRepo != nil {
		blocked, bErr := s.apModRepo.IsBlockedOrMuted(ctx, recipientUser.Profile.ID, senderProfile.ID)
		if bErr == nil && blocked {
			_, _, _ = s.apModRepo.TryRecordInboxEvent(ctx, model.APInboxEvent{
				ActivityID:   actID,
				ActorIRI:     actorIRI,
				ActorDomain:  senderDomain,
				ActivityType: actType,
				ObjectID:     extractIRIFromRaw(act.Object),
				Status:       model.APInboxEventRejected,
				ErrorMessage: "blocked by recipient",
			})
			return http.StatusAccepted, nil
		}
	}

	// Atomic idempotency via ap_inbox_events.
	objectID := extractIRIFromRaw(act.Object)
	var eventID uint64
	if s.apModRepo != nil {
		inserted, eid, err := s.apModRepo.TryRecordInboxEvent(ctx, model.APInboxEvent{
			ActivityID:   actID,
			ActorIRI:     actorIRI,
			ActorDomain:  senderDomain,
			ActivityType: actType,
			ObjectID:     objectID,
			Status:       model.APInboxEventProcessed,
		})
		if err != nil {
			return http.StatusInternalServerError, err
		}
		if !inserted {
			return http.StatusAccepted, nil
		}
		eventID = eid
	}

	status, eventStatus, handleErr := s.dispatchActivity(ctx, senderProfile, recipientUser, &act, rawBody)
	if s.apModRepo != nil && eventID != 0 {
		errMsg := ""
		if handleErr != nil {
			errMsg = handleErr.Error()
		}
		_ = s.apModRepo.UpdateInboxEventStatus(ctx, eventID, eventStatus, errMsg)
	}
	return status, handleErr
}

func (s *activityPubInboxService) dispatchActivity(
	ctx context.Context,
	senderProfile *model.Profile,
	recipientUser *model.User,
	act *inboundActivity,
	rawBody []byte,
) (int, string, error) {
	switch act.Type {
	case "Follow":
		return s.handleFollow(ctx, senderProfile, recipientUser, act)
	case "Accept":
		return s.handleAcceptOrReject(ctx, senderProfile, act, true)
	case "Reject":
		return s.handleAcceptOrReject(ctx, senderProfile, act, false)
	case "Undo":
		return s.handleUndo(ctx, senderProfile, recipientUser, act)
	case "Like":
		return s.handleLike(ctx, senderProfile, act)
	case "Create":
		return s.handleCreate(ctx, senderProfile, act, rawBody)
	case "Update":
		return s.handleUpdate(ctx, senderProfile, act, rawBody)
	case "Delete":
		return s.handleDelete(ctx, senderProfile, act)
	case "Announce":
		return s.handleAnnounce(ctx, act)
	default:
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}
}

func (s *activityPubInboxService) resolveTargetLocalUser(ctx context.Context, targetIRI string, recipientUser *model.User) (*model.User, error) {
	uName, _, err := activitypub.ParseActorHandle(targetIRI)
	if err != nil || uName == "" {
		return nil, errors.New("invalid target actor IRI")
	}
	if recipientUser != nil {
		if !strings.EqualFold(recipientUser.Profile.Username, uName) {
			return nil, errors.New("target user mismatch")
		}
		return recipientUser, nil
	}
	u, err := s.userRepo.GetByUsername(ctx, uName)
	if err != nil {
		return nil, err
	}
	if !u.ActivityPubEnabled() {
		return nil, errors.New("target user does not have ActivityPub enabled")
	}
	return u, nil
}

func (s *activityPubInboxService) handleFollow(ctx context.Context, senderProfile *model.Profile, recipientUser *model.User, act *inboundActivity) (int, string, error) {
	targetIRI := extractIRIFromRaw(act.Object)
	if targetIRI == "" {
		return http.StatusBadRequest, model.APInboxEventFailed, errors.New("follow missing object")
	}

	targetUser, err := s.resolveTargetLocalUser(ctx, targetIRI, recipientUser)
	if err != nil || !targetUser.ActivityPubEnabled() {
		return http.StatusNotFound, model.APInboxEventFailed, errors.New("follow target not found")
	}

	if s.apModRepo != nil {
		blocked, bErr := s.apModRepo.IsBlockedOrMuted(ctx, targetUser.Profile.ID, senderProfile.ID)
		if bErr == nil && blocked {
			return http.StatusAccepted, model.APInboxEventRejected, nil
		}
	}

	req, err := s.followerRepo.UpsertFollowerRequestWithActivity(ctx, targetUser.Profile.ID, senderProfile, act.ID)
	if err != nil {
		return http.StatusInternalServerError, model.APInboxEventFailed, err
	}

	if !targetUser.ManuallyApprovesFollowers {
		approved, aErr := s.followerRepo.ApproveFollowerRequest(ctx, targetUser.Profile.ID, req.ID)
		if aErr == nil && approved != nil && s.deliverySvc != nil && senderProfile.InboxURL != nil {
			oc := s.originConfig()
			actorIRI := oc.LocalActorIRI(targetUser.Profile.Username)
			acceptDoc := activitypub.NewAcceptFollowActivity(
				oc.Origin()+"/ap/activities/"+uuid.NewString(),
				actorIRI,
				act.ID,
				senderProfile.ActorURL(),
				actorIRI,
			)
			if raw, mErr := json.Marshal(acceptDoc); mErr == nil {
				sid := senderProfile.ID
				_ = s.deliverySvc.EnqueueDirectActivity(ctx, targetUser, &sid, *senderProfile.InboxURL, raw)
			}
		}
		return http.StatusAccepted, model.APInboxEventProcessed, nil
	}

	if s.notifySvc != nil {
		if nErr := s.notifySvc.Send(ctx, targetUser, notification.NewFollowRequest(senderProfile.DisplayName)); nErr != nil {
			s.logger.Error("failed to send follow request notification", "error", nErr)
		}
	}
	return http.StatusAccepted, model.APInboxEventProcessed, nil
}

func (s *activityPubInboxService) handleAcceptOrReject(ctx context.Context, senderProfile *model.Profile, act *inboundActivity, accept bool) (int, string, error) {
	var inner struct {
		Type   string `json:"type"`
		Actor  string `json:"actor"`
		Object string `json:"object"`
	}
	if err := json.Unmarshal(act.Object, &inner); err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, errors.New("invalid Accept/Reject object")
	}

	followTargetIRI := strings.TrimSpace(inner.Object)
	if followTargetIRI == "" || !strings.EqualFold(senderProfile.ActorURL(), followTargetIRI) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("Accept/Reject object does not match sender actor")
	}

	localUser, err := s.resolveTargetLocalUser(ctx, inner.Actor, nil)
	if err != nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore Accept/Reject targeting unknown local users.
	}

	if accept {
		if _, err := s.followerRepo.MarkFollowingApprovedByURL(ctx, localUser.Profile.ID, senderProfile.ActorURL()); err != nil && !errors.Is(err, repository.ErrNotFound) {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
	} else {
		if _, err := s.followerRepo.MarkFollowingRejectedByURL(ctx, localUser.Profile.ID, senderProfile.ActorURL()); err != nil && !errors.Is(err, repository.ErrNotFound) {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
	}
	return http.StatusAccepted, model.APInboxEventProcessed, nil
}

//nolint:gocyclo // handleUndo processes Undo(Follow) and Undo(Like) across workouts and route segments.
func (s *activityPubInboxService) handleUndo(ctx context.Context, senderProfile *model.Profile, recipientUser *model.User, act *inboundActivity) (int, string, error) {
	var inner struct {
		Type   string `json:"type"`
		Actor  string `json:"actor"`
		Object string `json:"object"`
	}
	if err := json.Unmarshal(act.Object, &inner); err != nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore malformed Undo payloads.
	}

	switch inner.Type {
	case "Follow":
		if strings.TrimSpace(inner.Actor) != "" && !strings.EqualFold(strings.TrimSpace(inner.Actor), senderProfile.ActorURL()) {
			return http.StatusForbidden, model.APInboxEventRejected, errors.New("Undo(Follow) actor mismatch")
		}
		targetUser, err := s.resolveTargetLocalUser(ctx, inner.Object, recipientUser)
		if err != nil {
			return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore Undo(Follow) for unknown local users.
		}
		if err := s.followerRepo.DeleteFollower(ctx, senderProfile.ID, targetUser.Profile.ID); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		return http.StatusAccepted, model.APInboxEventProcessed, nil

	case "Like":
		if strings.TrimSpace(inner.Actor) != "" && !strings.EqualFold(strings.TrimSpace(inner.Actor), senderProfile.ActorURL()) {
			return http.StatusForbidden, model.APInboxEventRejected, errors.New("Undo(Like) actor mismatch")
		}
		if s.workoutLikeRepo != nil && strings.TrimSpace(inner.Object) != "" {
			wid, rErr := s.apStatusRepo.ResolveWorkoutIDByObjectOrActivityID(ctx, 0, strings.TrimSpace(inner.Object))
			if rErr == nil && wid > 0 {
				if err := s.workoutLikeRepo.UnlikeByActorIRI(ctx, wid, senderProfile.ActorURL()); err != nil {
					return http.StatusInternalServerError, model.APInboxEventFailed, err
				}
				return http.StatusAccepted, model.APInboxEventProcessed, nil
			}
			if s.routeSegmentRepo != nil && s.outboxRepo != nil {
				if rsSt, sErr := s.outboxRepo.GetByObjectID(ctx, strings.TrimSpace(inner.Object)); sErr == nil && rsSt.RouteSegmentID != nil {
					_ = s.routeSegmentRepo.Unlike(ctx, *rsSt.RouteSegmentID, senderProfile.ID)
					return http.StatusAccepted, model.APInboxEventProcessed, nil
				}
			}
		}
		return http.StatusAccepted, model.APInboxEventIgnored, nil

	default:
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}
}

func (s *activityPubInboxService) isBlockedByWorkoutOwner(ctx context.Context, workoutID, senderProfileID uint64) bool {
	if s.apModRepo == nil || s.workoutRepo == nil || workoutID == 0 || senderProfileID == 0 {
		return false
	}
	w, err := s.workoutRepo.GetByIDForRead(ctx, workoutID, false)
	if err != nil || w == nil || w.ProfileID == 0 {
		return false
	}
	blocked, bErr := s.apModRepo.IsBlockedOrMuted(ctx, w.ProfileID, senderProfileID)
	return bErr == nil && blocked
}

func (s *activityPubInboxService) isBlockedByRouteSegmentOwner(ctx context.Context, segmentID, senderProfileID uint64) bool {
	if s.apModRepo == nil || s.routeSegmentRepo == nil || segmentID == 0 || senderProfileID == 0 {
		return false
	}
	rs, err := s.routeSegmentRepo.GetByID(ctx, segmentID)
	if err != nil || rs == nil || rs.ProfileID == 0 {
		return false
	}
	blocked, bErr := s.apModRepo.IsBlockedOrMuted(ctx, rs.ProfileID, senderProfileID)
	return bErr == nil && blocked
}

func (s *activityPubInboxService) handleLike(ctx context.Context, senderProfile *model.Profile, act *inboundActivity) (int, string, error) {
	objectIRI := extractIRIFromRaw(act.Object)
	if objectIRI == "" {
		return http.StatusBadRequest, model.APInboxEventFailed, errors.New("Like missing object")
	}

	wid, err := s.apStatusRepo.ResolveWorkoutIDByObjectOrActivityID(ctx, 0, objectIRI)
	if err == nil && wid > 0 {
		if s.isBlockedByWorkoutOwner(ctx, wid, senderProfile.ID) {
			return http.StatusAccepted, model.APInboxEventRejected, nil
		}
		if s.workoutLikeRepo != nil {
			if lErr := s.workoutLikeRepo.LikeByActorIRIWithActivity(ctx, wid, senderProfile.ActorURL(), act.ID); lErr != nil {
				return http.StatusInternalServerError, model.APInboxEventFailed, lErr
			}
		}
		s.notifyWorkoutOwner(ctx, wid, notification.NewWorkoutLike(senderProfile.DisplayName, wid))
		return http.StatusAccepted, model.APInboxEventProcessed, nil
	}

	if s.routeSegmentRepo != nil && s.outboxRepo != nil {
		if rsSt, sErr := s.outboxRepo.GetByObjectID(ctx, objectIRI); sErr == nil && rsSt.RouteSegmentID != nil {
			if s.isBlockedByRouteSegmentOwner(ctx, *rsSt.RouteSegmentID, senderProfile.ID) {
				return http.StatusAccepted, model.APInboxEventRejected, nil
			}
			if lErr := s.routeSegmentRepo.Like(ctx, *rsSt.RouteSegmentID, senderProfile.ID); lErr != nil {
				return http.StatusInternalServerError, model.APInboxEventFailed, lErr
			}
			return http.StatusAccepted, model.APInboxEventProcessed, nil
		}
	}

	return http.StatusAccepted, model.APInboxEventIgnored, nil
}

//nolint:gocyclo // handleCreate routes incoming Create(Note) activities across trails, workouts, and replies.
func (s *activityPubInboxService) handleCreate(ctx context.Context, senderProfile *model.Profile, act *inboundActivity, rawBody []byte) (int, string, error) {
	if trailMeta, ok := activitypub.ParseWandererTrailNote(act.Object); ok {
		return s.ingestRemoteTrailNote(ctx, senderProfile, act, trailMeta, rawBody)
	}
	if meta, ok := activitypub.ParseRemoteWorkoutNote(act.Object); ok {
		return s.ingestRemoteWorkoutNote(ctx, senderProfile, act, meta, rawBody, false)
	}

	var note struct {
		ID           string          `json:"id"`
		AttributedTo json.RawMessage `json:"attributedTo"`
		InReplyTo    json.RawMessage `json:"inReplyTo"`
		Content      string          `json:"content"`
	}
	if err := json.Unmarshal(act.Object, &note); err != nil || strings.TrimSpace(note.ID) == "" {
		return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore non-Note or malformed Create payloads.
	}

	inReplyTo := extractIRIFromRaw(note.InReplyTo)
	if inReplyTo == "" || strings.TrimSpace(note.Content) == "" {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}

	if attr := extractIRIFromRaw(note.AttributedTo); attr != "" && !strings.EqualFold(attr, senderProfile.ActorURL()) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("reply attributedTo does not match sender")
	}

	if s.workoutReplyRepo != nil {
		wid, err := s.workoutReplyRepo.ResolveWorkoutIDByObjectIRI(ctx, inReplyTo)
		if err == nil && wid > 0 {
			if s.isBlockedByWorkoutOwner(ctx, wid, senderProfile.ID) {
				return http.StatusAccepted, model.APInboxEventRejected, nil
			}
			if err := s.workoutReplyRepo.ReplyByActorIRI(ctx, wid, strings.TrimSpace(note.ID), senderProfile.ActorURL(), senderProfile.DisplayName, note.Content); err != nil {
				return http.StatusInternalServerError, model.APInboxEventFailed, err
			}
			s.notifyWorkoutOwner(ctx, wid, notification.NewWorkoutReply(senderProfile.DisplayName, wid))
			return http.StatusAccepted, model.APInboxEventProcessed, nil
		}
	}

	if s.routeSegmentRepo != nil && s.outboxRepo != nil {
		if rsSt, sErr := s.outboxRepo.GetByObjectID(ctx, inReplyTo); sErr == nil && rsSt.RouteSegmentID != nil {
			if s.isBlockedByRouteSegmentOwner(ctx, *rsSt.RouteSegmentID, senderProfile.ID) {
				return http.StatusAccepted, model.APInboxEventRejected, nil
			}
			if _, rErr := s.routeSegmentRepo.CreateReply(ctx, *rsSt.RouteSegmentID, senderProfile.ID, note.Content, strings.TrimSpace(note.ID)); rErr != nil {
				return http.StatusInternalServerError, model.APInboxEventFailed, rErr
			}
			return http.StatusAccepted, model.APInboxEventProcessed, nil
		}
	}

	return http.StatusAccepted, model.APInboxEventIgnored, nil
}

func (s *activityPubInboxService) handleUpdate(ctx context.Context, senderProfile *model.Profile, act *inboundActivity, rawBody []byte) (int, string, error) {
	if extractTypeFromRaw(act.Object) == "Person" {
		return s.handleUpdatePerson(ctx, senderProfile, act)
	}
	if trailMeta, ok := activitypub.ParseWandererTrailNote(act.Object); ok {
		return s.ingestRemoteTrailNote(ctx, senderProfile, act, trailMeta, rawBody)
	}
	if meta, ok := activitypub.ParseRemoteWorkoutNote(act.Object); ok {
		return s.ingestRemoteWorkoutNote(ctx, senderProfile, act, meta, rawBody, true)
	}

	var note struct {
		ID        string          `json:"id"`
		InReplyTo json.RawMessage `json:"inReplyTo"`
		Content   string          `json:"content"`
	}
	if err := json.Unmarshal(act.Object, &note); err != nil || strings.TrimSpace(note.ID) == "" {
		return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore non-Note or malformed Update payloads.
	}

	if s.outboxRepo == nil || s.workoutReplyRepo == nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}

	existing, err := s.outboxRepo.GetByObjectID(ctx, strings.TrimSpace(note.ID))
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return http.StatusAccepted, model.APInboxEventIgnored, nil
		}
		return http.StatusInternalServerError, model.APInboxEventFailed, err
	}

	if existing.ProfileID == nil || *existing.ProfileID != senderProfile.ID {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("Update(Note) sender does not own object")
	}

	if existing.StatusType == model.APStatusTypeReply {
		wid, wErr := s.workoutReplyRepo.ResolveWorkoutIDByObjectIRI(ctx, strings.TrimSpace(note.ID))
		if wErr != nil {
			return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore reply updates when parent workout cannot be resolved.
		}
		if err := s.workoutReplyRepo.UpdateReplyByObjectIRI(ctx, wid, strings.TrimSpace(note.ID), senderProfile.ActorURL(), senderProfile.DisplayName, note.Content); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		return http.StatusAccepted, model.APInboxEventProcessed, nil
	}
	return http.StatusAccepted, model.APInboxEventIgnored, nil
}

//nolint:gocyclo // handleDelete verifies object ownership and removes workouts, trails, or replies.
func (s *activityPubInboxService) handleDelete(ctx context.Context, senderProfile *model.Profile, act *inboundActivity) (int, string, error) {
	objectIRI := extractIRIFromRaw(act.Object)
	if objectIRI == "" || s.outboxRepo == nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}

	existing, err := s.outboxRepo.GetByObjectID(ctx, objectIRI)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return http.StatusAccepted, model.APInboxEventIgnored, nil
		}
		return http.StatusInternalServerError, model.APInboxEventFailed, err
	}

	if existing.ProfileID == nil || *existing.ProfileID != senderProfile.ID {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("Delete sender does not own object")
	}

	switch existing.StatusType {
	case model.APStatusTypeWorkout:
		if s.workoutRepo != nil {
			if err := s.workoutRepo.DeleteRemoteByAPStatusID(ctx, existing.ID); err != nil {
				return http.StatusInternalServerError, model.APInboxEventFailed, err
			}
		}
		_ = s.outboxRepo.SoftDeleteEntry(ctx, existing.ID)
		return http.StatusAccepted, model.APInboxEventProcessed, nil

	case model.APStatusTypeRouteSegment:
		if s.routeSegmentRepo != nil && existing.RouteSegmentID != nil {
			if rs, rErr := s.routeSegmentRepo.GetByID(ctx, *existing.RouteSegmentID); rErr == nil && rs.IsRemote {
				_ = s.routeSegmentRepo.Delete(ctx, rs)
			}
		}
		_ = s.outboxRepo.SoftDeleteEntry(ctx, existing.ID)
		return http.StatusAccepted, model.APInboxEventProcessed, nil

	case model.APStatusTypeReply:
		if s.workoutReplyRepo != nil {
			_ = s.workoutReplyRepo.SoftDeleteReplyByID(ctx, existing.ID)
		}
		return http.StatusAccepted, model.APInboxEventProcessed, nil

	default:
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}
}

func (s *activityPubInboxService) isDomainSuspended(ctx context.Context, domain string) bool {
	if s.apModRepo == nil || domain == "" {
		return false
	}
	allowlist := s.cfg != nil && s.cfg.ActivityPubAllowlistMode
	policy, pErr := s.apModRepo.GetEffectiveDomainPolicy(ctx, domain, allowlist)
	return pErr == nil && policy == model.APDomainPolicySuspend
}

func (s *activityPubInboxService) handleAnnounce(ctx context.Context, act *inboundActivity) (int, string, error) {
	objIRI := extractIRIFromRaw(act.Object)
	if objIRI == "" || s.apClient == nil || !strings.Contains(objIRI, "/api/v1/trail/") {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}
	if s.isDomainSuspended(ctx, extractDomainFromIRI(objIRI)) {
		return http.StatusAccepted, model.APInboxEventRejected, nil
	}
	body, statusCode, _, err := s.apClient.GetJSON(ctx, objIRI, "", activitypub.DefaultMaxJSONBytes, nil)
	if err != nil || statusCode < 200 || statusCode >= 300 {
		return http.StatusAccepted, model.APInboxEventIgnored, nil //nolint:nilerr // Ignore unreachable or non-2xx announced objects.
	}
	meta, ok := activitypub.ParseWandererTrailNote(body)
	if !ok || !strings.EqualFold(meta.ObjectID, objIRI) || !sameHostIRIs(objIRI, meta.AttributedTo) {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}
	authorProf, pErr := s.profileRepo.GetByURL(ctx, meta.AttributedTo)
	if pErr != nil {
		u := meta.AttributedTo
		authorProf, pErr = s.profileRepo.UpsertRemote(ctx, &model.Profile{URL: &u})
		if pErr != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, pErr
		}
	}
	return s.ingestRemoteTrailNote(ctx, authorProf, &inboundActivity{ID: act.ID + "#trail", Type: "Create", Object: body}, meta, body)
}

//nolint:gocyclo // ingestRemoteTrailNote validates trail metadata and enqueues remote import.
func (s *activityPubInboxService) ingestRemoteTrailNote(
	ctx context.Context,
	senderProfile *model.Profile,
	act *inboundActivity,
	meta *activitypub.RemoteTrailMeta,
	rawBody []byte,
) (int, string, error) {
	if meta.AttributedTo != "" && !strings.EqualFold(meta.AttributedTo, senderProfile.ActorURL()) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("trail attributedTo does not match sender")
	}
	if !sameHostIRIs(senderProfile.ActorURL(), meta.ObjectID) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("trail object host does not match sender actor host")
	}
	if s.outboxRepo == nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}

	toJSON, err := json.Marshal(meta.To)
	if err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, err
	}
	ccJSON, err := json.Marshal(meta.CC)
	if err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, err
	}
	var gpxURLPtr *string
	if meta.GPXURL != "" {
		g := meta.GPXURL
		gpxURLPtr = &g
	}

	var statusID uint64
	if existing, err := s.outboxRepo.GetByObjectID(ctx, meta.ObjectID); err == nil && existing != nil {
		if existing.ProfileID == nil || *existing.ProfileID != senderProfile.ID {
			return http.StatusForbidden, model.APInboxEventRejected, errors.New("sender does not own existing remote trail")
		}
		existing.Activity = rawBody
		existing.Payload = act.Object
		existing.Content = meta.Content
		existing.To = toJSON
		existing.CC = ccJSON
		existing.RemoteAttachmentURL = gpxURLPtr
		if err := s.outboxRepo.UpdateEntryFull(ctx, existing); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		statusID = existing.ID
	} else {
		pid := senderProfile.ID
		pub := meta.Published
		entry := &model.APStatus{
			PublicUUID:          uuid.New(),
			ProfileID:           &pid,
			StatusType:          model.APStatusTypeRouteSegment,
			Origin:              "remote",
			ActivityID:          act.ID,
			ObjectID:            meta.ObjectID,
			Activity:            rawBody,
			Payload:             act.Object,
			Content:             meta.Content,
			To:                  toJSON,
			CC:                  ccJSON,
			PublishedAt:         &pub,
			RemoteAttachmentURL: gpxURLPtr,
		}
		if err := s.outboxRepo.CreateEntry(ctx, entry); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		statusID = entry.ID
	}

	if s.gueClient != nil && statusID != 0 {
		rawArgs, err := json.Marshal(ImportRemoteRouteSegmentArgs{APStatusID: statusID})
		if err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		_ = s.gueClient.Enqueue(ctx, &gue.Job{
			Type: JobImportRemoteRouteSegment,
			Args: rawArgs,
		})
	}
	return http.StatusAccepted, model.APInboxEventProcessed, nil
}

//nolint:gocyclo // ingestRemoteWorkoutNote validates workout metadata and enqueues remote import.
func (s *activityPubInboxService) ingestRemoteWorkoutNote(
	ctx context.Context,
	senderProfile *model.Profile,
	act *inboundActivity,
	meta *activitypub.RemoteWorkoutMeta,
	rawBody []byte,
	isUpdate bool,
) (int, string, error) {
	if meta.AttributedTo != "" && !strings.EqualFold(meta.AttributedTo, senderProfile.ActorURL()) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("workout attributedTo does not match sender")
	}
	if !sameHostIRIs(senderProfile.ActorURL(), meta.ObjectID) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("workout object host does not match sender actor host")
	}

	if s.outboxRepo == nil {
		return http.StatusAccepted, model.APInboxEventIgnored, nil
	}

	toJSON, err := json.Marshal(meta.To)
	if err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, err
	}
	ccJSON, err := json.Marshal(meta.CC)
	if err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, err
	}
	var fitURLPtr *string
	if meta.FitURL != "" {
		f := meta.FitURL
		fitURLPtr = &f
	}

	var statusID uint64
	if existing, err := s.outboxRepo.GetByObjectID(ctx, meta.ObjectID); err == nil && existing != nil {
		if existing.ProfileID == nil || *existing.ProfileID != senderProfile.ID {
			return http.StatusForbidden, model.APInboxEventRejected, errors.New("sender does not own existing remote workout")
		}
		existing.Activity = rawBody
		existing.Payload = act.Object
		existing.Content = meta.Content
		existing.To = toJSON
		existing.CC = ccJSON
		existing.RemoteAttachmentURL = fitURLPtr
		if err := s.outboxRepo.UpdateEntryFull(ctx, existing); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		statusID = existing.ID
	} else {
		_ = isUpdate
		pid := senderProfile.ID
		pub := meta.Published
		entry := &model.APStatus{
			PublicUUID:          uuid.New(),
			ProfileID:           &pid,
			StatusType:          model.APStatusTypeWorkout,
			Origin:              "remote",
			ActivityID:          act.ID,
			ObjectID:            meta.ObjectID,
			Activity:            rawBody,
			Payload:             act.Object,
			Content:             meta.Content,
			To:                  toJSON,
			CC:                  ccJSON,
			PublishedAt:         &pub,
			RemoteAttachmentURL: fitURLPtr,
		}
		if err := s.outboxRepo.CreateEntry(ctx, entry); err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		statusID = entry.ID
	}

	if s.gueClient != nil && statusID != 0 {
		rawArgs, err := json.Marshal(ImportRemoteWorkoutArgs{APStatusID: statusID})
		if err != nil {
			return http.StatusInternalServerError, model.APInboxEventFailed, err
		}
		_ = s.gueClient.Enqueue(ctx, &gue.Job{
			Type: JobImportRemoteWorkout,
			Args: rawArgs,
		})
	}
	return http.StatusAccepted, model.APInboxEventProcessed, nil
}

func (s *activityPubInboxService) notifyWorkoutOwner(ctx context.Context, workoutID uint64, notif BaseNotification) {
	if s.notifySvc == nil || s.workoutRepo == nil || workoutID == 0 {
		return
	}
	w, err := s.workoutRepo.GetByIDForRead(ctx, workoutID, false)
	if err != nil || w == nil || w.Profile == nil || w.Profile.UserID == nil {
		return
	}
	owner, err := s.userRepo.GetByID(ctx, *w.Profile.UserID)
	if err != nil || owner == nil {
		return
	}
	if nErr := s.notifySvc.Send(ctx, owner, notif); nErr != nil {
		s.logger.Error("failed to send workout notification", "workout_id", workoutID, "error", nErr)
	}
}

func (s *activityPubInboxService) handleUpdatePerson(ctx context.Context, senderProfile *model.Profile, act *inboundActivity) (int, string, error) {
	objID := extractIRIFromRaw(act.Object)
	if !strings.EqualFold(objID, senderProfile.ActorURL()) {
		return http.StatusForbidden, model.APInboxEventRejected, errors.New("Update(Person) object does not match sender")
	}
	updatedProf, err := activitypub.RemoteProfileFromActor(act.Object)
	if err != nil {
		return http.StatusBadRequest, model.APInboxEventFailed, err
	}
	updatedProf.ID = senderProfile.ID
	if _, err := s.profileRepo.UpsertRemote(ctx, updatedProf); err != nil {
		return http.StatusInternalServerError, model.APInboxEventFailed, err
	}
	return http.StatusAccepted, model.APInboxEventProcessed, nil
}

func (s *activityPubInboxService) originConfig() activitypub.OriginConfig {
	host := ""
	webRoot := ""
	if s.cfg != nil {
		host = s.cfg.Host
		webRoot = s.cfg.WebRoot
	}
	return activitypub.OriginConfig{
		Host:           host,
		WebRoot:        webRoot,
		FallbackScheme: "https",
	}
}

func sameHostIRIs(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))
	if errA != nil || errB != nil || ua.Host == "" || ub.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Host, ub.Host)
}

func extractIRIFromRaw(raw json.RawMessage) string {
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
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.ID)
	}
	return ""
}

func extractTypeFromRaw(raw json.RawMessage) string {
	var obj struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.Type)
	}
	return ""
}

func extractDomainFromIRI(rawIRI string) string {
	u, err := url.Parse(strings.TrimSpace(rawIRI))
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(u.Hostname()))
}

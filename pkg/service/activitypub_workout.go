package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
)

const JobImportRemoteWorkout = "import_remote_workout"

type ImportRemoteWorkoutArgs struct {
	APStatusID uint64 `json:"ap_status_id"`
}

type ActivityPubWorkoutService interface {
	SyncWorkout(ctx context.Context, workoutID uint64) error
	UnpublishWorkout(ctx context.Context, owner *model.User, workoutID uint64) error
	ImportRemoteWorkout(ctx context.Context, apStatusID uint64) error
}

type activityPubWorkoutService struct {
	cfg          *config.Config
	logger       *slog.Logger
	apClient     *activitypub.HTTPClient
	userRepo     repository.User
	profileRepo  repository.Profile
	followerRepo repository.Follower
	workoutRepo  repository.Workout
	outboxRepo   repository.APOutbox
	modRepo      repository.APModeration
	deliverySvc  ActivityPubDeliveryService
	workoutSvc   WorkoutService
}

func NewActivityPubWorkoutService(injector do.Injector) (ActivityPubWorkoutService, error) {
	cfg, _ := do.Invoke[*config.Config](injector)
	logger, _ := do.Invoke[*slog.Logger](injector)
	if logger == nil {
		logger = slog.Default()
	}
	apClient, _ := do.Invoke[*activitypub.HTTPClient](injector)
	if apClient == nil {
		allowPriv := cfg != nil && cfg.ActivityPubAllowPrivateIPs
		apClient = activitypub.NewHTTPClient(allowPriv, "Aepyornis/1.0")
	}
	deliverySvc, _ := do.Invoke[ActivityPubDeliveryService](injector)
	workoutSvc, _ := do.Invoke[WorkoutService](injector)
	modRepo, _ := do.Invoke[repository.APModeration](injector)
	followerRepo, _ := do.Invoke[repository.Follower](injector)

	return &activityPubWorkoutService{
		cfg:          cfg,
		logger:       logger,
		apClient:     apClient,
		userRepo:     do.MustInvoke[repository.User](injector),
		profileRepo:  do.MustInvoke[repository.Profile](injector),
		followerRepo: followerRepo,
		workoutRepo:  do.MustInvoke[repository.Workout](injector),
		outboxRepo:   do.MustInvoke[repository.APOutbox](injector),
		modRepo:      modRepo,
		deliverySvc:  deliverySvc,
		workoutSvc:   workoutSvc,
	}, nil
}

func (s *activityPubWorkoutService) originConfig() activitypub.OriginConfig {
	host, webRoot := "", ""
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

//nolint:gocyclo // Workout ActivityPub sync handles visibility, FIT generation, and create/update fanout.
func (s *activityPubWorkoutService) SyncWorkout(ctx context.Context, workoutID uint64) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || workoutID == 0 {
		return nil
	}

	w, err := s.workoutRepo.GetDetailsByID(ctx, workoutID)
	if err != nil {
		return err
	}
	if w.IsRemote || w.Profile == nil || w.Profile.UserID == nil {
		return nil
	}

	owner, err := s.userRepo.GetByID(ctx, *w.Profile.UserID)
	if err != nil {
		return err
	}
	if !owner.ActivityPubEnabled() {
		return nil
	}

	shouldPublish := w.Visibility == model.WorkoutVisibilityPublic || w.Visibility == model.WorkoutVisibilityFollowers
	if !shouldPublish {
		return s.UnpublishWorkout(ctx, owner, w.ID)
	}

	existing, err := s.outboxRepo.GetEntryForWorkout(ctx, owner.ID, w.ID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}

	fitBytes, fitErr := activitypub.GenerateWorkoutFITForAudience(w, w.Visibility)
	if fitErr != nil && !errors.Is(fitErr, activitypub.ErrWorkoutMissingData) {
		return fitErr
	}

	hasRouteImg := false
	for _, att := range w.Attachments {
		if att.Kind == model.WorkoutAttachmentKindRouteImage {
			hasRouteImg = true
			break
		}
	}

	oc := s.originConfig()
	actorIRI := oc.LocalActorIRI(owner.Profile.Username)
	to, cc := activitypub.AudienceForWorkout(actorIRI, w.Visibility)
	toJSON, err := json.Marshal(to)
	if err != nil {
		return err
	}
	ccJSON, err := json.Marshal(cc)
	if err != nil {
		return err
	}

	isPlaceholder := existing == nil || strings.HasPrefix(existing.ObjectID, "local-workout:")
	if isPlaceholder {
		return s.publishNewWorkout(ctx, owner, w, existing, fitBytes, hasRouteImg, oc, actorIRI, to, cc, toJSON, ccJSON)
	}
	return s.publishUpdatedWorkout(ctx, owner, w, existing, fitBytes, hasRouteImg, oc, actorIRI, to, cc, toJSON, ccJSON)
}

func (s *activityPubWorkoutService) publishNewWorkout(
	ctx context.Context,
	owner *model.User,
	w *model.Workout,
	placeholder *model.APStatus,
	fitBytes []byte,
	hasRouteImg bool,
	oc activitypub.OriginConfig,
	actorIRI string,
	to, cc []string,
	toJSON, ccJSON []byte,
) error {
	var outboxWorkoutID *uint64
	if len(fitBytes) > 0 {
		ow := &model.APStatusWorkout{
			ProfileID:      &owner.Profile.ID,
			WorkoutID:      w.ID,
			FitFilename:    activitypub.WorkoutFITFilename(w),
			FitContent:     fitBytes,
			FitContentType: activitypub.FitMIMEType,
		}
		if err := s.outboxRepo.CreateWorkout(ctx, ow); err != nil {
			return err
		}
		outboxWorkoutID = &ow.ID
	}

	publicUUID := uuid.New()
	itemIRI := oc.LocalOutboxItemIRI(owner.Profile.Username, publicUUID)
	actIRI := itemIRI + "#create"

	noteDoc := activitypub.BuildWorkoutNote(oc, owner, w, publicUUID, w.Visibility, hasRouteImg)
	actDoc := activitypub.NewCreateActivity(actIRI, actorIRI, noteDoc, to, cc)
	noteJSON, err := json.Marshal(noteDoc)
	if err != nil {
		return err
	}
	actJSON, err := json.Marshal(actDoc)
	if err != nil {
		return err
	}
	contentStr, _ := noteDoc["content"].(string)
	now := time.Now().UTC()

	var status *model.APStatus
	if placeholder != nil && placeholder.ID != 0 {
		placeholder.PublicUUID = publicUUID
		placeholder.APStatusWorkoutID = outboxWorkoutID
		placeholder.ActivityID = actIRI
		placeholder.ObjectID = itemIRI
		placeholder.Activity = actJSON
		placeholder.Payload = noteJSON
		placeholder.Content = contentStr
		placeholder.To = toJSON
		placeholder.CC = ccJSON
		placeholder.PublishedAt = &now
		if err := s.outboxRepo.UpgradeLocalWorkoutStatus(ctx, placeholder); err != nil {
			return err
		}
		status = placeholder
	} else {
		wid := w.ID
		pid := owner.Profile.ID
		status = &model.APStatus{
			PublicUUID:        publicUUID,
			ProfileID:         &pid,
			WorkoutID:         &wid,
			APStatusWorkoutID: outboxWorkoutID,
			StatusType:        model.APStatusTypeWorkout,
			Origin:            "local",
			ActivityID:        actIRI,
			ObjectID:          itemIRI,
			Activity:          actJSON,
			Payload:           noteJSON,
			Content:           contentStr,
			To:                toJSON,
			CC:                ccJSON,
			PublishedAt:       &now,
		}
		if err := s.outboxRepo.CreateEntry(ctx, status); err != nil {
			return err
		}
	}

	if s.deliverySvc != nil {
		return s.deliverySvc.EnqueueStatusFanout(ctx, owner, status)
	}
	return nil
}

func (s *activityPubWorkoutService) publishUpdatedWorkout(
	ctx context.Context,
	owner *model.User,
	w *model.Workout,
	existing *model.APStatus,
	fitBytes []byte,
	hasRouteImg bool,
	oc activitypub.OriginConfig,
	actorIRI string,
	to, cc []string,
	toJSON, ccJSON []byte,
) error {
	if existing.APStatusWorkout != nil && len(fitBytes) > 0 {
		_ = s.outboxRepo.UpdateWorkoutContent(ctx, existing.APStatusWorkout.ID, activitypub.WorkoutFITFilename(w), fitBytes, activitypub.FitMIMEType)
	}

	noteDoc := activitypub.BuildWorkoutNote(oc, owner, w, existing.PublicUUID, w.Visibility, hasRouteImg)
	updateActID := fmt.Sprintf("%s#update-%d", existing.ObjectID, time.Now().UTC().UnixNano())
	actDoc := activitypub.NewUpdateActivity(updateActID, actorIRI, noteDoc, to, cc)
	noteJSON, err := json.Marshal(noteDoc)
	if err != nil {
		return err
	}
	actJSON, err := json.Marshal(actDoc)
	if err != nil {
		return err
	}
	contentStr, _ := noteDoc["content"].(string)

	existing.Activity = actJSON
	existing.Payload = noteJSON
	existing.Content = contentStr
	existing.To = toJSON
	existing.CC = ccJSON
	if err := s.outboxRepo.UpdateEntryFull(ctx, existing); err != nil {
		return err
	}

	if s.deliverySvc != nil {
		// Create an activity-type status row so delivery tracking works for this Update without overwriting workout status.
		pid := owner.Profile.ID
		now := time.Now().UTC()
		delStatus := &model.APStatus{
			PublicUUID:  uuid.New(),
			ProfileID:   &pid,
			StatusType:  "activity",
			Origin:      "local",
			ActivityID:  updateActID,
			ObjectID:    updateActID,
			Activity:    actJSON,
			Payload:     noteJSON,
			To:          toJSON,
			CC:          ccJSON,
			PublishedAt: &now,
		}
		if err := s.outboxRepo.CreateEntry(ctx, delStatus); err != nil {
			return err
		}
		return s.deliverySvc.EnqueueStatusFanout(ctx, owner, delStatus)
	}
	return nil
}

func (s *activityPubWorkoutService) UnpublishWorkout(ctx context.Context, owner *model.User, workoutID uint64) error {
	if owner == nil || workoutID == 0 {
		return nil
	}
	existing, err := s.outboxRepo.GetEntryForWorkout(ctx, owner.ID, workoutID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return err
	}

	if !strings.HasPrefix(existing.ObjectID, "local-workout:") && s.deliverySvc != nil && s.cfg != nil && s.cfg.IsActivityPubEnabled() {
		oc := s.originConfig()
		actorIRI := oc.LocalActorIRI(owner.Profile.Username)
		to, cc := activitypub.AudienceForWorkout(actorIRI, model.WorkoutVisibilityPublic)
		if len(existing.To) > 0 {
			_ = json.Unmarshal(existing.To, &to)
		}
		if len(existing.CC) > 0 {
			_ = json.Unmarshal(existing.CC, &cc)
		}
		delActID := fmt.Sprintf("%s#delete-%d", existing.ObjectID, time.Now().UTC().UnixNano())
		delDoc := activitypub.NewDeleteTombstoneActivity(delActID, actorIRI, existing.ObjectID, to, cc)
		if delJSON, mErr := json.Marshal(delDoc); mErr == nil {
			pid := owner.Profile.ID
			now := time.Now().UTC()
			delStatus := &model.APStatus{
				PublicUUID:  uuid.New(),
				ProfileID:   &pid,
				StatusType:  "activity",
				Origin:      "local",
				ActivityID:  delActID,
				ObjectID:    delActID,
				Activity:    delJSON,
				Payload:     delJSON,
				To:          existing.To,
				CC:          existing.CC,
				PublishedAt: &now,
			}
			if cErr := s.outboxRepo.CreateEntry(ctx, delStatus); cErr == nil {
				_ = s.deliverySvc.EnqueueStatusFanout(ctx, owner, delStatus)
			}
		}
	}

	_ = s.outboxRepo.SoftDeleteEntry(ctx, existing.ID)
	_ = s.outboxRepo.DeleteEntryForWorkout(ctx, owner.ID, workoutID)
	return nil
}

//nolint:gocyclo // Remote workout import decodes note metadata, downloads FIT attachments, and upserts the workout.
func (s *activityPubWorkoutService) ImportRemoteWorkout(ctx context.Context, apStatusID uint64) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || apStatusID == 0 {
		return nil
	}

	status, err := s.outboxRepo.GetByID(ctx, apStatusID)
	if err != nil {
		return err
	}
	if status.DeletedAt != nil || status.ProfileID == nil {
		return nil
	}

	authorProf, err := s.profileRepo.GetByID(ctx, *status.ProfileID)
	if err != nil {
		return err
	}
	if authorProf.IsLocal() {
		return nil
	}

	domain := ""
	if authorProf.Domain != nil {
		domain = strings.ToLower(strings.TrimSpace(*authorProf.Domain))
	}
	if s.modRepo != nil && domain != "" {
		policy, pErr := s.modRepo.GetEffectiveDomainPolicy(ctx, domain, s.cfg.ActivityPubAllowlistMode)
		if pErr == nil && policy == model.APDomainPolicySuspend {
			return nil
		}
	}

	meta, ok := activitypub.ParseRemoteWorkoutNote(status.Payload)
	if !ok {
		return nil
	}

	vis := model.WorkoutVisibilityFollowers
	for _, r := range append(meta.To, meta.CC...) {
		if r == activitypub.PublicCollectionIRI {
			vis = model.WorkoutVisibilityPublic
			break
		}
	}

	var parsedWorkout *model.Workout
	if meta.FitURL != "" && !s.cfg.Offline {
		fitBytes, dlErr := s.downloadRemoteFIT(ctx, authorProf, meta.FitURL)
		if dlErr != nil {
			s.logger.Warn("failed to download remote FIT, falling back to summary", "url", meta.FitURL, "error", dlErr)
		} else if len(fitBytes) > 0 {
			w, wErr := model.NewWorkout(authorProf, model.WorkoutTypeAutoDetect, meta.Notes, "remote.fit", fitBytes)
			if wErr == nil && len(w) > 0 {
				parsedWorkout = w[0]
			}
		}
	}

	if parsedWorkout == nil {
		wt := model.AsWorkoutType(meta.WorkoutType)
		if wt == "" {
			wt = model.WorkoutTypeRunning
		}
		name := meta.Name
		if name == "" {
			name = "Remote workout"
		}
		parsedWorkout = &model.Workout{
			ProfileID:     authorProf.ID,
			Profile:       authorProf,
			Date:          meta.Published,
			Name:          name,
			Notes:         meta.Notes,
			Type:          wt,
			TotalDistance: meta.TotalDistance,
			TotalDuration: meta.TotalDuration,
		}
		if meta.Location != "" {
			parsedWorkout.Data = &model.WorkoutGeoMeta{AddressString: meta.Location}
		}
	}

	parsedWorkout.ProfileID = authorProf.ID
	parsedWorkout.IsRemote = true
	parsedWorkout.RemoteAPStatusID = &status.ID
	parsedWorkout.RemoteURL = meta.URL
	parsedWorkout.RemoteFitURL = meta.FitURL
	parsedWorkout.Visibility = vis
	parsedWorkout.StoreOriginalFile = false
	parsedWorkout.File = nil

	existing, err := s.workoutRepo.GetByRemoteAPStatusID(ctx, status.ID)
	if err == nil && existing != nil {
		parsedWorkout.ID = existing.ID
		parsedWorkout.CreatedAt = existing.CreatedAt
		if saveErr := s.workoutRepo.Save(ctx, parsedWorkout); saveErr != nil {
			return saveErr
		}
	} else {
		if createErr := s.workoutRepo.Create(ctx, parsedWorkout); createErr != nil {
			if errors.Is(createErr, model.ErrWorkoutAlreadyExists) {
				return nil
			}
			return createErr
		}
	}

	if s.workoutSvc != nil {
		_ = s.workoutSvc.ReprocessWorkout(ctx, parsedWorkout)
	}
	s.syncRemoteWorkoutRouteImage(ctx, authorProf, parsedWorkout, meta.RouteImageURL)
	s.syncRemoteWorkoutImages(ctx, authorProf, parsedWorkout, meta.ImageURLs)
	return s.outboxRepo.SetWorkoutID(ctx, status.ID, parsedWorkout.ID)
}

func (s *activityPubWorkoutService) syncRemoteWorkoutImages(ctx context.Context, authorProf *model.Profile, w *model.Workout, imageURLs []string) {
	if w == nil || w.ID == 0 || s.cfg.Offline {
		return
	}

	images := make([]model.WorkoutAttachment, 0, len(imageURLs))
	for i, rawURL := range imageURLs {
		if len(images) >= MaxWorkoutImages {
			break
		}
		downloaded, _, err := s.downloadRemoteSignedBytes(ctx, authorProf, rawURL, "image/jpeg, image/png, image/gif, image/*, */*", MaxWorkoutImageUploadBytes+1)
		if err != nil || len(downloaded) == 0 {
			s.logger.Warn("failed to download remote workout image", "workout_id", w.ID, "url", rawURL, "error", err)
			continue
		}
		normalized, ct, normErr := NormalizeWorkoutImage(downloaded)
		if normErr != nil {
			s.logger.Warn("failed to normalize remote workout image", "workout_id", w.ID, "url", rawURL, "error", normErr)
			continue
		}
		ext := ".png"
		if ct == "image/jpeg" {
			ext = ".jpg"
		}
		sum := sha256.Sum256(normalized)
		images = append(images, model.WorkoutAttachment{
			WorkoutID:   w.ID,
			Kind:        model.WorkoutAttachmentKindImage,
			Filename:    fmt.Sprintf("photo-%d%s", i+1, ext),
			Content:     normalized,
			Checksum:    sum[:],
			ContentType: ct,
			SortOrder:   i + 1,
		})
	}

	if err := s.workoutRepo.ReplaceImageAttachments(ctx, w.ID, images); err != nil {
		s.logger.Warn("failed to store remote workout images", "workout_id", w.ID, "error", err)
	}
}

func (s *activityPubWorkoutService) syncRemoteWorkoutRouteImage(ctx context.Context, authorProf *model.Profile, w *model.Workout, routeImageURL string) {
	if w == nil || w.ID == 0 {
		return
	}

	var imgBytes []byte
	contentType := model.RouteImageMIMEType
	if model.WorkoutRoutePointCount(w) >= 2 {
		if generated, err := model.GenerateWorkoutRouteImage(w); err == nil && len(generated) > 0 {
			imgBytes = generated
		}
	}
	if len(imgBytes) == 0 && routeImageURL != "" && !s.cfg.Offline {
		if downloaded, ct, err := s.downloadRemoteSignedBytes(ctx, authorProf, routeImageURL, "image/png, image/*, */*", 8<<20); err == nil && len(downloaded) > 0 {
			imgBytes = downloaded
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "image/") {
				contentType = strings.TrimSpace(ct)
			}
		}
	}
	if len(imgBytes) == 0 {
		return
	}

	sum := sha256.Sum256(imgBytes)
	if _, err := s.workoutRepo.UpsertRouteImageAttachment(
		ctx,
		w.ID,
		model.WorkoutRouteImageFilename(w),
		contentType,
		imgBytes,
		sum[:],
	); err != nil {
		s.logger.Warn("failed to store remote workout route image", "workout_id", w.ID, "error", err)
	}
}

func (s *activityPubWorkoutService) downloadRemoteFIT(ctx context.Context, authorProf *model.Profile, fitURL string) ([]byte, error) {
	data, _, err := s.downloadRemoteSignedBytes(ctx, authorProf, fitURL, activitypub.FitMIMEType+", */*", 16<<20)
	return data, err
}

func (s *activityPubWorkoutService) downloadRemoteSignedBytes(ctx context.Context, authorProf *model.Profile, rawURL, accept string, maxBytes int64) ([]byte, string, error) {
	var signer *activitypub.SignerParams
	// Sign GET with a local follower's key if available (for followers-only endpoints).
	if s.followerRepo != nil {
		followers, err := s.followerRepo.ListApprovedFollowersPaginated(ctx, authorProf.ID, 10, 0)
		if err == nil {
			oc := s.originConfig()
			for _, f := range followers {
				if f.Profile != nil && f.Profile.IsLocal() && f.Profile.PrivateKey != "" {
					signer = &activitypub.SignerParams{
						KeyID:         oc.LocalActorIRI(f.Profile.Username) + "#main-key",
						PrivateKeyPEM: f.Profile.PrivateKey,
					}
					break
				}
			}
		}
	}

	data, contentType, statusCode, err := s.apClient.GetBytes(ctx, rawURL, accept, maxBytes, signer)
	if err != nil {
		return nil, "", err
	}
	if statusCode < 200 || statusCode >= 300 {
		return nil, "", fmt.Errorf("download %s returned HTTP %d", rawURL, statusCode)
	}
	return data, contentType, nil
}

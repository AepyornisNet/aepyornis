package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/restayway/gogis"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

const JobImportRemoteRouteSegment = "import_remote_route_segment"

type ImportRemoteRouteSegmentArgs struct {
	APStatusID uint64 `json:"ap_status_id"`
}

type ActivityPubRouteSegmentService interface {
	SyncRouteSegment(ctx context.Context, segmentID uint64) error
	UnpublishRouteSegment(ctx context.Context, owner *model.User, rs *model.RouteSegment) error
	ImportRemoteRouteSegment(ctx context.Context, apStatusID uint64) error
}

type activityPubRouteSegmentService struct {
	cfg              *config.Config
	logger           *slog.Logger
	gueClient        *gue.Client
	apClient         *activitypub.HTTPClient
	userRepo         repository.User
	profileRepo      repository.Profile
	routeSegmentRepo repository.RouteSegment
	outboxRepo       repository.APOutbox
	modRepo          repository.APModeration
	deliverySvc      ActivityPubDeliveryService
}

func NewActivityPubRouteSegmentService(injector do.Injector) (ActivityPubRouteSegmentService, error) {
	cfg, _ := do.Invoke[*config.Config](injector)
	logger, _ := do.Invoke[*slog.Logger](injector)
	if logger == nil {
		logger = slog.Default()
	}
	gueClient, _ := do.Invoke[*gue.Client](injector)
	apClient, _ := do.Invoke[*activitypub.HTTPClient](injector)
	if apClient == nil {
		allowPriv := cfg != nil && cfg.ActivityPubAllowPrivateIPs
		apClient = activitypub.NewHTTPClient(allowPriv, "Aepyornis/1.0")
	}
	deliverySvc, _ := do.Invoke[ActivityPubDeliveryService](injector)
	modRepo, _ := do.Invoke[repository.APModeration](injector)

	return &activityPubRouteSegmentService{
		cfg:              cfg,
		logger:           logger,
		gueClient:        gueClient,
		apClient:         apClient,
		userRepo:         do.MustInvoke[repository.User](injector),
		profileRepo:      do.MustInvoke[repository.Profile](injector),
		routeSegmentRepo: do.MustInvoke[repository.RouteSegment](injector),
		outboxRepo:       do.MustInvoke[repository.APOutbox](injector),
		modRepo:          modRepo,
		deliverySvc:      deliverySvc,
	}, nil
}

func (s *activityPubRouteSegmentService) originConfig() activitypub.OriginConfig {
	host, webRoot := "", ""
	if s.cfg != nil {
		host = s.cfg.Host
		webRoot = s.cfg.WebRoot
	}
	return activitypub.OriginConfig{Host: host, WebRoot: webRoot, FallbackScheme: "https"}
}

//nolint:gocyclo // Route segment ActivityPub sync handles visibility, cover image, and create/update fanout.
func (s *activityPubRouteSegmentService) SyncRouteSegment(ctx context.Context, segmentID uint64) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || segmentID == 0 {
		return nil
	}

	rs, err := s.routeSegmentRepo.GetByID(ctx, segmentID)
	if err != nil {
		return err
	}
	if rs.IsRemote {
		return nil
	}

	prof, err := s.profileRepo.GetByID(ctx, rs.ProfileID)
	if err != nil || prof.UserID == nil {
		return nil //nolint:nilerr // Skip sync when owner profile cannot be loaded or has no local user.
	}
	owner, err := s.userRepo.GetByID(ctx, *prof.UserID)
	if err != nil || !owner.ActivityPubEnabled() {
		return nil //nolint:nilerr // Skip sync when owner user cannot be loaded or has ActivityPub disabled.
	}

	if rs.Visibility != model.WorkoutVisibilityPublic && rs.Visibility != model.WorkoutVisibilityFollowers {
		return s.UnpublishRouteSegment(ctx, owner, rs)
	}

	if img, ct, iErr := s.routeSegmentRepo.GetCoverImage(ctx, rs.ID); iErr == nil && len(img) > 0 {
		rs.CoverImage = img
		rs.CoverImageContentType = ct
	}

	oc := s.originConfig()
	actorIRI := oc.LocalActorIRI(owner.Profile.Username)
	trailIRI := oc.LocalTrailIRI(rs.PublicUUID)
	to, cc := activitypub.AudienceForWorkout(actorIRI, rs.Visibility)
	toJSON, err := json.Marshal(to)
	if err != nil {
		return err
	}
	ccJSON, err := json.Marshal(cc)
	if err != nil {
		return err
	}

	noteDoc := activitypub.BuildWandererTrailNote(oc, owner, rs, to, cc)
	noteJSON, err := json.Marshal(noteDoc)
	if err != nil {
		return err
	}
	contentStr, _ := noteDoc["content"].(string)

	existing, err := s.outboxRepo.GetByObjectID(ctx, trailIRI)
	isNew := errors.Is(err, repository.ErrNotFound) || existing == nil

	if isNew {
		actID := trailIRI + "#create"
		actDoc := activitypub.NewCreateActivity(actID, actorIRI, noteDoc, to, cc)
		actJSON, err := json.Marshal(actDoc)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		pid := owner.Profile.ID
		rsID := rs.ID
		st := &model.APStatus{
			PublicUUID:     rs.PublicUUID,
			ProfileID:      &pid,
			RouteSegmentID: &rsID,
			StatusType:     model.APStatusTypeRouteSegment,
			Origin:         "local",
			ActivityID:     actID,
			ObjectID:       trailIRI,
			Activity:       actJSON,
			Payload:        noteJSON,
			Content:        contentStr,
			To:             toJSON,
			CC:             ccJSON,
			PublishedAt:    &now,
		}
		if err := s.outboxRepo.CreateEntry(ctx, st); err != nil {
			return err
		}
		rs.APStatusID = &st.ID
		_ = s.routeSegmentRepo.Save(ctx, rs)
		if s.deliverySvc != nil {
			return s.deliverySvc.EnqueueStatusFanout(ctx, owner, st)
		}
		return nil
	}

	actID := fmt.Sprintf("%s#update-%d", trailIRI, time.Now().UTC().UnixNano())
	actDoc := activitypub.NewUpdateActivity(actID, actorIRI, noteDoc, to, cc)
	actJSON, err := json.Marshal(actDoc)
	if err != nil {
		return err
	}

	existing.Activity = actJSON
	existing.Payload = noteJSON
	existing.Content = contentStr
	existing.To = toJSON
	existing.CC = ccJSON
	if err := s.outboxRepo.UpdateEntryFull(ctx, existing); err != nil {
		return err
	}

	if s.deliverySvc != nil {
		pid := owner.Profile.ID
		now := time.Now().UTC()
		delStatus := &model.APStatus{
			PublicUUID:  uuid.New(),
			ProfileID:   &pid,
			StatusType:  "activity",
			Origin:      "local",
			ActivityID:  actID,
			ObjectID:    actID,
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

func (s *activityPubRouteSegmentService) UnpublishRouteSegment(ctx context.Context, owner *model.User, rs *model.RouteSegment) error {
	if owner == nil || rs == nil {
		return nil
	}
	oc := s.originConfig()
	trailIRI := oc.LocalTrailIRI(rs.PublicUUID)
	existing, err := s.outboxRepo.GetByObjectID(ctx, trailIRI)
	if err != nil {
		return nil //nolint:nilerr // Nothing to unpublish if outbox entry does not exist.
	}

	if s.deliverySvc != nil && s.cfg != nil && s.cfg.IsActivityPubEnabled() {
		actorIRI := oc.LocalActorIRI(owner.Profile.Username)
		to, cc := activitypub.AudienceForWorkout(actorIRI, model.WorkoutVisibilityPublic)
		if len(existing.To) > 0 {
			_ = json.Unmarshal(existing.To, &to)
		}
		if len(existing.CC) > 0 {
			_ = json.Unmarshal(existing.CC, &cc)
		}
		delActID := fmt.Sprintf("%s#delete-%d", trailIRI, time.Now().UTC().UnixNano())
		delDoc := activitypub.NewDeleteTombstoneActivity(delActID, actorIRI, trailIRI, to, cc)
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

	return s.outboxRepo.SoftDeleteEntry(ctx, existing.ID)
}

//nolint:gocyclo // Remote route segment import decodes trail metadata, downloads GPX/cover, and upserts the segment.
func (s *activityPubRouteSegmentService) ImportRemoteRouteSegment(ctx context.Context, apStatusID uint64) error {
	if s.cfg == nil || !s.cfg.IsActivityPubEnabled() || apStatusID == 0 {
		return nil
	}

	status, err := s.outboxRepo.GetByID(ctx, apStatusID)
	if err != nil || status.DeletedAt != nil || status.ProfileID == nil {
		return err
	}

	authorProf, err := s.profileRepo.GetByID(ctx, *status.ProfileID)
	if err != nil || authorProf.IsLocal() {
		return err
	}

	domain := ""
	if authorProf.Domain != nil {
		domain = strings.ToLower(strings.TrimSpace(*authorProf.Domain))
	}
	policy := model.APDomainPolicyAllow
	if s.modRepo != nil && domain != "" {
		if p, pErr := s.modRepo.GetEffectiveDomainPolicy(ctx, domain, s.cfg.ActivityPubAllowlistMode); pErr == nil {
			policy = p
		}
	}
	if policy == model.APDomainPolicySuspend {
		return nil
	}

	meta, ok := activitypub.ParseWandererTrailNote(status.Payload)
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

	var gpxBytes []byte
	if meta.GPXURL != "" && !s.cfg.Offline {
		data, _, stCode, gErr := s.apClient.GetBytes(ctx, meta.GPXURL, "application/xml+gpx, application/gpx+xml, */*", 32<<20, nil)
		if gErr == nil && stCode >= 200 && stCode < 300 {
			gpxBytes = data
		}
	}

	var rs *model.RouteSegment
	if len(gpxBytes) > 0 {
		filename := path.Base(meta.GPXURL)
		if !strings.HasSuffix(strings.ToLower(filename), ".gpx") {
			filename = "trail.gpx"
		}
		if parsedRS, pErr := model.NewRouteSegment(meta.Content, filename, gpxBytes); pErr == nil {
			rs = parsedRS
		}
	}
	if rs == nil {
		h := sha256.Sum256([]byte(meta.ObjectID))
		rs = &model.RouteSegment{
			Filename: "trail.gpx",
			Checksum: h[:],
		}
	}

	if meta.Name != "" {
		rs.Name = meta.Name
	}
	rs.Description = meta.Content
	if meta.Category != "" {
		rs.Category = activitypub.CategoryFromWanderer(meta.Category)
	}
	rs.Subcategory = meta.Subcategory
	if meta.Difficulty != "" {
		rs.Difficulty = activitypub.DifficultyFromWanderer(meta.Difficulty)
	}
	rs.Tags = meta.Tags
	if meta.Duration > 0 {
		rs.EstimatedDuration = meta.Duration
	}
	if meta.Distance > 0 && rs.TotalDistance == 0 {
		rs.TotalDistance = meta.Distance
	}
	if meta.ElevationGain > 0 && rs.TotalUp == 0 {
		rs.TotalUp = meta.ElevationGain
	}
	if meta.ElevationLoss > 0 && rs.TotalDown == 0 {
		rs.TotalDown = meta.ElevationLoss
	}
	if meta.Location != nil {
		if meta.Location.Name != "" {
			rs.AddressString = meta.Location.Name
		}
		if rs.Center.IsZero() && (meta.Location.Latitude != 0 || meta.Location.Longitude != 0) {
			rs.Center = model.MapCenter{Lat: meta.Location.Latitude, Lng: meta.Location.Longitude}
		}
		if len(rs.Points.Points) == 0 && (meta.Location.Latitude != 0 || meta.Location.Longitude != 0) {
			rs.Points = gogis.LineString{Points: []gogis.Point{{Lat: meta.Location.Latitude, Lng: meta.Location.Longitude}}}
		}
	}

	if meta.ImageURL != "" && !s.cfg.Offline && policy != model.APDomainPolicyRejectMedia {
		if imgBytes, ct, stCode, iErr := s.apClient.GetBytes(ctx, meta.ImageURL, "image/*", 10<<20, nil); iErr == nil && stCode >= 200 && stCode < 300 && len(imgBytes) > 0 {
			rs.CoverImage = imgBytes
			if ct == "" {
				ct = "image/png"
			}
			rs.CoverImageContentType = ct
		}
	}

	rs.ProfileID = authorProf.ID
	rs.Visibility = vis
	rs.IsRemote = true
	rs.RemoteIRI = meta.ObjectID
	rs.RemoteURL = meta.URL
	rs.APStatusID = &status.ID
	rs.Dirty = true

	existing, err := s.routeSegmentRepo.GetByRemoteIRI(ctx, meta.ObjectID)
	if err == nil && existing != nil {
		rs.ID = existing.ID
		rs.PublicUUID = existing.PublicUUID
		rs.CreatedAt = existing.CreatedAt
	}
	if err := s.routeSegmentRepo.Save(ctx, rs); err != nil {
		return err
	}
	if err := s.outboxRepo.SetRouteSegmentID(ctx, status.ID, rs.ID); err != nil {
		return err
	}

	if s.gueClient != nil {
		rawArgs, err := json.Marshal(map[string]uint64{"id": rs.ID})
		if err != nil {
			return err
		}
		_ = s.gueClient.Enqueue(ctx, &gue.Job{
			Type: "update_route_segment",
			Args: rawArgs,
		})
	}
	return nil
}

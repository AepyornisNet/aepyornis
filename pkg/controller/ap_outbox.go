package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type ApOutboxController interface {
	Outbox(c *echo.Context) error
	OutboxItem(c *echo.Context) error
	OutboxFit(c *echo.Context) error
	OutboxRouteImage(c *echo.Context) error
	OutboxAttachment(c *echo.Context) error
	OutboxReplies(c *echo.Context) error
}

type apOutboxController struct {
	apOutboxRepo     repository.APOutbox
	cfg              *config.Config
	workoutRepo      repository.Workout
	userRepo         repository.User
	followerRepo     repository.Follower
	workoutReplyRepo repository.WorkoutReply
}

const outboxPageSize = 20

func NewApOutboxController(injector do.Injector) ApOutboxController {
	followerRepo, _ := do.Invoke[repository.Follower](injector)
	return &apOutboxController{
		apOutboxRepo:     do.MustInvoke[repository.APOutbox](injector),
		cfg:              do.MustInvoke[*config.Config](injector),
		workoutRepo:      do.MustInvoke[repository.Workout](injector),
		userRepo:         do.MustInvoke[repository.User](injector),
		followerRepo:     followerRepo,
		workoutReplyRepo: do.MustInvoke[repository.WorkoutReply](injector),
	}
}

func (ac *apOutboxController) targetActivityPubUser(c *echo.Context) (*model.User, error) {
	username := c.Param("username")
	if username == "" {
		return nil, errors.New("username not found")
	}

	user, err := ac.userRepo.GetByUsername(c.Request().Context(), username)
	if err != nil || !user.ActivityPubEnabled() {
		return nil, errors.New("resource not found")
	}

	return user, nil
}

func (ac *apOutboxController) originConfig(c *echo.Context) activitypub.OriginConfig {
	return activitypub.OriginConfig{
		Host:           ac.cfg.Host,
		WebRoot:        ac.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}
}

func (ac *apOutboxController) requestingViewer(c *echo.Context) (string, *model.Profile) {
	if authActor, ok := c.Get(activitypub.ActorContextKey).(*activitypub.AuthenticatedActor); ok && authActor != nil {
		return authActor.ActorIRI, authActor.Profile
	}
	return "", nil
}

func (ac *apOutboxController) canViewerReadAPStatus(
	ctx context.Context,
	c *echo.Context,
	ownerUser *model.User,
	viewerProfile *model.Profile,
	status *model.APStatus,
) (bool, error) {
	if status == nil || status.DeletedAt != nil || strings.HasPrefix(status.ObjectID, "local-") {
		return false, nil
	}

	recipients := extractAudienceList(status.To)
	recipients = append(recipients, extractAudienceList(status.CC)...)

	for _, r := range recipients {
		if r == activitypub.PublicCollectionIRI {
			return true, nil
		}
	}

	if viewerProfile == nil {
		return false, nil
	}
	if viewerProfile.ID == ownerUser.Profile.ID {
		return true, nil
	}

	ownerFollowersIRI := ac.originConfig(c).LocalActorIRI(ownerUser.Profile.Username) + "/followers"
	targetsFollowers := false
	viewerActorIRI := viewerProfile.ActorURL()
	for _, r := range recipients {
		if viewerActorIRI != "" && strings.EqualFold(r, viewerActorIRI) {
			return true, nil
		}
		if strings.EqualFold(r, ownerFollowersIRI) {
			targetsFollowers = true
		}
	}

	if targetsFollowers && ac.followerRepo != nil {
		return ac.followerRepo.IsFollowingApproved(ctx, viewerProfile.ID, ownerUser.Profile.ID)
	}
	return false, nil
}

func extractAudienceList(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err == nil {
		return out
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil && single != "" {
		return []string{single}
	}
	return nil
}

// Outbox returns the ActivityPub outbox collection for a local user.
func (ac *apOutboxController) Outbox(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actor, _ := ac.requestingViewer(c)

	var query dto.ActivityPubPageQuery
	if err := c.Bind(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	if err := c.Validate(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	page := query.Page

	actorURL := ac.originConfig(c).LocalActorIRI(targetUser.Profile.Username)
	outboxURL := actorURL + "/outbox"

	total, err := ac.apOutboxRepo.CountEntriesByUser(c.Request().Context(), actor, targetUser.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if page == 0 {
		doc := map[string]any{
			"@context":   activitypub.ActivityStreamsContextURI,
			"id":         outboxURL,
			"type":       "OrderedCollection",
			"totalItems": total,
			"first":      outboxURL + "?page=1",
		}
		if total > 0 {
			totalPages := (int(total) + outboxPageSize - 1) / outboxPageSize
			doc["last"] = fmt.Sprintf("%s?page=%d", outboxURL, totalPages)
		}
		payload, mErr := json.Marshal(doc)
		if mErr != nil {
			return renderApiError(c, http.StatusInternalServerError, mErr)
		}
		return renderActivityPubResponse(c, payload)
	}

	offset := (page - 1) * outboxPageSize
	entries, err := ac.apOutboxRepo.GetEntriesByUser(c.Request().Context(), actor, targetUser.ID, outboxPageSize, offset)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	orderedItems := make([]json.RawMessage, 0, len(entries))
	for _, entry := range entries {
		if len(entry.Activity) == 0 || strings.HasPrefix(entry.ObjectID, "local-") {
			continue
		}
		orderedItems = append(orderedItems, entry.Activity)
	}

	totalPages := 0
	if total > 0 {
		totalPages = (int(total) + outboxPageSize - 1) / outboxPageSize
	}

	pageDoc := map[string]any{
		"@context":     activitypub.WorkoutNoteContext(),
		"id":           fmt.Sprintf("%s?page=%d", outboxURL, page),
		"type":         "OrderedCollectionPage",
		"partOf":       outboxURL,
		"startIndex":   offset,
		"orderedItems": orderedItems,
	}
	if page > 1 {
		pageDoc["prev"] = fmt.Sprintf("%s?page=%d", outboxURL, page-1)
	}
	if page < totalPages {
		pageDoc["next"] = fmt.Sprintf("%s?page=%d", outboxURL, page+1)
	}

	payload, mErr := json.Marshal(pageDoc)
	if mErr != nil {
		return renderApiError(c, http.StatusInternalServerError, mErr)
	}
	return renderActivityPubResponse(c, payload)
}

func (ac *apOutboxController) loadAuthorizedEntry(c *echo.Context) (*model.APStatus, error) {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusNotFound, err.Error())
	}

	outboxID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	ctx := c.Request().Context()
	actor, viewerProfile := ac.requestingViewer(c)
	entry, err := ac.apOutboxRepo.GetEntryByUUIDAndUser(ctx, actor, targetUser.ID, outboxID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, echo.NewHTTPError(http.StatusNotFound, "not found")
		}
		return nil, echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	allowed, authErr := ac.canViewerReadAPStatus(ctx, c, targetUser, viewerProfile, entry)
	if authErr != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, authErr.Error())
	}
	if !allowed {
		return nil, echo.NewHTTPError(http.StatusNotFound, "not found")
	}
	return entry, nil
}

// OutboxItem returns the ActivityPub Object (Note) for a single outbox entry.
func (ac *apOutboxController) OutboxItem(c *echo.Context) error {
	entry, err := ac.loadAuthorizedEntry(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	// Serve the embedded Note Object (entry.Payload) with @context, or fall back to extracting activity["object"].
	var obj map[string]any
	if len(entry.Payload) > 0 && string(entry.Payload) != "null" && string(entry.Payload) != "{}" {
		_ = json.Unmarshal(entry.Payload, &obj)
	}
	if len(obj) == 0 && len(entry.Activity) > 0 {
		var act map[string]any
		if json.Unmarshal(entry.Activity, &act) == nil {
			if embedded, ok := act["object"].(map[string]any); ok {
				obj = embedded
			} else {
				obj = act
			}
		}
	}
	if obj == nil {
		obj = map[string]any{}
	}
	if _, hasCtx := obj["@context"]; !hasCtx {
		obj["@context"] = activitypub.WorkoutNoteContext()
	}

	if entry.WorkoutID != nil || entry.APStatusWorkout != nil {
		var wid uint64
		if entry.WorkoutID != nil {
			wid = *entry.WorkoutID
		} else {
			wid = entry.APStatusWorkout.WorkoutID
		}
		replyCount, countErr := ac.workoutReplyRepo.CountByWorkoutID(c.Request().Context(), wid)
		if countErr == nil {
			repliesID := entry.ObjectID + "/replies"
			obj["replies"] = map[string]any{
				"id":         repliesID,
				"type":       "OrderedCollection",
				"totalItems": replyCount,
				"first":      repliesID + "?page=1",
			}
		}
	}

	out, mErr := json.Marshal(obj)
	if mErr != nil {
		return renderApiError(c, http.StatusInternalServerError, mErr)
	}
	return renderActivityPubResponse(c, out)
}

// OutboxFit downloads the FIT attachment for an ActivityPub outbox entry.
func (ac *apOutboxController) OutboxFit(c *echo.Context) error {
	entry, err := ac.loadAuthorizedEntry(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	if entry.APStatusWorkout == nil || len(entry.APStatusWorkout.FitContent) == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("fit file not found"))
	}

	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", entry.APStatusWorkout.FitFilename))
	return c.Blob(http.StatusOK, activitypub.FitMIMEType, entry.APStatusWorkout.FitContent)
}

// OutboxRouteImage returns the route image attachment for an outbox entry.
func (ac *apOutboxController) OutboxRouteImage(c *echo.Context) error {
	entry, err := ac.loadAuthorizedEntry(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	var wid uint64
	if entry.WorkoutID != nil {
		wid = *entry.WorkoutID
	} else if entry.APStatusWorkout != nil {
		wid = entry.APStatusWorkout.WorkoutID
	}
	if wid == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("route image not found"))
	}

	attachment, attachmentErr := ac.workoutRepo.GetRouteImageAttachment(c.Request().Context(), wid)
	if attachmentErr != nil {
		if errors.Is(attachmentErr, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, errors.New("route image not found"))
		}
		return renderApiError(c, http.StatusInternalServerError, attachmentErr)
	}

	filename := attachment.Filename
	if filename == "" {
		filename = "workout-route.png"
	}
	contentType := attachment.ContentType
	if contentType == "" {
		contentType = model.RouteImageMIMEType
	}

	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	return c.Blob(http.StatusOK, contentType, attachment.Content)
}

// OutboxAttachment serves a workout image attachment for an authorized ActivityPub outbox entry.
func (ac *apOutboxController) OutboxAttachment(c *echo.Context) error {
	entry, err := ac.loadAuthorizedEntry(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	var wid uint64
	if entry.WorkoutID != nil {
		wid = *entry.WorkoutID
	} else if entry.APStatusWorkout != nil {
		wid = entry.APStatusWorkout.WorkoutID
	}
	if wid == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("attachment not found"))
	}

	attID, err := strconv.ParseUint(strings.TrimSpace(c.Param("attachment_id")), 10, 64)
	if err != nil || attID == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("attachment not found"))
	}

	attachment, attachmentErr := ac.workoutRepo.GetAttachmentByID(c.Request().Context(), wid, attID)
	if attachmentErr != nil {
		if errors.Is(attachmentErr, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, errors.New("attachment not found"))
		}
		return renderApiError(c, http.StatusInternalServerError, attachmentErr)
	}

	filename := strings.TrimSpace(attachment.Filename)
	if filename == "" {
		filename = "workout-photo.jpg"
	}
	contentType := strings.TrimSpace(attachment.ContentType)
	if contentType == "" {
		contentType = "image/jpeg"
	}

	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	return c.Blob(http.StatusOK, contentType, attachment.Content)
}

// OutboxReplies returns the ActivityPub replies collection for a workout note.
//
//nolint:gocyclo // paginates outbox replies with ActivityStreams OrderedCollection metadata
func (ac *apOutboxController) OutboxReplies(c *echo.Context) error {
	entry, err := ac.loadAuthorizedEntry(c)
	if err != nil {
		return renderApiError(c, err.(*echo.HTTPError).Code, err)
	}

	var wid uint64
	if entry.WorkoutID != nil {
		wid = *entry.WorkoutID
	} else if entry.APStatusWorkout != nil {
		wid = entry.APStatusWorkout.WorkoutID
	}
	if wid == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("this outbox entry does not support replies"))
	}

	var query dto.ActivityPubPageQuery
	if err := c.Bind(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	if err := c.Validate(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	page := query.Page
	ctx := c.Request().Context()
	repliesID := entry.ObjectID + "/replies"

	total, err := ac.workoutReplyRepo.CountByWorkoutID(ctx, wid)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if page == 0 {
		doc := map[string]any{
			"@context":   activitypub.ActivityStreamsContextURI,
			"id":         repliesID,
			"type":       "OrderedCollection",
			"totalItems": total,
			"first":      repliesID + "?page=1",
		}
		out, mErr := json.Marshal(doc)
		if mErr != nil {
			return renderApiError(c, http.StatusInternalServerError, mErr)
		}
		return renderActivityPubResponse(c, out)
	}

	offset := (page - 1) * outboxPageSize
	var pageReplies []model.APStatus
	if int64(offset) < total {
		pageReplies, err = ac.workoutReplyRepo.ListByWorkoutID(ctx, wid, outboxPageSize, offset)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
	}

	items := make([]string, 0, len(pageReplies))
	for _, r := range pageReplies {
		if strings.HasPrefix(r.ObjectID, "local-reply:") {
			continue
		}
		items = append(items, r.ObjectID)
	}

	totalPages := 0
	if total > 0 {
		totalPages = (int(total) + outboxPageSize - 1) / outboxPageSize
	}

	pageDoc := map[string]any{
		"@context":     activitypub.ActivityStreamsContextURI,
		"id":           fmt.Sprintf("%s?page=%d", repliesID, page),
		"type":         "OrderedCollectionPage",
		"partOf":       repliesID,
		"startIndex":   offset,
		"orderedItems": items,
	}
	if page > 1 {
		pageDoc["prev"] = fmt.Sprintf("%s?page=%d", repliesID, page-1)
	}
	if page < totalPages {
		pageDoc["next"] = fmt.Sprintf("%s?page=%d", repliesID, page+1)
	}

	out, mErr := json.Marshal(pageDoc)
	if mErr != nil {
		return renderApiError(c, http.StatusInternalServerError, mErr)
	}
	return renderActivityPubResponse(c, out)
}

package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/AepyornisNet/aepyornis/pkg/aputil"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	vocab "github.com/go-ap/activitypub"
	"github.com/go-ap/jsonld"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
)

type ApOutboxController interface {
	Outbox(c *echo.Context) error
	OutboxItem(c *echo.Context) error
	OutboxFit(c *echo.Context) error
	OutboxRouteImage(c *echo.Context) error
	OutboxReplies(c *echo.Context) error
}

type apOutboxController struct {
	apOutboxRepo     repository.APOutbox
	cfg              *config.Config
	workoutRepo      repository.Workout
	userRepo         repository.User
	workoutReplyRepo repository.WorkoutReply
}

const outboxPageSize = 20

func NewApOutboxController(injector do.Injector) ApOutboxController {
	return &apOutboxController{
		apOutboxRepo:     do.MustInvoke[repository.APOutbox](injector),
		cfg:              do.MustInvoke[*config.Config](injector),
		workoutRepo:      do.MustInvoke[repository.Workout](injector),
		userRepo:         do.MustInvoke[repository.User](injector),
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

// Outbox returns the ActivityPub outbox collection for a local user
// @Summary      Get ActivityPub outbox collection
// @Tags         activity-pub
// @Param        username  path   string  true   "Username"
// @Param        page      query  int     false  "Page number (1-based)"
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Router       /ap/users/{username}/outbox [get]
func (ac *apOutboxController) Outbox(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	actor, _ := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)

	var query dto.ActivityPubPageQuery
	if err := c.Bind(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	if err := c.Validate(&query); err != nil {
		return renderApiError(c, http.StatusBadRequest, errors.New("invalid page"))
	}
	page := query.Page

	actorURL := aputil.LocalActorURL(aputil.LocalActorURLConfig{
		Host:           ac.cfg.Host,
		WebRoot:        ac.cfg.WebRoot,
		FallbackHost:   c.Request().Host,
		FallbackScheme: c.Scheme(),
	}, targetUser.Profile.Username)
	outboxURL := actorURL + "/outbox"

	total, err := ac.apOutboxRepo.CountEntriesByUser(c.Request().Context(), actor, targetUser.ID)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	collection := vocab.OrderedCollectionNew(vocab.ID(outboxURL))
	collection.TotalItems = uint(total)
	collection.First = vocab.IRI(outboxURL + "?page=1")
	if total > 0 {
		totalPages := (int(total) + outboxPageSize - 1) / outboxPageSize
		collection.Last = vocab.IRI(fmt.Sprintf("%s?page=%d", outboxURL, totalPages))
	}

	if page == 0 {
		payload, err := jsonld.WithContext(
			jsonld.IRI(vocab.ActivityBaseURI),
		).Marshal(collection)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}

		return renderActivityPubResponse(c, payload)
	}

	offset := (page - 1) * outboxPageSize
	entries, err := ac.apOutboxRepo.GetEntriesByUser(c.Request().Context(), actor, targetUser.ID, outboxPageSize, offset)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	orderedItems := make(vocab.ItemCollection, 0, len(entries))
	for _, entry := range entries {
		if len(entry.Activity) == 0 {
			continue
		}

		activity := vocab.Activity{}
		if err := jsonld.Unmarshal(entry.Activity, &activity); err != nil {
			continue
		}

		orderedItems = append(orderedItems, activity)
	}

	totalPages := 0
	if total > 0 {
		totalPages = (int(total) + outboxPageSize - 1) / outboxPageSize
	}

	collectionPage := vocab.OrderedCollectionPageNew(collection)
	collectionPage.ID = vocab.ID(fmt.Sprintf("%s?page=%d", outboxURL, page))
	collectionPage.OrderedItems = orderedItems
	collectionPage.StartIndex = uint(offset)

	if page > 1 {
		collectionPage.Prev = vocab.IRI(fmt.Sprintf("%s?page=%d", outboxURL, page-1))
	}

	if page < totalPages {
		collectionPage.Next = vocab.IRI(fmt.Sprintf("%s?page=%d", outboxURL, page+1))
	}

	payload, err := jsonld.WithContext(
		jsonld.IRI(vocab.ActivityBaseURI),
	).Marshal(collectionPage)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	return renderActivityPubResponse(c, payload)
}

// OutboxItem returns a single ActivityPub outbox activity by UUID
// @Summary      Get ActivityPub outbox item
// @Tags         activity-pub
// @Param        username  path  string  true  "Username"
// @Param        id        path  string  true  "Outbox entry UUID"
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Router       /ap/users/{username}/outbox/{id} [get]
func (ac *apOutboxController) OutboxItem(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	outboxID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actor, _ := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)
	entry, err := ac.apOutboxRepo.GetEntryByUUIDAndUser(c.Request().Context(), actor, targetUser.ID, outboxID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	activityPayload := entry.Activity

	// For workout entries, add replies collection info to the note
	if entry.APStatusWorkout != nil {
		replyCount, countErr := ac.workoutReplyRepo.CountByWorkoutID(c.Request().Context(), entry.APStatusWorkout.WorkoutID)
		if countErr == nil && replyCount > 0 {
			// Deserialize the activity to add replies collection
			var activity map[string]any
			if err := json.Unmarshal(activityPayload, &activity); err == nil {
				if object, ok := activity["object"].(map[string]any); ok {
					repliesID := entry.ObjectID + "/replies"
					object["replies"] = map[string]any{
						"id":         repliesID,
						"type":       "OrderedCollection",
						"totalItems": replyCount,
						"first":      repliesID,
					}
					activity["object"] = object
				}
				if updatedPayload, err := json.Marshal(activity); err == nil {
					activityPayload = updatedPayload
				}
			}
		}
	}

	return renderActivityPubResponse(c, activityPayload)
}

// OutboxFit downloads the FIT attachment for an ActivityPub outbox entry
// @Summary      Download ActivityPub outbox FIT file
// @Tags         activity-pub
// @Param        username  path  string  true  "Username"
// @Param        id        path  string  true  "Outbox entry UUID"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary FIT content"
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Router       /ap/users/{username}/outbox/{id}/fit [get]
func (ac *apOutboxController) OutboxFit(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	outboxID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actor, _ := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)
	entry, err := ac.apOutboxRepo.GetEntryByUUIDAndUser(c.Request().Context(), actor, targetUser.ID, outboxID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if entry.APStatusWorkout == nil || len(entry.APStatusWorkout.FitContent) == 0 {
		return renderApiError(c, http.StatusNotFound, errors.New("fit file not found"))
	}

	c.Response().Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", entry.APStatusWorkout.FitFilename))
	return c.Blob(http.StatusOK, entry.APStatusWorkout.FitContentType, entry.APStatusWorkout.FitContent)
}

// OutboxRouteImage returns the route image attachment for an outbox entry
// @Summary      Get ActivityPub outbox route image
// @Tags         activity-pub
// @Param        username  path  string  true  "Username"
// @Param        id        path  string  true  "Outbox entry UUID"
// @Produce      octet-stream
// @Success      200  {string}  string  "binary image content"
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Router       /ap/users/{username}/outbox/{id}/route-image [get]
func (ac *apOutboxController) OutboxRouteImage(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	outboxID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actor, _ := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)
	entry, err := ac.apOutboxRepo.GetEntryByUUIDAndUser(c.Request().Context(), actor, targetUser.ID, outboxID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	if entry.APStatusWorkout == nil {
		return renderApiError(c, http.StatusNotFound, errors.New("route image not found"))
	}

	attachment, attachmentErr := ac.workoutRepo.GetRouteImageAttachment(c.Request().Context(), entry.APStatusWorkout.WorkoutID)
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

func buildRepliesCollectionPayload(replies []model.APStatus, repliesID string) ([]byte, error) {
	items := make(vocab.ItemCollection, 0, len(replies))
	for _, r := range replies {
		items = append(items, vocab.IRI(r.ObjectID))
	}

	rc := vocab.OrderedCollectionNew(vocab.ID(repliesID))
	rc.TotalItems = uint(len(replies))
	rc.OrderedItems = items

	return jsonld.WithContext(
		jsonld.IRI(vocab.ActivityBaseURI),
	).Marshal(rc)
}

func buildRepliesPagePayload(replies []model.APStatus, repliesID string, page int) ([]byte, error) {
	totalPages := (len(replies) + outboxPageSize - 1) / outboxPageSize
	if page < 1 {
		return nil, errors.New("invalid page")
	}

	offset := (page - 1) * outboxPageSize
	endOffset := offset + outboxPageSize
	if endOffset > len(replies) {
		endOffset = len(replies)
	}

	pageReplies := replies[offset:endOffset]
	items := make(vocab.ItemCollection, 0, len(pageReplies))
	for _, r := range pageReplies {
		items = append(items, vocab.IRI(r.ObjectID))
	}

	rc := vocab.OrderedCollectionNew(vocab.ID(repliesID))
	rp := vocab.OrderedCollectionPageNew(rc)
	rp.OrderedItems = items
	rp.StartIndex = uint(offset)
	rp.ID = vocab.ID(fmt.Sprintf("%s?page=%d", repliesID, page))
	if page > 1 {
		rp.Prev = vocab.IRI(fmt.Sprintf("%s?page=%d", repliesID, page-1))
	}
	if page < totalPages {
		rp.Next = vocab.IRI(fmt.Sprintf("%s?page=%d", repliesID, page+1))
	}

	return jsonld.WithContext(
		jsonld.IRI(vocab.ActivityBaseURI),
	).Marshal(rp)
}

// OutboxReplies returns the ActivityPub replies collection for a workout note
// @Summary      Get ActivityPub workout replies collection
// @Tags         activity-pub
// @Param        username  path   string  true   "Username"
// @Param        id        path   string  true   "Outbox entry UUID"
// @Param        page      query  int     false  "Page number (1-based)"
// @Produce      json
// @Success      200  {object}  map[string]string
// @Failure      400  {object}  map[string]string
// @Failure      404  {object}  map[string]string
// @Router       /ap/users/{username}/outbox/{id}/replies [get]
func (ac *apOutboxController) OutboxReplies(c *echo.Context) error {
	targetUser, err := ac.targetActivityPubUser(c)
	if err != nil {
		return renderApiError(c, http.StatusNotFound, err)
	}

	outboxID, err := uuid.Parse(strings.TrimSpace(c.Param("id")))
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	actor, _ := c.Get(aputil.RequestingActorContextKey).(*aputil.RequestActor)
	entry, err := ac.apOutboxRepo.GetEntryByUUIDAndUser(c.Request().Context(), actor, targetUser.ID, outboxID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return renderApiError(c, http.StatusNotFound, err)
		}

		return renderApiError(c, http.StatusInternalServerError, err)
	}

	// Only workout entries have replies
	if entry.APStatusWorkout == nil {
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

	// Get replies for this workout
	replies, err := ac.workoutReplyRepo.ListByWorkoutID(c.Request().Context(), entry.APStatusWorkout.WorkoutID, 10000, 0)
	if err != nil {
		return renderApiError(c, http.StatusInternalServerError, err)
	}

	repliesID := entry.ObjectID + "/replies"
	if page == 0 {
		payload, err := buildRepliesCollectionPayload(replies, repliesID)
		if err != nil {
			return renderApiError(c, http.StatusInternalServerError, err)
		}
		return renderActivityPubResponse(c, payload)
	}

	payload, err := buildRepliesPagePayload(replies, repliesID, page)
	if err != nil {
		return renderApiError(c, http.StatusBadRequest, err)
	}

	return renderActivityPubResponse(c, payload)
}

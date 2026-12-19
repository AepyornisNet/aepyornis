package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApOutboxController_AudienceAuthorizationAndRepliesPagination(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:              "local.example",
				ActivityPubActive: true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package, service.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	userRepo := do.MustInvoke[repository.User](injector)
	profileRepo := do.MustInvoke[repository.Profile](injector)
	followerRepo := do.MustInvoke[repository.Follower](injector)
	workoutRepo := do.MustInvoke[repository.Workout](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	ctx := context.Background()

	owner := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "outbox@local.example"},
		Profile:     model.Profile{Username: "alice", DisplayName: "Alice"},
	}
	require.NoError(t, owner.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, owner))

	dom := "remote.example"
	fURL := "https://remote.example/users/follower"
	followerProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{Username: "follower", Domain: &dom, URL: &fURL})
	require.NoError(t, err)
	fReq, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, followerProf)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, owner.Profile.ID, fReq.ID)
	require.NoError(t, err)

	strangerURL := "https://remote.example/users/stranger"
	strangerProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{Username: "stranger", Domain: &dom, URL: &strangerURL})
	require.NoError(t, err)

	now := time.Now().UTC()
	pubW := &model.Workout{ProfileID: owner.Profile.ID, Date: now.Add(-2 * time.Hour), Name: "Pub Run", Type: model.WorkoutTypeRunning, Visibility: model.WorkoutVisibilityPublic}
	require.NoError(t, workoutRepo.Create(ctx, pubW))
	folW := &model.Workout{ProfileID: owner.Profile.ID, Date: now.Add(-1 * time.Hour), Name: "Fol Run", Type: model.WorkoutTypeRunning, Visibility: model.WorkoutVisibilityFollowers}
	require.NoError(t, workoutRepo.Create(ctx, folW))

	pubUUID := uuid.New()
	folUUID := uuid.New()
	oc := activitypub.OriginConfig{Host: "local.example", FallbackScheme: "https"}
	followersIRI := oc.LocalActorIRI("alice") + "/followers"

	createEntry := func(w *model.Workout, id uuid.UUID, to, cc []string) {
		toJ, err := json.Marshal(to)
		require.NoError(t, err)
		ccJ, err := json.Marshal(cc)
		require.NoError(t, err)
		note := activitypub.BuildWorkoutNote(oc, owner, w, id, w.Visibility, false)
		noteJ, err := json.Marshal(note)
		require.NoError(t, err)
		actJ, err := json.Marshal(activitypub.NewCreateActivity(oc.LocalOutboxItemIRI("alice", id)+"#create", oc.LocalActorIRI("alice"), note, to, cc))
		require.NoError(t, err)
		pid := owner.Profile.ID
		wid := w.ID
		require.NoError(t, outboxRepo.CreateEntry(ctx, &model.APStatus{
			PublicUUID:  id,
			ProfileID:   &pid,
			WorkoutID:   &wid,
			StatusType:  model.APStatusTypeWorkout,
			Origin:      "local",
			ActivityID:  oc.LocalOutboxItemIRI("alice", id) + "#create",
			ObjectID:    oc.LocalOutboxItemIRI("alice", id),
			Activity:    actJ,
			Payload:     noteJ,
			To:          toJ,
			CC:          ccJ,
			PublishedAt: &now,
		}))
	}

	createEntry(pubW, pubUUID, []string{activitypub.PublicCollectionIRI}, []string{followersIRI})
	createEntry(folW, folUUID, []string{followersIRI}, []string{})

	ctrl := NewApOutboxController(injector)
	e := echo.New()
	e.Validator = validator.New()

	call := func(method, target, idParam string, viewer *model.Profile, fn func(*echo.Context) error) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		pv := echo.PathValues{{Name: "username", Value: "alice"}}
		if idParam != "" {
			pv = append(pv, echo.PathValue{Name: "id", Value: idParam})
		}
		c.SetPathValues(pv)
		if viewer != nil {
			c.Set(activitypub.ActorContextKey, &activitypub.AuthenticatedActor{ActorIRI: viewer.ActorURL(), Profile: viewer})
		}
		require.NoError(t, fn(c))
		return rec
	}

	// Unauthenticated: public visible, followers-only 404
	assert.Equal(t, http.StatusOK, call(http.MethodGet, "/ap/users/alice/outbox/"+pubUUID.String(), pubUUID.String(), nil, ctrl.OutboxItem).Code)
	assert.Equal(t, http.StatusNotFound, call(http.MethodGet, "/ap/users/alice/outbox/"+folUUID.String(), folUUID.String(), nil, ctrl.OutboxItem).Code)

	// Stranger: followers-only 404
	assert.Equal(t, http.StatusNotFound, call(http.MethodGet, "/ap/users/alice/outbox/"+folUUID.String(), folUUID.String(), strangerProf, ctrl.OutboxItem).Code)

	// Approved follower: followers-only 200
	assert.Equal(t, http.StatusOK, call(http.MethodGet, "/ap/users/alice/outbox/"+folUUID.String(), folUUID.String(), followerProf, ctrl.OutboxItem).Code)

	// OutboxReplies?page=99 does not panic and returns empty items
	recRep := call(http.MethodGet, "/ap/users/alice/outbox/"+pubUUID.String()+"/replies?page=99", pubUUID.String(), nil, ctrl.OutboxReplies)
	assert.Equal(t, http.StatusOK, recRep.Code)
}

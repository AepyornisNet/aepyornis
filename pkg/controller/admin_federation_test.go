package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/fsouza/slognil"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vgarvardt/gue/v6"
)

func TestAdminFederationController(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:              "local.example",
				ActivityPubActive: true,
				Offline:           true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package, service.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)
	do.ProvideValue(injector, &version.Version{RefName: "test"})
	do.ProvideValue(injector, slognil.NewLogger())
	do.ProvideValue(injector, (*gue.Client)(nil))

	userRepo := do.MustInvoke[repository.User](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	deliveryRepo := do.MustInvoke[repository.APStatusDelivery](injector)
	modRepo := do.MustInvoke[repository.APModeration](injector)
	ctx := context.Background()

	adminUser := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true, Admin: true},
		UserSecrets: model.UserSecrets{Email: "admin@local.example"},
		Profile:     model.Profile{Username: "adminuser", DisplayName: "Admin"},
	}
	require.NoError(t, adminUser.SetPassword("password123"))
	adminUser.Profile.User = adminUser
	require.NoError(t, adminUser.Profile.GenerateActivityPubKeys(false))
	require.NoError(t, userRepo.Create(ctx, adminUser))

	ac := NewAdminController(injector, func(context.Context) error { return nil })
	fc := NewAdminFederationController(injector)
	e := echo.New()
	e.Validator = validator.New()

	newAdminCtx := func(method, target, body string) (*echo.Context, *httptest.ResponseRecorder) {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		}
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", adminUser)
		return c, rec
	}

	// Cannot block own domain -> 400
	cOwn, recOwn := newAdminCtx(http.MethodPost, "/api/v2/admin/federation/domain-blocks", `{"domain":"local.example","policy":"suspend"}`)
	require.NoError(t, fc.CreateDomainBlock(cOwn))
	assert.Equal(t, http.StatusBadRequest, recOwn.Code)

	// Create, update, list, delete domain block
	cCreate, recCreate := newAdminCtx(http.MethodPost, "/api/v2/admin/federation/domain-blocks", `{"domain":"bad.example","policy":"suspend","public_comment":"spam"}`)
	require.NoError(t, fc.CreateDomainBlock(cCreate))
	assert.Equal(t, http.StatusCreated, recCreate.Code)

	var createdResp dto.Response[dto.AdminDomainBlockResponse]
	require.NoError(t, json.Unmarshal(recCreate.Body.Bytes(), &createdResp))
	blockID := createdResp.Results.ID
	assert.Equal(t, "bad.example", createdResp.Results.Domain)

	cUpd, recUpd := newAdminCtx(http.MethodPut, "/api/v2/admin/federation/domain-blocks/"+strconv.FormatUint(blockID, 10), `{"policy":"silence","public_comment":"muted"}`)
	cUpd.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(blockID, 10)}})
	require.NoError(t, fc.UpdateDomainBlock(cUpd))
	assert.Equal(t, http.StatusOK, recUpd.Code)

	// Create outbox status + pending/failed/dead_letter deliveries
	now := time.Now().UTC()
	profID := adminUser.Profile.ID
	st := &model.APStatus{
		PublicUUID:  uuid.New(),
		ProfileID:   &profID,
		StatusType:  "note",
		Origin:      "local",
		ActivityID:  "https://local.example/ap/activities/1",
		ObjectID:    "https://local.example/ap/objects/1",
		Activity:    json.RawMessage(`{"type":"Create"}`),
		Payload:     json.RawMessage(`{"type":"Note"}`),
		PublishedAt: &now,
	}
	require.NoError(t, outboxRepo.CreateEntry(ctx, st))

	dPend, err := deliveryRepo.EnqueueSingleTarget(ctx, st.ID, nil, "https://peer.example/inbox", "peer.example")
	require.NoError(t, err)
	require.NotZero(t, dPend.ID)

	dFail, err := deliveryRepo.EnqueueSingleTarget(ctx, st.ID, nil, "https://fail.example/inbox", "fail.example")
	require.NoError(t, err)
	code := 502
	require.NoError(t, deliveryRepo.MarkFailed(ctx, dFail.ID, model.APDeliveryStatusFailed, &code, "bad gateway", now, nil))

	dDead, err := deliveryRepo.EnqueueSingleTarget(ctx, st.ID, nil, "https://dead.example/inbox", "dead.example")
	require.NoError(t, err)
	require.NoError(t, deliveryRepo.MarkFailed(ctx, dDead.ID, model.APDeliveryStatusDeadLetter, &code, "permanent", now, nil))

	// GetOverview shows pending/failed/dead_letter counts
	cOv, recOv := newAdminCtx(http.MethodGet, "/api/v2/admin/overview", "")
	require.NoError(t, ac.GetOverview(cOv))
	assert.Equal(t, http.StatusOK, recOv.Code)
	var ovResp dto.Response[dto.AdminOverviewResponse]
	require.NoError(t, json.Unmarshal(recOv.Body.Bytes(), &ovResp))
	assert.Equal(t, int64(1), ovResp.Results.ActivityPubPendingDeliveries)
	assert.Equal(t, int64(1), ovResp.Results.ActivityPubFailedDeliveries)
	assert.Equal(t, int64(1), ovResp.Results.ActivityPubDeadLetterDeliveries)

	// Retry failed deliveries & purge dead letter
	cRetry, recRetry := newAdminCtx(http.MethodPost, "/api/v2/admin/federation/deliveries/retry-failed", "")
	require.NoError(t, fc.RetryAllFailedDeliveries(cRetry))
	assert.Equal(t, http.StatusOK, recRetry.Code)

	cPurge, recPurge := newAdminCtx(http.MethodDelete, "/api/v2/admin/federation/deliveries/dead-letter", "")
	require.NoError(t, fc.PurgeDeadLetterDeliveries(cPurge))
	assert.Equal(t, http.StatusOK, recPurge.Code)

	// Inbox events listing
	_, _, err = modRepo.TryRecordInboxEvent(ctx, model.APInboxEvent{
		ActivityID:   "https://peer.example/act/1",
		ActivityType: "Create",
		ActorIRI:     "https://peer.example/users/bob",
		ActorDomain:  "peer.example",
		Status:       model.APInboxEventProcessed,
	})
	require.NoError(t, err)
	cEv, recEv := newAdminCtx(http.MethodGet, "/api/v2/admin/federation/inbox-events", "")
	require.NoError(t, fc.ListInboxEvents(cEv))
	assert.Equal(t, http.StatusOK, recEv.Code)
	assert.Contains(t, recEv.Body.String(), "peer.example")

	// Rotate user AP key changes fingerprint
	oldResp := dto.NewUserProfileResponse(adminUser)
	cRot, recRot := newAdminCtx(http.MethodPost, "/api/v2/admin/users/"+strconv.FormatUint(adminUser.ID, 10)+"/rotate-ap-key", "")
	cRot.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(adminUser.ID, 10)}})
	require.NoError(t, ac.RotateUserAPKey(cRot))
	assert.Equal(t, http.StatusOK, recRot.Code)
	var rotResp dto.Response[dto.UserProfileResponse]
	require.NoError(t, json.Unmarshal(recRot.Body.Bytes(), &rotResp))
	assert.NotEmpty(t, rotResp.Results.PublicKeyFingerprint)
	assert.NotEqual(t, oldResp.PublicKeyFingerprint, rotResp.Results.PublicKeyFingerprint)

	// Delete domain block
	cDel, recDel := newAdminCtx(http.MethodDelete, "/api/v2/admin/federation/domain-blocks/"+strconv.FormatUint(blockID, 10), "")
	cDel.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(blockID, 10)}})
	require.NoError(t, fc.DeleteDomainBlock(cDel))
	assert.Equal(t, http.StatusOK, recDel.Code)
}

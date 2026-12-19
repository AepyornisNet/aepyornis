package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/google/uuid"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vgarvardt/gue/v6"
)

func TestDeliverActivityPubWorker_SharedInboxDedupAndStatusClassification(t *testing.T) {
	pool := dbpkg.TestPool(t)
	apEnabled := true
	cfg := &config.Config{
		Config: model.Config{
			EnvConfig: model.EnvConfig{
				Host:                       "local.example",
				ActivityPubActive:          true,
				ActivityPubAllowPrivateIPs: true,
			},
			UserConfig: model.UserConfig{
				ActivityPubEnabled: &apEnabled,
			},
		},
	}

	injector := do.New(repository.Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	userRepo := do.MustInvoke[repository.User](injector)
	profileRepo := do.MustInvoke[repository.Profile](injector)
	followerRepo := do.MustInvoke[repository.Follower](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	deliveryRepo := do.MustInvoke[repository.APStatusDelivery](injector)
	modRepo := do.MustInvoke[repository.APModeration](injector)
	ctx := context.Background()

	sender := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true},
		UserSecrets: model.UserSecrets{Email: "sender@local.example"},
		Profile:     model.Profile{Username: "sender", DisplayName: "Sender"},
	}
	require.NoError(t, sender.SetPassword("password123"))
	require.NoError(t, sender.Profile.GenerateActivityPubKeys(false))
	require.NoError(t, userRepo.Create(ctx, sender))

	var statusToReturn atomic.Int32
	statusToReturn.Store(http.StatusAccepted)
	var postCount atomic.Int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		postCount.Add(1)
		w.WriteHeader(int(statusToReturn.Load()))
	}))
	defer ts.Close()

	sharedInbox := ts.URL + "/shared-inbox"
	dom := "127.0.0.1"
	for _, uname := range []string{"f1", "f2"} {
		uIRI := ts.URL + "/users/" + uname
		inb := uIRI + "/inbox"
		p, err := profileRepo.UpsertRemote(ctx, &model.Profile{
			Username:       uname,
			Domain:         &dom,
			URL:            &uIRI,
			InboxURL:       &inb,
			SharedInboxURL: &sharedInbox,
		})
		require.NoError(t, err)
		req, err := followerRepo.UpsertFollowerRequest(ctx, sender.Profile.ID, p)
		require.NoError(t, err)
		_, err = followerRepo.ApproveFollowerRequest(ctx, sender.Profile.ID, req.ID)
		require.NoError(t, err)
	}

	apClient := activitypub.NewHTTPClient(true, "Test/1.0")
	handler := makeDeliverActivityPubHandler(cfg, slog.Default(), nil, apClient, deliveryRepo, outboxRepo, userRepo, modRepo)

	createEntry := func(suffix string) uint64 {
		now := time.Now().UTC()
		profID := sender.Profile.ID
		entry := &model.APStatus{
			PublicUUID:  uuid.New(),
			ProfileID:   &profID,
			StatusType:  model.APStatusTypeWorkout,
			Origin:      "local",
			ActivityID:  "https://local.example/act/" + suffix,
			ObjectID:    "https://local.example/obj/" + suffix,
			Activity:    json.RawMessage(`{"type":"Create"}`),
			PublishedAt: &now,
		}
		require.NoError(t, outboxRepo.CreateEntry(ctx, entry))
		return entry.ID
	}

	// 1. SharedInbox dedup: 2 followers -> 1 delivery target -> 1 HTTP 202 POST -> delivered
	e1 := createEntry("1")
	n, err := deliveryRepo.EnqueueDeliveryTargets(ctx, e1, sender.Profile.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	items, _, err := deliveryRepo.ListAdmin(ctx, model.APDeliveryStatusPending, "", 10, 0)
	require.NoError(t, err)
	require.Len(t, items, 1)

	rawArgs, err := json.Marshal(service.DeliverActivityPubArgs{DeliveryID: items[0].ID, SenderUserID: sender.ID})
	require.NoError(t, err)
	require.NoError(t, handler(ctx, &gue.Job{Args: rawArgs}))
	assert.Equal(t, int32(1), postCount.Load())

	updated, err := deliveryRepo.GetByID(ctx, items[0].ID)
	require.NoError(t, err)
	assert.Equal(t, model.APDeliveryStatusDelivered, updated.Status)

	// 2. HTTP 410 Gone -> dead_letter
	statusToReturn.Store(http.StatusGone)
	e2 := createEntry("2")
	del2, err := deliveryRepo.EnqueueSingleTarget(ctx, e2, nil, ts.URL+"/inbox-410", dom)
	require.NoError(t, err)
	rawArgs2, err := json.Marshal(service.DeliverActivityPubArgs{DeliveryID: del2.ID, SenderUserID: sender.ID})
	require.NoError(t, err)
	require.NoError(t, handler(ctx, &gue.Job{Args: rawArgs2}))
	got2, err := deliveryRepo.GetByID(ctx, del2.ID)
	require.NoError(t, err)
	assert.Equal(t, model.APDeliveryStatusDeadLetter, got2.Status)

	// 3. HTTP 503 -> failed with next_retry_at
	statusToReturn.Store(http.StatusServiceUnavailable)
	e3 := createEntry("3")
	del3, err := deliveryRepo.EnqueueSingleTarget(ctx, e3, nil, ts.URL+"/inbox-503", dom)
	require.NoError(t, err)
	rawArgs3, err := json.Marshal(service.DeliverActivityPubArgs{DeliveryID: del3.ID, SenderUserID: sender.ID})
	require.NoError(t, err)
	require.NoError(t, handler(ctx, &gue.Job{Args: rawArgs3}))
	got3, err := deliveryRepo.GetByID(ctx, del3.ID)
	require.NoError(t, err)
	assert.Equal(t, model.APDeliveryStatusFailed, got3.Status)
	assert.NotNil(t, got3.NextRetryAt)

	// 4. Suspended domain -> dead_letter without HTTP call
	prevPosts := postCount.Load()
	_, err = modRepo.UpsertDomainBlock(ctx, &model.APDomainBlock{
		Domain: "suspended.example",
		Policy: model.APDomainPolicySuspend,
	})
	require.NoError(t, err)
	e4 := createEntry("4")
	del4, err := deliveryRepo.EnqueueSingleTarget(ctx, e4, nil, "https://suspended.example/inbox", "suspended.example")
	require.NoError(t, err)
	rawArgs4, err := json.Marshal(service.DeliverActivityPubArgs{DeliveryID: del4.ID, SenderUserID: sender.ID})
	require.NoError(t, err)
	require.NoError(t, handler(ctx, &gue.Job{Args: rawArgs4}))
	got4, err := deliveryRepo.GetByID(ctx, del4.ID)
	require.NoError(t, err)
	assert.Equal(t, model.APDeliveryStatusDeadLetter, got4.Status)
	assert.Equal(t, prevPosts, postCount.Load())
}

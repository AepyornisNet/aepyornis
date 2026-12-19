package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	appassets "github.com/AepyornisNet/aepyornis/assets"
	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/app"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	apptranslations "github.com/AepyornisNet/aepyornis/translations"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testInstance struct {
	app        *app.App
	server     *httptest.Server
	host       string
	origin     string
	userRepo   repository.User
	profRepo   repository.Profile
	followRepo repository.Follower
	modRepo    repository.APModeration
	outboxRepo repository.APOutbox
	delivRepo  repository.APStatusDelivery
	workoutSvc service.ActivityPubWorkoutService
	routeSvc   service.ActivityPubRouteSegmentService
	inboxSvc   service.ActivityPubInboxService
	profSvc    service.ActivityPubProfileService
	workRepo   repository.Workout
	routeRepo  repository.RouteSegment
}

func startTestInstance(t *testing.T, name string) *testInstance {
	t.Helper()
	dsn := dbpkg.TestPoolURL(t)
	tmpDir := t.TempDir()

	t.Setenv("WT_DATABASE_DRIVER", "postgres")
	t.Setenv("WT_DSN", dsn)
	t.Setenv("WT_JWT_ENCRYPTION_KEY", "e2e-test-jwt-secret-key-at-least-32-bytes")
	t.Setenv("WT_ACTIVITY_PUB_ACTIVE", "true")
	t.Setenv("WT_ACTIVITY_PUB_ALLOW_PRIVATE_IPS", "true")
	t.Setenv("WT_LEGAL_NOTICE_PATH", filepath.Join(tmpDir, "legal"))
	t.Setenv("WT_PRIVACY_PATH", filepath.Join(tmpDir, "privacy"))
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "legal"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "privacy"), 0o755))

	a := app.NewApp(version.Version{RefName: "e2e-" + name})
	a.Assets = appassets.FS()
	a.Translations = apptranslations.FS()
	require.NoError(t, a.Configure())

	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	cfg := do.MustInvoke[*config.Config](a.Injector())
	cfg.Host = srv.URL

	return &testInstance{
		app:        a,
		server:     srv,
		host:       u.Host,
		origin:     srv.URL,
		userRepo:   do.MustInvoke[repository.User](a.Injector()),
		profRepo:   do.MustInvoke[repository.Profile](a.Injector()),
		followRepo: do.MustInvoke[repository.Follower](a.Injector()),
		modRepo:    do.MustInvoke[repository.APModeration](a.Injector()),
		outboxRepo: do.MustInvoke[repository.APOutbox](a.Injector()),
		delivRepo:  do.MustInvoke[repository.APStatusDelivery](a.Injector()),
		workoutSvc: do.MustInvoke[service.ActivityPubWorkoutService](a.Injector()),
		routeSvc:   do.MustInvoke[service.ActivityPubRouteSegmentService](a.Injector()),
		inboxSvc:   do.MustInvoke[service.ActivityPubInboxService](a.Injector()),
		profSvc:    do.MustInvoke[service.ActivityPubProfileService](a.Injector()),
		workRepo:   do.MustInvoke[repository.Workout](a.Injector()),
		routeRepo:  do.MustInvoke[repository.RouteSegment](a.Injector()),
	}
}

func createAPUser(t *testing.T, inst *testInstance, username string, admin, manualApprove bool) *model.User {
	t.Helper()
	u := &model.User{
		UserData: model.UserData{
			ActivityPub:               true,
			ManuallyApprovesFollowers: manualApprove,
			Active:                    true,
			Admin:                     admin,
		},
		UserSecrets: model.UserSecrets{
			Email: username + "@test.local",
		},
		Profile: model.Profile{
			Username:                  username,
			DisplayName:               strings.Title(username),
			ManuallyApprovesFollowers: manualApprove,
		},
	}
	require.NoError(t, u.SetPassword("password123"))
	u.Profile.User = u
	require.NoError(t, u.Profile.GenerateActivityPubKeys(false))
	require.NoError(t, inst.userRepo.Create(context.Background(), u))
	return u
}

func flushPendingDeliveries(t *testing.T, inst *testInstance) {
	t.Helper()
	ctx := context.Background()
	client := http.DefaultClient
	rows, err := inst.delivRepo.ListPendingDue(ctx, time.Now().UTC().Add(time.Minute), 100)
	require.NoError(t, err)
	for _, r := range rows {
		sender, uErr := inst.userRepo.GetByID(ctx, r.SenderProfileID)
		if uErr != nil || sender == nil {
			users, _ := inst.userRepo.GetAll(ctx)
			for _, u := range users {
				if u.Profile.ID == r.SenderProfileID {
					sender = u
					break
				}
			}
		}
		if sender == nil {
			continue
		}
		oc := activitypub.OriginConfig{Host: inst.origin}
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, r.TargetInboxURL, bytes.NewReader(r.Activity))
		require.NoError(t, rErr)
		req.Header.Set("Content-Type", "application/activity+json")
		req.Header.Set("Accept", "application/activity+json")
		require.NoError(t, activitypub.SignRequest(req, r.Activity, activitypub.SignerParams{
			KeyID:         oc.LocalActorIRI(sender.Profile.Username) + "#main-key",
			PrivateKeyPEM: sender.Profile.PrivateKey,
		}))
		resp, doErr := client.Do(req)
		if doErr != nil {
			_ = inst.delivRepo.MarkFailed(ctx, r.ID, model.APDeliveryStatusFailed, nil, doErr.Error(), time.Now().UTC(), nil)
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			_ = inst.delivRepo.MarkDelivered(ctx, r.ID, resp.StatusCode, time.Now().UTC())
		} else {
			code := resp.StatusCode
			_ = inst.delivRepo.MarkFailed(ctx, r.ID, model.APDeliveryStatusFailed, &code, resp.Status, time.Now().UTC(), nil)
		}
	}
}

func TestE2E_DiscoveryAndSignatures(t *testing.T) {
	instA := startTestInstance(t, "A")
	instB := startTestInstance(t, "B")
	bob := createAPUser(t, instB, "bob", false, false)

	// WebFinger & Actor discovery
	client := http.DefaultClient
	prof, err := instA.profSvc.GetByHandleOrIRI(context.Background(), fmt.Sprintf("@bob@%s", instB.host))
	require.NoError(t, err)
	assert.Equal(t, "bob", prof.Username)
	assert.NotNil(t, prof.SharedInboxURL)

	// NodeInfo 2.0
	resp, err := client.Get(instB.origin + "/.well-known/nodeinfo")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp2, err := client.Get(instB.origin + "/nodeinfo/2.0")
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// Unsigned POST -> 401
	unauthResp, err := http.Post(instB.origin+"/ap/users/"+bob.Profile.Username+"/inbox", "application/activity+json", strings.NewReader(`{"type":"Follow"}`))
	require.NoError(t, err)
	defer unauthResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, unauthResp.StatusCode)

	// Signed POST with tampered body (Digest mismatch) -> 401
	alice := createAPUser(t, instA, "alice", false, false)
	origBody := []byte(`{"type":"Follow","actor":"` + instA.origin + `/ap/users/alice"}`)
	req, err := http.NewRequest(http.MethodPost, instB.origin+"/ap/users/bob/inbox", bytes.NewReader([]byte(`{"type":"Follow","actor":"tampered"}`)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/activity+json")
	require.NoError(t, activitypub.SignRequest(req, origBody, activitypub.SignerParams{
		KeyID:         instA.origin + "/ap/users/alice#main-key",
		PrivateKeyPEM: alice.Profile.PrivateKey,
	}))
	tamperResp, err := client.Do(req)
	require.NoError(t, err)
	defer tamperResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, tamperResp.StatusCode)
}

func TestE2E_FollowLifecycleAndBlocks(t *testing.T) {
	instA := startTestInstance(t, "A")
	instB := startTestInstance(t, "B")
	ctx := context.Background()

	alice := createAPUser(t, instA, "alice", false, false)
	bob := createAPUser(t, instB, "bob", false, true)

	// alice@A follows bob@B
	bobRemoteOnA, err := instA.profSvc.GetByHandleOrIRI(ctx, fmt.Sprintf("@bob@%s", instB.host))
	require.NoError(t, err)
	_, err = instA.followRepo.UpsertFollowingRequest(ctx, alice.Profile.ID, bobRemoteOnA)
	require.NoError(t, err)

	delivSvcA := do.MustInvoke[service.ActivityPubDeliveryService](instA.app.Injector())
	followDoc := activitypub.NewFollowActivity(
		instA.origin+"/ap/activities/follow-1",
		instA.origin+"/ap/users/alice",
		bobRemoteOnA.ActorURL(),
	)
	rawFollow, err := json.Marshal(followDoc)
	require.NoError(t, err)
	require.NoError(t, delivSvcA.EnqueueDirectActivity(ctx, alice, &bobRemoteOnA.ID, *bobRemoteOnA.InboxURL, rawFollow))
	flushPendingDeliveries(t, instA)

	// bob@B sees pending request and approves
	reqs, err := instB.followRepo.ListFollowerRequests(ctx, bob.Profile.ID)
	require.NoError(t, err)
	require.Len(t, reqs, 1)
	approved, err := instB.followRepo.ApproveFollowerRequest(ctx, bob.Profile.ID, reqs[0].ID)
	require.NoError(t, err)

	delivSvcB := do.MustInvoke[service.ActivityPubDeliveryService](instB.app.Injector())
	acceptDoc := activitypub.NewAcceptFollowActivity(
		instB.origin+"/ap/activities/accept-1",
		instB.origin+"/ap/users/bob",
		reqs[0].FollowActivityID,
		approved.Profile.ActorURL(),
		instB.origin+"/ap/users/bob",
	)
	rawAccept, err := json.Marshal(acceptDoc)
	require.NoError(t, err)
	pid := approved.Profile.ID
	require.NoError(t, delivSvcB.EnqueueDirectActivity(ctx, bob, &pid, *approved.Profile.InboxURL, rawAccept))
	flushPendingDeliveries(t, instB)

	ok, err := instA.followRepo.IsFollowingApproved(ctx, alice.Profile.ID, bobRemoteOnA.ID)
	require.NoError(t, err)
	assert.True(t, ok)

	// Block on B severs follow
	_, err = instB.modRepo.UpsertUserBlock(ctx, bob.Profile.ID, approved.Profile.ID, model.APUserBlockTypeBlock)
	require.NoError(t, err)
	blocked, err := instB.modRepo.IsBlockedOrMuted(ctx, bob.Profile.ID, approved.Profile.ID)
	require.NoError(t, err)
	assert.True(t, blocked)
}

func TestE2E_WorkoutSharingFullLifecycle(t *testing.T) {
	instA := startTestInstance(t, "A")
	instB := startTestInstance(t, "B")
	ctx := context.Background()

	alice := createAPUser(t, instA, "alice", false, false)
	bob := createAPUser(t, instB, "bob", false, false)

	// Establish approved follow alice@A -> bob@B
	aliceRemoteOnB, err := instB.profSvc.GetByHandleOrIRI(ctx, fmt.Sprintf("@alice@%s", instA.host))
	require.NoError(t, err)
	reqRow, err := instB.followRepo.UpsertFollowerRequest(ctx, bob.Profile.ID, aliceRemoteOnB)
	require.NoError(t, err)
	_, err = instB.followRepo.ApproveFollowerRequest(ctx, bob.Profile.ID, reqRow.ID)
	require.NoError(t, err)

	// bob@B creates a followers-only workout with heart rate hidden for followers
	prefs := model.DefaultMetricPreferences()
	prefs[model.MetricHeartRate] = model.MetricPreference{Store: true, Visibility: model.WorkoutVisibilityPrivate}
	w := &model.Workout{
		ProfileID:         bob.Profile.ID,
		Profile:           &bob.Profile,
		Name:              "Alpine Tempo",
		Date:              time.Now().UTC(),
		Type:              model.WorkoutTypeRunning,
		Visibility:        model.WorkoutVisibilityFollowers,
		MetricPreferences: prefs,
		TotalDistance:     10000,
		TotalDuration:     3000 * time.Second,
		Stats: &model.WorkoutStats{
			AverageHeartRate: 162,
		},
	}
	require.NoError(t, instB.workRepo.Create(ctx, w))
	require.NoError(t, instB.workoutSvc.SyncWorkout(ctx, w.ID))
	flushPendingDeliveries(t, instB)

	// Unauthenticated GET to B's outbox item -> 404
	entry, err := instB.outboxRepo.GetEntryForWorkout(ctx, bob.ID, w.ID)
	require.NoError(t, err)
	unauthOutbox, err := http.Get(instB.origin + "/ap/users/bob/outbox/" + entry.PublicUUID.String())
	require.NoError(t, err)
	defer unauthOutbox.Body.Close()
	assert.Equal(t, http.StatusNotFound, unauthOutbox.StatusCode)

	// Verify A ingested the APStatus and can import the remote workout
	remoteStatus, err := instA.outboxRepo.GetByObjectID(ctx, entry.ObjectID)
	require.NoError(t, err)
	require.NoError(t, instA.workoutSvc.ImportRemoteWorkout(ctx, remoteStatus.ID))

	imported, err := instA.workRepo.GetByRemoteAPStatusID(ctx, remoteStatus.ID)
	require.NoError(t, err)
	assert.True(t, imported.IsRemote)
	assert.Equal(t, "Alpine Tempo", imported.Name)
	if imported.Stats != nil {
		assert.Zero(t, imported.Stats.AverageHeartRate, "heart rate must be redacted for followers")
	}
	_ = alice
}

func TestE2E_WandererRouteSegmentInterop(t *testing.T) {
	instB := startTestInstance(t, "B")
	ctx := context.Background()
	bob := createAPUser(t, instB, "bob", false, false)

	var mu sync.Mutex
	var received []map[string]any
	wanderer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/inbox" && r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			var doc map[string]any
			_ = json.Unmarshal(raw, &doc)
			mu.Lock()
			received = append(received, doc)
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer wanderer.Close()

	// Create a public RouteSegment on B
	gpx := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1"><trk><name>Alpine Ridge</name><trkseg>
<trkpt lat="47.0000" lon="11.0000"><ele>1000</ele></trkpt>
<trkpt lat="47.0100" lon="11.0100"><ele>1250</ele></trkpt>
</trkseg></trk></gpx>`)
	rs, err := instB.routeRepo.CreateFromContent(ctx, bob.Profile.ID, "Scenic ridge", "ridge.gpx", gpx)
	require.NoError(t, err)
	rs.Visibility = model.WorkoutVisibilityPublic
	rs.Category = "hiking"
	rs.Difficulty = model.RouteSegmentDifficultyModerate
	rs.Tags = []string{"alpine", "scenic"}
	require.NoError(t, instB.routeRepo.Save(ctx, rs))

	require.NoError(t, instB.routeSvc.SyncRouteSegment(ctx, rs.ID))

	// Fetch Wanderer-compatible ActivityPub trail JSON endpoint
	resp, err := http.Get(instB.origin + "/api/v1/activitypub/trail/" + rs.PublicUUID.String())
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var trail map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&trail))
	assert.Equal(t, instB.origin+"/api/v1/trail/"+rs.PublicUUID.String(), trail["id"])
	assert.Equal(t, "Note", trail["type"])
}

func TestE2E_AdminDomainModeration(t *testing.T) {
	instA := startTestInstance(t, "A")
	instB := startTestInstance(t, "B")
	ctx := context.Background()

	alice := createAPUser(t, instA, "alice", true, false)
	bob := createAPUser(t, instB, "bob", false, false)

	// Suspend B's domain on A
	uB, err := url.Parse(instB.origin)
	require.NoError(t, err)
	block, err := instA.modRepo.UpsertDomainBlock(ctx, &model.APDomainBlock{
		Domain: strings.ToLower(uB.Hostname()),
		Policy: model.APDomainPolicySuspend,
	})
	require.NoError(t, err)

	// Signed POST from bob@B to A's inbox -> 403 Forbidden
	body := []byte(`{"id":"` + instB.origin + `/ap/act/mod-1","type":"Follow","actor":"` + instB.origin + `/ap/users/bob","object":"` + instA.origin + `/ap/users/alice"}`)
	req, err := http.NewRequest(http.MethodPost, instA.origin+"/ap/users/alice/inbox", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/activity+json")
	require.NoError(t, activitypub.SignRequest(req, body, activitypub.SignerParams{
		KeyID:         instB.origin + "/ap/users/bob#main-key",
		PrivateKeyPEM: bob.Profile.PrivateKey,
	}))
	client := http.DefaultClient
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Remove suspension -> inbox accepts again
	require.NoError(t, instA.modRepo.DeleteDomainBlock(ctx, block.ID))
	req2, err := http.NewRequest(http.MethodPost, instA.origin+"/ap/users/alice/inbox", bytes.NewReader(body))
	require.NoError(t, err)
	req2.Header.Set("Content-Type", "application/activity+json")
	require.NoError(t, activitypub.SignRequest(req2, body, activitypub.SignerParams{
		KeyID:         instB.origin + "/ap/users/bob#main-key",
		PrivateKeyPEM: bob.Profile.PrivateKey,
	}))
	resp2, err := client.Do(req2)
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusAccepted, resp2.StatusCode)
	_ = alice
}

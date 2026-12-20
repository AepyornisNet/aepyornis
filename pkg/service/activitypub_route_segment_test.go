package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityPubRouteSegmentService_InboundWandererLifecycle(t *testing.T) {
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

	injector := do.New(repository.Package, Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	profileRepo := do.MustInvoke[repository.Profile](injector)
	rsRepo := do.MustInvoke[repository.RouteSegment](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	inboxSvc := do.MustInvoke[ActivityPubInboxService](injector)
	apRouteSvc := do.MustInvoke[ActivityPubRouteSegmentService](injector)
	ctx := context.Background()

	sampleGPX := `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="Wanderer"><trk><name>Innsbruck Ridge</name><trkseg>
<trkpt lat="47.268" lon="11.393"><ele>600</ele></trkpt>
<trkpt lat="47.278" lon="11.403"><ele>950</ele></trkpt>
</trkseg></trk></gpx>`
	samplePNG := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/trail.gpx":
			w.Header().Set("Content-Type", activitypub.WandererGPXMimeType)
			_, _ = w.Write([]byte(sampleGPX))
		case "/preview.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(samplePNG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	dom := "127.0.0.1"
	remoteActorIRI := ts.URL + "/api/v1/activitypub/user/flomp"
	remoteProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "flomp", Domain: &dom, URL: &remoteActorIRI,
	})
	require.NoError(t, err)

	trailIRI := ts.URL + "/api/v1/trail/wanderer-1"
	createAct, err := json.Marshal(map[string]any{
		"id":    ts.URL + "/act/trail-create-1",
		"type":  "Create",
		"actor": remoteActorIRI,
		"object": map[string]any{
			"id":           trailIRI,
			"type":         "Note",
			"name":         "Innsbruck Ridge",
			"content":      "<p>Classic ridge</p>",
			"attributedTo": remoteActorIRI,
			"url":          ts.URL + "/trails/wanderer-1",
			"to":           []string{activitypub.PublicCollectionIRI},
			"location":     map[string]any{"type": "Place", "name": "Innsbruck", "latitude": 47.27, "longitude": 11.40},
			"attachment": []map[string]any{
				{"type": "Image", "mediaType": "image/png", "url": ts.URL + "/preview.png"},
				{"type": "Document", "mediaType": activitypub.WandererGPXMimeType, "url": ts.URL + "/trail.gpx"},
			},
			"tag": []map[string]any{
				{"type": "Note", "name": "category", "content": "Hiking"},
				{"type": "Note", "name": "difficulty", "content": "difficult"},
				{"type": "Note", "name": "tag", "content": "ridge"},
			},
		},
	})
	require.NoError(t, err)

	st, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, createAct)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, st)

	apSt, err := outboxRepo.GetByObjectID(ctx, trailIRI)
	require.NoError(t, err)

	// Run import worker logic
	require.NoError(t, apRouteSvc.ImportRemoteRouteSegment(ctx, apSt.ID))

	imported, err := rsRepo.GetByRemoteIRI(ctx, trailIRI)
	require.NoError(t, err)
	assert.True(t, imported.IsRemote)
	assert.Equal(t, "Innsbruck Ridge", imported.Name)
	assert.Equal(t, "hiking", imported.Category)
	assert.Equal(t, model.RouteSegmentDifficultyDifficult, imported.Difficulty)
	assert.Equal(t, []string{"ridge"}, imported.Tags)

	// Comment Create
	commentAct, err := json.Marshal(map[string]any{
		"id":    ts.URL + "/act/trail-comment-1",
		"type":  "Create",
		"actor": remoteActorIRI,
		"object": map[string]any{
			"id":           ts.URL + "/notes/comment-1",
			"type":         "Note",
			"attributedTo": remoteActorIRI,
			"inReplyTo":    trailIRI,
			"content":      "Great views!",
		},
	})
	require.NoError(t, err)
	stC, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, commentAct)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stC)
	repCount, err := rsRepo.CountReplies(ctx, imported.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), repCount)

	// Like
	likeAct, err := json.Marshal(map[string]any{
		"id":     ts.URL + "/act/trail-like-1",
		"type":   "Like",
		"actor":  remoteActorIRI,
		"object": trailIRI,
	})
	require.NoError(t, err)
	stL, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, likeAct)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stL)
	likeCount, err := rsRepo.CountLikes(ctx, imported.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), likeCount)

	// Delete
	delAct, err := json.Marshal(map[string]any{
		"id":     ts.URL + "/act/trail-del-1",
		"type":   "Delete",
		"actor":  remoteActorIRI,
		"object": trailIRI,
	})
	require.NoError(t, err)
	stD, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, delAct)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stD)
	_, err = rsRepo.GetByRemoteIRI(ctx, trailIRI)
	require.ErrorIs(t, err, repository.ErrNotFound)
}

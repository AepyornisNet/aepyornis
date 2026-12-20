package service

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	apptranslations "github.com/AepyornisNet/aepyornis/translations"
	"github.com/invopop/ctxi18n"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityPubInboxService_FollowAcceptRejectUndoAndIdempotency(t *testing.T) {
	_ = ctxi18n.LoadWithDefault(apptranslations.FS(), "en")
	locCtx, _ := ctxi18n.WithLocale(context.Background(), "en")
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

	injector := do.New(repository.Package, Package)
	dbpkg.Provide(injector, pool)
	do.ProvideValue(injector, cfg)

	userRepo := do.MustInvoke[repository.User](injector)
	profileRepo := do.MustInvoke[repository.Profile](injector)
	followerRepo := do.MustInvoke[repository.Follower](injector)
	modRepo := do.MustInvoke[repository.APModeration](injector)
	inboxSvc := do.MustInvoke[ActivityPubInboxService](injector)
	ctx := context.Background()

	// Local user with manual follow approval
	manualUser := &model.User{
		UserData: model.UserData{
			ActivityPub:               true,
			Active:                    true,
			ManuallyApprovesFollowers: true,
		},
		UserSecrets: model.UserSecrets{Email: "manual@local.example"},
		Profile:     model.Profile{Username: "manual", DisplayName: "Manual"},
	}
	require.NoError(t, manualUser.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, manualUser))
	manualUser.SetContext(locCtx)

	// Local user with auto-approve
	autoUser := &model.User{
		UserData: model.UserData{
			ActivityPub:               true,
			Active:                    true,
			ManuallyApprovesFollowers: false,
		},
		UserSecrets: model.UserSecrets{Email: "auto@local.example"},
		Profile:     model.Profile{Username: "auto", DisplayName: "Auto"},
	}
	require.NoError(t, autoUser.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, autoUser))

	dom := "remote.example"
	remoteIRI := "https://remote.example/ap/users/bob"
	remoteInbox := remoteIRI + "/inbox"
	remoteProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "bob", Domain: &dom, URL: &remoteIRI, InboxURL: &remoteInbox,
	})
	require.NoError(t, err)

	// 1. Follow manualUser -> creates pending request + idempotent duplicate returns 202
	followManual, err := json.Marshal(map[string]any{
		"id":     "https://remote.example/act/follow-1",
		"type":   "Follow",
		"actor":  remoteIRI,
		"object": "https://local.example/ap/users/manual",
	})
	require.NoError(t, err)
	st, err := inboxSvc.ProcessActivity(ctx, remoteProf, manualUser, followManual)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, st)

	reqs, err := followerRepo.ListFollowerRequests(ctx, manualUser.Profile.ID)
	require.NoError(t, err)
	require.Len(t, reqs, 1)

	// Duplicate activity_id -> 202 without error
	stDup, err := inboxSvc.ProcessActivity(ctx, remoteProf, manualUser, followManual)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stDup)

	// 2. Follow autoUser -> auto-approved
	followAuto, err := json.Marshal(map[string]any{
		"id":     "https://remote.example/act/follow-2",
		"type":   "Follow",
		"actor":  remoteIRI,
		"object": "https://local.example/ap/users/auto",
	})
	require.NoError(t, err)
	stAuto, err := inboxSvc.ProcessActivity(ctx, remoteProf, autoUser, followAuto)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stAuto)

	approved, err := followerRepo.IsFollowingApproved(ctx, remoteProf.ID, autoUser.Profile.ID)
	require.NoError(t, err)
	assert.True(t, approved)

	// 3. Spoofed Accept claiming to accept follow of a different actor -> 403
	spoofedAccept, err := json.Marshal(map[string]any{
		"id":    "https://remote.example/act/spoof-accept",
		"type":  "Accept",
		"actor": remoteIRI,
		"object": map[string]any{
			"type":   "Follow",
			"actor":  "https://local.example/ap/users/manual",
			"object": "https://other.example/users/someone-else",
		},
	})
	require.NoError(t, err)
	stSpoof, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, spoofedAccept)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, stSpoof)

	// 4. Unrecognized activity type -> 202 & ignored in ap_inbox_events
	unknownAct, err := json.Marshal(map[string]any{
		"id":     "https://remote.example/act/move-1",
		"type":   "Move",
		"actor":  remoteIRI,
		"object": remoteIRI,
	})
	require.NoError(t, err)
	stUnk, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, unknownAct)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stUnk)

	evts, total, err := modRepo.ListInboxEvents(ctx, model.APInboxEventIgnored, "remote.example", 10, 0)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, evts, 1)

	// 5. Blocked remote actor's Follow is silently dropped (202, no follower row created)
	evilIRI := "https://remote.example/ap/users/evil"
	evilInbox := evilIRI + "/inbox"
	evilProf, err := profileRepo.UpsertRemote(ctx, &model.Profile{
		Username: "evil", Domain: &dom, URL: &evilIRI, InboxURL: &evilInbox,
	})
	require.NoError(t, err)
	_, err = modRepo.UpsertUserBlock(ctx, autoUser.Profile.ID, evilProf.ID, model.APUserBlockTypeBlock)
	require.NoError(t, err)

	followEvil, err := json.Marshal(map[string]any{
		"id":     "https://remote.example/act/follow-evil",
		"type":   "Follow",
		"actor":  evilIRI,
		"object": "https://local.example/ap/users/auto",
	})
	require.NoError(t, err)
	stEvil, err := inboxSvc.ProcessActivity(ctx, evilProf, autoUser, followEvil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stEvil)
	isEvilFollowing, err := followerRepo.IsFollowingActive(ctx, evilProf.ID, autoUser.Profile.ID)
	require.NoError(t, err)
	assert.False(t, isEvilFollowing)

	// 6. Remote reply Create + Update/Delete by non-owner rejected (403)
	workoutRepo := do.MustInvoke[repository.Workout](injector)
	outboxRepo := do.MustInvoke[repository.APOutbox](injector)
	replyRepo := do.MustInvoke[repository.WorkoutReply](injector)
	w := &model.Workout{
		ProfileID:  manualUser.Profile.ID,
		Date:       manualUser.CreatedAt,
		Name:       "Test Workout",
		Type:       model.WorkoutTypeRunning,
		Visibility: model.WorkoutVisibilityPublic,
	}
	require.NoError(t, workoutRepo.Create(ctx, w))
	_, err = outboxRepo.EnsureLocalWorkoutStatus(ctx, w.ID, manualUser.Profile.ID)
	require.NoError(t, err)
	parentSt, err := outboxRepo.GetEntryForWorkout(ctx, manualUser.ID, w.ID)
	require.NoError(t, err)

	replyObjID := "https://remote.example/notes/reply-1"
	createReply, err := json.Marshal(map[string]any{
		"id":    "https://remote.example/act/reply-1",
		"type":  "Create",
		"actor": remoteIRI,
		"object": map[string]any{
			"id":           replyObjID,
			"type":         "Note",
			"attributedTo": remoteIRI,
			"inReplyTo":    parentSt.ObjectID,
			"content":      "Nice run!",
		},
	})
	require.NoError(t, err)
	stRep, err := inboxSvc.ProcessActivity(ctx, remoteProf, nil, createReply)
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, stRep)

	countRep, err := replyRepo.CountByWorkoutID(ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), countRep)

	// Non-owner Update(Note) -> 403
	spoofUpdate, err := json.Marshal(map[string]any{
		"id":    "https://remote.example/act/spoof-upd-1",
		"type":  "Update",
		"actor": evilIRI,
		"object": map[string]any{
			"id":      replyObjID,
			"type":    "Note",
			"content": "Hacked!",
		},
	})
	require.NoError(t, err)
	stUpd, err := inboxSvc.ProcessActivity(ctx, evilProf, nil, spoofUpdate)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, stUpd)

	// Non-owner Delete -> 403
	spoofDel, err := json.Marshal(map[string]any{
		"id":     "https://remote.example/act/spoof-del-1",
		"type":   "Delete",
		"actor":  evilIRI,
		"object": replyObjID,
	})
	require.NoError(t, err)
	stDel, err := inboxSvc.ProcessActivity(ctx, evilProf, nil, spoofDel)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, stDel)
}

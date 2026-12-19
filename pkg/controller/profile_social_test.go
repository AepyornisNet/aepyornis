package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/AepyornisNet/aepyornis/pkg/validator"
	"github.com/AepyornisNet/aepyornis/pkg/version"
	"github.com/fsouza/slognil"
	"github.com/labstack/echo/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vgarvardt/gue/v6"
)

func TestProfileController_SocialLifecycle(t *testing.T) {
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
	profileRepo := do.MustInvoke[repository.Profile](injector)
	followerRepo := do.MustInvoke[repository.Follower](injector)
	modRepo := do.MustInvoke[repository.APModeration](injector)
	ctx := context.Background()

	owner := &model.User{
		UserData:    model.UserData{ActivityPub: true, Active: true, ManuallyApprovesFollowers: true},
		UserSecrets: model.UserSecrets{Email: "owner@local.example"},
		Profile:     model.Profile{Username: "owner", DisplayName: "Owner"},
	}
	require.NoError(t, owner.SetPassword("password123"))
	require.NoError(t, userRepo.Create(ctx, owner))

	dom := "remote.example"
	r1URL := "https://remote.example/users/r1"
	r1, err := profileRepo.UpsertRemote(ctx, &model.Profile{Username: "r1", Domain: &dom, URL: &r1URL})
	require.NoError(t, err)
	r2URL := "https://remote.example/users/r2"
	r2, err := profileRepo.UpsertRemote(ctx, &model.Profile{Username: "r2", Domain: &dom, URL: &r2URL})
	require.NoError(t, err)

	req1, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, r1)
	require.NoError(t, err)
	req2, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, r2)
	require.NoError(t, err)

	pc := NewProfileController(injector)
	e := echo.New()
	e.Validator = validator.New()

	newCtx := func(method, target, body string) (*echo.Context, *httptest.ResponseRecorder) {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		if body != "" {
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		}
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.Set("user_info", owner)
		return c, rec
	}

	// Accept req1
	c1, rec1 := newCtx(http.MethodPost, "/api/v2/profile/follow-requests/"+strconv.FormatUint(req1.ID, 10)+"/accept", "")
	c1.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(req1.ID, 10)}})
	require.NoError(t, pc.AcceptFollowRequest(c1))
	assert.Equal(t, http.StatusOK, rec1.Code)

	// Reject req2
	c2, rec2 := newCtx(http.MethodPost, "/api/v2/profile/follow-requests/"+strconv.FormatUint(req2.ID, 10)+"/reject", "")
	c2.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(req2.ID, 10)}})
	require.NoError(t, pc.RejectFollowRequest(c2))
	assert.Equal(t, http.StatusOK, rec2.Code)

	// List followers -> 1 approved (r1)
	cList, recList := newCtx(http.MethodGet, "/api/v2/profile/followers", "")
	require.NoError(t, pc.ListFollowers(cList))
	assert.Equal(t, http.StatusOK, recList.Code)
	var listResp struct {
		Results []json.RawMessage `json:"results"`
	}
	require.NoError(t, json.Unmarshal(recList.Body.Bytes(), &listResp))
	assert.Len(t, listResp.Results, 1)

	// Remove follower r1
	cRem, recRem := newCtx(http.MethodDelete, "/api/v2/profile/followers/"+strconv.FormatUint(req1.ID, 10), "")
	cRem.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(req1.ID, 10)}})
	require.NoError(t, pc.RemoveFollower(cRem))
	assert.Equal(t, http.StatusNoContent, recRem.Code)

	// Re-approve r1 and also make owner follow r1, then Block r1 -> removes mutual follow rows
	req1b, err := followerRepo.UpsertFollowerRequest(ctx, owner.Profile.ID, r1)
	require.NoError(t, err)
	_, err = followerRepo.ApproveFollowerRequest(ctx, owner.Profile.ID, req1b.ID)
	require.NoError(t, err)
	_, err = followerRepo.UpsertFollowingRequest(ctx, owner.Profile.ID, r1)
	require.NoError(t, err)

	cBlk, recBlk := newCtx(http.MethodPost, "/api/v2/profile/blocks", fmt.Sprintf(`{"profile_id":%d,"block_type":"block"}`, r1.ID))
	require.NoError(t, pc.CreateBlock(cBlk))
	assert.Equal(t, http.StatusCreated, recBlk.Code)

	ok1, err := followerRepo.IsFollowingActive(ctx, r1.ID, owner.Profile.ID)
	require.NoError(t, err)
	assert.False(t, ok1)
	ok2, err := followerRepo.IsFollowingActive(ctx, owner.Profile.ID, r1.ID)
	require.NoError(t, err)
	assert.False(t, ok2)

	blocked, err := modRepo.IsBlockedOrMuted(ctx, owner.Profile.ID, r1.ID)
	require.NoError(t, err)
	assert.True(t, blocked)

	// DeleteBlock returns 200 JSON message
	blocks, err := modRepo.ListUserBlocks(ctx, owner.Profile.ID, "")
	require.NoError(t, err)
	require.NotEmpty(t, blocks)
	cDelBlk, recDelBlk := newCtx(http.MethodDelete, "/api/v2/profile/blocks/"+strconv.FormatUint(blocks[0].ID, 10), "")
	cDelBlk.SetPathValues(echo.PathValues{{Name: "id", Value: strconv.FormatUint(blocks[0].ID, 10)}})
	require.NoError(t, pc.DeleteBlock(cDelBlk))
	assert.Equal(t, http.StatusOK, recDelBlk.Code)

	// UpdateActivityPubSettings updates bio and manually_approves_followers
	cAP, recAP := newCtx(http.MethodPut, "/api/v2/profile/activity-pub", `{"activity_pub":true,"manually_approves_followers":false,"bio":"Trail runner"}`)
	require.NoError(t, pc.UpdateActivityPubSettings(cAP))
	assert.Equal(t, http.StatusOK, recAP.Code)
	assert.Contains(t, recAP.Body.String(), "Trail runner")

	// EnableActivityPub returns 403 when instance AP is disabled
	disabled := false
	cfg.UserConfig.ActivityPubEnabled = &disabled
	cfg.EnvConfig.ActivityPubActive = false
	cDis, recDis := newCtx(http.MethodPost, "/api/v2/profile/enable-activity-pub", "")
	require.NoError(t, pc.EnableActivityPub(cDis))
	assert.Equal(t, http.StatusForbidden, recDis.Code)
}

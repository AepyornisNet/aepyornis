package service

import (
	"context"
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityPubRequestService_HTTPClientIsSSRFSafe(t *testing.T) {
	injector := do.New(Package)

	svc, err := NewActivityPubRequestService(injector)
	require.NoError(t, err)

	client := svc.HTTPClient()
	require.NotNil(t, client)
	assert.Greater(t, client.Timeout, int64(0))

	resp, err := client.Get("http://127.0.0.1:1/inbox")
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	require.Error(t, err)
	assert.ErrorIs(t, err, activitypub.ErrPrivateIPBlocked)

	err = svc.SendSignedActivity(context.Background(), "https://example.com/u/a#main-key", "invalid", "http://127.0.0.1:1/inbox", []byte("{}"))
	require.Error(t, err)
}

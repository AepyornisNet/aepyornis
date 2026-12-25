package activitypub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPClient_SSRFBlocking(t *testing.T) {
	ctx := context.Background()
	client := NewHTTPClient(false, "TestAgent/1.0")

	blockedURLs := []string{
		"http://127.0.0.1:8080/actor",
		"http://[::1]:8080/actor",
		"http://[::ffff:127.0.0.1]:8080/actor",
		"http://10.0.0.1/actor",
		"http://100.64.0.1/actor",
		"http://169.254.169.254/latest/meta-data/",
		"http://198.18.0.1/actor",
	}
	for _, u := range blockedURLs {
		_, _, _, err := client.GetJSON(ctx, u, "", DefaultMaxJSONBytes, nil)
		require.Error(t, err, "expected SSRF block for %s", u)
		assert.ErrorIs(t, err, ErrPrivateIPBlocked)
	}

	// Redirects to loopback must also be rejected when allowPrivateIPs == false.
	// Note: using 127.0.0.1 test server won't even be dialed when allowPrivateIPs == false,
	// so verify validateTargetURL directly as well as allowed mode on httptest.NewServer.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		case "/ok":
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/big":
			_, _ = w.Write([]byte("0123456789abcdef"))
		}
	}))
	defer ts.Close()

	// Blocked on loopback when allowPrivateIPs == false
	_, blockedStatus, _, err := client.GetJSON(ctx, ts.URL+"/ok", "", DefaultMaxJSONBytes, nil)
	assert.Zero(t, blockedStatus)
	require.ErrorIs(t, err, ErrPrivateIPBlocked)

	// Allowed when allowPrivateIPs == true
	allowClient := NewHTTPClient(true, "TestAgent/1.0")
	body, status, _, err := allowClient.GetJSON(ctx, ts.URL+"/redirect", "", DefaultMaxJSONBytes, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"ok":true}`, string(body))

	// Body limit rejection
	_, bigStatus, _, err := allowClient.GetJSON(ctx, ts.URL+"/big", "", 8, nil)
	assert.Equal(t, http.StatusOK, bigStatus)
	require.ErrorIs(t, err, ErrBodyTooLarge)
}

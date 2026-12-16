package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/model/dto"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func defaultAPIUser(t *testing.T, a *App) *model.User {
	t.Helper()
	u := defaultUser(t, a)
	u.APIKey = "my-api-key"
	u.APIActive = true
	require.NoError(t, do.MustInvoke[repository.User](a.injector).Save(context.Background(), u))

	return u
}

func validateAPIUser(t *testing.T, u *model.User, b []byte) {
	t.Helper()

	assert.NotContains(t, string(b), "\"password\"")
	if u.Password != "" {
		assert.NotContains(t, string(b), u.Password)
	}

	var resp dto.Response[dto.UserProfileResponse]

	err := json.Unmarshal(b, &resp)
	require.NoError(t, err)

	assert.Equal(t, u.Profile.Username, resp.Results.Username)
	assert.Empty(t, resp.Results.Profile.APIKey)
}

func TestAPI_WhoAmI_V2(t *testing.T) { //nolint:funlen
	a := configuredApp(t)
	e := a.echo
	ts := httptest.NewServer(e)
	url := ts.URL + "/api/v2/whoami"
	u := defaultAPIUser(t, a)

	t.Run("with valid authorization header", func(t *testing.T) {
		client := &http.Client{}

		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)

		req.Header.Set("Authorization", "Bearer my-api-key")

		res, err := client.Do(req)
		require.NoError(t, err)

		if res != nil {
			defer res.Body.Close()
		}

		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Contains(t, string(b), u.Profile.Username)

		validateAPIUser(t, u, b)
	})

	t.Run("with invalid authorization header", func(t *testing.T) {
		client := &http.Client{}

		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)

		req.Header.Set("Authorization", "Bearer wrong-api-key")

		res, err := client.Do(req)
		require.NoError(t, err)

		if res != nil {
			defer res.Body.Close()
		}

		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
		assert.Contains(t, string(b), "Unauthorized")
	})

	t.Run("with valid query parameter", func(t *testing.T) {
		client := &http.Client{}

		req, err := http.NewRequest(http.MethodGet, url+"?api-key=my-api-key", nil)
		require.NoError(t, err)

		res, err := client.Do(req)
		require.NoError(t, err)

		if res != nil {
			defer res.Body.Close()
		}

		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusOK, res.StatusCode)
		assert.Contains(t, string(b), u.Profile.Username)

		validateAPIUser(t, u, b)
	})

	t.Run("with invalid query parameter", func(t *testing.T) {
		client := &http.Client{}

		req, err := http.NewRequest(http.MethodGet, url+"?api-key=wrong-api-key", nil)
		require.NoError(t, err)

		res, err := client.Do(req)
		require.NoError(t, err)

		if res != nil {
			defer res.Body.Close()
		}

		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
		assert.Contains(t, string(b), "Unauthorized")
	})

	t.Run("with stale jwt cookie", func(t *testing.T) {
		client := &http.Client{}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"name": "deleted-or-renamed-user",
			"exp":  time.Now().Add(time.Hour).Unix(),
		})

		tokenString, err := token.SignedString(a.Config.JWTSecret())
		require.NoError(t, err)

		req, err := http.NewRequest(http.MethodGet, url, nil)
		require.NoError(t, err)
		req.AddCookie(&http.Cookie{
			Name:     "token",
			Value:    tokenString,
			HttpOnly: true,
			Secure:   true,
			SameSite: http.SameSiteLaxMode,
		})

		res, err := client.Do(req)
		require.NoError(t, err)

		if res != nil {
			defer res.Body.Close()
		}

		b, err := io.ReadAll(res.Body)
		require.NoError(t, err)

		assert.Equal(t, http.StatusUnauthorized, res.StatusCode)
		assert.Contains(t, string(b), dto.ErrNotAuthorized.Error())
	})
}

package app

import (
	"context"
	"testing"

	dbpkg "github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
	"github.com/stretchr/testify/require"
)

func configuredApp(t *testing.T) *App {
	t.Helper()
	dsn := dbpkg.TestPoolURL(t)

	t.Setenv("WT_DATABASE_DRIVER", "postgres")
	t.Setenv("WT_DSN", dsn)

	a := defaultApp(t)

	t.Run("should self-configure", func(t *testing.T) {
		require.NoError(t, a.Configure())
	})

	return a
}

func defaultUser(t *testing.T, a *App) *model.User {
	t.Helper()

	u := &model.User{
		UserData: model.UserData{
			Active: true,
		},
		UserSecrets: model.UserSecrets{
			Email:    "my-username@example.com",
			Password: "my-password",
		},
		Profile: model.Profile{Username: "my-username", DisplayName: "my-name"},
	}

	require.NoError(t, do.MustInvoke[repository.User](a.injector).Create(context.Background(), u))

	return u
}

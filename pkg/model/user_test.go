package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() { //nolint:gochecknoinits
	goOffline()
}

func defaultUser() *User {
	return &User{
		UserSecrets: UserSecrets{
			Email:    "my-email@example.com",
			Password: "my-password",
		},
		Profile: Profile{
			Username:    "my-username",
			DisplayName: "my-name",
		},
	}
}

func dummyMapData() *WorkoutGeoMeta {
	return &WorkoutGeoMeta{}
}

func TestUser_IsValid(t *testing.T) {
	u := defaultUser()
	u.Active = true

	require.NoError(t, u.IsValid())
	assert.True(t, u.IsActive())
}

func TestUser_PasswordIsValid(t *testing.T) {
	pwd := "my-password"
	u := defaultUser()
	u.Active = true
	u.Password = ""

	require.NoError(t, u.IsValid())
	assert.Empty(t, u.Salt)
	assert.Empty(t, u.Password)
	assert.False(t, u.ValidLogin(pwd))

	require.NoError(t, u.SetPassword(pwd))

	require.NoError(t, u.IsValid())
	assert.NotEmpty(t, u.Salt)
	assert.NotEmpty(t, u.Password)
	require.NotEqual(t, u.Password, pwd)

	assert.True(t, u.ValidLogin(pwd))
	assert.False(t, u.ValidLogin(pwd+pwd))
}

func TestUser_IsNotActive(t *testing.T) {
	u := User{
		UserData: UserData{
			Active: false,
		},
		UserSecrets: UserSecrets{
			Email:    "my-email@example.com",
			Password: "my-password",
		},
		Profile: Profile{Username: "my-username", DisplayName: "my-name"},
	}

	require.NoError(t, u.IsValid())
	assert.False(t, u.IsActive())
}

func TestUser_EmailAddressIsValid(t *testing.T) {
	u := User{
		UserSecrets: UserSecrets{
			Email:    "my-username@localhost",
			Password: "my-password",
		},
		Profile: Profile{Username: "my-username", DisplayName: "my-name"},
	}

	require.NoError(t, u.IsValid())
	assert.False(t, u.IsActive())
}

func TestUser_EmailIsNotValid(t *testing.T) {
	u := User{
		UserSecrets: UserSecrets{
			Email:    "not-an-email",
			Password: "my-password",
		},
		Profile: Profile{Username: "my-username", DisplayName: "my-name"},
	}

	require.ErrorIs(t, u.IsValid(), ErrEmailInvalid)
	assert.False(t, u.IsActive())
}

func TestUser_PasswordNotSet(t *testing.T) {
	u := User{
		UserData: UserData{
			Active: true,
		},
		UserSecrets: UserSecrets{
			Email:    "my-email@example.com",
			Password: "",
		},
		Profile: Profile{Username: "username", DisplayName: "my-name"},
	}

	require.NoError(t, u.IsValid())
	assert.True(t, u.IsActive())
	assert.False(t, u.ValidLogin(""))
	assert.False(t, u.ValidLogin("anything"))
}

func TestUser_FederatedNoEmailNoPassword(t *testing.T) {
	u := User{
		UserData: UserData{
			Active: true,
		},
		Profile: Profile{Username: "feduser", DisplayName: "Fed User"},
	}

	require.NoError(t, u.IsValid())
	assert.True(t, u.IsActive())
	assert.False(t, u.ValidLogin("anything"))
}

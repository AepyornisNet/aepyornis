package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsValidOAuthRedirectURI(t *testing.T) {
	assert.True(t, isValidOAuthRedirectURI("aepyornis://callback"))
	assert.True(t, isValidOAuthRedirectURI("com.example.aepyornis:/oauth2redirect"))
	assert.True(t, isValidOAuthRedirectURI("https://app.example.com/callback"))
	assert.True(t, isValidOAuthRedirectURI("http://localhost:8080/callback"))
	assert.True(t, isValidOAuthRedirectURI("http://127.0.0.1:4200/callback"))

	assert.False(t, isValidOAuthRedirectURI(""))
	assert.False(t, isValidOAuthRedirectURI("http://example.com/callback"))
	assert.False(t, isValidOAuthRedirectURI("javascript:alert(1)"))
	assert.False(t, isValidOAuthRedirectURI("data:text/html,hi"))
	assert.False(t, isValidOAuthRedirectURI("https://app.example.com/*"))
}

func TestIsValidOAuthClientURI(t *testing.T) {
	assert.True(t, isValidOAuthClientURI("https://client.example.com"))
	assert.True(t, isValidOAuthClientURI("http://localhost:3000"))
	assert.False(t, isValidOAuthClientURI("javascript:alert(1)"))
	assert.False(t, isValidOAuthClientURI("http://client.example.com"))
	assert.False(t, isValidOAuthClientURI("data:text/html,test"))
}

func TestNormalizeOAuthScopes(t *testing.T) {
	s, err := normalizeOAuthScopes("", "read")
	require.NoError(t, err)
	assert.Equal(t, "read", s)

	s, err = normalizeOAuthScopes("read write read", "read write")
	require.NoError(t, err)
	assert.Equal(t, "read write", s)

	_, err = normalizeOAuthScopes("write", "read")
	require.Error(t, err)

	_, err = normalizeOAuthScopes("admin", "read write")
	require.Error(t, err)
}

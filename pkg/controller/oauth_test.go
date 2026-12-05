package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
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

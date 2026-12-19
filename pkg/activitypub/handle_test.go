package activitypub

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseActorHandle(t *testing.T) {
	cases := []struct {
		input    string
		username string
		domain   string
	}{
		{"@alice@example.com", "alice", "example.com"},
		{"alice@example.com", "alice", "example.com"},
		{"acct:alice@Example.COM", "alice", "example.com"},
		{"alice", "alice", ""},
		{"https://example.com/ap/users/alice", "alice", "example.com"},
		{"https://example.com/users/alice", "alice", "example.com"},
		{"https://example.com/@alice", "alice", "example.com"},
		{"https://wanderer.example/api/v1/activitypub/user/alice", "alice", "wanderer.example"},
	}

	for _, tc := range cases {
		u, d, err := ParseActorHandle(tc.input)
		require.NoError(t, err, tc.input)
		assert.Equal(t, tc.username, u, tc.input)
		assert.Equal(t, tc.domain, d, tc.input)
	}

	for _, bad := range []string{"", "a@b@c", "https://example.com/", "alice/bob"} {
		_, _, err := ParseActorHandle(bad)
		require.Error(t, err, bad)
	}
}

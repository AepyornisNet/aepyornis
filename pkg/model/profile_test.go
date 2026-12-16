package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProfile_NormalizeAndIsLocal(t *testing.T) {
	domain := "  Remote.Example  "
	local := &Profile{Username: "alice", DisplayName: "Alice Doe"}
	local.Normalize()
	assert.Equal(t, "alice", local.Username)
	assert.True(t, local.IsLocal())

	remote := &Profile{Username: "bob", Domain: &domain}
	remote.Normalize()
	assert.False(t, remote.IsLocal())
}

func TestProfile_ValidateAndMergeRemote(t *testing.T) {
	empty := &Profile{Username: "bob"}
	require.Error(t, empty.ValidateRemoteUpsert())

	actorURL := "https://remote.example/ap/users/bob"
	inbox := actorURL + "/inbox"
	incoming := &Profile{
		Username: "bob",
		URL:      &actorURL,
		InboxURL: &inbox,
	}
	require.NoError(t, incoming.ValidateRemoteUpsert())
	incoming.EnsureRemoteDisplayName()
	assert.Equal(t, "bob", incoming.DisplayName)

	existing := &Profile{
		Username:    "bob",
		DisplayName: "Bob Old",
		URL:         &actorURL,
	}
	existing.MergeRemote(incoming)
	assert.Equal(t, "bob", existing.DisplayName)
	require.NotNil(t, existing.InboxURL)
	assert.Equal(t, inbox, *existing.InboxURL)
}

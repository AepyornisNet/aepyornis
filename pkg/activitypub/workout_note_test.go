package activitypub

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildWorkoutNote_MetricRedactionAndContext(t *testing.T) {
	cfg := OriginConfig{Host: "aepy.example", FallbackScheme: "https"}
	user := &model.User{
		Profile: model.Profile{Username: "alice", DisplayName: "Alice"},
	}

	w := &model.Workout{
		Model:         model.Model{ID: 42},
		Date:          time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC),
		Name:          "Morning Trail",
		Type:          model.WorkoutTypeRunning,
		Visibility:    model.WorkoutVisibilityPublic,
		TotalDistance: 10000,
		TotalDuration: 45 * time.Minute,
		MetricPreferences: model.MetricPreferences{
			model.MetricHeartRate: {Store: true, Visibility: model.WorkoutVisibilityPrivate},
			model.MetricPower:     {Store: true, Visibility: model.WorkoutVisibilityPrivate},
			model.MetricElevation: {Store: true, Visibility: model.WorkoutVisibilityFollowers},
			model.MetricSpeed:     {Store: true, Visibility: model.WorkoutVisibilityPublic},
		},
		Stats: &model.WorkoutStats{
			AverageSpeed:     3.7,
			MaxSpeed:         4.8,
			AverageHeartRate: 155,
			MaxHeartRate:     178,
			AveragePower:     240,
			MaxPower:         360,
			TotalUp:          320,
			TotalDown:        310,
			MinElevation:     100,
			MaxElevation:     420,
		},
		Data: &model.WorkoutGeoMeta{
			AddressString: "Innsbruck",
		},
	}

	note := BuildWorkoutNote(cfg, user, w, uuid.New(), model.WorkoutVisibilityPublic, true)
	raw, err := json.Marshal(note)
	require.NoError(t, err)
	rawStr := string(raw)

	assert.Contains(t, rawStr, "https://joinaepyornis.org/ns#")
	assert.NotContains(t, rawStr, ".orh")
	assert.Contains(t, rawStr, `"aepy:averageSpeed"`)

	// Redacted for public audience:
	for _, hidden := range []string{
		"aepy:averageHeartRate",
		"aepy:maxHeartRate",
		"aepy:averagePower",
		"aepy:maxPower",
		"aepy:totalUp",
		"aepy:totalDown",
		"aepy:minElevation",
		"aepy:maxElevation",
	} {
		assert.NotContains(t, rawStr, hidden)
	}

	// attachment must always be a JSON array [...]
	var parsed struct {
		Attachment json.RawMessage `json:"attachment"`
	}
	require.NoError(t, json.Unmarshal(raw, &parsed))
	assert.True(t, len(parsed.Attachment) > 0 && parsed.Attachment[0] == '[')
}

func TestParseRemoteWorkoutNote(t *testing.T) {
	plainNote := []byte(`{"id":"https://masto.example/users/bob/statuses/1","type":"Note","content":"Hello world"}`)
	_, ok := ParseRemoteWorkoutNote(plainNote)
	assert.False(t, ok, "ordinary Mastodon Note must NOT be treated as a workout")

	fitNote := []byte(`{
		"id":"https://aepy.example/ap/users/alice/outbox/1234",
		"type":"Note",
		"attributedTo":"https://aepy.example/ap/users/alice",
		"name":"Evening Ride",
		"aepy:workoutType":"cycling",
		"attachment":[{"type":"Document","mediaType":"application/vnd.ant.fit","url":"https://aepy.example/ap/users/alice/outbox/1234/fit"}]
	}`)
	meta, ok := ParseRemoteWorkoutNote(fitNote)
	require.True(t, ok)
	assert.Equal(t, "Evening Ride", meta.Name)
	assert.Equal(t, "https://aepy.example/ap/users/alice/outbox/1234/fit", meta.FitURL)
}

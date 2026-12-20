package activitypub

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/restayway/gogis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildWandererTrailNote_GoldenJSON(t *testing.T) {
	cfg := OriginConfig{Host: "aepy.example", FallbackScheme: "https"}
	owner := &model.User{
		Profile: model.Profile{Username: "alice", DisplayName: "Alice"},
	}
	segUUID := uuid.MustParse("11111111-2222-3333-4444-555555555555")
	rs := &model.RouteSegment{
		Model:             model.Model{ID: 7, CreatedAt: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)},
		PublicUUID:        segUUID,
		Name:              "Nordkette Ridge",
		Category:          "hiking",
		Subcategory:       "Alpine",
		Difficulty:        model.RouteSegmentDifficultyDifficult,
		Visibility:        model.WorkoutVisibilityPublic,
		Description:       "Steep alpine ridge",
		AddressString:     "Innsbruck",
		Filename:          "nordkette.gpx",
		Content:           []byte(`<gpx version="1.1"></gpx>`),
		Center:            model.MapCenter{Lat: 47.306, Lng: 11.380},
		Points:            gogis.LineString{Points: []gogis.Point{{Lat: 47.306, Lng: 11.380}}},
		TotalDistance:     8450,
		TotalUp:           920,
		TotalDown:         310,
		EstimatedDuration: 185,
		Tags:              []string{"alpine", "ridge"},
	}

	to, cc := AudienceForWorkout(cfg.LocalActorIRI("alice"), rs.Visibility)
	note := BuildWandererTrailNote(cfg, owner, rs, to, cc)
	raw, err := json.Marshal(note)
	require.NoError(t, err)

	var decoded struct {
		ID         string          `json:"id"`
		Type       string          `json:"type"`
		To         []string        `json:"to"`
		CC         []string        `json:"cc"`
		Location   TrailLocation   `json:"location"`
		Attachment json.RawMessage `json:"attachment"`
		Tag        []TrailTag      `json:"tag"`
	}
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, "https://aepy.example/api/v1/trail/11111111-2222-3333-4444-555555555555", decoded.ID)
	assert.Equal(t, "Note", decoded.Type)
	assert.Equal(t, "Place", decoded.Location.Type)
	assert.InDelta(t, 47.306, decoded.Location.Latitude, 0.001)
	assert.Equal(t, []string{PublicCollectionIRI}, decoded.To)
	assert.Equal(t, []string{"https://aepy.example/ap/users/alice/followers"}, decoded.CC)
	assert.True(t, len(decoded.Attachment) > 0 && decoded.Attachment[0] == '[', "attachment MUST be JSON array")

	var atts []Attachment
	require.NoError(t, json.Unmarshal(decoded.Attachment, &atts))
	require.Len(t, atts, 1)
	assert.Equal(t, WandererGPXMimeType, atts[0].MediaType)

	tagMap := make(map[string]string)
	for _, tg := range decoded.Tag {
		if tg.Name != "" && tg.Name != "tag" {
			tagMap[tg.Name] = tg.Content
		}
	}
	assert.Equal(t, "Hiking", tagMap["category"])
	assert.Equal(t, "difficult", tagMap["difficulty"])
	assert.Equal(t, "920.00m", tagMap["elevation_gain"])
	assert.Equal(t, "310.00m", tagMap["elevation_loss"])
	assert.Equal(t, "8450.00m", tagMap["distance"])
	assert.Equal(t, "185.0m", tagMap["duration"])
}

func TestParseWandererTrailNote_RoundTripAndStandardGPX(t *testing.T) {
	wandererExample := []byte(`{
		"@context": "https://www.w3.org/ns/activitystreams",
		"id": "https://wanderer.example/api/v1/trail/abc123",
		"type": "Note",
		"name": "Stubai High Trail",
		"content": "<p>Great alpine trail</p>",
		"attributedTo": "https://wanderer.example/api/v1/activitypub/user/flomp",
		"url": "https://wanderer.example/trails/abc123",
		"published": "2026-06-01T12:00:00Z",
		"startTime": "2026-06-01T12:00:00Z",
		"to": ["https://www.w3.org/ns/activitystreams#Public"],
		"cc": ["https://wanderer.example/api/v1/activitypub/user/flomp/followers"],
		"location": {
			"type": "Place",
			"name": "Neustift",
			"latitude": 47.11,
			"longitude": 11.31
		},
		"attachment": [
			{"type": "Image", "mediaType": "image/jpeg", "url": "https://wanderer.example/api/v1/files/trails/abc123/cover.jpg"},
			{"type": "Document", "mediaType": "application/xml+gpx", "url": "https://wanderer.example/api/v1/files/trails/abc123/trail.gpx"}
		],
		"tag": [
			{"type": "Note", "name": "category", "content": "Hiking"},
			{"type": "Note", "name": "subcategory", "content": "Hut-to-hut"},
			{"type": "Note", "name": "difficulty", "content": "moderate"},
			{"type": "Note", "name": "elevation_gain", "content": "1200m"},
			{"type": "Note", "name": "elevation_loss", "content": "800m"},
			{"type": "Note", "name": "distance", "content": "15400m"},
			{"type": "Note", "name": "duration", "content": "300m"},
			{"type": "Note", "name": "tag", "content": "glacier"}
		]
	}`)

	meta, ok := ParseWandererTrailNote(wandererExample)
	require.True(t, ok)
	assert.Equal(t, "Stubai High Trail", meta.Name)
	assert.Equal(t, "Hiking", meta.Category)
	assert.Equal(t, "Hut-to-hut", meta.Subcategory)
	assert.Equal(t, "moderate", meta.Difficulty)
	assert.InDelta(t, 1200, meta.ElevationGain, 0.01)
	assert.InDelta(t, 800, meta.ElevationLoss, 0.01)
	assert.InDelta(t, 15400, meta.Distance, 0.01)
	assert.InDelta(t, 300, meta.Duration, 0.01)
	assert.Equal(t, []string{"glacier"}, meta.Tags)
	assert.Equal(t, "https://wanderer.example/api/v1/files/trails/abc123/trail.gpx", meta.GPXURL)
	assert.Equal(t, "https://wanderer.example/api/v1/files/trails/abc123/cover.jpg", meta.ImageURL)

	// Also accepts standard application/gpx+xml
	standardGPX := []byte(`{
		"id": "https://other.example/api/v1/trail/xyz",
		"type": "Note",
		"name": "Standard GPX",
		"attachment": [{"type": "Document", "mediaType": "application/gpx+xml", "url": "https://other.example/gpx.gpx"}]
	}`)
	meta2, ok2 := ParseWandererTrailNote(standardGPX)
	require.True(t, ok2)
	assert.Equal(t, "https://other.example/gpx.gpx", meta2.GPXURL)
}

package dto

import (
	"testing"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedactWorkoutDetailResponse(t *testing.T) {
	avgHR := 150.0
	avgSpd := 4.5
	totalUp := 200.0
	prefs := model.MetricPreferences{
		model.MetricHeartRate: {Store: true, Visibility: model.WorkoutVisibilityPrivate},
		model.MetricSpeed:     {Store: true, Visibility: model.WorkoutVisibilityFollowers},
		model.MetricElevation: {Store: true, Visibility: model.WorkoutVisibilityPublic},
	}.Normalize()

	makeDetail := func() WorkoutDetailResponse {
		return WorkoutDetailResponse{
			WorkoutResponse: WorkoutResponse{
				AverageHeartRate:  &avgHR,
				AverageSpeed:      &avgSpd,
				TotalUp:           &totalUp,
				MetricPreferences: prefs,
			},
			Records: &WorkoutRecordsResponse{
				ExtraMetrics: []string{"heart-rate", "hr-zone", "speed", "elevation"},
				Details: &MapDataDetailsResponse{
					Speed:     []float64{4.5},
					Elevation: []float64{100},
					ExtraMetrics: map[string][]any{
						"heart-rate": {150.0},
						"hr-zone":    {2},
						"speed":      {4.5},
					},
					ZoneRanges: map[string][]ZoneRangeResponse{
						"heart-rate": {{Zone: 1}},
					},
				},
			},
		}
	}

	// Owner sees everything
	ownerResp := makeDetail()
	RedactWorkoutDetailResponse(&ownerResp, prefs, model.WorkoutAudienceOwner)
	require.NotNil(t, ownerResp.AverageHeartRate)
	require.NotNil(t, ownerResp.AverageSpeed)
	require.NotNil(t, ownerResp.TotalUp)
	require.NotNil(t, ownerResp.MetricPreferences)

	// Follower sees speed & elevation, not private heart-rate
	followerResp := makeDetail()
	RedactWorkoutDetailResponse(&followerResp, prefs, model.WorkoutVisibilityFollowers)
	assert.Nil(t, followerResp.AverageHeartRate)
	assert.NotNil(t, followerResp.AverageSpeed)
	assert.NotNil(t, followerResp.TotalUp)
	assert.Nil(t, followerResp.MetricPreferences)
	assert.Equal(t, []string{"speed", "elevation"}, followerResp.Records.ExtraMetrics)
	assert.NotContains(t, followerResp.Records.Details.ExtraMetrics, "heart-rate")
	assert.NotContains(t, followerResp.Records.Details.ExtraMetrics, "hr-zone")
	assert.NotContains(t, followerResp.Records.Details.ZoneRanges, "heart-rate")
	assert.Contains(t, followerResp.Records.Details.ExtraMetrics, "speed")

	// Public sees only elevation
	publicResp := makeDetail()
	RedactWorkoutDetailResponse(&publicResp, prefs, model.WorkoutVisibilityPublic)
	assert.Nil(t, publicResp.AverageHeartRate)
	assert.Nil(t, publicResp.AverageSpeed)
	assert.NotNil(t, publicResp.TotalUp)
	assert.Nil(t, publicResp.Records.Details.Speed)
	assert.NotNil(t, publicResp.Records.Details.Elevation)
}

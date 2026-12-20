package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMetricPreferences_NormalizeAndVisibility(t *testing.T) {
	prefs := MetricPreferences{
		MetricHeartRate: {Store: false, Visibility: WorkoutVisibilityPublic},
		MetricSpeed:     {Store: true, Visibility: WorkoutVisibilityFollowers},
		MetricPower:     {Store: true, Visibility: WorkoutVisibilityPrivate},
	}.Normalize()

	assert.False(t, prefs.ShouldStore(MetricHeartRate))
	assert.True(t, prefs.ShouldStore(MetricSpeed))
	assert.True(t, prefs.ShouldStore(MetricCadence))

	// Owner always sees stored metrics; non-stored is false for non-owners.
	assert.True(t, prefs.VisibleForAudience(MetricHeartRate, WorkoutAudienceOwner))
	assert.False(t, prefs.VisibleForAudience(MetricHeartRate, WorkoutVisibilityFollowers))
	assert.False(t, prefs.VisibleForAudience(MetricHeartRate, WorkoutVisibilityPublic))

	// Followers-only speed is visible to owner and followers, not public.
	assert.True(t, prefs.VisibleForAudience(MetricSpeed, WorkoutAudienceOwner))
	assert.True(t, prefs.VisibleForAudience(MetricSpeed, WorkoutVisibilityFollowers))
	assert.False(t, prefs.VisibleForAudience(MetricSpeed, WorkoutVisibilityPublic))

	// Private power is visible only to owner.
	assert.True(t, prefs.VisibleForAudience(MetricPower, WorkoutAudienceOwner))
	assert.False(t, prefs.VisibleForAudience(MetricPower, WorkoutVisibilityFollowers))
	assert.False(t, prefs.VisibleForAudience(MetricPower, WorkoutVisibilityPublic))

	// Warning helper
	assert.True(t, prefs.HasUnstoredWithOriginalFile(true))
	assert.False(t, prefs.HasUnstoredWithOriginalFile(false))
}

func TestWorkout_StripUnstoredMetrics(t *testing.T) {
	w := &Workout{
		MetricPreferences: MetricPreferences{
			MetricHeartRate: {Store: false, Visibility: WorkoutVisibilityPublic},
			MetricElevation: {Store: false, Visibility: WorkoutVisibilityPublic},
		},
		Stats: &WorkoutStats{
			AverageHeartRate: 155,
			MaxHeartRate:     180,
			TotalUp:          400,
			MaxElevation:     900,
			AverageSpeed:     5.5,
		},
		Records: []WorkoutRecord{
			{
				Elevation:  850,
				SlopeGrade: 4.5,
				ExtraMetrics: ExtraMetrics{
					"heart-rate": 150,
					"speed":      5.5,
				},
			},
		},
		Laps: []WorkoutLap{
			{
				Stats: &WorkoutStats{
					AverageHeartRate: 155,
					TotalUp:          400,
					AverageSpeed:     5.5,
				},
			},
		},
		Climbs: []WorkoutClimb{{Index: 1}},
	}

	w.StripUnstoredMetrics()

	assert.Zero(t, w.Stats.AverageHeartRate)
	assert.Zero(t, w.Stats.MaxHeartRate)
	assert.Zero(t, w.Stats.TotalUp)
	assert.Zero(t, w.Stats.MaxElevation)
	assert.Equal(t, 5.5, w.Stats.AverageSpeed)

	assert.Zero(t, w.Records[0].Elevation)
	assert.Zero(t, w.Records[0].SlopeGrade)
	assert.NotContains(t, w.Records[0].ExtraMetrics, "heart-rate")
	assert.Contains(t, w.Records[0].ExtraMetrics, "speed")
	assert.Nil(t, w.Climbs)
	assert.Equal(t, []string{"speed"}, w.ExtraMetrics)
}

func TestDefaultMetricPreferences_HealthMetricsPrivateByDefault(t *testing.T) {
	prefs := DefaultMetricPreferences()

	for _, healthKey := range []MetricKey{MetricHeartRate, MetricRespirationRate} {
		assert.True(t, prefs.ShouldStore(healthKey))
		assert.Equal(t, WorkoutVisibilityPrivate, prefs[healthKey].Visibility)
		assert.True(t, prefs.VisibleForAudience(healthKey, WorkoutAudienceOwner))
		assert.False(t, prefs.VisibleForAudience(healthKey, WorkoutVisibilityFollowers))
		assert.False(t, prefs.VisibleForAudience(healthKey, WorkoutVisibilityPublic))
	}

	assert.Equal(t, WorkoutVisibilityPublic, prefs[MetricSpeed].Visibility)
	assert.True(t, prefs.VisibleForAudience(MetricSpeed, WorkoutVisibilityPublic))
}

func TestUserResetDefaults_PrivacyDefaults(t *testing.T) {
	u := &User{}
	u.ResetDefaults()

	assert.True(t, u.ManuallyApprovesFollowers)
	assert.True(t, u.Profile.ManuallyApprovesFollowers)
	assert.Equal(t, WorkoutVisibilityFollowers, u.DefaultWorkoutVisibility)
	assert.Equal(t, WorkoutVisibilityFollowers, u.EffectiveDefaultWorkoutVisibility())
}

func TestWorkoutSetParsedData_NilUpdatedDataDoesNotPanic(t *testing.T) {
	w := &Workout{
		Model: Model{ID: 42},
		Data:  &WorkoutGeoMeta{Model: Model{ID: 7}, AddressString: "Home"},
	}
	updated := &Workout{
		Data: nil,
	}

	assert.NotPanics(t, func() {
		w.SetParsedData(updated)
	})
	if assert.NotNil(t, w.Data) {
		assert.Equal(t, uint64(7), w.Data.ID)
		assert.Equal(t, "Home", w.Data.AddressString)
	}
}

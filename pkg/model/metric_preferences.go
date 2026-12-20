package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

type MetricKey string

const (
	MetricHeartRate       MetricKey = "heart-rate"
	MetricCadence         MetricKey = "cadence"
	MetricSpeed           MetricKey = "speed"
	MetricPower           MetricKey = "power"
	MetricTemperature     MetricKey = "temperature"
	MetricElevation       MetricKey = "elevation"
	MetricRespirationRate MetricKey = "respiration-rate"
)

// WorkoutAudienceOwner is an internal audience sentinel indicating the workout owner.
const WorkoutAudienceOwner WorkoutVisibility = "owner"

var allMetricKeys = []MetricKey{
	MetricHeartRate,
	MetricCadence,
	MetricSpeed,
	MetricPower,
	MetricTemperature,
	MetricElevation,
	MetricRespirationRate,
}

func AllMetricKeys() []MetricKey {
	out := make([]MetricKey, len(allMetricKeys))
	copy(out, allMetricKeys)
	return out
}

func (k MetricKey) IsValid() bool {
	return slices.Contains(allMetricKeys, k)
}

type MetricPreference struct {
	Store      bool              `json:"store"`
	Visibility WorkoutVisibility `json:"visibility"`
}

type MetricPreferences map[MetricKey]MetricPreference

func DefaultMetricPreferences() MetricPreferences {
	prefs := make(MetricPreferences, len(allMetricKeys))
	for _, k := range allMetricKeys {
		vis := WorkoutVisibilityPublic
		if k == MetricHeartRate || k == MetricRespirationRate {
			vis = WorkoutVisibilityPrivate
		}
		prefs[k] = MetricPreference{
			Store:      true,
			Visibility: vis,
		}
	}
	return prefs
}

// Normalize returns a complete MetricPreferences map with valid defaults for any missing/invalid keys.
func (mp MetricPreferences) Normalize() MetricPreferences {
	out := DefaultMetricPreferences()
	for k, v := range mp {
		if !k.IsValid() {
			continue
		}
		vis := v.Visibility
		if !vis.IsValid() {
			vis = out[k].Visibility
		}
		out[k] = MetricPreference{
			Store:      v.Store,
			Visibility: vis,
		}
	}
	return out
}

func (mp MetricPreferences) ShouldStore(k MetricKey) bool {
	if len(mp) == 0 {
		return true
	}
	p, ok := mp[k]
	if !ok {
		return true
	}
	return p.Store
}

func (mp MetricPreferences) VisibleForAudience(k MetricKey, audience WorkoutVisibility) bool {
	if audience == WorkoutAudienceOwner {
		return true
	}
	if !mp.ShouldStore(k) {
		return false
	}
	if len(mp) == 0 {
		return true
	}
	p, ok := mp[k]
	if !ok {
		return true
	}
	switch audience {
	case WorkoutVisibilityFollowers:
		return p.Visibility == WorkoutVisibilityFollowers || p.Visibility == WorkoutVisibilityPublic
	case WorkoutVisibilityPublic:
		return p.Visibility == WorkoutVisibilityPublic
	default:
		return false
	}
}

func (mp MetricPreferences) HasUnstoredWithOriginalFile(storeOriginal bool) bool {
	if !storeOriginal {
		return false
	}
	for _, k := range allMetricKeys {
		if !mp.ShouldStore(k) {
			return true
		}
	}
	return false
}

// Scan implements sql.Scanner for MetricPreferences JSON serialization.
func (mp *MetricPreferences) Scan(value any) error {
	if value == nil {
		*mp = nil
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return errors.New(fmt.Sprint("failed to unmarshal MetricPreferences:", value))
	}
	if len(bytes) == 0 {
		*mp = nil
		return nil
	}
	res := MetricPreferences{}
	if err := json.Unmarshal(bytes, &res); err != nil {
		return err
	}
	*mp = res
	return nil
}

// Value implements driver.Valuer for MetricPreferences JSON serialization.
func (mp MetricPreferences) Value() (driver.Value, error) {
	if len(mp) == 0 {
		return nil, nil
	}
	return json.Marshal(mp)
}

// FilterStatsByMetric keeps only stats fields allowed by shouldKeep.
func FilterStatsByMetric(stats *WorkoutStats, shouldKeep func(MetricKey) bool) {
	if stats == nil {
		return
	}
	if !shouldKeep(MetricElevation) {
		stats.MinElevation = 0
		stats.MaxElevation = 0
		stats.TotalUp = 0
		stats.TotalDown = 0
		stats.AverageSlope = 0
		stats.MinSlope = 0
		stats.MaxSlope = 0
	}
	if !shouldKeep(MetricSpeed) {
		stats.AverageSpeed = 0
		stats.AverageSpeedNoPause = 0
		stats.MinSpeed = 0
		stats.MaxSpeed = 0
	}
	if !shouldKeep(MetricCadence) {
		stats.AverageCadence = 0
		stats.MinCadence = 0
		stats.MaxCadence = 0
	}
	if !shouldKeep(MetricHeartRate) {
		stats.AverageHeartRate = 0
		stats.MinHeartRate = 0
		stats.MaxHeartRate = 0
	}
	if !shouldKeep(MetricRespirationRate) {
		stats.AverageRespirationRate = 0
		stats.MinRespirationRate = 0
		stats.MaxRespirationRate = 0
	}
	if !shouldKeep(MetricPower) {
		stats.AveragePower = 0
		stats.MinPower = 0
		stats.MaxPower = 0
	}
	if !shouldKeep(MetricTemperature) {
		stats.AverageTemperature = 0
		stats.MinTemperature = 0
		stats.MaxTemperature = 0
	}
}

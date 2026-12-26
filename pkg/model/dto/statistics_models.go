package dto

import (
	"github.com/AepyornisNet/aepyornis/pkg/model"
)

// StatisticsResponse represents the API response for statistics
type StatisticsResponse struct {
	UserID       uint                        `json:"user_id"`
	BucketFormat string                      `json:"bucket_format"`
	Buckets      map[string]StatisticBuckets `json:"buckets"`
}

// StatisticBuckets represents statistics grouped by workout type
type StatisticBuckets struct {
	WorkoutType      string                   `json:"workout_type"`
	LocalWorkoutType string                   `json:"local_workout_type"`
	Buckets          map[string]StatisticData `json:"buckets"`
}

// StatisticData represents statistics for a specific bucket
type StatisticData struct {
	Bucket              string  `json:"bucket"`
	Workouts            int     `json:"workouts"`
	DurationSeconds     float64 `json:"duration_seconds"`
	Distance            float64 `json:"distance"`
	Up                  float64 `json:"up"`
	Down                float64 `json:"down"`
	Repetitions         int64   `json:"repetitions"`
	Weight              float64 `json:"weight"`
	AverageSpeed        float64 `json:"average_speed"`
	AverageSpeedNoPause float64 `json:"average_speed_no_pause"`
	MaxSpeed            float64 `json:"max_speed"`
	AverageHeartRate    float64 `json:"average_heart_rate"`
	AveragePower        float64 `json:"average_power"`
	AverageCadence      float64 `json:"average_cadence"`
	Duration            float64 `json:"duration"`
}

type PeriodSummaryResponse struct {
	Workouts        int64   `json:"workouts"`
	Distance        float64 `json:"distance"`
	DurationSeconds float64 `json:"duration_seconds"`
	Up              float64 `json:"up"`
	ActiveDays      int64   `json:"active_days"`
}

type DailyActivityResponse struct {
	Date            string  `json:"date"`
	Workouts        int64   `json:"workouts"`
	Distance        float64 `json:"distance"`
	DurationSeconds float64 `json:"duration_seconds"`
	Up              float64 `json:"up"`
}

type WeekdaySummaryResponse struct {
	Weekday         int     `json:"weekday"`
	Workouts        int64   `json:"workouts"`
	Distance        float64 `json:"distance"`
	DurationSeconds float64 `json:"duration_seconds"`
	Up              float64 `json:"up"`
}

type YearlyMonthResponse struct {
	Month           int     `json:"month"`
	Workouts        int64   `json:"workouts"`
	Distance        float64 `json:"distance"`
	DurationSeconds float64 `json:"duration_seconds"`
	Up              float64 `json:"up"`
}

type YearlyComparisonResponse struct {
	Year   int                   `json:"year"`
	Months []YearlyMonthResponse `json:"months"`
}

type ActiveEquipmentUsageResponse struct {
	ID              uint64  `json:"id"`
	Name            string  `json:"name"`
	Workouts        int64   `json:"workouts"`
	Distance        float64 `json:"distance"`
	DurationSeconds float64 `json:"duration_seconds"`
}

type StatisticsInsightsResponse struct {
	Current           PeriodSummaryResponse          `json:"current"`
	Previous          *PeriodSummaryResponse         `json:"previous,omitempty"`
	CurrentStreakDays int                            `json:"current_streak_days"`
	LongestStreakDays int                            `json:"longest_streak_days"`
	DailyActivity     []DailyActivityResponse        `json:"daily_activity"`
	WeekdayTotals     []WeekdaySummaryResponse       `json:"weekday_totals"`
	YearlyComparison  []YearlyComparisonResponse     `json:"yearly_comparison"`
	ActiveEquipment   []ActiveEquipmentUsageResponse `json:"active_equipment"`
}

// NewStatisticsResponse creates a new statistics response from database statistics
func NewStatisticsResponse(stats *model.Statistics) StatisticsResponse {
	buckets := make(map[string]StatisticBuckets)

	for workoutType, workoutBuckets := range stats.Buckets {
		bucketData := make(map[string]StatisticData)

		for bucketKey, bucket := range workoutBuckets.Buckets {
			bucketData[bucketKey] = StatisticData{
				Bucket:              bucket.Bucket,
				Workouts:            bucket.Workouts,
				DurationSeconds:     bucket.DurationSeconds,
				Distance:            bucket.Distance,
				Up:                  bucket.Up,
				Down:                bucket.Down,
				Repetitions:         bucket.Repetitions,
				Weight:              bucket.Weight,
				AverageSpeed:        bucket.AverageSpeed,
				AverageSpeedNoPause: bucket.AverageSpeedNoPause,
				MaxSpeed:            bucket.MaxSpeed,
				AverageHeartRate:    bucket.AverageHeartRate,
				AveragePower:        bucket.AveragePower,
				AverageCadence:      bucket.AverageCadence,
				Duration:            bucket.Duration.Seconds(),
			}
		}

		buckets[string(workoutType)] = StatisticBuckets{
			WorkoutType:      string(workoutType),
			LocalWorkoutType: workoutBuckets.LocalWorkoutType,
			Buckets:          bucketData,
		}
	}

	return StatisticsResponse{
		UserID:       uint(stats.UserID),
		BucketFormat: stats.BucketFormat,
		Buckets:      buckets,
	}
}

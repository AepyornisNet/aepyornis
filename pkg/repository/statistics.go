package repository

import (
	"context"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type DistanceRecordRankingRow struct {
	WorkoutID       uint64
	WorkoutType     model.WorkoutType
	WorkoutDate     time.Time
	WorkoutName     string
	Label           string
	TargetDistance  float64
	Distance        float64
	DurationSeconds float64
	Average         float64
}

type ClimbRecordRankingRow struct {
	WorkoutID   uint64
	WorkoutDate time.Time
	WorkoutName string
	Gain        float64
	Length      float64
	AvgSlope    float64
	Duration    time.Duration
	Category    string
	StartIdx    int
	EndIdx      int
}

type PeriodSummary struct {
	Workouts        int64
	Distance        float64
	DurationSeconds float64
	Up              float64
	ActiveDays      int64
}

type DailyActivityPoint struct {
	Date            string
	Workouts        int64
	Distance        float64
	DurationSeconds float64
	Up              float64
}

type WeekdaySummary struct {
	Weekday         int // 0 = Monday .. 6 = Sunday
	Workouts        int64
	Distance        float64
	DurationSeconds float64
	Up              float64
}

type YearlyMonthPoint struct {
	Month           int
	Workouts        int64
	Distance        float64
	DurationSeconds float64
	Up              float64
}

type YearlyComparisonSeries struct {
	Year   int
	Months []YearlyMonthPoint
}

type ActiveEquipmentUsage struct {
	ID              uint64
	Name            string
	Workouts        int64
	Distance        float64
	DurationSeconds float64
}

type StatisticsInsights struct {
	Current           PeriodSummary
	Previous          *PeriodSummary
	CurrentStreakDays int
	LongestStreakDays int
	DailyActivity     []DailyActivityPoint
	WeekdayTotals     []WeekdaySummary
	YearlyComparison  []YearlyComparisonSeries
	ActiveEquipment   []ActiveEquipmentUsage
}

type Statistics interface {
	GetStatistics(ctx context.Context, user *model.User, cfg model.StatConfig) (*model.Statistics, error)
	GetInsights(ctx context.Context, user *model.User, since string, workoutType string) (*StatisticsInsights, error)
	GetTotals(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, workoutType model.WorkoutType, startDate, endDate *time.Time) ([]model.Bucket, error)
	GetHighestWorkoutType(ctx context.Context, profileID uint64) (model.WorkoutType, error)
	CountVisibleWorkouts(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool) (int64, error)
	ListStoredDistanceRecords(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, startDate, endDate *time.Time) ([]DistanceRecordRankingRow, error)
	ListStoredPowerRecords(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, startDate, endDate *time.Time) ([]DistanceRecordRankingRow, error)
	GetDistanceRecordRanking(
		ctx context.Context,
		targetProfileID, viewerProfileID uint64,
		viewerIsAdmin bool,
		workoutType model.WorkoutType,
		label string,
		startDate, endDate *time.Time,
		limit, offset int,
	) ([]DistanceRecordRankingRow, int64, error)
	GetPowerRecordRanking(
		ctx context.Context,
		targetProfileID, viewerProfileID uint64,
		viewerIsAdmin bool,
		workoutType model.WorkoutType,
		label string,
		startDate, endDate *time.Time,
		limit, offset int,
	) ([]DistanceRecordRankingRow, int64, error)
	GetClimbRanking(
		ctx context.Context,
		targetProfileID, viewerProfileID uint64,
		viewerIsAdmin bool,
		workoutType model.WorkoutType,
		startDate, endDate *time.Time,
		limit, offset int,
	) ([]ClimbRecordRankingRow, int64, error)
	GetIntervalRecordsWithRank(ctx context.Context, profileID, workoutID uint64, workoutType model.WorkoutType, recordType string) ([]model.WorkoutIntervalRecordWithRank, error)
	GetAllPersonalRecords(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, startDate, endDate *time.Time) ([]*model.WorkoutPersonalRecord, error)
}

type statisticsRepository struct {
	queries *sqlc.Queries
}

func NewStatistics(injector do.Injector) (Statistics, error) {
	return &statisticsRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *statisticsRepository) GetStatistics(ctx context.Context, user *model.User, cfg model.StatConfig) (*model.Statistics, error) {
	if user == nil || user.IsAnonymous() {
		return nil, model.ErrAnonymousUser
	}

	res := &model.Statistics{
		UserID:       user.ID,
		BucketFormat: cfg.GetBucketString("postgres"),
		Buckets:      make(map[model.WorkoutType]model.Buckets),
	}

	var since *time.Time
	if s := cfg.GetSince(); s != "" && s != "forever" {
		if t := parseSinceTime(s, time.Now().UTC()); t != nil {
			since = t
		}
	}

	var wtPtr *string
	if cfg.WorkoutType != "" && cfg.WorkoutType != "all" {
		wt := cfg.WorkoutType
		wtPtr = &wt
	}

	rows, err := r.queries.GetUserWorkoutStatistics(ctx, sqlc.GetUserWorkoutStatisticsParams{
		TruncUnit:   cfg.GetTruncUnit(),
		ProfileID:   uint64ToInt64(user.Profile.ID),
		Since:       since,
		WorkoutType: wtPtr,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	units := &user.PreferredUnits
	for _, row := range rows {
		wt := model.AsWorkoutType(row.WorkoutType)
		b := model.Bucket{
			Bucket:              row.Bucket,
			WorkoutType:         wt,
			Workouts:            int(row.Workouts),
			Distance:            row.Distance,
			Duration:            time.Duration(row.Duration),
			Up:                  row.Up,
			Down:                row.Down,
			Repetitions:         row.Repetitions,
			Weight:              row.Weight,
			AverageSpeed:        row.AverageSpeed,
			AverageSpeedNoPause: row.AverageSpeedNoPause,
			MaxSpeed:            row.MaxSpeed,
			AverageHeartRate:    row.AverageHeartRate,
			AveragePower:        row.AveragePower,
			AverageCadence:      row.AverageCadence,
		}
		b.Localize(units)

		if _, ok := res.Buckets[wt]; !ok {
			localType := string(wt)
			if user.GetContext() != nil {
				localType = user.I18n(wt.StringT())
			}
			res.Buckets[wt] = model.Buckets{
				WorkoutType:      wt,
				LocalWorkoutType: localType,
				Buckets:          map[string]model.Bucket{},
			}
		}
		res.Buckets[wt].Buckets[b.Bucket] = b
	}

	return res, nil
}

func (r *statisticsRepository) GetTotals(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	workoutType model.WorkoutType,
	startDate, endDate *time.Time,
) ([]model.Bucket, error) {
	var wtPtr *string
	if workoutType != "" && workoutType != "all" {
		s := string(workoutType)
		wtPtr = &s
	}

	rows, err := r.queries.GetUserWorkoutTotals(ctx, sqlc.GetUserWorkoutTotalsParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     wtPtr,
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.Bucket, 0, len(rows))
	for _, row := range rows {
		out = append(out, model.Bucket{
			Bucket:      "all",
			WorkoutType: model.AsWorkoutType(row.WorkoutType),
			Workouts:    int(row.Workouts),
			Distance:    row.Distance,
			Duration:    time.Duration(row.Duration),
			Up:          row.Up,
		})
	}
	return out, nil
}

func (r *statisticsRepository) GetHighestWorkoutType(ctx context.Context, profileID uint64) (model.WorkoutType, error) {
	wt, err := r.queries.GetHighestWorkoutType(ctx, uint64ToInt64(profileID))
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return model.WorkoutTypeRunning, nil
		}
		return "", mapDBError(err)
	}
	return model.AsWorkoutType(wt), nil
}

func (r *statisticsRepository) CountVisibleWorkouts(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool) (int64, error) {
	count, err := r.queries.CountVisibleWorkoutsByProfile(ctx, sqlc.CountVisibleWorkoutsByProfileParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
	})
	if err != nil {
		return 0, mapDBError(err)
	}
	return count, nil
}

func (r *statisticsRepository) ListStoredDistanceRecords(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	startDate, endDate *time.Time,
) ([]DistanceRecordRankingRow, error) {
	rows, err := r.queries.ListStoredDistanceRecords(ctx, sqlc.ListStoredDistanceRecordsParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]DistanceRecordRankingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DistanceRecordRankingRow{
			WorkoutID:       int64ToUint64(row.WorkoutID),
			WorkoutType:     model.AsWorkoutType(row.WorkoutType),
			WorkoutDate:     row.WorkoutDate,
			WorkoutName:     row.WorkoutName,
			Label:           row.Label,
			TargetDistance:  row.TargetDistance,
			Distance:        row.Distance,
			DurationSeconds: row.DurationSeconds,
			Average:         row.Average,
		})
	}
	return out, nil
}

func (r *statisticsRepository) ListStoredPowerRecords(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	startDate, endDate *time.Time,
) ([]DistanceRecordRankingRow, error) {
	rows, err := r.queries.ListStoredPowerRecords(ctx, sqlc.ListStoredPowerRecordsParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]DistanceRecordRankingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DistanceRecordRankingRow{
			WorkoutID:       int64ToUint64(row.WorkoutID),
			WorkoutType:     model.AsWorkoutType(row.WorkoutType),
			WorkoutDate:     row.WorkoutDate,
			WorkoutName:     row.WorkoutName,
			Label:           row.Label,
			TargetDistance:  row.TargetDistance,
			Distance:        row.Distance,
			DurationSeconds: row.DurationSeconds,
			Average:         row.Average,
		})
	}
	return out, nil
}

func (r *statisticsRepository) GetDistanceRecordRanking(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	workoutType model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]DistanceRecordRankingRow, int64, error) {
	total, err := r.queries.CountDistanceRecordRanking(ctx, sqlc.CountDistanceRecordRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		Label:           stringPtr(label),
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := r.queries.ListDistanceRecordRanking(ctx, sqlc.ListDistanceRecordRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		Label:           stringPtr(label),
		StartDate:       startDate,
		EndDate:         endDate,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	out := make([]DistanceRecordRankingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DistanceRecordRankingRow{
			WorkoutID:       int64ToUint64(row.WorkoutID),
			WorkoutDate:     row.WorkoutDate,
			WorkoutName:     row.WorkoutName,
			Label:           row.Label,
			TargetDistance:  row.TargetDistance,
			Distance:        row.Distance,
			DurationSeconds: row.DurationSeconds,
			Average:         row.Average,
		})
	}
	return out, total, nil
}

func (r *statisticsRepository) GetPowerRecordRanking(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	workoutType model.WorkoutType,
	label string,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]DistanceRecordRankingRow, int64, error) {
	total, err := r.queries.CountPowerRecordRanking(ctx, sqlc.CountPowerRecordRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		Label:           stringPtr(label),
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := r.queries.ListPowerRecordRanking(ctx, sqlc.ListPowerRecordRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		Label:           stringPtr(label),
		StartDate:       startDate,
		EndDate:         endDate,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	out := make([]DistanceRecordRankingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, DistanceRecordRankingRow{
			WorkoutID:       int64ToUint64(row.WorkoutID),
			WorkoutDate:     row.WorkoutDate,
			WorkoutName:     row.WorkoutName,
			Label:           row.Label,
			TargetDistance:  row.TargetDistance,
			Distance:        row.Distance,
			DurationSeconds: row.DurationSeconds,
			Average:         row.Average,
		})
	}
	return out, total, nil
}

func (r *statisticsRepository) GetClimbRanking(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	workoutType model.WorkoutType,
	startDate, endDate *time.Time,
	limit, offset int,
) ([]ClimbRecordRankingRow, int64, error) {
	total, err := r.queries.CountClimbRanking(ctx, sqlc.CountClimbRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		StartDate:       startDate,
		EndDate:         endDate,
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := r.queries.ListClimbRanking(ctx, sqlc.ListClimbRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		StartDate:       startDate,
		EndDate:         endDate,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	out := make([]ClimbRecordRankingRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ClimbRecordRankingRow{
			WorkoutID:   int64ToUint64(row.WorkoutID),
			WorkoutDate: row.WorkoutDate,
			WorkoutName: row.WorkoutName,
			Gain:        row.Gain,
			Length:      row.Length,
			AvgSlope:    row.AvgSlope,
			Duration:    time.Duration(row.Duration),
			Category:    row.Category,
			StartIdx:    int(row.StartIdx),
			EndIdx:      int(row.EndIdx),
		})
	}
	return out, total, nil
}

func (r *statisticsRepository) GetIntervalRecordsWithRank(
	ctx context.Context,
	profileID, workoutID uint64,
	workoutType model.WorkoutType,
	recordType string,
) ([]model.WorkoutIntervalRecordWithRank, error) {
	rows, err := r.queries.GetIntervalRecordsWithRank(ctx, sqlc.GetIntervalRecordsWithRankParams{
		ProfileID:   uint64ToInt64(profileID),
		WorkoutID:   uint64ToInt64(workoutID),
		WorkoutType: stringPtr(string(workoutType)),
		RecordType:  recordType,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]model.WorkoutIntervalRecordWithRank, 0, len(rows))
	for _, row := range rows {
		best := model.WorkoutIntervalBest{
			Model: model.Model{
				ID:        int64ToUint64(row.ID),
				CreatedAt: derefTime(row.CreatedAt),
				UpdatedAt: derefTime(row.UpdatedAt),
			},
			WorkoutID:       int64ToUint64(row.WorkoutID),
			Label:           derefString(row.Label),
			TargetDistance:  derefFloat64(row.TargetDistance),
			Distance:        derefFloat64(row.Distance),
			DurationSeconds: derefFloat64(row.DurationSeconds),
			Average:         derefFloat64(row.Average),
			Type:            model.WorkoutIntervalBestType(row.Type),
			StartIndex:      int(derefInt64(row.StartIndex)),
			EndIndex:        int(derefInt64(row.EndIndex)),
		}
		out = append(out, model.WorkoutIntervalRecordWithRank{
			WorkoutIntervalBest: best,
			Rank:                row.Rank,
		})
	}
	return out, nil
}

//nolint:gocyclo // aggregates stored distance, power, and metric records across workout types
func (r *statisticsRepository) GetAllPersonalRecords(
	ctx context.Context,
	targetProfileID, viewerProfileID uint64,
	viewerIsAdmin bool,
	startDate, endDate *time.Time,
) ([]*model.WorkoutPersonalRecord, error) {
	distRows, err := r.ListStoredDistanceRecords(ctx, targetProfileID, viewerProfileID, viewerIsAdmin, startDate, endDate)
	if err != nil {
		return nil, err
	}
	distByType := make(map[model.WorkoutType]map[string]model.DistanceRecord)
	for _, row := range distRows {
		byLabel, ok := distByType[row.WorkoutType]
		if !ok {
			byLabel = make(map[string]model.DistanceRecord)
			distByType[row.WorkoutType] = byLabel
		}
		byLabel[row.Label] = model.DistanceRecord{
			Label:          row.Label,
			TargetDistance: row.TargetDistance,
			Distance:       row.Distance,
			Duration:       time.Duration(row.DurationSeconds * float64(time.Second)),
			AverageSpeed:   row.Average,
			WorkoutID:      row.WorkoutID,
			Date:           row.WorkoutDate,
			Active:         true,
		}
	}

	powerRows, err := r.ListStoredPowerRecords(ctx, targetProfileID, viewerProfileID, viewerIsAdmin, startDate, endDate)
	if err != nil {
		return nil, err
	}
	powerByType := make(map[model.WorkoutType]map[string]model.PowerRecord)
	for _, row := range powerRows {
		byLabel, ok := powerByType[row.WorkoutType]
		if !ok {
			byLabel = make(map[string]model.PowerRecord)
			powerByType[row.WorkoutType] = byLabel
		}
		speed := 0.0
		if row.DurationSeconds > 0 {
			speed = row.Distance / row.DurationSeconds
		}
		byLabel[row.Label] = model.PowerRecord{
			Label:          row.Label,
			TargetDuration: row.TargetDistance,
			Distance:       row.Distance,
			Duration:       time.Duration(row.DurationSeconds * float64(time.Second)),
			AveragePower:   row.Average,
			AverageSpeed:   speed,
			WorkoutID:      row.WorkoutID,
			Date:           row.WorkoutDate,
			Active:         true,
		}
	}

	excludedTypes := model.ExcludedRecordWorkoutTypes()
	excludedTypeStrs := make([]string, len(excludedTypes))
	for i, wt := range excludedTypes {
		excludedTypeStrs[i] = string(wt)
	}
	excludedSubTypes := model.ExcludedRecordSubTypes()

	rs := make([]*model.WorkoutPersonalRecord, 0, len(model.DistanceWorkoutTypes()))
	for _, wt := range model.DistanceWorkoutTypes() {
		metrics, err := r.queries.GetPersonalRecordMetrics(ctx, sqlc.GetPersonalRecordMetricsParams{
			TargetProfileID:  uint64ToInt64(targetProfileID),
			ViewerProfileID:  uint64ToInt64(viewerProfileID),
			ViewerIsAdmin:    viewerIsAdmin,
			WorkoutType:      stringPtr(string(wt)),
			StartDate:        startDate,
			EndDate:          endDate,
			ExcludedTypes:    excludedTypeStrs,
			ExcludedSubTypes: excludedSubTypes,
		})
		if err != nil {
			return nil, mapDBError(err)
		}

		pr := &model.WorkoutPersonalRecord{
			WorkoutType: wt,
			Distance: model.Float64Record{
				ID:    int64ToUint64(metrics.DistanceID),
				Value: metrics.DistanceValue,
				Date:  metrics.DistanceDate,
			},
			MaxSpeed: model.Float64Record{
				ID:    int64ToUint64(metrics.MaxSpeedID),
				Value: metrics.MaxSpeedValue,
				Date:  metrics.MaxSpeedDate,
			},
			TotalUp: model.Float64Record{
				ID:    int64ToUint64(metrics.TotalUpID),
				Value: metrics.TotalUpValue,
				Date:  metrics.TotalUpDate,
			},
			AverageSpeed: model.Float64Record{
				ID:    int64ToUint64(metrics.AverageSpeedID),
				Value: metrics.AverageSpeedValue,
				Date:  metrics.AverageSpeedDate,
			},
			AverageSpeedNoPause: model.Float64Record{
				ID:    int64ToUint64(metrics.AverageSpeedNoPauseID),
				Value: metrics.AverageSpeedNoPauseValue,
				Date:  metrics.AverageSpeedNoPauseDate,
			},
			Duration: model.DurationRecord{
				ID:    int64ToUint64(metrics.DurationID),
				Value: time.Duration(metrics.DurationValue),
				Date:  metrics.DurationDate,
			},
		}

		if byLabel, ok := distByType[wt]; ok {
			for _, target := range model.DistanceRecordTargetsFor(wt) {
				if rec, found := byLabel[target.Label]; found {
					pr.DistanceRecords = append(pr.DistanceRecords, rec)
				}
			}
		}
		if byLabel, ok := powerByType[wt]; ok {
			for _, target := range model.PowerRecordTargetsFor(wt) {
				if rec, found := byLabel[target.Label]; found {
					pr.PowerRecords = append(pr.PowerRecords, rec)
				}
			}
		}

		pr.Active = pr.Distance.Value > 0 ||
			pr.MaxSpeed.Value > 0 ||
			pr.TotalUp.Value > 0 ||
			pr.Duration.Value > 0 ||
			len(pr.DistanceRecords) > 0 ||
			len(pr.PowerRecords) > 0

		rs = append(rs, pr)
	}
	return rs, nil
}

func (r *statisticsRepository) GetInsights(ctx context.Context, user *model.User, sinceStr string, workoutType string) (*StatisticsInsights, error) {
	if user == nil || user.IsAnonymous() {
		return nil, model.ErrAnonymousUser
	}

	now := time.Now().UTC()
	profileID := uint64ToInt64(user.Profile.ID)
	since := resolveInsightsSince(sinceStr, now)
	wtPtr := resolveInsightsWorkoutType(workoutType)

	current, err := r.getPeriodSummary(ctx, profileID, since, nil, wtPtr)
	if err != nil {
		return nil, err
	}

	insights := &StatisticsInsights{Current: current}

	if prev, err := r.getPreviousPeriodSummary(ctx, profileID, since, now, wtPtr); err != nil {
		return nil, err
	} else if prev != nil {
		insights.Previous = prev
	}

	dailyRows, err := r.queries.GetUserDailyActivity(ctx, sqlc.GetUserDailyActivityParams{
		ProfileID:   profileID,
		Since:       since,
		WorkoutType: wtPtr,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	daily, weekdays, activeDates := buildDailyAndWeekdayActivity(dailyRows)
	insights.DailyActivity = daily
	insights.WeekdayTotals = weekdays
	insights.CurrentStreakDays, insights.LongestStreakDays = computeDayStreaks(activeDates, now)

	yearlyRows, err := r.queries.GetUserYearlyMonthlyStats(ctx, sqlc.GetUserYearlyMonthlyStatsParams{
		ProfileID:   profileID,
		StartYear:   int32(now.Year() - 2),
		WorkoutType: wtPtr,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	insights.YearlyComparison = buildYearlyComparison(yearlyRows)

	equip, err := r.getActiveEquipmentUsage(ctx, profileID, since, wtPtr)
	if err != nil {
		return nil, err
	}
	insights.ActiveEquipment = equip

	return insights, nil
}

func resolveInsightsSince(sinceStr string, now time.Time) *time.Time {
	if sinceStr == "" || sinceStr == "forever" {
		return nil
	}
	return parseSinceTime(sinceStr, now)
}

func resolveInsightsWorkoutType(workoutType string) *string {
	if workoutType == "" || workoutType == "all" {
		return nil
	}
	wt := workoutType
	return &wt
}

func (r *statisticsRepository) getPeriodSummary(
	ctx context.Context,
	profileID int64,
	startDate *time.Time,
	endDate *time.Time,
	workoutType *string,
) (PeriodSummary, error) {
	row, err := r.queries.GetUserPeriodSummary(ctx, sqlc.GetUserPeriodSummaryParams{
		ProfileID:   profileID,
		StartDate:   startDate,
		EndDate:     endDate,
		WorkoutType: workoutType,
	})
	if err != nil {
		return PeriodSummary{}, mapDBError(err)
	}
	return PeriodSummary{
		Workouts:        row.Workouts,
		Distance:        row.Distance,
		DurationSeconds: time.Duration(row.Duration).Seconds(),
		Up:              row.Up,
		ActiveDays:      row.ActiveDays,
	}, nil
}

func (r *statisticsRepository) getPreviousPeriodSummary(
	ctx context.Context,
	profileID int64,
	since *time.Time,
	now time.Time,
	workoutType *string,
) (*PeriodSummary, error) {
	if since == nil {
		return nil, nil
	}
	window := now.Sub(*since)
	if window <= 0 {
		return nil, nil
	}
	prevStart := since.Add(-window)
	prev, err := r.getPeriodSummary(ctx, profileID, &prevStart, since, workoutType)
	if err != nil {
		return nil, err
	}
	return &prev, nil
}

func buildDailyAndWeekdayActivity(
	dailyRows []sqlc.GetUserDailyActivityRow,
) ([]DailyActivityPoint, []WeekdaySummary, []time.Time) {
	weekdayTotals := make([]WeekdaySummary, 7)
	for i := range weekdayTotals {
		weekdayTotals[i].Weekday = i
	}

	daily := make([]DailyActivityPoint, 0, len(dailyRows))
	activeDates := make([]time.Time, 0, len(dailyRows))
	for _, row := range dailyRows {
		durSec := time.Duration(row.Duration).Seconds()
		daily = append(daily, DailyActivityPoint{
			Date:            row.Day,
			Workouts:        row.Workouts,
			Distance:        row.Distance,
			DurationSeconds: durSec,
			Up:              row.Up,
		})

		if parsed, parseErr := time.Parse("2006-01-02", row.Day); parseErr == nil {
			activeDates = append(activeDates, parsed)
			// Convert Sunday=0..Saturday=6 into Monday=0..Sunday=6
			idx := (int(parsed.Weekday()) + 6) % 7
			weekdayTotals[idx].Workouts += row.Workouts
			weekdayTotals[idx].Distance += row.Distance
			weekdayTotals[idx].DurationSeconds += durSec
			weekdayTotals[idx].Up += row.Up
		}
	}

	return daily, weekdayTotals, activeDates
}

func (r *statisticsRepository) getActiveEquipmentUsage(
	ctx context.Context,
	profileID int64,
	since *time.Time,
	workoutType *string,
) ([]ActiveEquipmentUsage, error) {
	equipRows, err := r.queries.ListUserActiveEquipmentUsage(ctx, sqlc.ListUserActiveEquipmentUsageParams{
		ProfileID:   profileID,
		Since:       since,
		WorkoutType: workoutType,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	equipOut := make([]ActiveEquipmentUsage, 0, len(equipRows))
	for _, row := range equipRows {
		equipOut = append(equipOut, ActiveEquipmentUsage{
			ID:              int64ToUint64(row.ID),
			Name:            row.Name,
			Workouts:        row.Workouts,
			Distance:        row.Distance,
			DurationSeconds: time.Duration(row.Duration).Seconds(),
		})
	}
	return equipOut, nil
}

func computeDayStreaks(sortedDates []time.Time, now time.Time) (int, int) {
	if len(sortedDates) == 0 {
		return 0, 0
	}

	longest := 1
	run := 1
	for i := 1; i < len(sortedDates); i++ {
		diffDays := int(sortedDates[i].Sub(sortedDates[i-1]).Hours() / 24)
		if diffDays == 1 {
			run++
			if run > longest {
				longest = run
			}
		} else if diffDays > 1 {
			run = 1
		}
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	last := sortedDates[len(sortedDates)-1]
	daysSinceLast := int(today.Sub(last).Hours() / 24)
	if daysSinceLast > 1 {
		return 0, longest
	}

	current := 1
	for i := len(sortedDates) - 1; i > 0; i-- {
		diffDays := int(sortedDates[i].Sub(sortedDates[i-1]).Hours() / 24)
		if diffDays == 1 {
			current++
		} else if diffDays > 1 {
			break
		}
	}

	return current, longest
}

func buildYearlyComparison(rows []sqlc.GetUserYearlyMonthlyStatsRow) []YearlyComparisonSeries {
	byYear := make(map[int][]YearlyMonthPoint)
	years := make([]int, 0, 3)

	for _, row := range rows {
		y := int(row.Year)
		m := int(row.Month)
		if m < 1 || m > 12 {
			continue
		}
		months, ok := byYear[y]
		if !ok {
			months = make([]YearlyMonthPoint, 12)
			for i := 0; i < 12; i++ {
				months[i].Month = i + 1
			}
			byYear[y] = months
			years = append(years, y)
		}
		months[m-1] = YearlyMonthPoint{
			Month:           m,
			Workouts:        row.Workouts,
			Distance:        row.Distance,
			DurationSeconds: time.Duration(row.Duration).Seconds(),
			Up:              row.Up,
		}
	}

	out := make([]YearlyComparisonSeries, 0, len(years))
	for _, y := range years {
		out = append(out, YearlyComparisonSeries{
			Year:   y,
			Months: byYear[y],
		})
	}
	return out
}

func parseSinceTime(since string, now time.Time) *time.Time {
	var t time.Time
	switch since {
	case "7 days":
		t = now.AddDate(0, 0, -7)
	case "15 days":
		t = now.AddDate(0, 0, -15)
	case "30 days":
		t = now.AddDate(0, 0, -30)
	case "ytd":
		t = time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	case "1 month", "1 month ago":
		t = now.AddDate(0, -1, 0)
	case "3 months", "3 months ago":
		t = now.AddDate(0, -3, 0)
	case "6 months", "6 months ago":
		t = now.AddDate(0, -6, 0)
	case "1 year", "1 year ago":
		t = now.AddDate(-1, 0, 0)
	case "2 years", "2 years ago":
		t = now.AddDate(-2, 0, 0)
	case "5 years", "5 years ago":
		t = now.AddDate(-5, 0, 0)
	case "10 years", "10 years ago":
		t = now.AddDate(-10, 0, 0)
	default:
		return nil
	}
	return &t
}

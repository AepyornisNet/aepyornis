package repository

import (
	"context"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/jackc/pgx/v5/pgtype"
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

type Statistics interface {
	GetStatistics(ctx context.Context, user *model.User, cfg model.StatConfig) (*model.Statistics, error)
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
		UserID:  user.ID,
		Buckets: make(map[model.WorkoutType]model.Buckets),
	}

	var since *time.Time
	if s := cfg.GetSince(); s != "" && s != "forever" {
		if t := parseSinceTime(s, time.Now().UTC()); t != nil {
			since = t
		}
	}

	rows, err := r.queries.GetUserWorkoutStatistics(ctx, sqlc.GetUserWorkoutStatisticsParams{
		DateFormat: cfg.GetBucketString("postgres"),
		ProfileID:  uint64ToInt64(user.Profile.ID),
		Since:      timePtrToTimestamptz(since),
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
			AverageSpeed:        row.AverageSpeed,
			AverageSpeedNoPause: row.AverageSpeedNoPause,
			MaxSpeed:            row.MaxSpeed,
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
	})
	if err != nil {
		return nil, 0, mapDBError(err)
	}

	rows, err := r.queries.ListClimbRanking(ctx, sqlc.ListClimbRankingParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
		WorkoutType:     stringPtr(string(workoutType)),
		StartDate:       timePtrToTimestamptz(startDate),
		EndDate:         timePtrToTimestamptz(endDate),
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
			StartDate:        timePtrToTimestamptz(startDate),
			EndDate:          timePtrToTimestamptz(endDate),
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
				Date:  timestamptzValue(metrics.DistanceDate),
			},
			MaxSpeed: model.Float64Record{
				ID:    int64ToUint64(metrics.MaxSpeedID),
				Value: metrics.MaxSpeedValue,
				Date:  timestamptzValue(metrics.MaxSpeedDate),
			},
			TotalUp: model.Float64Record{
				ID:    int64ToUint64(metrics.TotalUpID),
				Value: metrics.TotalUpValue,
				Date:  timestamptzValue(metrics.TotalUpDate),
			},
			AverageSpeed: model.Float64Record{
				ID:    int64ToUint64(metrics.AverageSpeedID),
				Value: metrics.AverageSpeedValue,
				Date:  timestamptzValue(metrics.AverageSpeedDate),
			},
			AverageSpeedNoPause: model.Float64Record{
				ID:    int64ToUint64(metrics.AverageSpeedNoPauseID),
				Value: metrics.AverageSpeedNoPauseValue,
				Date:  timestamptzValue(metrics.AverageSpeedNoPauseDate),
			},
			Duration: model.DurationRecord{
				ID:    int64ToUint64(metrics.DurationID),
				Value: time.Duration(metrics.DurationValue),
				Date:  timestamptzValue(metrics.DurationDate),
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

func timestamptzValue(ts pgtype.Timestamptz) time.Time {
	if !ts.Valid {
		return time.Time{}
	}
	return ts.Time
}

func parseSinceTime(since string, now time.Time) *time.Time {
	var t time.Time
	switch since {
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

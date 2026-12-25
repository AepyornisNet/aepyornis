package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/codingsince1985/geo-golang"
	"github.com/jackc/pgx/v5"
	"github.com/restayway/gogis"
)

func mapWorkoutFromSQLC(row sqlc.Workout) *model.Workout {
	var mp model.MetricPreferences
	if len(row.MetricPreferences) > 0 && string(row.MetricPreferences) != "null" {
		_ = json.Unmarshal(row.MetricPreferences, &mp)
	}
	var extraMetrics []string
	if len(row.ExtraMetrics) > 0 && string(row.ExtraMetrics) != "null" {
		_ = json.Unmarshal(row.ExtraMetrics, &extraMetrics)
	}
	var plannedWorkout *model.PlannedWorkout
	if len(row.PlannedWorkout) > 0 && string(row.PlannedWorkout) != "null" {
		var pw model.PlannedWorkout
		if err := json.Unmarshal(row.PlannedWorkout, &pw); err == nil {
			plannedWorkout = &pw
		}
	}
	return &model.Workout{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		PublicUUID:        row.PublicUuid,
		ProfileID:         int64ToUint64(row.ProfileID),
		Date:              row.Date,
		DateEnd:           derefTime(row.DateEnd),
		Visibility:        model.WorkoutVisibility(derefString(row.Visibility)),
		StoreOriginalFile: row.StoreOriginalFile == nil || *row.StoreOriginalFile,
		MetricPreferences: mp,
		Name:              row.Name,
		Creator:           derefString(row.Creator),
		Notes:             derefString(row.Notes),
		Type:              model.AsWorkoutType(derefString(row.Type)),
		SubType:           derefString(row.SubType),
		CustomType:        derefString(row.CustomType),
		StatsID:           int64PtrToUint64Ptr(row.StatsID),
		TotalDistance:     derefFloat64(row.TotalDistance),
		TotalDistance2D:   derefFloat64(row.TotalDistance2D),
		TotalDuration:     time.Duration(derefInt64(row.TotalDuration)),
		PauseDuration:     time.Duration(derefInt64(row.PauseDuration)),
		TotalRepetitions:  int(derefInt64(row.TotalRepetitions)),
		TotalWeight:       derefFloat64(row.TotalWeight),
		ExtraMetrics:      extraMetrics,
		PlannedWorkout:    plannedWorkout,
		Locked:            derefBool(row.Locked),
		Dirty:             derefBool(row.Dirty),
		IsRemote:          row.IsRemote,
		RemoteAPStatusID:  int64PtrToUint64Ptr(row.RemoteApStatusID),
		RemoteURL:         derefString(row.RemoteUrl),
		RemoteFitURL:      derefString(row.RemoteFitUrl),
	}
}

func mapWorkoutStatsFromSQLC(row sqlc.WorkoutStat) *model.WorkoutStats {
	return &model.WorkoutStats{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		MinElevation:           derefFloat64(row.MinElevation),
		MaxElevation:           derefFloat64(row.MaxElevation),
		TotalUp:                derefFloat64(row.TotalUp),
		TotalDown:              derefFloat64(row.TotalDown),
		AverageSlope:           derefFloat64(row.AverageSlope),
		MinSlope:               derefFloat64(row.MinSlope),
		MaxSlope:               derefFloat64(row.MaxSlope),
		AverageSpeed:           derefFloat64(row.AverageSpeed),
		AverageSpeedNoPause:    derefFloat64(row.AverageSpeedNoPause),
		MinSpeed:               derefFloat64(row.MinSpeed),
		MaxSpeed:               derefFloat64(row.MaxSpeed),
		AverageCadence:         derefFloat64(row.AverageCadence),
		MinCadence:             derefFloat64(row.MinCadence),
		MaxCadence:             derefFloat64(row.MaxCadence),
		AverageHeartRate:       derefFloat64(row.AverageHeartRate),
		MinHeartRate:           derefFloat64(row.MinHeartRate),
		MaxHeartRate:           derefFloat64(row.MaxHeartRate),
		AverageRespirationRate: derefFloat64(row.AverageRespirationRate),
		MinRespirationRate:     derefFloat64(row.MinRespirationRate),
		MaxRespirationRate:     derefFloat64(row.MaxRespirationRate),
		AveragePower:           derefFloat64(row.AveragePower),
		MinPower:               derefFloat64(row.MinPower),
		MaxPower:               derefFloat64(row.MaxPower),
		AverageTemperature:     derefFloat64(row.AverageTemperature),
		MinTemperature:         derefFloat64(row.MinTemperature),
		MaxTemperature:         derefFloat64(row.MaxTemperature),
	}
}

func mapWorkoutGeoMetaFromSQLC(row sqlc.WorkoutGeoMetum) *model.WorkoutGeoMeta {
	var addr *geo.Address
	if len(row.Address) > 0 && string(row.Address) != "null" {
		var a geo.Address
		if err := json.Unmarshal(row.Address, &a); err == nil {
			addr = &a
		}
	}
	var ctr model.MapCenter
	if len(row.Center) > 0 && string(row.Center) != "null" {
		_ = json.Unmarshal(row.Center, &ctr)
	}
	return &model.WorkoutGeoMeta{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		Address:       addr,
		AddressString: derefString(row.AddressString),
		Center:        ctr,
		WorkoutID:     int64ToUint64(row.WorkoutID),
	}
}

func mapWorkoutFileFromSQLC(row sqlc.WorkoutFile) *model.WorkoutFile {
	return &model.WorkoutFile{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		Filename:  derefString(row.Filename),
		Content:   row.Content,
		Checksum:  row.Checksum,
		WorkoutID: int64ToUint64(row.WorkoutID),
	}
}

func copyWorkoutRecords(ctx context.Context, tx pgx.Tx, workoutID int64, records []model.WorkoutRecord) error {
	if len(records) == 0 {
		return nil
	}
	rows := make([][]any, len(records))
	for i, rec := range records {
		var em []byte
		if len(rec.ExtraMetrics) > 0 {
			raw, err := json.Marshal(rec.ExtraMetrics)
			if err != nil {
				return err
			}
			em = raw
		}
		var pt any
		if rec.Point != nil && (rec.Point.Lat != 0 || rec.Point.Lng != 0) {
			pt = encodeEWKBPoint(rec.Point.Lat, rec.Point.Lng)
		}
		var t any
		if !rec.Time.IsZero() {
			t = rec.Time
		}
		rows[i] = []any{
			workoutID,
			int64(i),
			t,
			em,
			pt,
			rec.Elevation,
			rec.Distance,
			rec.Distance2D,
			rec.TotalDistance,
			rec.TotalDistance2D,
			int64(rec.Duration),
			int64(rec.TotalDuration),
			rec.SlopeGrade,
			rec.Pause,
		}
	}
	_, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"workout_records"},
		[]string{
			"workout_id", "sort_order", "time", "extra_metrics", "point",
			"elevation", "distance", "distance2_d", "total_distance", "total_distance2_d",
			"duration", "total_duration", "slope_grade", "pause",
		},
		pgx.CopyFromRows(rows),
	)
	return mapDBError(err)
}

func mapWorkoutRecordsFromSQLC(rows []sqlc.ListWorkoutRecordsByWorkoutIDRow) []model.WorkoutRecord {
	out := make([]model.WorkoutRecord, 0, len(rows))
	for _, row := range rows {
		var em model.ExtraMetrics
		if len(row.ExtraMetrics) > 0 && string(row.ExtraMetrics) != "null" {
			_ = json.Unmarshal(row.ExtraMetrics, &em)
		}
		var pt *gogis.Point
		if row.HasPoint {
			pt = &gogis.Point{Lat: row.Lat, Lng: row.Lng}
		}
		out = append(out, model.WorkoutRecord{
			WorkoutID:       int64ToUint64(row.WorkoutID),
			SortOrder:       int(row.SortOrder),
			Time:            derefTime(row.Time),
			ExtraMetrics:    em,
			Point:           pt,
			Elevation:       derefFloat64(row.Elevation),
			Distance:        derefFloat64(row.Distance),
			Distance2D:      derefFloat64(row.Distance2D),
			TotalDistance:   derefFloat64(row.TotalDistance),
			TotalDistance2D: derefFloat64(row.TotalDistance2D),
			Duration:        time.Duration(derefInt64(row.Duration)),
			TotalDuration:   time.Duration(derefInt64(row.TotalDuration)),
			SlopeGrade:      derefFloat64(row.SlopeGrade),
			Pause:           sql.NullBool{Bool: derefBool(row.Pause), Valid: row.Pause != nil},
		})
	}
	return out
}

func insertWorkoutStats(ctx context.Context, q *sqlc.Queries, s *model.WorkoutStats, now time.Time) (int64, error) {
	row, err := q.InsertWorkoutStats(ctx, sqlc.InsertWorkoutStatsParams{
		CreatedAt:              &now,
		UpdatedAt:              &now,
		MinElevation:           &s.MinElevation,
		MaxElevation:           &s.MaxElevation,
		TotalUp:                &s.TotalUp,
		TotalDown:              &s.TotalDown,
		AverageSlope:           &s.AverageSlope,
		MinSlope:               &s.MinSlope,
		MaxSlope:               &s.MaxSlope,
		AverageSpeed:           &s.AverageSpeed,
		AverageSpeedNoPause:    &s.AverageSpeedNoPause,
		MinSpeed:               &s.MinSpeed,
		MaxSpeed:               &s.MaxSpeed,
		AverageCadence:         &s.AverageCadence,
		MinCadence:             &s.MinCadence,
		MaxCadence:             &s.MaxCadence,
		AverageHeartRate:       &s.AverageHeartRate,
		MinHeartRate:           &s.MinHeartRate,
		MaxHeartRate:           &s.MaxHeartRate,
		AverageRespirationRate: &s.AverageRespirationRate,
		MinRespirationRate:     &s.MinRespirationRate,
		MaxRespirationRate:     &s.MaxRespirationRate,
		AveragePower:           &s.AveragePower,
		MinPower:               &s.MinPower,
		MaxPower:               &s.MaxPower,
		AverageTemperature:     &s.AverageTemperature,
		MinTemperature:         &s.MinTemperature,
		MaxTemperature:         &s.MaxTemperature,
	})
	if err != nil {
		return 0, mapDBError(err)
	}
	s.ID = int64ToUint64(row.ID)
	return row.ID, nil
}

func updateWorkoutStats(ctx context.Context, q *sqlc.Queries, s *model.WorkoutStats, now time.Time) error {
	_, err := q.UpdateWorkoutStats(ctx, sqlc.UpdateWorkoutStatsParams{
		ID:                     uint64ToInt64(s.ID),
		UpdatedAt:              &now,
		MinElevation:           &s.MinElevation,
		MaxElevation:           &s.MaxElevation,
		TotalUp:                &s.TotalUp,
		TotalDown:              &s.TotalDown,
		AverageSlope:           &s.AverageSlope,
		MinSlope:               &s.MinSlope,
		MaxSlope:               &s.MaxSlope,
		AverageSpeed:           &s.AverageSpeed,
		AverageSpeedNoPause:    &s.AverageSpeedNoPause,
		MinSpeed:               &s.MinSpeed,
		MaxSpeed:               &s.MaxSpeed,
		AverageCadence:         &s.AverageCadence,
		MinCadence:             &s.MinCadence,
		MaxCadence:             &s.MaxCadence,
		AverageHeartRate:       &s.AverageHeartRate,
		MinHeartRate:           &s.MinHeartRate,
		MaxHeartRate:           &s.MaxHeartRate,
		AverageRespirationRate: &s.AverageRespirationRate,
		MinRespirationRate:     &s.MinRespirationRate,
		MaxRespirationRate:     &s.MaxRespirationRate,
		AveragePower:           &s.AveragePower,
		MinPower:               &s.MinPower,
		MaxPower:               &s.MaxPower,
		AverageTemperature:     &s.AverageTemperature,
		MinTemperature:         &s.MinTemperature,
		MaxTemperature:         &s.MaxTemperature,
	})
	return mapDBError(err)
}

func upsertWorkoutGeoMeta(ctx context.Context, q *sqlc.Queries, wid int64, gm *model.WorkoutGeoMeta, now time.Time) error {
	row, err := q.UpsertWorkoutGeoMeta(ctx, sqlc.UpsertWorkoutGeoMetaParams{
		CreatedAt:     &now,
		UpdatedAt:     &now,
		Address:       marshalNullableJSON(gm.Address),
		AddressString: stringPtr(gm.AddressString),
		Center:        marshalNullableJSON(gm.Center),
		WorkoutID:     wid,
	})
	if err != nil {
		return mapDBError(err)
	}
	gm.ID = int64ToUint64(row.ID)
	gm.WorkoutID = int64ToUint64(row.WorkoutID)
	return nil
}

func marshalExtraMetricsJSON(metrics []string) json.RawMessage {
	if len(metrics) == 0 {
		return nil
	}
	raw, err := json.Marshal(metrics)
	if err != nil {
		return nil
	}
	return json.RawMessage(raw)
}

func parseOrderByAndDir(filters *model.WorkoutFilters) (string, string) {
	orderBy := "date"
	orderDir := "desc"
	if filters != nil {
		if filters.OrderBy != "" {
			orderBy = filters.OrderBy
		}
		if filters.OrderDir == "asc" || filters.OrderDir == "desc" {
			orderDir = filters.OrderDir
		}
	}
	return orderBy, orderDir
}

func mapWorkoutFilterArgs(filters *model.WorkoutFilters) (*string, *string, *time.Time) {
	if filters == nil {
		return nil, nil, nil
	}
	var wt, sub *string
	var since *time.Time
	if filters.Type != "" {
		s := string(filters.Type)
		wt = &s
	}
	if filters.SubType != "" {
		s := filters.SubType
		sub = &s
	}
	if filters.Since != "" && filters.Since != "forever" {
		since = parseSinceTime(filters.Since, time.Now().UTC())
	}
	return wt, sub, since
}

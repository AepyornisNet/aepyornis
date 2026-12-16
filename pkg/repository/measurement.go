package repository

import (
	"context"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Measurement interface {
	CountByUserID(ctx context.Context, userID uint64) (int64, error)
	ListByUserID(ctx context.Context, userID uint64, limit int, offset int) ([]*model.Measurement, error)
	GetByUserIDForDateOrNew(ctx context.Context, userID uint64, date time.Time) (*model.Measurement, error)
	LatestValuesAt(ctx context.Context, userID uint64, at time.Time) (model.MeasurementSnapshot, error)
	Save(ctx context.Context, measurement *model.Measurement) error
	Delete(ctx context.Context, measurement *model.Measurement) error
}

type measurementRepository struct {
	queries *sqlc.Queries
}

func NewMeasurement(injector do.Injector) (Measurement, error) {
	return &measurementRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *measurementRepository) CountByUserID(ctx context.Context, userID uint64) (int64, error) {
	total, err := r.queries.CountMeasurementsByUserID(ctx, uint64ToInt64(userID))
	if err != nil {
		return 0, mapDBError(err)
	}
	return total, nil
}

func (r *measurementRepository) ListByUserID(ctx context.Context, userID uint64, limit int, offset int) ([]*model.Measurement, error) {
	var (
		rows []sqlc.Measurement
		err  error
	)

	if limit > 0 {
		rows, err = r.queries.ListMeasurementsByUserID(ctx, sqlc.ListMeasurementsByUserIDParams{
			UserID: uint64ToInt64(userID),
			Limit:  nonZeroLimit(limit),
			Offset: nonZeroOffset(offset),
		})
	} else {
		rows, err = r.queries.ListAllMeasurementsByUserID(ctx, uint64ToInt64(userID))
	}
	if err != nil {
		return nil, mapDBError(err)
	}

	measurements := make([]*model.Measurement, len(rows))
	for i, row := range rows {
		measurements[i] = mapMeasurementFromSQLC(row)
	}
	return measurements, nil
}

func (r *measurementRepository) GetByUserIDForDateOrNew(ctx context.Context, userID uint64, date time.Time) (*model.Measurement, error) {
	d := model.DateFromTime(date)
	row, err := r.queries.GetMeasurementByUserIDAndDate(ctx, sqlc.GetMeasurementByUserIDAndDateParams{
		UserID: uint64ToInt64(userID),
		Date:   d.Time(),
	})
	if err != nil {
		if errors.Is(mapDBError(err), ErrNotFound) {
			return &model.Measurement{
				UserID: userID,
				Date:   d,
			}, nil
		}
		return nil, mapDBError(err)
	}

	return mapMeasurementFromSQLC(row), nil
}

func (r *measurementRepository) LatestValuesAt(ctx context.Context, userID uint64, at time.Time) (model.MeasurementSnapshot, error) {
	d := model.DateFromTime(at)
	row, err := r.queries.GetLatestMeasurementValuesAt(ctx, sqlc.GetLatestMeasurementValuesAtParams{
		UserID: uint64ToInt64(userID),
		Date:   d.Time(),
	})
	if err != nil {
		return model.MeasurementSnapshot{}, mapDBError(err)
	}

	return model.MeasurementSnapshot{
		Weight:           row.Weight,
		Height:           row.Height,
		FTP:              row.Ftp,
		RestingHeartRate: row.RestingHeartRate,
		MaxHeartRate:     row.MaxHeartRate,
	}, nil
}

func (r *measurementRepository) Save(ctx context.Context, measurement *model.Measurement) error {
	if measurement == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()
	d := model.DateFromTime(measurement.Date.Time())
	row, err := r.queries.UpsertMeasurement(ctx, sqlc.UpsertMeasurementParams{
		CreatedAt:        &now,
		UpdatedAt:        &now,
		Date:             d.Time(),
		Weight:           ptrFloat64(measurement.Weight),
		Height:           ptrFloat64(measurement.Height),
		Steps:            ptrFloat64(measurement.Steps),
		Ftp:              ptrFloat64(measurement.FTP),
		RestingHeartRate: ptrFloat64(measurement.RestingHeartRate),
		MaxHeartRate:     ptrFloat64(measurement.MaxHeartRate),
		UserID:           uint64ToInt64(measurement.UserID),
	})
	if err != nil {
		return mapDBError(err)
	}

	*measurement = *mapMeasurementFromSQLC(row)
	return nil
}

func (r *measurementRepository) Delete(ctx context.Context, measurement *model.Measurement) error {
	if measurement == nil || measurement.ID == 0 {
		return ErrInvalidInput
	}
	return mapDBError(r.queries.DeleteMeasurementByID(ctx, sqlc.DeleteMeasurementByIDParams{
		ID:     uint64ToInt64(measurement.ID),
		UserID: uint64ToInt64(measurement.UserID),
	}))
}

func mapMeasurementFromSQLC(row sqlc.Measurement) *model.Measurement {
	return &model.Measurement{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		Date:             model.DateFromTime(row.Date),
		Weight:           derefFloat64(row.Weight),
		Height:           derefFloat64(row.Height),
		Steps:            derefFloat64(row.Steps),
		FTP:              derefFloat64(row.Ftp),
		RestingHeartRate: derefFloat64(row.RestingHeartRate),
		MaxHeartRate:     derefFloat64(row.MaxHeartRate),
		UserID:           uint64(row.UserID),
	}
}

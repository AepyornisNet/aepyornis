package repository

import (
	"context"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/samber/do/v2"
)

type Equipment interface {
	GetByProfileID(ctx context.Context, profileID uint64, id uint64) (*model.Equipment, error)
	GetByProfileIDs(ctx context.Context, profileID uint64, ids []uint64) ([]*model.Equipment, error)
	CountByProfileID(ctx context.Context, profileID uint64) (int64, error)
	ListByProfileID(ctx context.Context, profileID uint64, limit int, offset int) ([]*model.Equipment, error)
	Save(ctx context.Context, e *model.Equipment) error
	Delete(ctx context.Context, e *model.Equipment) error
}

type equipmentRepository struct {
	queries *sqlc.Queries
}

func NewEquipment(injector do.Injector) (Equipment, error) {
	return &equipmentRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *equipmentRepository) GetByProfileID(ctx context.Context, profileID uint64, id uint64) (*model.Equipment, error) {
	row, err := r.queries.GetEquipmentByProfileAndID(ctx, sqlc.GetEquipmentByProfileAndIDParams{
		ProfileID: uint64ToInt64(profileID),
		ID:        uint64ToInt64(id),
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	equipment, err := mapEquipmentFromSQLC(row)
	if err != nil {
		return nil, err
	}

	workoutRows, err := r.queries.ListEquipmentWorkoutsSummary(ctx, row.ID)
	if err != nil {
		return nil, mapDBError(err)
	}

	equipment.Workouts = make([]model.Workout, len(workoutRows))
	for i, wr := range workoutRows {
		equipment.Workouts[i] = model.Workout{
			Model:            model.Model{ID: uint64(wr.ID)},
			Date:             wr.Date,
			Type:             model.WorkoutType(derefString(wr.Type)),
			TotalDistance:    derefFloat64(wr.TotalDistance),
			TotalDuration:    time.Duration(derefInt64(wr.TotalDuration)),
			TotalRepetitions: int(derefInt64(wr.TotalRepetitions)),
		}
	}

	return equipment, nil
}

func (r *equipmentRepository) GetByProfileIDs(ctx context.Context, profileID uint64, ids []uint64) ([]*model.Equipment, error) {
	if len(ids) == 0 {
		return []*model.Equipment{}, nil
	}

	rows, err := r.queries.ListEquipmentByProfileAndIDs(ctx, sqlc.ListEquipmentByProfileAndIDsParams{
		ProfileID: uint64ToInt64(profileID),
		Column2:   uint64SliceToInt64(ids),
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	result := make([]*model.Equipment, len(rows))
	for i, row := range rows {
		e, err := mapEquipmentFromSQLC(row)
		if err != nil {
			return nil, err
		}
		result[i] = e
	}
	return result, nil
}

func (r *equipmentRepository) CountByProfileID(ctx context.Context, profileID uint64) (int64, error) {
	total, err := r.queries.CountEquipmentByProfileID(ctx, uint64ToInt64(profileID))
	if err != nil {
		return 0, mapDBError(err)
	}
	return total, nil
}

func (r *equipmentRepository) ListByProfileID(ctx context.Context, profileID uint64, limit int, offset int) ([]*model.Equipment, error) {
	var (
		rows []sqlc.Equipment
		err  error
	)

	if limit > 0 {
		rows, err = r.queries.ListEquipmentByProfileID(ctx, sqlc.ListEquipmentByProfileIDParams{
			ProfileID: uint64ToInt64(profileID),
			Limit:     nonZeroLimit(limit),
			Offset:    nonZeroOffset(offset),
		})
	} else {
		rows, err = r.queries.ListAllEquipmentByProfileID(ctx, uint64ToInt64(profileID))
	}
	if err != nil {
		return nil, mapDBError(err)
	}

	result := make([]*model.Equipment, len(rows))
	for i, row := range rows {
		e, err := mapEquipmentFromSQLC(row)
		if err != nil {
			return nil, err
		}
		result[i] = e
	}
	return result, nil
}

func (r *equipmentRepository) Save(ctx context.Context, e *model.Equipment) error {
	if e == nil {
		return ErrInvalidInput
	}

	defaultFor := e.DefaultFor
	if defaultFor == nil {
		defaultFor = []model.WorkoutType{}
	}
	defaultForJSON, err := marshalJSON(defaultFor)
	if err != nil {
		return err
	}

	now := time.Now().UTC()

	if e.ID == 0 {
		row, err := r.queries.CreateEquipment(ctx, sqlc.CreateEquipmentParams{
			CreatedAt:   &now,
			UpdatedAt:   &now,
			Name:        e.Name,
			Description: ptrString(e.Description),
			DefaultFor:  defaultForJSON,
			ProfileID:   uint64ToInt64(e.ProfileID),
			Active:      ptrBool(e.Active),
			Notes:       ptrString(e.Notes),
		})
		if err != nil {
			return mapDBError(err)
		}
		mapped, err := mapEquipmentFromSQLC(row)
		if err != nil {
			return err
		}
		*e = *mapped
		return nil
	}

	row, err := r.queries.UpdateEquipment(ctx, sqlc.UpdateEquipmentParams{
		ID:          uint64ToInt64(e.ID),
		UpdatedAt:   &now,
		Name:        e.Name,
		Description: ptrString(e.Description),
		DefaultFor:  defaultForJSON,
		ProfileID:   uint64ToInt64(e.ProfileID),
		Active:      ptrBool(e.Active),
		Notes:       ptrString(e.Notes),
	})
	if err != nil {
		return mapDBError(err)
	}
	mapped, err := mapEquipmentFromSQLC(row)
	if err != nil {
		return err
	}
	*e = *mapped
	return nil
}

func (r *equipmentRepository) Delete(ctx context.Context, e *model.Equipment) error {
	if e == nil || e.ID == 0 {
		return ErrInvalidInput
	}
	return mapDBError(r.queries.DeleteEquipmentByID(ctx, sqlc.DeleteEquipmentByIDParams{
		ID:        uint64ToInt64(e.ID),
		ProfileID: uint64ToInt64(e.ProfileID),
	}))
}

func mapEquipmentFromSQLC(row sqlc.Equipment) (*model.Equipment, error) {
	defaultFor, err := unmarshalJSON[[]model.WorkoutType](row.DefaultFor)
	if err != nil {
		return nil, err
	}
	return &model.Equipment{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		Name:        row.Name,
		Description: derefString(row.Description),
		DefaultFor:  defaultFor,
		ProfileID:   uint64(row.ProfileID),
		Active:      derefBool(row.Active),
		Notes:       derefString(row.Notes),
	}, nil
}

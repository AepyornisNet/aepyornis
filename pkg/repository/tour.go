package repository

import (
	"context"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/samber/do/v2"
)

const (
	tourTrackTolerance   = 0.0005
	tourMaxTracksPerTour = 500
	tourListMaxLimit     = 100
)

// TourListQuery describes filters for listing tours visible to a viewer.
type TourListQuery struct {
	ViewerProfileID uint64
	ViewerIsAdmin   bool
	Search          string
	Limit           int
	Offset          int
}

type Tour interface {
	GetByID(ctx context.Context, id uint64) (*model.Tour, error)
	GetByProfileAndID(ctx context.Context, profileID uint64, id uint64) (*model.Tour, error)
	CountByViewer(ctx context.Context, viewerProfileID uint64, isAdmin bool, search string) (int64, error)
	ListForViewer(ctx context.Context, q TourListQuery) ([]*model.Tour, error)
	Save(ctx context.Context, t *model.Tour) error
	Delete(ctx context.Context, profileID uint64, id uint64) error

	ListWorkouts(ctx context.Context, tourID uint64) ([]*model.Workout, error)
	AddWorkouts(ctx context.Context, tourID uint64, workoutIDs []uint64) error
	RemoveWorkouts(ctx context.Context, tourID uint64, workoutIDs []uint64) error
	GetTracks(ctx context.Context, tourID uint64) ([]HeatmapTrack, error)
	GetStats(ctx context.Context, tourID uint64) (*model.TourStats, error)
	GetStatistics(ctx context.Context, profileID uint64) (*model.TourStatistics, error)
}

type tourRepository struct {
	queries *sqlc.Queries
}

func NewTour(injector do.Injector) (Tour, error) {
	return &tourRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *tourRepository) GetByID(ctx context.Context, id uint64) (*model.Tour, error) {
	row, err := r.queries.GetTourByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapTourFromSQLC(row)
}

func (r *tourRepository) GetByProfileAndID(ctx context.Context, profileID uint64, id uint64) (*model.Tour, error) {
	row, err := r.queries.GetTourByProfileAndID(ctx, sqlc.GetTourByProfileAndIDParams{
		ID:        uint64ToInt64(id),
		ProfileID: uint64ToInt64(profileID),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapTourFromSQLC(row)
}

func (r *tourRepository) CountByViewer(ctx context.Context, viewerProfileID uint64, isAdmin bool, search string) (int64, error) {
	total, err := r.queries.CountToursByProfileID(ctx, sqlc.CountToursByProfileIDParams{
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   isAdmin,
		Search:          ptrString(search),
	})
	if err != nil {
		return 0, mapDBError(err)
	}
	return total, nil
}

func (r *tourRepository) ListForViewer(ctx context.Context, q TourListQuery) ([]*model.Tour, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > tourListMaxLimit {
		limit = tourListMaxLimit
	}

	rows, err := r.queries.ListTours(ctx, sqlc.ListToursParams{
		ViewerProfileID: uint64ToInt64(q.ViewerProfileID),
		ViewerIsAdmin:   q.ViewerIsAdmin,
		Search:          ptrString(q.Search),
		LimitRows:       int32(limit),
		OffsetRows:      nonZeroOffset(q.Offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	result := make([]*model.Tour, 0, len(rows))
	for _, row := range rows {
		tour, err := mapTourListRowFromSQLC(row)
		if err != nil {
			return nil, err
		}
		result = append(result, tour)
	}
	return result, nil
}

func (r *tourRepository) Save(ctx context.Context, t *model.Tour) error {
	if t == nil {
		return ErrInvalidInput
	}

	now := time.Now().UTC()

	if t.ID == 0 {
		row, err := r.queries.CreateTour(ctx, sqlc.CreateTourParams{
			CreatedAt:   now,
			UpdatedAt:   now,
			ProfileID:   uint64ToInt64(t.ProfileID),
			Name:        t.Name,
			Description: ptrString(t.Description),
			Visibility:  string(t.Visibility),
		})
		if err != nil {
			return mapDBError(err)
		}
		mapped, err := mapTourFromSQLC(row)
		if err != nil {
			return err
		}
		*t = *mapped
		return nil
	}

	row, err := r.queries.UpdateTour(ctx, sqlc.UpdateTourParams{
		ID:          uint64ToInt64(t.ID),
		UpdatedAt:   now,
		Name:        t.Name,
		Description: ptrString(t.Description),
		Visibility:  string(t.Visibility),
	})
	if err != nil {
		return mapDBError(err)
	}
	mapped, err := mapTourFromSQLC(row)
	if err != nil {
		return err
	}
	*t = *mapped
	return nil
}

func (r *tourRepository) Delete(ctx context.Context, profileID uint64, id uint64) error {
	deleted, err := r.queries.DeleteTour(ctx, sqlc.DeleteTourParams{
		ID:        uint64ToInt64(id),
		ProfileID: uint64ToInt64(profileID),
	})
	if err != nil {
		return mapDBError(err)
	}
	if deleted == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *tourRepository) ListWorkouts(ctx context.Context, tourID uint64) ([]*model.Workout, error) {
	rows, err := r.queries.GetTourWorkouts(ctx, uint64ToInt64(tourID))
	if err != nil {
		return nil, mapDBError(err)
	}

	wids := make([]int64, len(rows))
	statsIDs := make([]int64, 0, len(rows))
	for i, row := range rows {
		wids[i] = row.ID
		if row.StatsID != nil {
			statsIDs = append(statsIDs, *row.StatsID)
		}
	}

	statsMap := make(map[uint64]*model.WorkoutStats, len(statsIDs))
	if len(statsIDs) > 0 {
		if statsRows, sErr := r.queries.GetWorkoutStatsByIDs(ctx, statsIDs); sErr == nil {
			for _, sr := range statsRows {
				st := mapWorkoutStatsFromSQLC(sr)
				statsMap[st.ID] = st
			}
		}
	}

	geoMap := make(map[uint64]*model.WorkoutGeoMeta, len(rows))
	if geoRows, gErr := r.queries.GetWorkoutGeoMetaByWorkoutIDs(ctx, wids); gErr == nil {
		for _, gr := range geoRows {
			gm := mapWorkoutGeoMetaFromSQLC(gr)
			geoMap[gm.WorkoutID] = gm
		}
	}

	result := make([]*model.Workout, 0, len(rows))
	for _, row := range rows {
		w := mapWorkoutFromSQLC(row)
		if w.StatsID != nil {
			w.Stats = statsMap[*w.StatsID]
		}
		if gm, ok := geoMap[w.ID]; ok {
			w.Data = gm
		}
		result = append(result, w)
	}
	return result, nil
}

func (r *tourRepository) AddWorkouts(ctx context.Context, tourID uint64, workoutIDs []uint64) error {
	for _, workoutID := range workoutIDs {
		if workoutID == 0 {
			continue
		}
		err := r.queries.AddWorkoutsToTour(ctx, sqlc.AddWorkoutsToTourParams{
			TourID:    uint64ToInt64(tourID),
			WorkoutID: uint64ToInt64(workoutID),
		})
		if err != nil {
			return mapDBError(err)
		}
	}
	return nil
}

func (r *tourRepository) RemoveWorkouts(ctx context.Context, tourID uint64, workoutIDs []uint64) error {
	if len(workoutIDs) == 0 {
		return nil
	}
	return mapDBError(r.queries.DeleteWorkoutsFromTour(ctx, sqlc.DeleteWorkoutsFromTourParams{
		TourID:  uint64ToInt64(tourID),
		Column2: uint64SliceToInt64(workoutIDs),
	}))
}

func (r *tourRepository) GetTracks(ctx context.Context, tourID uint64) ([]HeatmapTrack, error) {
	rows, err := r.queries.GetTourWorkoutTracks(ctx, sqlc.GetTourWorkoutTracksParams{
		TourID:    uint64ToInt64(tourID),
		Tolerance: tourTrackTolerance,
	})
	if err != nil {
		return nil, mapDBError(err)
	}

	out := make([]HeatmapTrack, 0, len(rows))
	for _, row := range rows {
		if row.Polyline == "" {
			continue
		}
		out = append(out, HeatmapTrack{
			ID:            int64ToUint64(row.ID),
			PublicUUID:    row.PublicUuid,
			Name:          row.Name,
			Type:          row.Type,
			SubType:       row.SubType,
			Date:          row.Date,
			TotalDistance: row.TotalDistance,
			TotalDuration: time.Duration(row.TotalDuration),
			Polyline:      row.Polyline,
		})
	}
	if len(out) > tourMaxTracksPerTour {
		out = out[:tourMaxTracksPerTour]
	}
	return out, nil
}

func (r *tourRepository) GetStats(ctx context.Context, tourID uint64) (*model.TourStats, error) {
	row, err := r.queries.GetTourStats(ctx, uint64ToInt64(tourID))
	if err != nil {
		return nil, mapDBError(err)
	}

	return &model.TourStats{
		WorkoutCount:  row.WorkoutCount,
		TotalDistance: row.TotalDistance,
		TotalDuration: time.Duration(row.TotalDuration),
		TotalUp:       row.TotalUp,
		TotalDown:     row.TotalDown,
		FirstDate:     pgTimestampToTime(row.FirstDate),
		LastDate:      pgTimestampToTime(row.LastDate),
	}, nil
}

// pgTimestampToTime converts a nullable pgtype.Timestamp to a time.Time,
// returning the zero value when the timestamp is NULL.
func pgTimestampToTime(ts pgtype.Timestamp) time.Time {
	if !ts.Valid {
		return time.Time{}
	}
	return ts.Time
}

func (r *tourRepository) GetStatistics(ctx context.Context, profileID uint64) (*model.TourStatistics, error) {
	row, err := r.queries.GetTourStatistics(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}

	return &model.TourStatistics{
		TourCount:     row.TourCount,
		WorkoutCount:  row.WorkoutCount,
		TotalDistance: row.TotalDistance,
		TotalDuration: time.Duration(row.TotalDuration),
		TotalUp:       row.TotalUp,
		TotalDown:     row.TotalDown,
	}, nil
}

func mapTourFromSQLC(row sqlc.Tour) (*model.Tour, error) {
	return &model.Tour{
		Model: model.Model{
			ID:        uint64(row.ID),
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		},
		Name:        row.Name,
		Description: derefString(row.Description),
		Visibility:  model.TourVisibility(row.Visibility),
		ProfileID:   uint64(row.ProfileID),
	}, nil
}

func mapTourListRowFromSQLC(row sqlc.ListToursRow) (*model.Tour, error) {
	tour, err := mapTourFromSQLC(sqlc.Tour{
		ID:          row.ID,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
		ProfileID:   row.ProfileID,
		Name:        row.Name,
		Description: row.Description,
		Visibility:  row.Visibility,
	})
	if err != nil {
		return nil, err
	}
	tour.WorkoutCount = row.WorkoutCount
	tour.Stats = &model.TourStats{
		WorkoutCount:  row.WorkoutCount,
		TotalDistance: row.TotalDistance,
		TotalDuration: time.Duration(row.TotalDuration),
		TotalUp:       row.TotalUp,
		TotalDown:     row.TotalDown,
		FirstDate:     pgTimestampToTime(row.FirstDate),
		LastDate:      pgTimestampToTime(row.LastDate),
	}
	return tour, nil
}

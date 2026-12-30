package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db"
	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/samber/do/v2"
)

type HeatmapBounds struct {
	MinLat float64
	MinLng float64
	MaxLat float64
	MaxLng float64
}

type CoordinatePoint struct {
	Lat    float64
	Lng    float64
	Weight int64
}

type HeatmapTrack struct {
	ID            uint64
	PublicUUID    string
	Name          string
	Type          string
	SubType       string
	Date          time.Time
	TotalDistance float64
	TotalDuration time.Duration
	Polyline      string
}

type WorkoutFilterOptions struct {
	Types          []model.WorkoutType
	SubTypes       []string
	SubTypesByType map[string][]string
}

type Workout interface {
	GetByProfileID(ctx context.Context, profileID uint64, id uint64) (*model.Workout, error)
	ListByProfileID(ctx context.Context, profileID uint64) ([]*model.Workout, error)
	ListByProfileIDWithDetails(ctx context.Context, profileID uint64) ([]*model.Workout, error)
	CountByProfileAndFilters(ctx context.Context, profileID uint64, filters *model.WorkoutFilters) (int64, error)
	ListByProfileAndFilters(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, limit int, offset int) ([]*model.Workout, error)
	GetByIDForRead(ctx context.Context, id uint64, withRouteSegmentMatches bool) (*model.Workout, error)
	GetByPublicUUIDForRead(ctx context.Context, publicUUID uuid.UUID, withRouteSegmentMatches bool) (*model.Workout, error)
	GetDetailsByID(ctx context.Context, id uint64) (*model.Workout, error)
	GetByRemoteAPStatusID(ctx context.Context, apStatusID uint64) (*model.Workout, error)
	GetByProfileAndDate(ctx context.Context, profileID uint64, date time.Time) (*model.Workout, error)
	DeleteRemoteByAPStatusID(ctx context.Context, apStatusID uint64) error
	ListByIDsForProfile(ctx context.Context, profileID uint64, ids []uint64, withFile bool) ([]*model.Workout, error)
	ListCalendar(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, start, end time.Time) ([]*model.Workout, error)
	GetFilterOptions(ctx context.Context, profileID uint64) (WorkoutFilterOptions, error)
	CountRecentFeed(ctx context.Context, viewerProfileID uint64, scope string) (int64, error)
	ListRecentFeed(ctx context.Context, viewerProfileID uint64, scope string, limit, offset int) ([]*model.Workout, error)
	ListAllIDs(ctx context.Context) ([]uint64, error)

	Create(ctx context.Context, w *model.Workout) error
	Save(ctx context.Context, w *model.Workout) error
	Delete(ctx context.Context, workoutID uint64) error
	SetDirty(ctx context.Context, workoutID uint64, dirty bool) error
	ReplaceEquipment(ctx context.Context, workoutID uint64, equipmentIDs []uint64) error
	AppendEquipmentToWorkouts(ctx context.Context, workoutIDs, equipmentIDs []uint64) error
	PurgeDisabledData(ctx context.Context, w *model.Workout, prefs model.MetricPreferences) error
	UpdateIntervalRecords(ctx context.Context, workoutID uint64, records []*model.WorkoutIntervalBest) error

	GetCoordinates(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, bounds *HeatmapBounds) ([]CoordinatePoint, error)
	GetAggregatedCoordinates(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, bounds *HeatmapBounds, cellSize float64) ([]CoordinatePoint, error)
	GetHeatmapTracks(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, tolerance float64) ([]HeatmapTrack, error)
	GetGeoMetaByID(ctx context.Context, geoMetaID uint64) (*model.WorkoutGeoMeta, error)
	SaveGeoMeta(ctx context.Context, gm *model.WorkoutGeoMeta) error
	GetRouteImageAttachment(ctx context.Context, workoutID uint64) (*model.WorkoutAttachment, error)
	GetAttachmentByID(ctx context.Context, workoutID, attachmentID uint64) (*model.WorkoutAttachment, error)
	UpsertRouteImageAttachment(ctx context.Context, workoutID uint64, filename, contentType string, content []byte, checksum []byte) (*model.WorkoutAttachment, error)
	DeleteRouteImageAttachment(ctx context.Context, workoutID uint64) error
	CountImageAttachments(ctx context.Context, workoutID uint64) (int64, error)
	AddImageAttachment(ctx context.Context, workoutID uint64, filename, contentType string, content, checksum []byte) (*model.WorkoutAttachment, error)
	DeleteImageAttachment(ctx context.Context, workoutID, attachmentID uint64) error
	ReplaceImageAttachments(ctx context.Context, workoutID uint64, images []model.WorkoutAttachment) error
	CanRead(ctx context.Context, viewer *model.User, workoutID uint64) (bool, error)
	AudienceMap(ctx context.Context, viewer *model.User, workouts []*model.Workout) (map[uint64]model.WorkoutVisibility, error)
}

type workoutRepository struct {
	queries     *sqlc.Queries
	txm         db.TxManager
	profileRepo Profile
}

func NewWorkout(injector do.Injector) (Workout, error) {
	return &workoutRepository{
		queries:     do.MustInvoke[*sqlc.Queries](injector),
		txm:         do.MustInvoke[db.TxManager](injector),
		profileRepo: do.MustInvoke[Profile](injector),
	}, nil
}

func (r *workoutRepository) GetByProfileID(ctx context.Context, profileID uint64, id uint64) (*model.Workout, error) {
	w, err := r.GetDetailsByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if w.ProfileID != profileID {
		return nil, ErrNotFound
	}
	return w, nil
}

func (r *workoutRepository) ListByProfileID(ctx context.Context, profileID uint64) ([]*model.Workout, error) {
	rows, err := r.queries.ListWorkoutsByProfile(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateWorkoutsList(ctx, rows, false, false)
}

func (r *workoutRepository) ListByProfileIDWithDetails(ctx context.Context, profileID uint64) ([]*model.Workout, error) {
	rows, err := r.queries.ListWorkoutsByProfile(ctx, uint64ToInt64(profileID))
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]*model.Workout, 0, len(rows))
	for _, row := range rows {
		w := mapWorkoutFromSQLC(row)
		r.hydrateWorkoutDetails(ctx, w, true, false)
		out = append(out, w)
	}
	return out, nil
}

func (r *workoutRepository) CountByProfileAndFilters(ctx context.Context, profileID uint64, filters *model.WorkoutFilters) (int64, error) {
	wt, sub, since := mapWorkoutFilterArgs(filters)
	count, err := r.queries.CountWorkoutsByProfileAndFilters(ctx, sqlc.CountWorkoutsByProfileAndFiltersParams{
		TargetProfileID: uint64ToInt64(profileID),
		ViewerProfileID: uint64ToInt64(profileID),
		ViewerIsAdmin:   true,
		WorkoutType:     wt,
		SubType:         sub,
		Since:           since,
	})
	return count, mapDBError(err)
}

func (r *workoutRepository) ListByProfileAndFilters(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, limit int, offset int) ([]*model.Workout, error) {
	wt, sub, since := mapWorkoutFilterArgs(filters)
	orderBy, orderDir := parseOrderByAndDir(filters)
	if limit <= 0 {
		limit = 10000
	}
	rows, err := r.queries.ListWorkoutsByProfileAndFilters(ctx, sqlc.ListWorkoutsByProfileAndFiltersParams{
		TargetProfileID: uint64ToInt64(profileID),
		ViewerProfileID: uint64ToInt64(profileID),
		ViewerIsAdmin:   true,
		WorkoutType:     wt,
		SubType:         sub,
		Since:           since,
		OrderBy:         orderBy,
		OrderDir:        orderDir,
		LimitRows:       int32(limit),
		OffsetRows:      int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateWorkoutsList(ctx, rows, true, true)
}

func (r *workoutRepository) GetByIDForRead(ctx context.Context, id uint64, withRouteSegmentMatches bool) (*model.Workout, error) {
	row, err := r.queries.GetWorkoutByID(ctx, uint64ToInt64(id))
	if err != nil {
		return nil, mapDBError(err)
	}
	w := mapWorkoutFromSQLC(row)
	r.hydrateWorkoutDetails(ctx, w, true, withRouteSegmentMatches)
	if w.ProfileID != 0 {
		if p, pErr := r.profileRepo.GetByID(ctx, w.ProfileID); pErr == nil {
			w.Profile = p
		}
	}
	return w, nil
}

func (r *workoutRepository) GetByPublicUUIDForRead(ctx context.Context, publicUUID uuid.UUID, withRouteSegmentMatches bool) (*model.Workout, error) {
	if publicUUID == uuid.Nil {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetWorkoutByPublicUUID(ctx, publicUUID)
	if err != nil {
		return nil, mapDBError(err)
	}
	w := mapWorkoutFromSQLC(row)
	r.hydrateWorkoutDetails(ctx, w, true, withRouteSegmentMatches)
	if w.ProfileID != 0 {
		if p, pErr := r.profileRepo.GetByID(ctx, w.ProfileID); pErr == nil {
			w.Profile = p
		}
	}
	return w, nil
}

func (r *workoutRepository) GetDetailsByID(ctx context.Context, id uint64) (*model.Workout, error) {
	return r.GetByIDForRead(ctx, id, false)
}

func (r *workoutRepository) GetByRemoteAPStatusID(ctx context.Context, apStatusID uint64) (*model.Workout, error) {
	if apStatusID == 0 {
		return nil, ErrInvalidInput
	}
	id := uint64ToInt64(apStatusID)
	row, err := r.queries.GetWorkoutByRemoteAPStatusID(ctx, &id)
	if err != nil {
		return nil, mapDBError(err)
	}
	w := mapWorkoutFromSQLC(row)
	r.hydrateWorkoutDetails(ctx, w, false, false)
	return w, nil
}

func (r *workoutRepository) GetByProfileAndDate(ctx context.Context, profileID uint64, date time.Time) (*model.Workout, error) {
	if profileID == 0 || date.IsZero() {
		return nil, ErrInvalidInput
	}
	row, err := r.queries.GetWorkoutByProfileAndDate(ctx, sqlc.GetWorkoutByProfileAndDateParams{
		ProfileID: uint64ToInt64(profileID),
		Date:      date,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapWorkoutFromSQLC(row), nil
}

func (r *workoutRepository) DeleteRemoteByAPStatusID(ctx context.Context, apStatusID uint64) error {
	w, err := r.GetByRemoteAPStatusID(ctx, apStatusID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	if !w.IsRemote {
		return nil
	}
	return r.Delete(ctx, w.ID)
}

func (r *workoutRepository) ListByIDsForProfile(ctx context.Context, profileID uint64, ids []uint64, withFile bool) ([]*model.Workout, error) {
	if len(ids) == 0 {
		return []*model.Workout{}, nil
	}
	rows, err := r.queries.ListWorkoutsByIDsAndProfile(ctx, sqlc.ListWorkoutsByIDsAndProfileParams{
		ProfileID: uint64ToInt64(profileID),
		Column2:   uint64SliceToInt64(ids),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateWorkoutsList(ctx, rows, withFile, false)
}

func (r *workoutRepository) ListCalendar(ctx context.Context, targetProfileID, viewerProfileID uint64, viewerIsAdmin bool, start, end time.Time) ([]*model.Workout, error) {
	rows, err := r.queries.ListWorkoutCalendar(ctx, sqlc.ListWorkoutCalendarParams{
		TargetProfileID: uint64ToInt64(targetProfileID),
		StartDate:       start,
		EndDate:         end,
		ViewerProfileID: uint64ToInt64(viewerProfileID),
		ViewerIsAdmin:   viewerIsAdmin,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateWorkoutsList(ctx, rows, false, false)
}

func (r *workoutRepository) GetFilterOptions(ctx context.Context, profileID uint64) (WorkoutFilterOptions, error) {
	rawTypes, err := r.queries.ListWorkoutTypesByProfile(ctx, uint64ToInt64(profileID))
	if err != nil {
		return WorkoutFilterOptions{}, mapDBError(err)
	}
	rawSubTypes, err := r.queries.ListWorkoutSubTypesByProfile(ctx, uint64ToInt64(profileID))
	if err != nil {
		return WorkoutFilterOptions{}, mapDBError(err)
	}
	rawPairs, err := r.queries.ListWorkoutTypeSubTypesByProfile(ctx, uint64ToInt64(profileID))
	if err != nil {
		return WorkoutFilterOptions{}, mapDBError(err)
	}
	types := make([]model.WorkoutType, 0, len(rawTypes))
	for _, t := range rawTypes {
		if t != nil && *t != "" {
			types = append(types, model.AsWorkoutType(*t))
		}
	}
	subTypes := make([]string, 0, len(rawSubTypes))
	for _, st := range rawSubTypes {
		if st != nil && *st != "" {
			subTypes = append(subTypes, *st)
		}
	}
	subTypesByType := make(map[string][]string)
	for _, p := range rawPairs {
		subTypesByType[p.Type] = append(subTypesByType[p.Type], p.SubType)
	}
	return WorkoutFilterOptions{Types: types, SubTypes: subTypes, SubTypesByType: subTypesByType}, nil
}

func (r *workoutRepository) CountRecentFeed(ctx context.Context, viewerProfileID uint64, scope string) (int64, error) {
	if scope == "global" {
		c, err := r.queries.CountRecentFeedGlobal(ctx, uint64ToInt64(viewerProfileID))
		return c, mapDBError(err)
	}
	c, err := r.queries.CountRecentFeedFollowing(ctx, uint64ToInt64(viewerProfileID))
	return c, mapDBError(err)
}

func (r *workoutRepository) ListRecentFeed(ctx context.Context, viewerProfileID uint64, scope string, limit, offset int) ([]*model.Workout, error) {
	if limit <= 0 {
		limit = 20
	}
	var rows []sqlc.Workout
	var err error
	if scope == "global" {
		rows, err = r.queries.ListRecentFeedGlobal(ctx, sqlc.ListRecentFeedGlobalParams{
			ViewerProfileID: uint64ToInt64(viewerProfileID),
			LimitRows:       int32(limit),
			OffsetRows:      int32(offset),
		})
	} else {
		rows, err = r.queries.ListRecentFeedFollowing(ctx, sqlc.ListRecentFeedFollowingParams{
			ViewerProfileID: uint64ToInt64(viewerProfileID),
			LimitRows:       int32(limit),
			OffsetRows:      int32(offset),
		})
	}
	if err != nil {
		return nil, mapDBError(err)
	}
	return r.hydrateWorkoutsList(ctx, rows, false, true)
}

func (r *workoutRepository) ListAllIDs(ctx context.Context) ([]uint64, error) {
	ids, err := r.queries.ListAllWorkoutIDs(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]uint64, len(ids))
	for i, id := range ids {
		out[i] = int64ToUint64(id)
	}
	return out, nil
}

func (r *workoutRepository) Create(ctx context.Context, w *model.Workout) error {
	if w == nil || w.ProfileID == 0 {
		return ErrInvalidInput
	}
	return r.txm.WithPgxTx(ctx, func(txCtx context.Context, tx pgx.Tx, q *sqlc.Queries) error {
		now := time.Now().UTC()
		var statsID *int64
		if w.Stats != nil {
			sid, err := insertWorkoutStats(txCtx, q, w.Stats, now)
			if err != nil {
				return err
			}
			statsID = &sid
			u := int64ToUint64(sid)
			w.StatsID = &u
		}
		vis := string(w.Visibility)
		if vis == "" {
			vis = string(model.WorkoutVisibilityFollowers)
		}
		mpJSON, _ := marshalOptionalJSON(w.MetricPreferences)
		var plannedJSON json.RawMessage
		if w.PlannedWorkout != nil {
			plannedJSON, _ = marshalOptionalJSON(w.PlannedWorkout)
		}
		wt := string(w.Type)
		dur := int64(w.TotalDuration)
		pause := int64(w.PauseDuration)
		reps := int64(w.TotalRepetitions)

		if w.PublicUUID == uuid.Nil {
			w.PublicUUID = uuid.New()
		}
		row, err := q.CreateWorkout(txCtx, sqlc.CreateWorkoutParams{
			CreatedAt:         &now,
			UpdatedAt:         &now,
			ProfileID:         uint64ToInt64(w.ProfileID),
			Date:              w.Date,
			DateEnd:           optionalTimePtr(w.DateEnd),
			Visibility:        &vis,
			StoreOriginalFile: &w.StoreOriginalFile,
			MetricPreferences: mpJSON,
			Name:              w.Name,
			Creator:           stringPtr(w.Creator),
			Notes:             stringPtr(w.Notes),
			Type:              &wt,
			SubType:           stringPtr(w.SubType),
			CustomType:        stringPtr(w.CustomType),
			StatsID:           statsID,
			TotalDistance:     &w.TotalDistance,
			TotalDistance2D:   &w.TotalDistance2D,
			TotalDuration:     &dur,
			PauseDuration:     &pause,
			TotalRepetitions:  &reps,
			TotalWeight:       &w.TotalWeight,
			ExtraMetrics:      marshalExtraMetricsJSON(w.ExtraMetrics),
			Locked:            &w.Locked,
			Dirty:             &w.Dirty,
			IsRemote:          w.IsRemote,
			RemoteApStatusID:  uint64PtrToInt64Ptr(w.RemoteAPStatusID),
			RemoteUrl:         stringPtr(w.RemoteURL),
			RemoteFitUrl:      stringPtr(w.RemoteFitURL),
			PublicUuid:        w.PublicUUID,
			PlannedWorkout:    plannedJSON,
		})
		if err != nil {
			if errors.Is(mapDBError(err), ErrConflict) {
				return model.ErrWorkoutAlreadyExists
			}
			return mapDBError(err)
		}
		w.ID = int64ToUint64(row.ID)
		w.CreatedAt = derefTime(row.CreatedAt)
		w.UpdatedAt = derefTime(row.UpdatedAt)

		return r.persistChildren(txCtx, tx, q, row.ID, w, now, false)
	})
}

func (r *workoutRepository) Save(ctx context.Context, w *model.Workout) error {
	if w == nil {
		return ErrInvalidInput
	}
	if w.ID == 0 {
		return r.Create(ctx, w)
	}
	return r.txm.WithPgxTx(ctx, func(txCtx context.Context, tx pgx.Tx, q *sqlc.Queries) error {
		now := time.Now().UTC()
		var statsID *int64
		if w.StatsID != nil {
			s := uint64ToInt64(*w.StatsID)
			statsID = &s
		}
		if w.Stats != nil {
			if w.Stats.ID == 0 {
				sid, err := insertWorkoutStats(txCtx, q, w.Stats, now)
				if err != nil {
					return err
				}
				statsID = &sid
				u := int64ToUint64(sid)
				w.StatsID = &u
			} else {
				if err := updateWorkoutStats(txCtx, q, w.Stats, now); err != nil {
					return err
				}
				sid := uint64ToInt64(w.Stats.ID)
				statsID = &sid
			}
		}

		vis := string(w.Visibility)
		mpJSON, _ := marshalOptionalJSON(w.MetricPreferences)
		var plannedJSON json.RawMessage
		if w.PlannedWorkout != nil {
			plannedJSON, _ = marshalOptionalJSON(w.PlannedWorkout)
		}
		wt := string(w.Type)
		dur := int64(w.TotalDuration)
		pause := int64(w.PauseDuration)
		reps := int64(w.TotalRepetitions)

		row, err := q.UpdateWorkout(txCtx, sqlc.UpdateWorkoutParams{
			ID:                uint64ToInt64(w.ID),
			UpdatedAt:         &now,
			Date:              w.Date,
			DateEnd:           optionalTimePtr(w.DateEnd),
			Visibility:        &vis,
			StoreOriginalFile: &w.StoreOriginalFile,
			MetricPreferences: mpJSON,
			Name:              w.Name,
			Creator:           stringPtr(w.Creator),
			Notes:             stringPtr(w.Notes),
			Type:              &wt,
			SubType:           stringPtr(w.SubType),
			CustomType:        stringPtr(w.CustomType),
			StatsID:           statsID,
			TotalDistance:     &w.TotalDistance,
			TotalDistance2D:   &w.TotalDistance2D,
			TotalDuration:     &dur,
			PauseDuration:     &pause,
			TotalRepetitions:  &reps,
			TotalWeight:       &w.TotalWeight,
			ExtraMetrics:      marshalExtraMetricsJSON(w.ExtraMetrics),
			Locked:            &w.Locked,
			Dirty:             &w.Dirty,
			IsRemote:          w.IsRemote,
			RemoteApStatusID:  uint64PtrToInt64Ptr(w.RemoteAPStatusID),
			RemoteUrl:         stringPtr(w.RemoteURL),
			RemoteFitUrl:      stringPtr(w.RemoteFitURL),
			PlannedWorkout:    plannedJSON,
		})
		if err != nil {
			return mapDBError(err)
		}
		w.UpdatedAt = derefTime(row.UpdatedAt)

		return r.persistChildren(txCtx, tx, q, row.ID, w, now, true)
	})
}

//nolint:gocyclo // persists all workout child tables in one transaction
func (r *workoutRepository) persistChildren(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, wid int64, w *model.Workout, now time.Time, replace bool) error {
	if w.Data != nil {
		if err := upsertWorkoutGeoMeta(ctx, q, wid, w.Data, now); err != nil {
			return err
		}
	}
	if w.File != nil && len(w.File.Checksum) > 0 {
		row, err := q.UpsertWorkoutFile(ctx, sqlc.UpsertWorkoutFileParams{
			CreatedAt: &now,
			UpdatedAt: &now,
			Filename:  stringPtr(w.File.Filename),
			Content:   w.File.Content,
			Checksum:  w.File.Checksum,
			WorkoutID: wid,
		})
		if err != nil {
			if errors.Is(mapDBError(err), ErrConflict) {
				return model.ErrWorkoutAlreadyExists
			}
			return mapDBError(err)
		}
		w.File.ID = int64ToUint64(row.ID)
		w.File.WorkoutID = int64ToUint64(row.WorkoutID)
	}
	if replace {
		if err := q.DeleteWorkoutLapsByWorkoutID(ctx, wid); err != nil {
			return mapDBError(err)
		}
		if err := q.DeleteWorkoutClimbsByWorkoutID(ctx, wid); err != nil {
			return mapDBError(err)
		}
		if err := q.DeleteWorkoutEventsByWorkoutID(ctx, wid); err != nil {
			return mapDBError(err)
		}
		if err := q.DeleteWorkoutRecordsByWorkoutID(ctx, wid); err != nil {
			return mapDBError(err)
		}
	}
	for i, lap := range w.Laps {
		var lapStatsID *int64
		if lap.Stats != nil {
			sid, err := insertWorkoutStats(ctx, q, lap.Stats, now)
			if err != nil {
				return err
			}
			lapStatsID = &sid
		}
		td := int64(lap.TotalDuration)
		pd := int64(lap.PauseDuration)
		var stepIdx *int16
		if lap.WorkoutStepIndex != nil {
			v := int16(*lap.WorkoutStepIndex)
			stepIdx = &v
		}
		if err := q.InsertWorkoutLap(ctx, sqlc.InsertWorkoutLapParams{
			WorkoutID:        wid,
			SortOrder:        int64(i),
			StatsID:          lapStatsID,
			Start:            &lap.Start,
			Stop:             &lap.Stop,
			TotalDistance:    &lap.TotalDistance,
			TotalDuration:    &td,
			PauseDuration:    &pd,
			WorkoutStepIndex: stepIdx,
			Intensity:        stringPtr(lap.Intensity),
		}); err != nil {
			return mapDBError(err)
		}
	}
	for i, c := range w.Climbs {
		idx := int64(c.Index)
		tp := string(c.Type)
		sIdx := int64(c.StartIdx)
		eIdx := int64(c.EndIdx)
		sJSON, err := json.Marshal(c.Start)
		if err != nil {
			return err
		}
		eJSON, err := json.Marshal(c.End)
		if err != nil {
			return err
		}
		dur := int64(c.Duration)
		cat := string(c.Category)
		if err := q.InsertWorkoutClimb(ctx, sqlc.InsertWorkoutClimbParams{
			WorkoutID: wid,
			SortOrder: int64(i),
			Index:     &idx,
			Type:      &tp,
			StartIdx:  &sIdx,
			Start:     json.RawMessage(sJSON),
			EndIdx:    &eIdx,
			End:       json.RawMessage(eJSON),
			Gain:      &c.Gain,
			Length:    &c.Length,
			AvgSlope:  &c.AvgSlope,
			Duration:  &dur,
			Category:  &cat,
		}); err != nil {
			return mapDBError(err)
		}
	}
	for i, ev := range w.Events {
		eg := int16(ev.EventGroup)
		if err := q.InsertWorkoutEvent(ctx, sqlc.InsertWorkoutEventParams{
			WorkoutID:      wid,
			SortOrder:      int64(i),
			Timestamp:      &ev.Timestamp,
			StartTimestamp: &ev.StartTimestamp,
			Event:          stringPtr(ev.Event),
			EventType:      stringPtr(ev.EventType),
			EventGroup:     &eg,
			Payload:        ev.Payload,
		}); err != nil {
			return mapDBError(err)
		}
	}
	if err := copyWorkoutRecords(ctx, tx, wid, w.Records); err != nil {
		return err
	}
	if replace {
		if err := q.DeleteWorkoutTrack(ctx, wid); err != nil {
			return mapDBError(err)
		}
	}
	if len(w.Records) >= 2 {
		if err := q.RefreshWorkoutTrack(ctx, wid); err != nil {
			return mapDBError(err)
		}
	}
	if len(w.Equipment) > 0 {
		for _, eq := range w.Equipment {
			if eq.ID == 0 {
				continue
			}
			if err := q.InsertWorkoutEquipment(ctx, sqlc.InsertWorkoutEquipmentParams{
				WorkoutID:   wid,
				EquipmentID: uint64ToInt64(eq.ID),
			}); err != nil {
				return mapDBError(err)
			}
		}
	}
	return nil
}

func (r *workoutRepository) Delete(ctx context.Context, workoutID uint64) error {
	rows, err := r.queries.DeleteWorkoutByID(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *workoutRepository) SetDirty(ctx context.Context, workoutID uint64, dirty bool) error {
	now := time.Now().UTC()
	return mapDBError(r.queries.SetWorkoutDirty(ctx, sqlc.SetWorkoutDirtyParams{
		ID:        uint64ToInt64(workoutID),
		Dirty:     &dirty,
		UpdatedAt: &now,
	}))
}

func (r *workoutRepository) ReplaceEquipment(ctx context.Context, workoutID uint64, equipmentIDs []uint64) error {
	wid := uint64ToInt64(workoutID)
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteWorkoutEquipmentByWorkoutID(txCtx, wid); err != nil {
			return mapDBError(err)
		}
		for _, eid := range equipmentIDs {
			if err := q.InsertWorkoutEquipment(txCtx, sqlc.InsertWorkoutEquipmentParams{
				WorkoutID:   wid,
				EquipmentID: uint64ToInt64(eid),
			}); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
}

func (r *workoutRepository) AppendEquipmentToWorkouts(ctx context.Context, workoutIDs, equipmentIDs []uint64) error {
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		for _, wid := range workoutIDs {
			for _, eid := range equipmentIDs {
				if err := q.InsertWorkoutEquipment(txCtx, sqlc.InsertWorkoutEquipmentParams{
					WorkoutID:   uint64ToInt64(wid),
					EquipmentID: uint64ToInt64(eid),
				}); err != nil {
					return mapDBError(err)
				}
			}
		}
		return nil
	})
}

//nolint:gocyclo // purges disabled metric columns across workout tables
func (r *workoutRepository) PurgeDisabledData(ctx context.Context, w *model.Workout, prefs model.MetricPreferences) error {
	if w == nil || len(prefs) == 0 {
		return nil
	}
	var keys []string
	if p, ok := prefs[model.MetricHeartRate]; ok && !p.Store {
		keys = append(keys, "heart_rate")
	}
	if p, ok := prefs[model.MetricCadence]; ok && !p.Store {
		keys = append(keys, "cadence")
	}
	if p, ok := prefs[model.MetricPower]; ok && !p.Store {
		keys = append(keys, "power")
	}
	if p, ok := prefs[model.MetricTemperature]; ok && !p.Store {
		keys = append(keys, "temperature")
	}
	if p, ok := prefs[model.MetricSpeed]; ok && !p.Store {
		keys = append(keys, "speed")
	}
	if p, ok := prefs[model.MetricRespirationRate]; ok && !p.Store {
		keys = append(keys, "respiration_rate")
	}
	elePref, hasEle := prefs[model.MetricElevation]
	clearEle := hasEle && !elePref.Store

	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if len(keys) > 0 || clearEle {
			if err := q.PurgeWorkoutRecordMetrics(txCtx, sqlc.PurgeWorkoutRecordMetricsParams{
				Keys:           keys,
				ClearElevation: clearEle,
				WorkoutID:      uint64ToInt64(w.ID),
			}); err != nil {
				return mapDBError(err)
			}
		}
		if clearEle {
			if err := q.DeleteWorkoutClimbsByWorkoutID(txCtx, uint64ToInt64(w.ID)); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
}

func (r *workoutRepository) UpdateIntervalRecords(ctx context.Context, workoutID uint64, records []*model.WorkoutIntervalBest) error {
	wid := uint64ToInt64(workoutID)
	return r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteIntervalRecordsByWorkoutID(txCtx, wid); err != nil {
			return mapDBError(err)
		}
		now := time.Now().UTC()
		for _, rec := range records {
			sIdx := int64(rec.StartIndex)
			eIdx := int64(rec.EndIndex)
			if err := q.InsertIntervalRecord(txCtx, sqlc.InsertIntervalRecordParams{
				CreatedAt:       &now,
				UpdatedAt:       &now,
				WorkoutID:       wid,
				Label:           stringPtr(rec.Label),
				TargetDistance:  &rec.TargetDistance,
				Distance:        &rec.Distance,
				DurationSeconds: &rec.DurationSeconds,
				Average:         &rec.Average,
				Type:            string(rec.Type),
				StartIndex:      &sIdx,
				EndIndex:        &eIdx,
			}); err != nil {
				return mapDBError(err)
			}
		}
		return nil
	})
}

func (r *workoutRepository) GetCoordinates(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, bounds *HeatmapBounds) ([]CoordinatePoint, error) {
	wt, sub, since := mapWorkoutFilterArgs(filters)
	excludeIndoor := filters == nil || !filters.IncludeIndoor
	var minLon, minLat, maxLon, maxLat *float64
	if bounds != nil {
		minLon, minLat, maxLon, maxLat = &bounds.MinLng, &bounds.MinLat, &bounds.MaxLng, &bounds.MaxLat
	}
	rows, err := r.queries.ListWorkoutCoordinatesRaw(ctx, sqlc.ListWorkoutCoordinatesRawParams{
		ProfileID:     uint64ToInt64(profileID),
		WorkoutType:   wt,
		SubType:       sub,
		ExcludeIndoor: excludeIndoor,
		Since:         since,
		MinLon:        minLon,
		MinLat:        minLat,
		MaxLon:        maxLon,
		MaxLat:        maxLat,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]CoordinatePoint, 0, len(rows))
	for _, row := range rows {
		out = append(out, CoordinatePoint{Lat: row.Lat, Lng: row.Lng, Weight: 1})
	}
	return out, nil
}

func (r *workoutRepository) GetAggregatedCoordinates(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, bounds *HeatmapBounds, cellSize float64) ([]CoordinatePoint, error) {
	wt, sub, since := mapWorkoutFilterArgs(filters)
	excludeIndoor := filters == nil || !filters.IncludeIndoor
	var minLon, minLat, maxLon, maxLat *float64
	if bounds != nil {
		minLon, minLat, maxLon, maxLat = &bounds.MinLng, &bounds.MinLat, &bounds.MaxLng, &bounds.MaxLat
	}
	rows, err := r.queries.ListWorkoutCoordinatesAggregated(ctx, sqlc.ListWorkoutCoordinatesAggregatedParams{
		CellSize:      cellSize,
		ProfileID:     uint64ToInt64(profileID),
		WorkoutType:   wt,
		SubType:       sub,
		ExcludeIndoor: excludeIndoor,
		Since:         since,
		MinLon:        minLon,
		MinLat:        minLat,
		MaxLon:        maxLon,
		MaxLat:        maxLat,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make([]CoordinatePoint, 0, len(rows))
	for _, row := range rows {
		out = append(out, CoordinatePoint{Lat: row.Lat, Lng: row.Lng, Weight: row.Weight})
	}
	return out, nil
}

func (r *workoutRepository) GetHeatmapTracks(ctx context.Context, profileID uint64, filters *model.WorkoutFilters, tolerance float64) ([]HeatmapTrack, error) {
	wt, sub, since := mapWorkoutFilterArgs(filters)
	excludeIndoor := filters == nil || !filters.IncludeIndoor

	rows, err := r.queries.ListWorkoutHeatmapTracks(ctx, sqlc.ListWorkoutHeatmapTracksParams{
		Tolerance:     tolerance,
		ProfileID:     uint64ToInt64(profileID),
		WorkoutType:   wt,
		SubType:       sub,
		ExcludeIndoor: excludeIndoor,
		Since:         since,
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
	return out, nil
}

func (r *workoutRepository) GetGeoMetaByID(ctx context.Context, geoMetaID uint64) (*model.WorkoutGeoMeta, error) {
	row, err := r.queries.GetWorkoutGeoMetaByID(ctx, uint64ToInt64(geoMetaID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapWorkoutGeoMetaFromSQLC(row), nil
}

func (r *workoutRepository) SaveGeoMeta(ctx context.Context, gm *model.WorkoutGeoMeta) error {
	if gm == nil || gm.WorkoutID == 0 {
		return ErrInvalidInput
	}
	return upsertWorkoutGeoMeta(ctx, r.queries, uint64ToInt64(gm.WorkoutID), gm, time.Now().UTC())
}

func (r *workoutRepository) GetRouteImageAttachment(ctx context.Context, workoutID uint64) (*model.WorkoutAttachment, error) {
	row, err := r.queries.GetRouteImageAttachment(ctx, uint64ToInt64(workoutID))
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapWorkoutAttachmentFromSQLC(row), nil
}

func (r *workoutRepository) GetAttachmentByID(ctx context.Context, workoutID, attachmentID uint64) (*model.WorkoutAttachment, error) {
	row, err := r.queries.GetAttachmentByIDAndWorkoutID(ctx, sqlc.GetAttachmentByIDAndWorkoutIDParams{
		ID:        uint64ToInt64(attachmentID),
		WorkoutID: uint64ToInt64(workoutID),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapWorkoutAttachmentFromSQLC(row), nil
}

func (r *workoutRepository) UpsertRouteImageAttachment(ctx context.Context, workoutID uint64, filename, contentType string, content []byte, checksum []byte) (*model.WorkoutAttachment, error) {
	now := time.Now().UTC()
	existing, err := r.queries.GetRouteImageAttachment(ctx, uint64ToInt64(workoutID))
	if err == nil {
		updated, uErr := r.queries.UpdateWorkoutAttachment(ctx, sqlc.UpdateWorkoutAttachmentParams{
			ID:          existing.ID,
			UpdatedAt:   &now,
			Filename:    filename,
			Content:     content,
			Checksum:    checksum,
			ContentType: contentType,
			SortOrder:   existing.SortOrder,
		})
		if uErr != nil {
			return nil, mapDBError(uErr)
		}
		return mapWorkoutAttachmentFromSQLC(updated), nil
	}
	if !errors.Is(mapDBError(err), ErrNotFound) {
		return nil, mapDBError(err)
	}
	inserted, err := r.queries.InsertWorkoutAttachment(ctx, sqlc.InsertWorkoutAttachmentParams{
		CreatedAt:   &now,
		UpdatedAt:   &now,
		WorkoutID:   uint64ToInt64(workoutID),
		Kind:        "route_image",
		Filename:    filename,
		Content:     content,
		Checksum:    checksum,
		ContentType: contentType,
		SortOrder:   0,
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return mapWorkoutAttachmentFromSQLC(inserted), nil
}

func (r *workoutRepository) DeleteRouteImageAttachment(ctx context.Context, workoutID uint64) error {
	return mapDBError(r.queries.DeleteRouteImageAttachment(ctx, uint64ToInt64(workoutID)))
}

func (r *workoutRepository) CountImageAttachments(ctx context.Context, workoutID uint64) (int64, error) {
	count, err := r.queries.CountWorkoutImagesByWorkoutID(ctx, uint64ToInt64(workoutID))
	return count, mapDBError(err)
}

func (r *workoutRepository) AddImageAttachment(ctx context.Context, workoutID uint64, filename, contentType string, content, checksum []byte) (*model.WorkoutAttachment, error) {
	if workoutID == 0 || len(content) == 0 {
		return nil, ErrInvalidInput
	}
	now := time.Now().UTC()
	var created *model.WorkoutAttachment
	err := r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		maxOrder, mErr := q.GetMaxAttachmentSortOrderByWorkoutID(txCtx, uint64ToInt64(workoutID))
		if mErr != nil {
			return mErr
		}
		inserted, iErr := q.InsertWorkoutAttachment(txCtx, sqlc.InsertWorkoutAttachmentParams{
			CreatedAt:   &now,
			UpdatedAt:   &now,
			WorkoutID:   uint64ToInt64(workoutID),
			Kind:        model.WorkoutAttachmentKindImage,
			Filename:    filename,
			Content:     content,
			Checksum:    checksum,
			ContentType: contentType,
			SortOrder:   int64(maxOrder) + 1,
		})
		if iErr != nil {
			return iErr
		}
		created = mapWorkoutAttachmentFromSQLC(inserted)
		return nil
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return created, nil
}

func (r *workoutRepository) DeleteImageAttachment(ctx context.Context, workoutID, attachmentID uint64) error {
	if workoutID == 0 || attachmentID == 0 {
		return ErrInvalidInput
	}
	rows, err := r.queries.DeleteWorkoutImageAttachmentByID(ctx, sqlc.DeleteWorkoutImageAttachmentByIDParams{
		ID:        uint64ToInt64(attachmentID),
		WorkoutID: uint64ToInt64(workoutID),
	})
	if err != nil {
		return mapDBError(err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *workoutRepository) ReplaceImageAttachments(ctx context.Context, workoutID uint64, images []model.WorkoutAttachment) error {
	if workoutID == 0 {
		return ErrInvalidInput
	}
	now := time.Now().UTC()
	return mapDBError(r.txm.WithTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		if err := q.DeleteWorkoutImageAttachmentsByWorkoutID(txCtx, uint64ToInt64(workoutID)); err != nil {
			return err
		}
		for i, img := range images {
			if len(img.Content) == 0 {
				continue
			}
			img.Normalize()
			if _, err := q.InsertWorkoutAttachment(txCtx, sqlc.InsertWorkoutAttachmentParams{
				CreatedAt:   &now,
				UpdatedAt:   &now,
				WorkoutID:   uint64ToInt64(workoutID),
				Kind:        model.WorkoutAttachmentKindImage,
				Filename:    img.Filename,
				Content:     img.Content,
				Checksum:    img.Checksum,
				ContentType: img.ContentType,
				SortOrder:   int64(i + 1),
			}); err != nil {
				return err
			}
		}
		return nil
	}))
}

func (r *workoutRepository) CanRead(ctx context.Context, viewer *model.User, workoutID uint64) (bool, error) {
	vid, isAdmin := viewerInfo(viewer)
	ok, err := r.queries.CanReadWorkout(ctx, sqlc.CanReadWorkoutParams{
		WorkoutID:       uint64ToInt64(workoutID),
		ViewerProfileID: vid,
		ViewerIsAdmin:   isAdmin,
	})
	return ok, mapDBError(err)
}

func (r *workoutRepository) AudienceMap(ctx context.Context, viewer *model.User, workouts []*model.Workout) (map[uint64]model.WorkoutVisibility, error) {
	out := make(map[uint64]model.WorkoutVisibility, len(workouts))
	if len(workouts) == 0 {
		return out, nil
	}
	vid, isAdmin := viewerInfo(viewer)
	approvedCache := make(map[uint64]bool)
	for _, w := range workouts {
		if w == nil {
			continue
		}
		if isAdmin || (vid != 0 && int64ToUint64(vid) == w.ProfileID) {
			out[w.ID] = model.WorkoutAudienceOwner
			continue
		}
		if w.Visibility == model.WorkoutVisibilityFollowers && vid != 0 {
			ok, cached := approvedCache[w.ProfileID]
			if !cached {
				ok, _ = r.queries.IsFollowingApproved(ctx, sqlc.IsFollowingApprovedParams{
					ProfileID:          vid,
					FollowingProfileID: uint64ToInt64(w.ProfileID),
				})
				approvedCache[w.ProfileID] = ok
			}
			if ok {
				out[w.ID] = model.WorkoutVisibilityFollowers
				continue
			}
		}
		out[w.ID] = model.WorkoutVisibilityPublic
	}
	return out, nil
}

//nolint:gocyclo // batch-hydrates workout list associations
func (r *workoutRepository) hydrateWorkoutsList(ctx context.Context, rows []sqlc.Workout, withFile, withProfile bool) ([]*model.Workout, error) {
	if len(rows) == 0 {
		return []*model.Workout{}, nil
	}
	wids := make([]int64, len(rows))
	var statsIDs []int64
	out := make([]*model.Workout, 0, len(rows))
	byID := make(map[uint64]*model.Workout, len(rows))
	for i, row := range rows {
		w := mapWorkoutFromSQLC(row)
		wids[i] = row.ID
		if row.StatsID != nil {
			statsIDs = append(statsIDs, *row.StatsID)
		}
		out = append(out, w)
		byID[w.ID] = w
	}

	if len(statsIDs) > 0 {
		if statsRows, err := r.queries.GetWorkoutStatsByIDs(ctx, statsIDs); err == nil {
			statsMap := make(map[uint64]*model.WorkoutStats, len(statsRows))
			for _, sr := range statsRows {
				st := mapWorkoutStatsFromSQLC(sr)
				statsMap[st.ID] = st
			}
			for _, w := range out {
				if w.StatsID != nil {
					w.Stats = statsMap[*w.StatsID]
				}
			}
		}
	}

	if geoRows, err := r.queries.GetWorkoutGeoMetaByWorkoutIDs(ctx, wids); err == nil {
		for _, gr := range geoRows {
			gm := mapWorkoutGeoMetaFromSQLC(gr)
			if w, ok := byID[gm.WorkoutID]; ok {
				w.Data = gm
			}
		}
	}

	if attRows, err := r.queries.ListWorkoutAttachmentMetadataByWorkoutIDs(ctx, wids); err == nil {
		for _, ar := range attRows {
			if w, ok := byID[int64ToUint64(ar.WorkoutID)]; ok {
				w.Attachments = append(w.Attachments, model.WorkoutAttachment{
					Model: model.Model{
						ID:        int64ToUint64(ar.ID),
						CreatedAt: derefTime(ar.CreatedAt),
						UpdatedAt: derefTime(ar.UpdatedAt),
					},
					WorkoutID:   int64ToUint64(ar.WorkoutID),
					Kind:        ar.Kind,
					Filename:    ar.Filename,
					ContentType: ar.ContentType,
					SortOrder:   int(ar.SortOrder),
				})
			}
		}
	}

	if withFile {
		if fileRows, err := r.queries.GetWorkoutFilesByWorkoutIDs(ctx, wids); err == nil {
			for _, fr := range fileRows {
				wf := mapWorkoutFileFromSQLC(fr)
				if w, ok := byID[wf.WorkoutID]; ok {
					w.File = wf
				}
			}
		}
	}

	if withProfile {
		profileCache := make(map[uint64]*model.Profile)
		for _, w := range out {
			if w.ProfileID == 0 {
				continue
			}
			if cached, ok := profileCache[w.ProfileID]; ok {
				w.Profile = cached
			} else if p, pErr := r.profileRepo.GetByID(ctx, w.ProfileID); pErr == nil {
				profileCache[w.ProfileID] = p
				w.Profile = p
			}
		}
	}
	return out, nil
}

//nolint:gocyclo // hydrates full workout details and optional relations
func (r *workoutRepository) hydrateWorkoutDetails(ctx context.Context, w *model.Workout, withEquipment, withMatches bool) {
	wid := uint64ToInt64(w.ID)
	if w.StatsID != nil {
		if statsRows, err := r.queries.GetWorkoutStatsByIDs(ctx, []int64{uint64ToInt64(*w.StatsID)}); err == nil && len(statsRows) > 0 {
			w.Stats = mapWorkoutStatsFromSQLC(statsRows[0])
		}
	}
	if gmRow, err := r.queries.GetWorkoutGeoMetaByWorkoutID(ctx, wid); err == nil {
		w.Data = mapWorkoutGeoMetaFromSQLC(gmRow)
	}
	if fRow, err := r.queries.GetWorkoutFileByWorkoutID(ctx, wid); err == nil {
		w.File = mapWorkoutFileFromSQLC(fRow)
	}
	if recRows, err := r.queries.ListWorkoutRecordsByWorkoutID(ctx, wid); err == nil {
		w.Records = mapWorkoutRecordsFromSQLC(recRows)
	}
	if lapRows, err := r.queries.ListWorkoutLapsByWorkoutID(ctx, wid); err == nil {
		var lapStatsIDs []int64
		for _, lr := range lapRows {
			if lr.StatsID != nil {
				lapStatsIDs = append(lapStatsIDs, *lr.StatsID)
			}
		}
		lapStatsMap := make(map[uint64]*model.WorkoutStats, len(lapStatsIDs))
		if len(lapStatsIDs) > 0 {
			if sr, sErr := r.queries.GetWorkoutStatsByIDs(ctx, lapStatsIDs); sErr == nil {
				for _, s := range sr {
					st := mapWorkoutStatsFromSQLC(s)
					lapStatsMap[st.ID] = st
				}
			}
		}
		w.Laps = make([]model.WorkoutLap, 0, len(lapRows))
		for _, lr := range lapRows {
			var stepIdx *uint16
			if lr.WorkoutStepIndex != nil && *lr.WorkoutStepIndex >= 0 {
				v := uint16(*lr.WorkoutStepIndex)
				stepIdx = &v
			}
			lap := model.WorkoutLap{
				WorkoutID:        int64ToUint64(lr.WorkoutID),
				SortOrder:        int(lr.SortOrder),
				StatsID:          int64PtrToUint64Ptr(lr.StatsID),
				Start:            derefTime(lr.Start),
				Stop:             derefTime(lr.Stop),
				TotalDistance:    derefFloat64(lr.TotalDistance),
				TotalDuration:    time.Duration(derefInt64(lr.TotalDuration)),
				PauseDuration:    time.Duration(derefInt64(lr.PauseDuration)),
				WorkoutStepIndex: stepIdx,
				Intensity:        derefString(lr.Intensity),
			}
			if lap.StatsID != nil {
				lap.Stats = lapStatsMap[*lap.StatsID]
			}
			w.Laps = append(w.Laps, lap)
		}
	}
	if climbRows, err := r.queries.ListWorkoutClimbsByWorkoutID(ctx, wid); err == nil {
		w.Climbs = make([]model.WorkoutClimb, 0, len(climbRows))
		for _, cr := range climbRows {
			var startRec, endRec model.WorkoutRecord
			if len(cr.Start) > 0 && string(cr.Start) != "null" {
				_ = json.Unmarshal(cr.Start, &startRec)
			}
			if len(cr.End) > 0 && string(cr.End) != "null" {
				_ = json.Unmarshal(cr.End, &endRec)
			}
			w.Climbs = append(w.Climbs, model.WorkoutClimb{
				WorkoutID: int64ToUint64(cr.WorkoutID),
				SortOrder: int(cr.SortOrder),
				Index:     int(derefInt64(cr.Index)),
				Type:      model.SlopeKind(derefString(cr.Type)),
				StartIdx:  int(derefInt64(cr.StartIdx)),
				Start:     startRec,
				EndIdx:    int(derefInt64(cr.EndIdx)),
				End:       endRec,
				Gain:      derefFloat64(cr.Gain),
				Length:    derefFloat64(cr.Length),
				AvgSlope:  derefFloat64(cr.AvgSlope),
				Duration:  time.Duration(derefInt64(cr.Duration)),
				Category:  model.Category(derefString(cr.Category)),
			})
		}
	}
	if evRows, err := r.queries.ListWorkoutEventsByWorkoutID(ctx, wid); err == nil {
		w.Events = make([]model.WorkoutEvent, 0, len(evRows))
		for _, er := range evRows {
			var eg uint8
			if er.EventGroup != nil {
				eg = uint8(*er.EventGroup)
			}
			w.Events = append(w.Events, model.WorkoutEvent{
				WorkoutID:      int64ToUint64(er.WorkoutID),
				SortOrder:      int(er.SortOrder),
				Timestamp:      derefTime(er.Timestamp),
				StartTimestamp: derefTime(er.StartTimestamp),
				Event:          derefString(er.Event),
				EventType:      derefString(er.EventType),
				EventGroup:     eg,
				Payload:        er.Payload,
			})
		}
	}
	if attRows, err := r.queries.ListWorkoutAttachmentMetadataByWorkoutIDs(ctx, []int64{wid}); err == nil {
		w.Attachments = make([]model.WorkoutAttachment, 0, len(attRows))
		for _, ar := range attRows {
			w.Attachments = append(w.Attachments, model.WorkoutAttachment{
				Model: model.Model{
					ID:        int64ToUint64(ar.ID),
					CreatedAt: derefTime(ar.CreatedAt),
					UpdatedAt: derefTime(ar.UpdatedAt),
				},
				WorkoutID:   int64ToUint64(ar.WorkoutID),
				Kind:        ar.Kind,
				Filename:    ar.Filename,
				ContentType: ar.ContentType,
				SortOrder:   int(ar.SortOrder),
			})
		}
	}
	if withEquipment {
		if eqRows, err := r.queries.ListEquipmentByWorkoutID(ctx, wid); err == nil {
			w.Equipment = make([]model.Equipment, 0, len(eqRows))
			for _, er := range eqRows {
				if eq, mErr := mapEquipmentFromSQLC(er); mErr == nil {
					w.Equipment = append(w.Equipment, *eq)
				}
			}
		}
	}
	if withMatches {
		if mRows, err := r.queries.ListRouteSegmentMatchesByWorkoutID(ctx, wid); err == nil {
			w.RouteSegmentMatches = make([]*model.RouteSegmentMatch, 0, len(mRows))
			for _, mr := range mRows {
				w.RouteSegmentMatches = append(w.RouteSegmentMatches, &model.RouteSegmentMatch{
					ID:             int64ToUint64(mr.ID),
					RouteSegmentID: int64ToUint64(mr.RouteSegmentID),
					WorkoutID:      int64ToUint64(mr.WorkoutID),
					FirstID:        int(derefInt64(mr.FirstID)),
					LastID:         int(derefInt64(mr.LastID)),
					Distance:       derefFloat64(mr.Distance),
					Duration:       time.Duration(derefInt64(mr.Duration)),
					RouteSegment: &model.RouteSegment{
						Model:         model.Model{ID: int64ToUint64(mr.RouteSegmentID)},
						ProfileID:     int64ToUint64(mr.SegmentProfileID),
						Visibility:    model.WorkoutVisibility(mr.SegmentVisibility),
						Name:          mr.SegmentName,
						Category:      derefString(mr.SegmentCategory),
						Difficulty:    model.RouteSegmentDifficulty(derefString(mr.SegmentDifficulty)),
						TotalDistance: derefFloat64(mr.SegmentTotalDistance),
						TotalUp:       derefFloat64(mr.SegmentTotalUp),
					},
				})
			}
		}
	}
}

func mapWorkoutAttachmentFromSQLC(row sqlc.WorkoutAttachment) *model.WorkoutAttachment {
	return &model.WorkoutAttachment{
		Model: model.Model{
			ID:        int64ToUint64(row.ID),
			CreatedAt: derefTime(row.CreatedAt),
			UpdatedAt: derefTime(row.UpdatedAt),
		},
		WorkoutID:   int64ToUint64(row.WorkoutID),
		Kind:        row.Kind,
		Filename:    row.Filename,
		Content:     row.Content,
		Checksum:    row.Checksum,
		ContentType: row.ContentType,
		SortOrder:   int(row.SortOrder),
	}
}

func optionalTimePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/samber/do/v2"
)

type WorkoutService interface {
	AddWorkoutsFromFile(ctx context.Context, profile *model.Profile, workoutType model.WorkoutType, notes, filename string, content []byte) ([]*model.Workout, []error)
	ReprocessWorkout(ctx context.Context, workout *model.Workout) error
}

type workoutService struct {
	workoutRepo      repository.Workout
	equipmentRepo    repository.Equipment
	routeSegmentRepo repository.RouteSegment
}

func NewWorkoutService(injector do.Injector) (WorkoutService, error) {
	return &workoutService{
		workoutRepo:      do.MustInvoke[repository.Workout](injector),
		equipmentRepo:    do.MustInvoke[repository.Equipment](injector),
		routeSegmentRepo: do.MustInvoke[repository.RouteSegment](injector),
	}, nil
}

func (s *workoutService) AddWorkoutsFromFile(
	ctx context.Context,
	profile *model.Profile,
	workoutType model.WorkoutType,
	notes, filename string,
	content []byte,
) ([]*model.Workout, []error) {
	if profile == nil {
		return nil, []error{model.ErrNoUser}
	}

	ws, err := model.NewWorkout(profile, workoutType, notes, filename, content)
	if err != nil {
		return nil, []error{fmt.Errorf("%w: %s", model.ErrInvalidData, err)}
	}

	errs := []error{}
	defaultVisibility := model.WorkoutVisibilityPrivate
	storeOriginal := true
	defaultPrefs := model.DefaultMetricPreferences()
	if profile.User != nil {
		defaultVisibility = profile.User.EffectiveDefaultWorkoutVisibility()
		storeOriginal = profile.User.StoreOriginalFile
		defaultPrefs = profile.User.EffectiveDefaultMetricPreferences()
	}

	equipmentList := profile.Equipment
	if len(equipmentList) == 0 && profile.ID != 0 {
		if loaded, lErr := s.equipmentRepo.ListByProfileID(ctx, profile.ID, 0, 0); lErr == nil {
			equipmentList = make([]model.Equipment, 0, len(loaded))
			for _, e := range loaded {
				equipmentList = append(equipmentList, *e)
			}
		}
	}

	for _, w := range ws {
		w.Visibility = defaultVisibility
		w.StoreOriginalFile = storeOriginal
		w.MetricPreferences = defaultPrefs
		w.StripUnstoredMetrics()
		if !w.StoreOriginalFile {
			w.File = nil
		}

		if err := s.workoutRepo.Create(ctx, w); err != nil {
			errs = append(errs, err)
			continue
		}

		var eqIDs []uint64
		for _, e := range equipmentList {
			if e.Active && e.ValidFor(&w.Type) {
				eqIDs = append(eqIDs, e.ID)
			}
		}
		if len(eqIDs) > 0 {
			if err := s.workoutRepo.ReplaceEquipment(ctx, w.ID, eqIDs); err != nil {
				errs = append(errs, err)
			}
		}
	}

	return ws, errs
}

func (s *workoutService) ReprocessWorkout(ctx context.Context, w *model.Workout) error {
	if w == nil {
		return errors.New("nil workout")
	}

	if !w.HasFile() {
		w.Dirty = false
		return s.workoutRepo.Save(ctx, w)
	}

	updated, err := w.ReparseFile()
	if err != nil {
		return err
	}
	if updated == nil {
		return errors.New("parsed workout has no records")
	}

	w.SetParsedData(updated)

	if w.Data != nil {
		w.Data.UpdateAddress()
		if err := s.workoutRepo.SaveGeoMeta(ctx, w.Data); err != nil {
			return err
		}
	}

	if err := s.routeSegmentRepo.RematchWorkout(ctx, w.ID); err != nil {
		return err
	}

	w.UpdateAverages()
	w.UpdateExtraMetrics()
	intervalRecords := w.ComputeIntervalRecords()
	if err := s.workoutRepo.UpdateIntervalRecords(ctx, w.ID, intervalRecords); err != nil {
		return err
	}
	w.CalculateSlopes()

	w.Dirty = false
	return s.workoutRepo.Save(ctx, w)
}

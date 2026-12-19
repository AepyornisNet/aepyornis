package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/activitypub"
	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/samber/do/v2"
	"github.com/vgarvardt/gue/v6"
)

const (
	// MainQueue is the default queue used for most background tasks.
	MainQueue = ""
	// GeoQueue is the queue for geocoding tasks; limited to 1 worker to respect rate limits.
	GeoQueue = "geo"

	mainWorkerCount = 10
	geoWorkerCount  = 1
)

// Worker wraps gue worker pools and the scheduler that enqueues periodic jobs.
type Worker struct {
	client    *gue.Client
	mainPool  *gue.WorkerPool
	geoPool   *gue.WorkerPool
	logger    *slog.Logger
	adminRepo repository.Admin
	userRepo  repository.User
	cfg       *config.Config
	delay     time.Duration
}

// New creates a Worker using dependencies from the provided injector.
func New(injector do.Injector) (*Worker, error) {
	cfg := do.MustInvoke[*config.Config](injector)
	adminRepo := do.MustInvoke[repository.Admin](injector)
	userRepo := do.MustInvoke[repository.User](injector)
	workoutRepo := do.MustInvoke[repository.Workout](injector)
	workoutSvc := do.MustInvoke[service.WorkoutService](injector)
	logger := do.MustInvoke[*slog.Logger](injector).With("module", "worker")

	gc := do.MustInvoke[*gue.Client](injector)
	if gc == nil {
		return nil, errors.New("worker: missing gue client")
	}

	wm := gue.WorkMap{
		JobUpdateWorkout: makeUpdateWorkoutHandler(
			gc,
			logger,
			workoutRepo,
			workoutSvc,
			func() service.ActivityPubWorkoutService {
				s, _ := do.Invoke[service.ActivityPubWorkoutService](injector)
				return s
			}(),
		),
		JobImportRemoteWorkout: makeImportRemoteWorkoutHandler(
			logger,
			func() service.ActivityPubWorkoutService {
				s, _ := do.Invoke[service.ActivityPubWorkoutService](injector)
				return s
			}(),
		),
		JobUpdateRouteSegment: makeUpdateRouteSegmentHandler(
			logger,
			do.MustInvoke[repository.RouteSegment](injector),
			func() service.ActivityPubRouteSegmentService {
				s, _ := do.Invoke[service.ActivityPubRouteSegmentService](injector)
				return s
			}(),
		),
		JobImportRemoteRouteSegment: makeImportRemoteRouteSegmentHandler(
			logger,
			func() service.ActivityPubRouteSegmentService {
				s, _ := do.Invoke[service.ActivityPubRouteSegmentService](injector)
				return s
			}(),
		),
		JobAutoImport: makeAutoImportHandler(cfg, gc, logger, userRepo, workoutSvc),
		JobDeliverActivityPub: makeDeliverActivityPubHandler(
			cfg,
			logger,
			gc,
			func() *activitypub.HTTPClient {
				if c, err := do.Invoke[*activitypub.HTTPClient](injector); err == nil && c != nil {
					return c
				}
				return activitypub.NewHTTPClient(cfg.ActivityPubAllowPrivateIPs, "Aepyornis/1.0")
			}(),
			do.MustInvoke[repository.APStatusDelivery](injector),
			do.MustInvoke[repository.APOutbox](injector),
			userRepo,
			do.MustInvoke[repository.APModeration](injector),
		),
	}

	geoWM := gue.WorkMap{
		JobUpdateAddress: makeUpdateAddressHandler(workoutRepo, logger),
	}

	mainPool, err := gue.NewWorkerPool(gc, wm, mainWorkerCount)
	if err != nil {
		return nil, fmt.Errorf("worker: creating main worker pool: %w", err)
	}

	geoPool, err := gue.NewWorkerPool(gc, geoWM, geoWorkerCount, gue.WithPoolQueue(GeoQueue))
	if err != nil {
		return nil, fmt.Errorf("worker: creating geo worker pool: %w", err)
	}

	return &Worker{
		client:    gc,
		mainPool:  mainPool,
		geoPool:   geoPool,
		logger:    logger,
		adminRepo: adminRepo,
		userRepo:  userRepo,
		cfg:       cfg,
		delay:     time.Duration(cfg.WorkerDelaySeconds) * time.Second,
	}, nil
}

// Client returns the underlying gue.Client so callers can enqueue jobs directly.
func (w *Worker) Client() *gue.Client {
	return w.client
}

// Start runs the worker pools and the scheduler. It blocks until ctx is cancelled.
func (w *Worker) Start(ctx context.Context) {
	w.logger.Info("Background worker starting", "delay_seconds", w.delay.Seconds())
	if w.cfg.Debug {
		w.requeueFailedJobsOnStartup(ctx)
	}

	go func() {
		if err := w.mainPool.Run(ctx); err != nil && ctx.Err() == nil {
			w.logger.Error("Main worker pool stopped unexpectedly", "error", err)
		}
	}()

	go func() {
		if err := w.geoPool.Run(ctx); err != nil && ctx.Err() == nil {
			w.logger.Error("Geo worker pool stopped unexpectedly", "error", err)
		}
	}()

	if !w.cfg.AutoImportEnabled {
		w.logger.Info("Auto-import scheduler disabled", "auto_import_enabled", false)
		<-ctx.Done()
		return
	}

	w.runScheduler(ctx)
}

func (w *Worker) requeueFailedJobsOnStartup(ctx context.Context) {
	count, err := w.adminRepo.RequeueFailedJobs(ctx, time.Now().UTC())
	if err != nil {
		w.logger.Error("Failed to requeue previously failed jobs on startup", "error", err)
		return
	}

	if count > 0 {
		w.logger.Info("Requeued failed jobs on startup", "count", count)
	}
}

func (w *Worker) runScheduler(ctx context.Context) {
	for {
		w.scheduleOnce(ctx)

		select {
		case <-ctx.Done():
			return
		case <-time.After(w.delay):
		}
	}
}

func (w *Worker) scheduleOnce(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			w.logger.Error(fmt.Sprintf("panic in scheduler: %#v", r))
			fmt.Println("stacktrace from panic:\n" + string(debug.Stack()))
		}
	}()

	w.logger.Info("Auto import check started")
	w.enqueueAutoImports(ctx)
	w.logger.Info("Auto import check finished")
}

func (w *Worker) enqueueAutoImports(ctx context.Context) {
	ids, err := w.userRepo.ListIDs(ctx)
	if err != nil {
		w.logger.Error("enqueueAutoImports: query failed", "error", err)
		return
	}

	for _, id := range ids {
		w.enqueueJob(ctx, MainQueue, JobAutoImport, idArgs{ID: id})
	}
}

func (w *Worker) enqueueJob(ctx context.Context, queue, jobType string, args any) {
	if err := enqueueJob(ctx, w.client, queue, jobType, args); err != nil {
		w.logger.Error("Failed to enqueue job", "job_type", jobType, "error", err)
	}
}

func enqueueJob(ctx context.Context, client *gue.Client, queue, jobType string, args any) error {
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}

	j := &gue.Job{Queue: queue, Type: jobType, Args: raw}
	return client.Enqueue(ctx, j)
}

// idArgs is the shared JSON payload for all single-entity jobs.
type idArgs struct {
	ID uint64 `json:"id"`
}

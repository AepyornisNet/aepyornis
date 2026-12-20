package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/vgarvardt/gue/v6"
)

const JobUpdateRouteSegment = "update_route_segment"

// EnqueueRouteSegmentUpdate enqueues a job to re-match the given route segment.
// Call this wherever a route segment is created or marked dirty.
func EnqueueRouteSegmentUpdate(ctx context.Context, client *gue.Client, segmentID uint64) error {
	return enqueueJob(ctx, client, MainQueue, JobUpdateRouteSegment, idArgs{ID: segmentID})
}

func makeUpdateRouteSegmentHandler(
	logger *slog.Logger,
	routeSegmentRepo repository.RouteSegment,
	apRouteSvc service.ActivityPubRouteSegmentService,
) gue.WorkFunc {
	return func(ctx context.Context, j *gue.Job) error {
		var args idArgs
		if err := json.Unmarshal(j.Args, &args); err != nil {
			return fmt.Errorf("update_route_segment: unmarshal args: %w", err)
		}

		l := logger.With("route_segment_id", args.ID)

		rs, err := routeSegmentRepo.GetByID(ctx, args.ID)
		if err != nil {
			return fmt.Errorf("update_route_segment: get route segment %d: %w", args.ID, err)
		}

		if (len(rs.CoverImage) == 0 || rs.Dirty) && len(rs.Points.Points) >= 2 {
			if img, imgErr := model.GenerateRouteSegmentImage(rs); imgErr == nil && len(img) > 0 {
				rs.CoverImage = img
				rs.CoverImageContentType = model.RouteImageMIMEType
				_ = routeSegmentRepo.Save(ctx, rs)
			}
		}

		if rs.Dirty {
			l.Info("Updating route segment")
			if err := routeSegmentRepo.RematchRouteSegment(ctx, rs.ID); err != nil {
				return fmt.Errorf("error rematching route segment %d: %w", rs.ID, err)
			}
		}

		if !rs.IsRemote && apRouteSvc != nil {
			if err := apRouteSvc.SyncRouteSegment(ctx, rs.ID); err != nil {
				l.Warn("failed to sync route segment to ActivityPub", "error", err)
			}
		}

		l.Debug("rematchRouteSegmentToWorkouts done")
		return nil
	}
}

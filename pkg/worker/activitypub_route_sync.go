package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/vgarvardt/gue/v6"
)

const JobImportRemoteRouteSegment = service.JobImportRemoteRouteSegment

func makeImportRemoteRouteSegmentHandler(logger *slog.Logger, apRouteSvc service.ActivityPubRouteSegmentService) gue.WorkFunc {
	return func(ctx context.Context, j *gue.Job) error {
		if apRouteSvc == nil {
			return nil
		}
		var args service.ImportRemoteRouteSegmentArgs
		if err := json.Unmarshal(j.Args, &args); err != nil {
			return fmt.Errorf("import_remote_route_segment: unmarshal args: %w", err)
		}
		if args.APStatusID == 0 {
			return nil
		}
		if err := apRouteSvc.ImportRemoteRouteSegment(ctx, args.APStatusID); err != nil {
			logger.Warn("failed to import remote route segment", "ap_status_id", args.APStatusID, "error", err)
			return err
		}
		return nil
	}
}

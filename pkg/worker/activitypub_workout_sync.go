package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/vgarvardt/gue/v6"
)

const JobImportRemoteWorkout = service.JobImportRemoteWorkout

func makeImportRemoteWorkoutHandler(logger *slog.Logger, apWorkoutSvc service.ActivityPubWorkoutService) gue.WorkFunc {
	return func(ctx context.Context, j *gue.Job) error {
		if apWorkoutSvc == nil {
			return nil
		}
		var args service.ImportRemoteWorkoutArgs
		if err := json.Unmarshal(j.Args, &args); err != nil {
			return fmt.Errorf("import_remote_workout: unmarshal args: %w", err)
		}
		if args.APStatusID == 0 {
			return nil
		}
		if err := apWorkoutSvc.ImportRemoteWorkout(ctx, args.APStatusID); err != nil {
			logger.Warn("failed to import remote workout", "ap_status_id", args.APStatusID, "error", err)
			return err
		}
		return nil
	}
}

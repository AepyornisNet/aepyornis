package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/config"
	"github.com/AepyornisNet/aepyornis/pkg/converters"
	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/AepyornisNet/aepyornis/pkg/repository"
	"github.com/AepyornisNet/aepyornis/pkg/service"
	"github.com/vgarvardt/gue/v6"
)

const (
	JobAutoImport          = "auto_import"
	maxAutoImportFileBytes = 50 << 20 // 50 MiB
)

const fileAddDelay = -1 * time.Minute

var ErrNothingImported = errors.New("nothing imported")

func makeAutoImportHandler(cfg *config.Config, client *gue.Client, logger *slog.Logger, userRepo repository.User, workoutSvc service.WorkoutService) gue.WorkFunc {
	return func(ctx context.Context, j *gue.Job) error {
		if !cfg.AutoImportEnabled {
			logger.Debug("Skipping auto-import job because auto import is disabled")
			return nil
		}

		var args idArgs
		if err := json.Unmarshal(j.Args, &args); err != nil {
			return fmt.Errorf("auto_import: unmarshal args: %w", err)
		}

		return autoImportForUser(ctx, client, userRepo, workoutSvc, logger.With("user_id", args.ID), args.ID)
	}
}

func autoImportForUser(ctx context.Context, client *gue.Client, userRepo repository.User, workoutSvc service.WorkoutService, l *slog.Logger, userID uint64) error {
	u, err := userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}

	ok, err := u.CanImportFromDirectory()
	if err != nil {
		return fmt.Errorf("could not use auto-import dir %v for user %v: %w", u.AutoImportDirectory, u.Email, err)
	}

	if !ok {
		return nil
	}

	l = l.With("user", u.Email)
	l.Info("Importing from '" + u.AutoImportDirectory + "'")

	files, err := filepath.Glob(filepath.Join(u.AutoImportDirectory, "*"))
	if err != nil {
		return err
	}

	for _, path := range files {
		pl := l.With("path", path)
		if err := importForUser(ctx, client, workoutSvc, pl, u, path); err != nil {
			pl.Error("Could not import: " + err.Error())
		}
	}

	return nil
}

func importForUser(ctx context.Context, client *gue.Client, workoutSvc service.WorkoutService, logger *slog.Logger, u *model.User, path string) error {
	cleanDir := filepath.Clean(u.AutoImportDirectory)
	cleanPath := filepath.Clean(path)
	if filepath.Dir(cleanPath) != cleanDir {
		return errors.New("auto-import path escapes configured directory")
	}

	info, err := os.Lstat(cleanPath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		logger.Warn("Skipping symlink in auto-import directory", "path", cleanPath)
		return nil
	}

	if !fileCanBeImported(cleanPath, info) {
		return nil
	}
	if info.Size() > maxAutoImportFileBytes {
		return fmt.Errorf("file exceeds maximum auto-import size (%d bytes)", maxAutoImportFileBytes)
	}

	if importErr := importFile(ctx, client, workoutSvc, logger, u, cleanPath); importErr != nil {
		logger.Error("Could not import: " + importErr.Error())
		return moveImportFile(logger, cleanDir, cleanPath, "failed")
	}

	return moveImportFile(logger, cleanDir, cleanPath, "done")
}

func importFile(ctx context.Context, client *gue.Client, workoutSvc service.WorkoutService, logger *slog.Logger, u *model.User, path string) error {
	logger.Info("Importing path")

	dat, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	u.Profile.User = u
	ws, addErr := workoutSvc.AddWorkoutsFromFile(ctx, &u.Profile, model.WorkoutTypeAutoDetect, "", path, dat)
	if len(addErr) > 0 {
		return addErr[0]
	}

	if len(ws) == 0 {
		return ErrNothingImported
	}

	for _, w := range ws {
		if err := EnqueueWorkoutUpdate(ctx, client, w.ID); err != nil {
			logger.Error("Failed to enqueue workout update after import", "workout_id", w.ID, "error", err)
		}
	}

	logger.Info("Finished import.")

	return nil
}

func moveImportFile(logger *slog.Logger, dir, path, statusDir string) error {
	destDir := filepath.Join(dir, statusDir)
	destPath := filepath.Join(destDir, filepath.Base(path))

	logger.Info("Moving file", "src", path, "dst", destPath)

	if _, err := os.Stat(destDir); errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(destDir, 0o750); err != nil {
			return err
		}
	}

	if err := os.Rename(path, destPath); err != nil {
		return err
	}

	logger.Info("Files moved", "destination", destDir)

	return nil
}

func fileCanBeImported(p string, i os.FileInfo) bool {
	if i.IsDir() {
		return false
	}

	if i.ModTime().After(time.Now().Add(fileAddDelay)) {
		return false
	}

	return slices.Contains(converters.SupportedFileTypes, strings.ToLower(filepath.Ext(p)))
}

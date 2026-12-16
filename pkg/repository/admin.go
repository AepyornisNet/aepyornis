package repository

import (
	"context"
	"time"

	"github.com/AepyornisNet/aepyornis/pkg/db/sqlc"
	"github.com/samber/do/v2"
)

type AdminOverviewCounts struct {
	TotalUsers         int64
	ActiveUsers        int64
	APIActiveUsers     int64
	TotalWorkouts      int64
	TotalRouteSegments int64
	TotalOAuthClients  int64
	ActiveSessions     int64
	TotalAPStatuses    int64
	TotalAPDeliveries  int64
	FailedJobs         int64
	PendingJobs        int64
}

type Admin interface {
	GetOverviewCounts(ctx context.Context, now time.Time) (AdminOverviewCounts, error)
	GetUserWorkoutCounts(ctx context.Context) (map[uint64]int64, error)
	ListFailedJobs(ctx context.Context, limit, offset int) ([]sqlc.GueJob, error)
	RequeueFailedJobs(ctx context.Context, now time.Time) (int64, error)
	CleanupFailedJobs(ctx context.Context) (int64, error)
	ClearAllSessions(ctx context.Context) error
}

type adminRepository struct {
	queries *sqlc.Queries
}

func NewAdmin(injector do.Injector) (Admin, error) {
	return &adminRepository{queries: do.MustInvoke[*sqlc.Queries](injector)}, nil
}

func (r *adminRepository) GetOverviewCounts(ctx context.Context, now time.Time) (AdminOverviewCounts, error) {
	row, err := r.queries.GetOverviewCounts(ctx, now)
	if err != nil {
		return AdminOverviewCounts{}, mapDBError(err)
	}
	failedJobs, err := r.queries.CountFailedJobs(ctx)
	if err != nil {
		return AdminOverviewCounts{}, mapDBError(err)
	}
	pendingJobs, err := r.queries.CountPendingJobs(ctx)
	if err != nil {
		return AdminOverviewCounts{}, mapDBError(err)
	}
	return AdminOverviewCounts{
		TotalUsers:         row.TotalUsers,
		ActiveUsers:        row.ActiveUsers,
		APIActiveUsers:     row.ApiActiveUsers,
		TotalWorkouts:      row.TotalWorkouts,
		TotalRouteSegments: row.TotalRouteSegments,
		TotalOAuthClients:  row.TotalOauthClients,
		ActiveSessions:     row.ActiveSessions,
		TotalAPStatuses:    row.TotalApStatuses,
		TotalAPDeliveries:  row.TotalApDeliveries,
		FailedJobs:         failedJobs,
		PendingJobs:        pendingJobs,
	}, nil
}

func (r *adminRepository) GetUserWorkoutCounts(ctx context.Context) (map[uint64]int64, error) {
	rows, err := r.queries.GetUserWorkoutCounts(ctx)
	if err != nil {
		return nil, mapDBError(err)
	}
	out := make(map[uint64]int64, len(rows))
	for _, row := range rows {
		out[int64ToUint64(row.UserID)] = row.WorkoutCount
	}
	return out, nil
}

func (r *adminRepository) ListFailedJobs(ctx context.Context, limit, offset int) ([]sqlc.GueJob, error) {
	rows, err := r.queries.ListFailedJobs(ctx, sqlc.ListFailedJobsParams{
		Limit:  int32(limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, mapDBError(err)
	}
	return rows, nil
}

func (r *adminRepository) RequeueFailedJobs(ctx context.Context, now time.Time) (int64, error) {
	n, err := r.queries.RequeueFailedJobs(ctx, now)
	return n, mapDBError(err)
}

func (r *adminRepository) CleanupFailedJobs(ctx context.Context) (int64, error) {
	n, err := r.queries.DeleteFailedJobs(ctx)
	return n, mapDBError(err)
}

func (r *adminRepository) ClearAllSessions(ctx context.Context) error {
	return mapDBError(r.queries.DeleteAllSessions(ctx))
}

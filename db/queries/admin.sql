-- name: GetOverviewCounts :one
SELECT
    (SELECT COUNT(*)::bigint FROM users) AS total_users,
    (SELECT COUNT(*)::bigint FROM users WHERE active = true) AS active_users,
    (SELECT COUNT(*)::bigint FROM users WHERE api_active = true) AS api_active_users,
    (SELECT COUNT(*)::bigint FROM workouts) AS total_workouts,
    (SELECT COUNT(*)::bigint FROM route_segments) AS total_route_segments,
    (SELECT COUNT(*)::bigint FROM oauth_clients) AS total_oauth_clients,
    (SELECT COUNT(*)::bigint FROM auth_sessions WHERE revoked_at IS NULL AND expires_at > $1) AS active_sessions,
    (SELECT COUNT(*)::bigint FROM ap_statuses) AS total_ap_statuses,
    (SELECT COUNT(*)::bigint FROM ap_outbox_delivery) AS total_ap_deliveries;

-- name: GetUserWorkoutCounts :many
SELECT
    p.user_id::bigint AS user_id,
    COUNT(w.id)::bigint AS workout_count
FROM profiles p
LEFT JOIN workouts w ON w.profile_id = p.id
WHERE p.user_id IS NOT NULL
GROUP BY p.user_id;

-- name: CountFailedJobs :one
SELECT COUNT(*)::bigint FROM gue_jobs
WHERE error_count > 0;

-- name: CountPendingJobs :one
SELECT COUNT(*)::bigint FROM gue_jobs
WHERE error_count = 0;

-- name: ListFailedJobs :many
SELECT * FROM gue_jobs
WHERE error_count > 0
ORDER BY updated_at DESC
LIMIT $1 OFFSET $2;

-- name: RequeueFailedJobs :execrows
UPDATE gue_jobs
SET run_at = $1, error_count = 0, last_error = NULL, updated_at = $1
WHERE error_count > 0;

-- name: DeleteFailedJobs :execrows
DELETE FROM gue_jobs
WHERE error_count > 0;

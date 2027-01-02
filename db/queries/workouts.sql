-- name: CreateWorkout :one
INSERT INTO workouts (
    created_at,
    updated_at,
    profile_id,
    date,
    date_end,
    visibility,
    store_original_file,
    metric_preferences,
    name,
    creator,
    notes,
    type,
    sub_type,
    custom_type,
    stats_id,
    total_distance,
    total_distance2_d,
    total_duration,
    pause_duration,
    total_repetitions,
    total_weight,
    extra_metrics,
    locked,
    dirty,
    is_remote,
    remote_ap_status_id,
    remote_url,
    remote_fit_url,
    public_uuid,
    planned_workout
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, COALESCE(NULLIF(sqlc.arg(public_uuid)::uuid, '00000000-0000-0000-0000-000000000000'::uuid), gen_random_uuid()), sqlc.arg(planned_workout)
)
RETURNING *;

-- name: UpdateWorkout :one
UPDATE workouts
SET
    updated_at = $2,
    date = $3,
    date_end = $4,
    visibility = $5,
    store_original_file = $6,
    metric_preferences = $7,
    name = $8,
    creator = $9,
    notes = $10,
    type = $11,
    sub_type = $12,
    custom_type = $13,
    stats_id = $14,
    total_distance = $15,
    total_distance2_d = $16,
    total_duration = $17,
    pause_duration = $18,
    total_repetitions = $19,
    total_weight = $20,
    extra_metrics = $21,
    locked = $22,
    dirty = $23,
    is_remote = $24,
    remote_ap_status_id = $25,
    remote_url = $26,
    remote_fit_url = $27,
    planned_workout = $28
WHERE id = $1
RETURNING *;

-- name: GetWorkoutByID :one
SELECT * FROM workouts
WHERE id = $1;

-- name: GetWorkoutByPublicUUID :one
SELECT * FROM workouts
WHERE public_uuid = $1;

-- name: GetWorkoutByRemoteAPStatusID :one
SELECT * FROM workouts
WHERE remote_ap_status_id = $1;

-- name: GetWorkoutByProfileAndDate :one
SELECT * FROM workouts
WHERE profile_id = $1 AND date = $2;

-- name: DeleteWorkoutByID :execrows
DELETE FROM workouts
WHERE id = $1;

-- name: SetWorkoutDirty :exec
UPDATE workouts
SET dirty = $2, updated_at = $3
WHERE id = $1;

-- name: ListAllWorkoutIDs :many
SELECT id FROM workouts
ORDER BY id ASC;

-- name: ListWorkoutsByIDsAndProfile :many
SELECT * FROM workouts
WHERE profile_id = $1 AND id = ANY($2::bigint[])
ORDER BY date DESC, id DESC;

-- name: ListWorkoutsByProfile :many
SELECT * FROM workouts
WHERE profile_id = $1
ORDER BY date DESC, id DESC;

-- name: ListWorkoutCalendar :many
SELECT * FROM workouts w
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.date >= sqlc.arg('start_date')
  AND w.date < sqlc.arg('end_date')
  AND (
      sqlc.arg('target_profile_id')::bigint = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
ORDER BY w.date ASC, w.id ASC;

-- name: ListWorkoutTypesByProfile :many
SELECT DISTINCT w.type
FROM workouts w
WHERE w.profile_id = $1
  AND w.type IS NOT NULL
  AND w.type <> ''
ORDER BY w.type ASC;

-- name: ListWorkoutSubTypesByProfile :many
SELECT DISTINCT w.sub_type
FROM workouts w
WHERE w.profile_id = $1
  AND w.sub_type IS NOT NULL
  AND w.sub_type <> ''
ORDER BY w.sub_type ASC;

-- name: ListWorkoutTypeSubTypesByProfile :many
SELECT w.type::text AS type, w.sub_type::text AS sub_type
FROM workouts w
WHERE w.profile_id = $1
  AND w.type IS NOT NULL
  AND w.type <> ''
  AND w.sub_type IS NOT NULL
  AND w.sub_type <> ''
GROUP BY w.type, w.sub_type
ORDER BY w.type ASC, w.sub_type ASC;

-- name: CanReadWorkout :one
SELECT EXISTS (
    SELECT 1 FROM workouts w
    WHERE w.id = sqlc.arg('workout_id')
      AND (
          w.profile_id = sqlc.arg('viewer_profile_id')::bigint
          OR sqlc.arg('viewer_is_admin')::boolean = true
          OR w.visibility = 'public'
          OR (
              w.visibility = 'followers'
              AND sqlc.arg('viewer_profile_id')::bigint > 0
              AND EXISTS (
                  SELECT 1 FROM followers f
                  WHERE f.following_profile_id = w.profile_id
                    AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                    AND f.approved = true
              )
          )
      )
)::boolean AS can_read;

-- name: CountWorkoutsByProfileAndFilters :one
SELECT COUNT(*)::bigint
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND (
      sqlc.arg('target_profile_id')::bigint = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
  AND (sqlc.narg('sub_type')::text IS NULL OR w.sub_type = sqlc.narg('sub_type')::text)
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
  AND (sqlc.narg('visibility')::text IS NULL OR w.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(w.notes, '') ILIKE '%' || sqlc.narg('search')::text || '%');

-- name: ListWorkoutsByProfileAndFilters :many
SELECT w.*
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND (
      sqlc.arg('target_profile_id')::bigint = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR w.visibility = 'public'
      OR (
          w.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = w.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
  AND (sqlc.narg('sub_type')::text IS NULL OR w.sub_type = sqlc.narg('sub_type')::text)
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
  AND (sqlc.narg('visibility')::text IS NULL OR w.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(w.notes, '') ILIKE '%' || sqlc.narg('search')::text || '%')
ORDER BY
    CASE WHEN sqlc.arg('order_by')::text = 'total_distance' AND sqlc.arg('order_dir')::text = 'asc' THEN w.total_distance END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_distance' AND sqlc.arg('order_dir')::text = 'desc' THEN w.total_distance END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_duration' AND sqlc.arg('order_dir')::text = 'asc' THEN w.total_duration END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_duration' AND sqlc.arg('order_dir')::text = 'desc' THEN w.total_duration END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_weight' AND sqlc.arg('order_dir')::text = 'asc' THEN w.total_weight END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_weight' AND sqlc.arg('order_dir')::text = 'desc' THEN w.total_weight END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_repetitions' AND sqlc.arg('order_dir')::text = 'asc' THEN w.total_repetitions END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_repetitions' AND sqlc.arg('order_dir')::text = 'desc' THEN w.total_repetitions END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_up' AND sqlc.arg('order_dir')::text = 'asc' THEN ws.total_up END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_up' AND sqlc.arg('order_dir')::text = 'desc' THEN ws.total_up END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_down' AND sqlc.arg('order_dir')::text = 'asc' THEN ws.total_down END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'total_down' AND sqlc.arg('order_dir')::text = 'desc' THEN ws.total_down END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'average_speed_no_pause' AND sqlc.arg('order_dir')::text = 'asc' THEN ws.average_speed_no_pause END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'average_speed_no_pause' AND sqlc.arg('order_dir')::text = 'desc' THEN ws.average_speed_no_pause END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'max_speed' AND sqlc.arg('order_dir')::text = 'asc' THEN ws.max_speed END ASC,
    CASE WHEN sqlc.arg('order_by')::text = 'max_speed' AND sqlc.arg('order_dir')::text = 'desc' THEN ws.max_speed END DESC,
    CASE WHEN sqlc.arg('order_by')::text = 'date' AND sqlc.arg('order_dir')::text = 'asc' THEN w.date END ASC,
    w.date DESC,
    w.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: ListRecentFeedGlobal :many
SELECT w.*
FROM workouts w
WHERE w.visibility = 'public'
   OR w.profile_id = sqlc.arg('viewer_profile_id')::bigint
   OR (
       w.visibility = 'followers'
       AND sqlc.arg('viewer_profile_id')::bigint > 0
       AND EXISTS (
           SELECT 1 FROM followers f
           WHERE f.following_profile_id = w.profile_id
             AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
             AND f.approved = true
       )
   )
ORDER BY w.date DESC, w.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: ListRecentFeedFollowing :many
SELECT w.*
FROM workouts w
WHERE w.profile_id = sqlc.arg('viewer_profile_id')::bigint
   OR (
       w.visibility IN ('public', 'followers')
       AND sqlc.arg('viewer_profile_id')::bigint > 0
       AND EXISTS (
           SELECT 1 FROM followers f
           WHERE f.following_profile_id = w.profile_id
             AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
             AND f.approved = true
       )
   )
ORDER BY w.date DESC, w.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: CountRecentFeedGlobal :one
SELECT COUNT(*)::bigint
FROM workouts w
WHERE w.visibility = 'public'
   OR w.profile_id = sqlc.arg('viewer_profile_id')::bigint
   OR (
       w.visibility = 'followers'
       AND sqlc.arg('viewer_profile_id')::bigint > 0
       AND EXISTS (
           SELECT 1 FROM followers f
           WHERE f.following_profile_id = w.profile_id
             AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
             AND f.approved = true
       )
   );

-- name: CountRecentFeedFollowing :one
SELECT COUNT(*)::bigint
FROM workouts w
WHERE w.profile_id = sqlc.arg('viewer_profile_id')::bigint
   OR (
       w.visibility IN ('public', 'followers')
       AND sqlc.arg('viewer_profile_id')::bigint > 0
       AND EXISTS (
           SELECT 1 FROM followers f
           WHERE f.following_profile_id = w.profile_id
             AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
             AND f.approved = true
       )
   );

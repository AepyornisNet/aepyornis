-- name: GetUserWorkoutStatistics :many
SELECT
    to_char(w.date, sqlc.arg('date_format')::text) AS bucket,
    COALESCE(w.type, '')::text AS workout_type,
    COUNT(*)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration,
    COALESCE(SUM(w.pause_duration), 0)::bigint AS pause_duration,
    COALESCE(SUM(COALESCE(ws.total_up, 0)), 0)::double precision AS up,
    COALESCE(SUM(COALESCE(ws.total_down, 0)), 0)::double precision AS down,
    COALESCE(SUM(w.total_repetitions), 0)::bigint AS repetitions,
    COALESCE(SUM(w.total_weight), 0)::double precision AS weight,
    COALESCE(MAX(ws.max_speed), 0)::double precision AS max_speed,
    CASE
        WHEN SUM(COALESCE(w.total_duration, 0)) > 0
        THEN (SUM(COALESCE(w.total_distance, 0)) / (SUM(COALESCE(w.total_duration, 0))::double precision / 1000000000.0))::double precision
        ELSE 0::double precision
    END AS average_speed,
    CASE
        WHEN SUM(GREATEST(COALESCE(w.total_duration, 0) - COALESCE(w.pause_duration, 0), 0)) > 0
        THEN (SUM(COALESCE(w.total_distance, 0)) / (SUM(GREATEST(COALESCE(w.total_duration, 0) - COALESCE(w.pause_duration, 0), 0))::double precision / 1000000000.0))::double precision
        ELSE 0::double precision
    END AS average_speed_no_pause
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
GROUP BY bucket, w.type
ORDER BY bucket ASC, w.type ASC;

-- name: GetUserWorkoutTotals :many
SELECT
    COALESCE(w.type, '')::text AS workout_type,
    COUNT(*)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration,
    COALESCE(SUM(COALESCE(ws.total_up, 0)), 0)::double precision AS up,
    COALESCE(SUM(COALESCE(ws.total_down, 0)), 0)::double precision AS down,
    COALESCE(SUM(w.total_repetitions), 0)::bigint AS repetitions,
    COALESCE(SUM(w.total_weight), 0)::double precision AS weight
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
GROUP BY w.type
ORDER BY w.type ASC;

-- name: GetHighestWorkoutType :one
SELECT COALESCE(w.type, '')::text AS workout_type
FROM workouts w
WHERE w.profile_id = $1
  AND w.type IS NOT NULL
  AND w.type <> ''
GROUP BY w.type
ORDER BY COUNT(*) DESC, w.type ASC
LIMIT 1;

-- name: CountVisibleWorkoutsByProfile :one
SELECT COUNT(*)::bigint
FROM workouts w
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
  );

-- name: ListStoredDistanceRecords :many
SELECT
    w.type::text AS workout_type,
    wir.label::text AS label,
    wir.target_distance::double precision AS target_distance,
    wir.distance::double precision AS distance,
    wir.duration_seconds::double precision AS duration_seconds,
    wir.average::double precision AS average,
    wir.workout_id::bigint AS workout_id,
    w.date AS workout_date,
    w.name::text AS workout_name
FROM (
    SELECT
        wir.*,
        w.date,
        w.type,
        ROW_NUMBER() OVER (
            PARTITION BY w.type, wir.label
            ORDER BY wir.duration_seconds ASC, w.date ASC, wir.id ASC
        ) AS rn
    FROM workout_interval_records wir
    JOIN workouts w ON w.id = wir.workout_id
    WHERE w.profile_id = sqlc.arg('target_profile_id')
      AND wir.type = 'speed'
      AND COALESCE(w.sub_type, '') <> 'virtual'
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
      AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
      AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
) wir
JOIN workouts w ON w.id = wir.workout_id
WHERE wir.rn = 1
ORDER BY w.type ASC, wir.target_distance ASC;

-- name: ListStoredPowerRecords :many
SELECT
    w.type::text AS workout_type,
    wir.label::text AS label,
    wir.target_distance::double precision AS target_distance,
    wir.distance::double precision AS distance,
    wir.duration_seconds::double precision AS duration_seconds,
    wir.average::double precision AS average,
    wir.workout_id::bigint AS workout_id,
    w.date AS workout_date,
    w.name::text AS workout_name
FROM (
    SELECT
        wir.*,
        w.date,
        w.type,
        ROW_NUMBER() OVER (
            PARTITION BY w.type, wir.label
            ORDER BY wir.average DESC, w.date ASC, wir.id ASC
        ) AS rn
    FROM workout_interval_records wir
    JOIN workouts w ON w.id = wir.workout_id
    WHERE w.profile_id = sqlc.arg('target_profile_id')
      AND wir.type = 'power'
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
      AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
      AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
) wir
JOIN workouts w ON w.id = wir.workout_id
WHERE wir.rn = 1
ORDER BY w.type ASC, wir.target_distance ASC;

-- name: CountDistanceRecordRanking :one
SELECT COUNT(*)::bigint
FROM workout_interval_records wir
JOIN workouts w ON w.id = wir.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND wir.type = 'speed'
  AND wir.label = sqlc.arg('label')
  AND COALESCE(w.sub_type, '') <> 'virtual'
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz);

-- name: ListDistanceRecordRanking :many
SELECT
    wir.workout_id::bigint AS workout_id,
    w.date AS workout_date,
    w.name::text AS workout_name,
    wir.label::text AS label,
    wir.target_distance::double precision AS target_distance,
    wir.distance::double precision AS distance,
    wir.duration_seconds::double precision AS duration_seconds,
    wir.average::double precision AS average
FROM workout_interval_records wir
JOIN workouts w ON w.id = wir.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND wir.type = 'speed'
  AND wir.label = sqlc.arg('label')
  AND COALESCE(w.sub_type, '') <> 'virtual'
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
ORDER BY wir.duration_seconds ASC, w.date ASC, wir.id ASC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: CountPowerRecordRanking :one
SELECT COUNT(*)::bigint
FROM workout_interval_records wir
JOIN workouts w ON w.id = wir.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND wir.type = 'power'
  AND wir.label = sqlc.arg('label')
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz);

-- name: ListPowerRecordRanking :many
SELECT
    wir.workout_id::bigint AS workout_id,
    w.date AS workout_date,
    w.name::text AS workout_name,
    wir.label::text AS label,
    wir.target_distance::double precision AS target_distance,
    wir.distance::double precision AS distance,
    wir.duration_seconds::double precision AS duration_seconds,
    wir.average::double precision AS average
FROM workout_interval_records wir
JOIN workouts w ON w.id = wir.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND wir.type = 'power'
  AND wir.label = sqlc.arg('label')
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
ORDER BY wir.average DESC, w.date ASC, wir.id ASC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: CountClimbRanking :one
SELECT COUNT(*)::bigint
FROM workout_climbs wc
JOIN workouts w ON w.id = wc.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND COALESCE(w.sub_type, '') <> 'virtual'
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz);

-- name: ListClimbRanking :many
SELECT
    wc.workout_id::bigint AS workout_id,
    w.date AS workout_date,
    w.name::text AS workout_name,
    wc.gain::double precision AS gain,
    wc.length::double precision AS length,
    wc.avg_slope::double precision AS avg_slope,
    wc.duration::bigint AS duration,
    COALESCE(wc.category, '')::text AS category,
    COALESCE(wc.start_idx, 0)::bigint AS start_idx,
    COALESCE(wc.end_idx, 0)::bigint AS end_idx
FROM workout_climbs wc
JOIN workouts w ON w.id = wc.workout_id
WHERE w.profile_id = sqlc.arg('target_profile_id')
  AND w.type = sqlc.arg('workout_type')
  AND COALESCE(w.sub_type, '') <> 'virtual'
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
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date <= sqlc.narg('end_date')::timestamptz)
ORDER BY wc.gain DESC, wc.length DESC, w.date ASC, wc.sort_order ASC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

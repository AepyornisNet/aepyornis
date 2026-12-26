-- name: GetUserWorkoutStatistics :many
SELECT
    to_char(date_trunc(sqlc.arg('trunc_unit')::text, w.date), 'YYYY-MM-DD')::text AS bucket,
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
    END AS average_speed_no_pause,
    COALESCE(AVG(NULLIF(ws.average_heart_rate, 0)), 0)::double precision AS average_heart_rate,
    COALESCE(AVG(NULLIF(ws.average_power, 0)), 0)::double precision AS average_power,
    COALESCE(AVG(NULLIF(ws.average_cadence, 0)), 0)::double precision AS average_cadence
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
GROUP BY bucket, w.type
ORDER BY bucket ASC, w.type ASC;

-- name: GetUserPeriodSummary :one
SELECT
    COUNT(*)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration,
    COALESCE(SUM(COALESCE(ws.total_up, 0)), 0)::double precision AS up,
    COUNT(DISTINCT to_char(w.date, 'YYYY-MM-DD'))::bigint AS active_days
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('start_date')::timestamptz IS NULL OR w.date >= sqlc.narg('start_date')::timestamptz)
  AND (sqlc.narg('end_date')::timestamptz IS NULL OR w.date < sqlc.narg('end_date')::timestamptz)
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text);

-- name: GetUserDailyActivity :many
SELECT
    to_char(w.date, 'YYYY-MM-DD')::text AS day,
    COUNT(*)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration,
    COALESCE(SUM(COALESCE(ws.total_up, 0)), 0)::double precision AS up
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
GROUP BY day
ORDER BY day ASC;

-- name: GetUserYearlyMonthlyStats :many
SELECT
    EXTRACT(YEAR FROM w.date)::int AS year,
    EXTRACT(MONTH FROM w.date)::int AS month,
    COUNT(*)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration,
    COALESCE(SUM(COALESCE(ws.total_up, 0)), 0)::double precision AS up
FROM workouts w
LEFT JOIN workout_stats ws ON ws.id = w.stats_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND EXTRACT(YEAR FROM w.date)::int >= sqlc.arg('start_year')::int
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
GROUP BY year, month
ORDER BY year ASC, month ASC;

-- name: ListUserActiveEquipmentUsage :many
SELECT
    e.id,
    e.name,
    COUNT(w.id)::bigint AS workouts,
    COALESCE(SUM(w.total_distance), 0)::double precision AS distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS duration
FROM equipment e
JOIN workout_equipment we ON we.equipment_id = e.id
JOIN workouts w ON w.id = we.workout_id
WHERE e.profile_id = sqlc.arg('profile_id')
  AND e.active = true
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
GROUP BY e.id, e.name
ORDER BY distance DESC, duration DESC
LIMIT 8;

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

-- name: GetPersonalRecordMetrics :one
WITH visible_workouts AS (
    SELECT
        w.id,
        w.date,
        w.type,
        w.sub_type,
        COALESCE(w.total_distance, 0)::double precision AS total_distance,
        COALESCE(w.total_duration, 0)::double precision AS total_duration,
        COALESCE(ws.max_speed, 0)::double precision AS max_speed,
        COALESCE(ws.total_up, 0)::double precision AS total_up,
        COALESCE(ws.average_speed, 0)::double precision AS average_speed,
        COALESCE(ws.average_speed_no_pause, 0)::double precision AS average_speed_no_pause
    FROM workouts w
    LEFT JOIN workout_stats ws ON w.stats_id = ws.id
    LEFT JOIN workout_geo_meta gm ON w.id = gm.workout_id
    WHERE w.profile_id = sqlc.arg('target_profile_id')
      AND w.type = sqlc.arg('workout_type')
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
),
eligible_workouts AS (
    SELECT *
    FROM visible_workouts vw
    WHERE (cardinality(sqlc.arg('excluded_types')::text[]) = 0 OR NOT (vw.type = ANY(sqlc.arg('excluded_types')::text[])))
      AND (vw.sub_type IS NULL OR cardinality(sqlc.arg('excluded_sub_types')::text[]) = 0 OR NOT (vw.sub_type = ANY(sqlc.arg('excluded_sub_types')::text[])))
      AND (vw.sub_type IS NULL OR LOWER(vw.sub_type) NOT LIKE '%virtual%')
)
SELECT
    COALESCE((SELECT id FROM eligible_workouts ORDER BY total_distance DESC LIMIT 1), 0)::bigint AS distance_id,
    COALESCE((SELECT total_distance FROM eligible_workouts ORDER BY total_distance DESC LIMIT 1), 0)::double precision AS distance_value,
    COALESCE((SELECT date FROM eligible_workouts ORDER BY total_distance DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS distance_date,

    COALESCE((SELECT id FROM eligible_workouts ORDER BY max_speed DESC LIMIT 1), 0)::bigint AS max_speed_id,
    COALESCE((SELECT max_speed FROM eligible_workouts ORDER BY max_speed DESC LIMIT 1), 0)::double precision AS max_speed_value,
    COALESCE((SELECT date FROM eligible_workouts ORDER BY max_speed DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS max_speed_date,

    COALESCE((SELECT id FROM eligible_workouts ORDER BY total_up DESC LIMIT 1), 0)::bigint AS total_up_id,
    COALESCE((SELECT total_up FROM eligible_workouts ORDER BY total_up DESC LIMIT 1), 0)::double precision AS total_up_value,
    COALESCE((SELECT date FROM eligible_workouts ORDER BY total_up DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS total_up_date,

    COALESCE((SELECT id FROM eligible_workouts ORDER BY average_speed DESC LIMIT 1), 0)::bigint AS average_speed_id,
    COALESCE((SELECT average_speed FROM eligible_workouts ORDER BY average_speed DESC LIMIT 1), 0)::double precision AS average_speed_value,
    COALESCE((SELECT date FROM eligible_workouts ORDER BY average_speed DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS average_speed_date,

    COALESCE((SELECT id FROM eligible_workouts ORDER BY average_speed_no_pause DESC LIMIT 1), 0)::bigint AS average_speed_no_pause_id,
    COALESCE((SELECT average_speed_no_pause FROM eligible_workouts ORDER BY average_speed_no_pause DESC LIMIT 1), 0)::double precision AS average_speed_no_pause_value,
    COALESCE((SELECT date FROM eligible_workouts ORDER BY average_speed_no_pause DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS average_speed_no_pause_date,

    COALESCE((SELECT id FROM visible_workouts ORDER BY total_duration DESC LIMIT 1), 0)::bigint AS duration_id,
    COALESCE((SELECT total_duration FROM visible_workouts ORDER BY total_duration DESC LIMIT 1), 0)::double precision AS duration_value,
    COALESCE((SELECT date FROM visible_workouts ORDER BY total_duration DESC LIMIT 1), '0001-01-01T00:00:00Z'::timestamptz)::timestamptz AS duration_date;

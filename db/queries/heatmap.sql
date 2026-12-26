-- name: ListWorkoutCoordinatesRaw :many
SELECT
    ST_Y(wr.point)::double precision AS lat,
    ST_X(wr.point)::double precision AS lng
FROM workout_records wr
JOIN workouts w ON w.id = wr.workout_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND wr.point IS NOT NULL
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
  AND (sqlc.narg('sub_type')::text IS NULL OR w.sub_type = sqlc.narg('sub_type')::text)
  AND (
      NOT sqlc.arg('exclude_indoor')::boolean
      OR (
          w.type NOT IN ('virtual_activity', 'indoor_hand_cycling')
          AND LOWER(TRIM(COALESCE(w.sub_type, ''))) NOT IN ('spin', 'treadmill')
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%indoor%'
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%virtual%'
      )
  )
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (
      sqlc.narg('min_lon')::double precision IS NULL
      OR ST_Intersects(
          wr.point,
          ST_MakeEnvelope(
              sqlc.narg('min_lon')::double precision,
              sqlc.narg('min_lat')::double precision,
              sqlc.narg('max_lon')::double precision,
              sqlc.narg('max_lat')::double precision,
              4326
          )
      )
  )
ORDER BY wr.workout_id ASC, wr.sort_order ASC;

-- name: ListWorkoutCoordinatesAggregated :many
SELECT
    ST_Y(ST_SnapToGrid(wr.point, sqlc.arg('cell_size')::double precision))::double precision AS lat,
    ST_X(ST_SnapToGrid(wr.point, sqlc.arg('cell_size')::double precision))::double precision AS lng,
    COUNT(*)::bigint AS weight
FROM workout_records wr
JOIN workouts w ON w.id = wr.workout_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND wr.point IS NOT NULL
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
  AND (sqlc.narg('sub_type')::text IS NULL OR w.sub_type = sqlc.narg('sub_type')::text)
  AND (
      NOT sqlc.arg('exclude_indoor')::boolean
      OR (
          w.type NOT IN ('virtual_activity', 'indoor_hand_cycling')
          AND LOWER(TRIM(COALESCE(w.sub_type, ''))) NOT IN ('spin', 'treadmill')
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%indoor%'
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%virtual%'
      )
  )
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
  AND (
      sqlc.narg('min_lon')::double precision IS NULL
      OR ST_Intersects(
          wr.point,
          ST_MakeEnvelope(
              sqlc.narg('min_lon')::double precision,
              sqlc.narg('min_lat')::double precision,
              sqlc.narg('max_lon')::double precision,
              sqlc.narg('max_lat')::double precision,
              4326
          )
      )
  )
GROUP BY 1, 2;

-- name: RefreshWorkoutTrack :exec
INSERT INTO workout_tracks (workout_id, track, updated_at)
SELECT
    wr.workout_id,
    ST_SimplifyPreserveTopology(
        ST_MakeLine(wr.point ORDER BY wr.sort_order),
        0.00005
    ) AS track,
    NOW()
FROM workout_records wr
WHERE wr.workout_id = sqlc.arg('workout_id')::bigint
  AND wr.point IS NOT NULL
GROUP BY wr.workout_id
HAVING COUNT(*) >= 2
ON CONFLICT (workout_id) DO UPDATE SET
    track = EXCLUDED.track,
    updated_at = EXCLUDED.updated_at;

-- name: DeleteWorkoutTrack :exec
DELETE FROM workout_tracks
WHERE workout_id = sqlc.arg('workout_id')::bigint;

-- name: ListWorkoutHeatmapTracks :many
SELECT
    w.id,
    w.public_uuid::text AS public_uuid,
    w.name,
    COALESCE(w.type, '')::text AS type,
    COALESCE(w.sub_type, '')::text AS sub_type,
    w.date,
    COALESCE(w.total_distance, 0)::double precision AS total_distance,
    COALESCE(w.total_duration, 0)::bigint AS total_duration,
    ST_AsEncodedPolyline(
        CASE
            WHEN sqlc.arg('tolerance')::double precision > 0
                THEN ST_SimplifyPreserveTopology(wt.track, sqlc.arg('tolerance')::double precision)
            ELSE wt.track
        END,
        5
    )::text AS polyline
FROM workout_tracks wt
JOIN workouts w ON w.id = wt.workout_id
WHERE w.profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('workout_type')::text IS NULL OR w.type = sqlc.narg('workout_type')::text)
  AND (sqlc.narg('sub_type')::text IS NULL OR w.sub_type = sqlc.narg('sub_type')::text)
  AND (
      NOT sqlc.arg('exclude_indoor')::boolean
      OR (
          w.type NOT IN ('virtual_activity', 'indoor_hand_cycling')
          AND LOWER(TRIM(COALESCE(w.sub_type, ''))) NOT IN ('spin', 'treadmill')
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%indoor%'
          AND LOWER(COALESCE(w.sub_type, '')) NOT LIKE '%virtual%'
      )
  )
  AND (sqlc.narg('since')::timestamptz IS NULL OR w.date >= sqlc.narg('since')::timestamptz)
ORDER BY w.date DESC;

-- name: CreateTour :one
INSERT INTO tours (
    created_at, updated_at, profile_id, name, description, visibility
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: GetTourByID :one
SELECT * FROM tours
WHERE id = $1;

-- name: GetTourByProfileAndID :one
SELECT * FROM tours
WHERE id = $1 AND profile_id = $2;

-- name: UpdateTour :one
UPDATE tours
SET
    updated_at = $2,
    name = $3,
    description = $4,
    visibility = $5
WHERE id = $1
RETURNING *;

-- name: DeleteTour :execrows
DELETE FROM tours
WHERE id = $1 AND profile_id = $2;

-- name: CountToursByProfileID :one
SELECT COUNT(*)::bigint
FROM tours
WHERE (
      profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR visibility = 'public'
      OR (
          visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = tours.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('search')::text IS NULL OR name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(description, '') ILIKE '%' || sqlc.narg('search')::text || '%');

-- name: ListTours :many
SELECT
    t.id, t.created_at, t.updated_at, t.profile_id, t.name, t.description, t.visibility,
    tw.workout_count,
    tw.total_distance,
    tw.total_duration,
    tw.total_up,
    tw.total_down,
    tw.first_date,
    tw.last_date
FROM tours t
JOIN LATERAL (
    SELECT
        COUNT(w.id)::bigint AS workout_count,
        COALESCE(SUM(w.total_distance), 0)::double precision AS total_distance,
        COALESCE(SUM(w.total_duration), 0)::bigint AS total_duration,
        COALESCE(SUM(s.total_up), 0)::double precision AS total_up,
        COALESCE(SUM(s.total_down), 0)::double precision AS total_down,
        MIN(w.date)::timestamp AS first_date,
        MAX(w.date)::timestamp AS last_date
    FROM tour_workouts tw2
    JOIN workouts w ON w.id = tw2.workout_id
    LEFT JOIN workout_stats s ON s.id = w.stats_id
    WHERE tw2.tour_id = t.id
) tw ON true
WHERE (
      t.profile_id = sqlc.arg('viewer_profile_id')::bigint
      OR sqlc.arg('viewer_is_admin')::boolean = true
      OR t.visibility = 'public'
      OR (
          t.visibility = 'followers'
          AND sqlc.arg('viewer_profile_id')::bigint > 0
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = t.profile_id
                AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                AND f.approved = true
          )
      )
  )
  AND (sqlc.narg('search')::text IS NULL OR t.name ILIKE '%' || sqlc.narg('search')::text || '%' OR COALESCE(t.description, '') ILIKE '%' || sqlc.narg('search')::text || '%')
ORDER BY t.updated_at DESC, t.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: AddWorkoutsToTour :exec
INSERT INTO tour_workouts (tour_id, workout_id)
VALUES ($1, $2)
ON CONFLICT (tour_id, workout_id) DO NOTHING;

-- name: RemoveWorkoutFromTour :execrows
DELETE FROM tour_workouts
WHERE tour_id = $1 AND workout_id = $2;

-- name: DeleteWorkoutsFromTour :exec
DELETE FROM tour_workouts
WHERE tour_id = $1 AND workout_id = ANY($2::bigint[]);

-- name: ListTourWorkoutIDs :many
SELECT workout_id FROM tour_workouts
WHERE tour_id = $1
ORDER BY workout_id ASC;

-- name: GetTourWorkouts :many
SELECT w.*
FROM tour_workouts tw
JOIN workouts w ON w.id = tw.workout_id
WHERE tw.tour_id = $1
ORDER BY w.date ASC, w.id ASC;

-- name: GetTourWorkoutTracks :many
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
FROM tour_workouts tw
JOIN workout_tracks wt ON wt.workout_id = tw.workout_id
JOIN workouts w ON w.id = tw.workout_id
WHERE tw.tour_id = sqlc.arg('tour_id')
ORDER BY w.date ASC, w.id ASC;

-- name: GetTourStats :one
SELECT
    COUNT(w.id)::bigint AS workout_count,
    COALESCE(SUM(w.total_distance), 0)::double precision AS total_distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS total_duration,
    COALESCE(SUM(s.total_up), 0)::double precision AS total_up,
    COALESCE(SUM(s.total_down), 0)::double precision AS total_down,
    MIN(w.date)::timestamp AS first_date,
    MAX(w.date)::timestamp AS last_date
FROM tour_workouts tw
JOIN workouts w ON w.id = tw.workout_id
LEFT JOIN workout_stats s ON s.id = w.stats_id
WHERE tw.tour_id = $1;

-- name: GetTourStatistics :one
SELECT
    COUNT(t.id)::bigint AS tour_count,
    COUNT(w.id)::bigint AS workout_count,
    COALESCE(SUM(w.total_distance), 0)::double precision AS total_distance,
    COALESCE(SUM(w.total_duration), 0)::bigint AS total_duration,
    COALESCE(SUM(s.total_up), 0)::double precision AS total_up,
    COALESCE(SUM(s.total_down), 0)::double precision AS total_down
FROM tours t
LEFT JOIN tour_workouts tw ON tw.tour_id = t.id
LEFT JOIN workouts w ON w.id = tw.workout_id
LEFT JOIN workout_stats s ON s.id = w.stats_id
WHERE (
      t.profile_id = sqlc.arg('profile_id')::bigint
      OR (
          t.visibility IN ('followers', 'public')
          AND EXISTS (
              SELECT 1 FROM followers f
              WHERE f.following_profile_id = t.profile_id
                AND f.profile_id = sqlc.arg('profile_id')::bigint
                AND f.approved = true
          )
      )
  );

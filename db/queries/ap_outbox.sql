-- name: CreateAPStatusWorkout :one
INSERT INTO ap_outbox_workout (
    created_at, updated_at, profile_id, workout_id,
    fit_filename, fit_content, fit_checksum, fit_content_type
) VALUES (
    $1, $2, $3, $4,
    $5, $6, $7, $8
)
ON CONFLICT (profile_id, workout_id) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    fit_filename = EXCLUDED.fit_filename,
    fit_content = EXCLUDED.fit_content,
    fit_checksum = EXCLUDED.fit_checksum,
    fit_content_type = EXCLUDED.fit_content_type
RETURNING *;

-- name: UpdateAPStatusWorkoutContent :one
UPDATE ap_outbox_workout
SET
    updated_at = $2,
    fit_filename = $3,
    fit_content = $4,
    fit_checksum = $5,
    fit_content_type = $6
WHERE id = $1
RETURNING *;

-- name: DeleteAPStatusWorkoutByProfileAndWorkout :execrows
DELETE FROM ap_outbox_workout
WHERE profile_id = $1 AND workout_id = $2;

-- name: GetOutboxEntryForWorkout :one
SELECT s.*
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = sqlc.arg('workout_id')::bigint
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
ORDER BY s.id ASC
LIMIT 1;

-- name: GetPublishedWorkoutsMap :many
SELECT ow.workout_id::bigint AS workout_id
FROM ap_outbox_workout ow
JOIN profiles p ON p.id = ow.profile_id
WHERE p.user_id = $1
  AND ow.workout_id = ANY($2::bigint[]);

-- name: CountOutboxEntriesByProfile :one
SELECT COUNT(*)::bigint
FROM ap_statuses s
WHERE s.profile_id = sqlc.arg('owner_profile_id')
  AND s.origin = 'local'
  AND s.deleted_at IS NULL
  AND (
      sqlc.arg('owner_profile_id')::bigint = sqlc.arg('viewer_profile_id')::bigint
      OR COALESCE(s."to", '[]'::jsonb) @> '["https://www.w3.org/ns/activitystreams#Public"]'::jsonb
      OR COALESCE(s.cc, '[]'::jsonb) @> '["https://www.w3.org/ns/activitystreams#Public"]'::jsonb
      OR (
          sqlc.arg('viewer_profile_id')::bigint > 0
          AND (
              (
                  sqlc.narg('viewer_actor_url')::text IS NOT NULL
                  AND (
                      COALESCE(s."to", '[]'::jsonb) @> jsonb_build_array(sqlc.narg('viewer_actor_url')::text)
                      OR COALESCE(s.cc, '[]'::jsonb) @> jsonb_build_array(sqlc.narg('viewer_actor_url')::text)
                  )
              )
              OR (
                  sqlc.narg('owner_followers_url')::text IS NOT NULL
                  AND (
                      COALESCE(s."to", '[]'::jsonb) @> jsonb_build_array(sqlc.narg('owner_followers_url')::text)
                      OR COALESCE(s.cc, '[]'::jsonb) @> jsonb_build_array(sqlc.narg('owner_followers_url')::text)
                  )
                  AND EXISTS (
                      SELECT 1 FROM followers f
                      WHERE f.following_profile_id = s.profile_id
                        AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                        AND f.approved = true
                  )
              )
          )
      )
  );

-- name: ListOutboxEntriesByProfile :many
SELECT s.*
FROM ap_statuses s
WHERE s.profile_id = sqlc.arg('owner_profile_id')
  AND s.origin = 'local'
  AND s.deleted_at IS NULL
  AND (
      sqlc.arg('owner_profile_id')::bigint = sqlc.arg('viewer_profile_id')::bigint
      OR COALESCE(s."to", '[]'::jsonb) @> '["https://www.w3.org/ns/activitystreams#Public"]'::jsonb
      OR COALESCE(s.cc, '[]'::jsonb) @> '["https://www.w3.org/ns/activitystreams#Public"]'::jsonb
      OR (
          sqlc.arg('viewer_profile_id')::bigint > 0
          AND (
              (
                  sqlc.narg('viewer_actor_url')::text IS NOT NULL
                  AND (
                      COALESCE(s."to", '[]'::jsonb) @> jsonb_build_array(sqlc.narg('viewer_actor_url')::text)
                      OR COALESCE(s.cc, '[]'::jsonb) @> jsonb_build_array(sqlc.narg('viewer_actor_url')::text)
                  )
              )
              OR (
                  sqlc.narg('owner_followers_url')::text IS NOT NULL
                  AND (
                      COALESCE(s."to", '[]'::jsonb) @> jsonb_build_array(sqlc.narg('owner_followers_url')::text)
                      OR COALESCE(s.cc, '[]'::jsonb) @> jsonb_build_array(sqlc.narg('owner_followers_url')::text)
                  )
                  AND EXISTS (
                      SELECT 1 FROM followers f
                      WHERE f.following_profile_id = s.profile_id
                        AND f.profile_id = sqlc.arg('viewer_profile_id')::bigint
                        AND f.approved = true
                  )
              )
          )
      )
  )
ORDER BY s.published_at DESC NULLS LAST, s.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: GetOutboxEntryByUUIDAndProfile :one
SELECT * FROM ap_statuses
WHERE public_uuid = $1 AND profile_id = $2 AND origin = 'local' AND deleted_at IS NULL;

-- name: GetAPStatusWorkoutByID :one
SELECT * FROM ap_outbox_workout
WHERE id = $1;

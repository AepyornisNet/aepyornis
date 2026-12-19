-- name: InsertAPStatusLike :exec
INSERT INTO ap_status_likes (
    created_at, updated_at, status_id, profile_id, activity_id
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (status_id, profile_id) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    activity_id = COALESCE(NULLIF(EXCLUDED.activity_id, ''), ap_status_likes.activity_id);

-- name: DeleteAPStatusLike :execrows
DELETE FROM ap_status_likes
WHERE status_id = $1 AND profile_id = $2;

-- name: DeleteAPStatusLikeByActivityID :execrows
DELETE FROM ap_status_likes
WHERE activity_id = $1;

-- name: GetAPStatusLikeByWorkoutAndProfile :one
SELECT l.*
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = $1
  AND l.profile_id = $2
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
ORDER BY l.id DESC
LIMIT 1;

-- name: DeleteAPStatusLikeByWorkoutAndProfile :execrows
DELETE FROM ap_status_likes l
USING ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE l.status_id = s.id
  AND COALESCE(s.workout_id, ow.workout_id) = $1
  AND l.profile_id = $2
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL;

-- name: ListWorkoutLikesByWorkoutID :many
SELECT l.*
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = sqlc.arg('workout_id')::bigint
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
ORDER BY l.created_at DESC, l.id DESC;

-- name: CountWorkoutLikesMap :many
SELECT
    COALESCE(s.workout_id, ow.workout_id)::bigint AS workout_id,
    COUNT(*)::bigint AS like_count
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = ANY(sqlc.arg('workout_ids')::bigint[])
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
GROUP BY COALESCE(s.workout_id, ow.workout_id);

-- name: LikedWorkoutMapByProfile :many
SELECT COALESCE(s.workout_id, ow.workout_id)::bigint AS workout_id
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = ANY(sqlc.arg('workout_ids')::bigint[])
  AND l.profile_id = $1
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL;

-- name: ListRecentWorkoutLikesByWorkoutIDs :many
SELECT
    COALESCE(s.workout_id, ow.workout_id)::bigint AS workout_id,
    l.id,
    l.created_at,
    l.updated_at,
    l.status_id,
    l.profile_id,
    l.activity_id
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
CROSS JOIN LATERAL (
    SELECT l2.id, l2.created_at, l2.updated_at, l2.status_id, l2.profile_id, l2.activity_id
    FROM ap_status_likes l2
    WHERE l2.status_id = s.id
    ORDER BY l2.created_at DESC, l2.id DESC
    LIMIT sqlc.arg('limit_per_workout')::int
) l
WHERE COALESCE(s.workout_id, ow.workout_id) = ANY(sqlc.arg('workout_ids')::bigint[])
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
ORDER BY 1 ASC, l.created_at DESC, l.id DESC;

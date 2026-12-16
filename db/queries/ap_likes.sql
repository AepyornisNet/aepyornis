-- name: InsertAPStatusLike :exec
INSERT INTO ap_status_likes (
    created_at, updated_at, status_id, profile_id
) VALUES (
    $1, $2, $3, $4
)
ON CONFLICT (status_id, profile_id) DO NOTHING;

-- name: DeleteAPStatusLike :execrows
DELETE FROM ap_status_likes
WHERE status_id = $1 AND profile_id = $2;

-- name: ListWorkoutLikesByWorkoutID :many
SELECT l.*
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = $1
ORDER BY l.created_at DESC, l.id DESC;

-- name: CountWorkoutLikesMap :many
SELECT
    ow.workout_id::bigint AS workout_id,
    COUNT(*)::bigint AS like_count
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = ANY($1::bigint[])
GROUP BY ow.workout_id;

-- name: LikedWorkoutMapByProfile :many
SELECT ow.workout_id::bigint AS workout_id
FROM ap_status_likes l
JOIN ap_statuses s ON s.id = l.status_id
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = ANY($1::bigint[])
  AND l.profile_id = $2;

-- name: ListRecentWorkoutLikesByWorkoutIDs :many
SELECT
    ow.workout_id::bigint AS workout_id,
    l.id,
    l.created_at,
    l.updated_at,
    l.status_id,
    l.profile_id
FROM ap_outbox_workout ow
JOIN ap_statuses s ON s.ap_status_workout_id = ow.id
CROSS JOIN LATERAL (
    SELECT l2.id, l2.created_at, l2.updated_at, l2.status_id, l2.profile_id
    FROM ap_status_likes l2
    WHERE l2.status_id = s.id
    ORDER BY l2.created_at DESC, l2.id DESC
    LIMIT sqlc.arg('limit_per_workout')::int
) l
WHERE ow.workout_id = ANY(sqlc.arg('workout_ids')::bigint[])
ORDER BY ow.workout_id ASC, l.created_at DESC, l.id DESC;

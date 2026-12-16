-- name: GetAPStatusByID :one
SELECT * FROM ap_statuses
WHERE id = $1;

-- name: GetAPStatusByObjectID :one
SELECT * FROM ap_statuses
WHERE object_id = $1;

-- name: GetAPStatusByActivityID :one
SELECT * FROM ap_statuses
WHERE activity_id = $1;

-- name: GetAPStatusByWorkoutID :one
SELECT s.*
FROM ap_statuses s
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = $1
ORDER BY s.id ASC
LIMIT 1;

-- name: ResolveWorkoutIDByObjectOrActivityID :one
SELECT ow.workout_id::bigint AS workout_id
FROM ap_statuses s
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE s.object_id = $1 OR s.activity_id = $1
LIMIT 1;

-- name: ResolveWorkoutIDFromReplyObjectID :one
WITH RECURSIVE chain AS (
    SELECT s.id, s.ap_status_workout_id, s.in_reply_to_object_id, 0 AS depth
    FROM ap_statuses s
    WHERE s.object_id = $1 OR s.activity_id = $1
    UNION ALL
    SELECT p.id, p.ap_status_workout_id, p.in_reply_to_object_id, c.depth + 1
    FROM ap_statuses p
    JOIN chain c ON p.object_id = c.in_reply_to_object_id
    WHERE c.ap_status_workout_id IS NULL AND c.depth < 10
)
SELECT ow.workout_id::bigint AS workout_id
FROM chain c
JOIN ap_outbox_workout ow ON ow.id = c.ap_status_workout_id
WHERE c.ap_status_workout_id IS NOT NULL
LIMIT 1;

-- name: CreateAPStatus :one
INSERT INTO ap_statuses (
    created_at, updated_at, public_uuid, profile_id, ap_status_workout_id,
    route_segment_id, status_type, origin, activity_id, object_id,
    in_reply_to_object_id, activity, payload, content, summary,
    "to", cc, bcc, published_at
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10,
    $11, $12, $13, $14, $15,
    $16, $17, $18, $19
)
RETURNING *;

-- name: UpdateAPStatusActivityJSON :exec
UPDATE ap_statuses
SET activity = $2, payload = $3, updated_at = $4
WHERE id = $1;

-- name: PublishAPStatusReply :exec
UPDATE ap_statuses
SET
    activity_id = $2,
    object_id = $3,
    activity = $4,
    payload = $5,
    published_at = $6,
    origin = 'local',
    status_type = 'reply',
    profile_id = $7,
    updated_at = $6
WHERE id = $1;

-- name: UpdateReplyContentByObjectID :execrows
UPDATE ap_statuses
SET content = $2, summary = $3, payload = $4, activity = $5, updated_at = $6
WHERE object_id = $1;

-- name: DeleteAPStatusByObjectID :execrows
DELETE FROM ap_statuses
WHERE object_id = $1;

-- name: CountRepliesByWorkoutID :one
SELECT COUNT(*)::bigint
FROM ap_statuses s
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = $1 AND s.status_type = 'reply';

-- name: CountRepliesMapByWorkoutIDs :many
SELECT
    ow.workout_id::bigint AS workout_id,
    COUNT(*)::bigint AS reply_count
FROM ap_statuses s
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = ANY($1::bigint[])
  AND s.status_type = 'reply'
GROUP BY ow.workout_id;

-- name: ListRepliesByWorkoutID :many
SELECT s.*
FROM ap_statuses s
JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE ow.workout_id = $1
  AND s.status_type = 'reply'
ORDER BY s.published_at ASC NULLS LAST, s.id ASC
LIMIT $2 OFFSET $3;

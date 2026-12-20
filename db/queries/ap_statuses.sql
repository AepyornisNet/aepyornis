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
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = sqlc.arg('workout_id')::bigint
  AND s.status_type = 'workout'
  AND s.deleted_at IS NULL
ORDER BY s.id ASC
LIMIT 1;

-- name: ResolveWorkoutIDByObjectOrActivityID :one
SELECT COALESCE(s.workout_id, ow.workout_id)::bigint AS workout_id
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE (s.object_id = $1 OR s.activity_id = $1)
  AND s.deleted_at IS NULL
LIMIT 1;

-- name: ResolveWorkoutIDFromReplyObjectID :one
WITH RECURSIVE chain AS (
    SELECT s.id, s.workout_id, s.ap_status_workout_id, s.in_reply_to_object_id, 0 AS depth
    FROM ap_statuses s
    WHERE (s.object_id = $1 OR s.activity_id = $1)
      AND s.deleted_at IS NULL
    UNION ALL
    SELECT p.id, p.workout_id, p.ap_status_workout_id, p.in_reply_to_object_id, c.depth + 1
    FROM ap_statuses p
    JOIN chain c ON p.object_id = c.in_reply_to_object_id
    WHERE c.workout_id IS NULL AND c.ap_status_workout_id IS NULL AND c.depth < 10 AND p.deleted_at IS NULL
)
SELECT COALESCE(c.workout_id, ow.workout_id)::bigint AS workout_id
FROM chain c
LEFT JOIN ap_outbox_workout ow ON ow.id = c.ap_status_workout_id
WHERE COALESCE(c.workout_id, ow.workout_id) IS NOT NULL
LIMIT 1;

-- name: CreateAPStatus :one
INSERT INTO ap_statuses (
    created_at, updated_at, public_uuid, profile_id, workout_id, ap_status_workout_id,
    route_segment_id, status_type, origin, activity_id, object_id,
    in_reply_to_object_id, activity, payload, content, summary,
    "to", cc, bcc, published_at, remote_attachment_url
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11,
    $12, $13, $14, $15, $16,
    $17, $18, $19, $20, $21
)
RETURNING *;

-- name: UpdateAPStatusActivityJSON :exec
UPDATE ap_statuses
SET activity = $2, payload = $3, updated_at = $4
WHERE id = $1;

-- name: UpdateAPStatusFull :exec
UPDATE ap_statuses
SET
    activity = $2,
    payload = $3,
    content = $4,
    summary = $5,
    "to" = $6,
    cc = $7,
    updated_at = $8
WHERE id = $1;

-- name: UpdateAPStatusWorkoutLink :exec
UPDATE ap_statuses
SET workout_id = $2,
    updated_at = $3
WHERE id = $1;

-- name: UpdateAPStatusRouteSegmentLink :exec
UPDATE ap_statuses
SET route_segment_id = $2,
    updated_at = $3
WHERE id = $1;

-- name: UpgradeLocalWorkoutStatus :exec
UPDATE ap_statuses
SET
    public_uuid = $2,
    ap_status_workout_id = $3,
    activity_id = $4,
    object_id = $5,
    activity = $6,
    payload = $7,
    content = $8,
    "to" = $9,
    cc = $10,
    published_at = $11,
    updated_at = $11
WHERE id = $1;

-- name: GetAPStatusByIDAndProfile :one
SELECT * FROM ap_statuses
WHERE id = $1 AND profile_id = $2 AND deleted_at IS NULL;

-- name: SoftDeleteAPStatusByID :exec
UPDATE ap_statuses
SET deleted_at = $2, updated_at = $2
WHERE id = $1;

-- name: PublishAPStatusReply :exec
UPDATE ap_statuses
SET
    public_uuid = $2,
    activity_id = $3,
    object_id = $4,
    activity = $5,
    payload = $6,
    "to" = $7,
    cc = $8,
    published_at = $9,
    origin = 'local',
    status_type = 'reply',
    profile_id = $10,
    updated_at = $9
WHERE id = $1;

-- name: UpdateReplyContentByObjectID :execrows
UPDATE ap_statuses
SET
    content = $2,
    summary = COALESCE(sqlc.narg('summary'), summary),
    payload = COALESCE(sqlc.narg('payload'), payload),
    activity = COALESCE(sqlc.narg('activity'), activity),
    updated_at = $3
WHERE object_id = $1
  AND profile_id = sqlc.arg('profile_id')
  AND deleted_at IS NULL;

-- name: DeleteAPStatusByObjectID :execrows
DELETE FROM ap_statuses
WHERE object_id = $1;

-- name: CountRepliesByWorkoutID :one
SELECT COUNT(*)::bigint
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = sqlc.arg('workout_id')::bigint
  AND s.status_type = 'reply'
  AND s.deleted_at IS NULL;

-- name: CountRepliesMapByWorkoutIDs :many
SELECT
    COALESCE(s.workout_id, ow.workout_id)::bigint AS workout_id,
    COUNT(*)::bigint AS reply_count
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = ANY(sqlc.arg('workout_ids')::bigint[])
  AND s.status_type = 'reply'
  AND s.deleted_at IS NULL
GROUP BY COALESCE(s.workout_id, ow.workout_id);

-- name: ListRepliesByWorkoutID :many
SELECT s.*
FROM ap_statuses s
LEFT JOIN ap_outbox_workout ow ON ow.id = s.ap_status_workout_id
WHERE COALESCE(s.workout_id, ow.workout_id) = sqlc.arg('workout_id')::bigint
  AND s.status_type = 'reply'
  AND s.deleted_at IS NULL
ORDER BY s.published_at ASC NULLS LAST, s.id ASC
LIMIT $1 OFFSET $2;

-- name: CountRepliesByRouteSegmentID :one
SELECT COUNT(*)::bigint
FROM ap_statuses s
WHERE s.route_segment_id = $1
  AND s.status_type = 'reply'
  AND s.deleted_at IS NULL;

-- name: ListRepliesByRouteSegmentID :many
SELECT s.*
FROM ap_statuses s
WHERE s.route_segment_id = $1
  AND s.status_type = 'reply'
  AND s.deleted_at IS NULL
ORDER BY s.published_at ASC NULLS LAST, s.id ASC
LIMIT $2 OFFSET $3;

-- name: InsertAPStatusDelivery :exec
INSERT INTO ap_outbox_delivery (
    created_at, updated_at, ap_status_id, profile_id, target_inbox_url, target_domain, status, attempts, delivered_at
) VALUES (
    $1, $2, sqlc.arg('ap_status_id')::bigint, sqlc.narg('profile_id')::bigint,
    COALESCE(NULLIF($3::text, ''), 'unknown:' || sqlc.arg('ap_status_id')::bigint::text),
    sqlc.narg('target_domain')::text, 'delivered', 1, $4
)
ON CONFLICT (ap_status_id, profile_id) DO NOTHING;

-- name: ListPendingDeliveriesForEntry :many
SELECT
    s.id::bigint AS entry_id,
    owner_profiles.user_id::bigint AS user_id,
    s.activity AS activity,
    follower_profiles.url::text AS actor_iri,
    follower_profiles.inbox_url::text AS actor_inbox
FROM ap_statuses s
JOIN profiles owner_profiles ON owner_profiles.id = s.profile_id
JOIN followers f ON f.following_profile_id = owner_profiles.id AND f.approved = true
JOIN profiles follower_profiles ON follower_profiles.id = f.profile_id
LEFT JOIN ap_outbox_delivery d ON d.ap_status_id = s.id AND d.profile_id = follower_profiles.id
WHERE s.id = $1
  AND d.id IS NULL
  AND owner_profiles.user_id IS NOT NULL
  AND follower_profiles.url IS NOT NULL
  AND follower_profiles.inbox_url IS NOT NULL
ORDER BY follower_profiles.id ASC;

-- name: UpsertDeliveryTarget :one
INSERT INTO ap_outbox_delivery (
    created_at, updated_at, ap_status_id, profile_id, target_inbox_url, target_domain, status, attempts, next_retry_at
) VALUES (
    $1, $1, $2, $3, $4, $5, 'pending', 0, $1
)
ON CONFLICT (ap_status_id, target_inbox_url) DO NOTHING
RETURNING *;

-- name: MarkDeliverySucceeded :exec
UPDATE ap_outbox_delivery
SET status = 'delivered',
    delivered_at = $2,
    http_status = $3,
    attempts = attempts + 1,
    last_attempt_at = $2,
    last_error = NULL,
    next_retry_at = NULL,
    updated_at = $2
WHERE id = $1;

-- name: MarkDeliveryFailed :exec
UPDATE ap_outbox_delivery
SET status = $2,
    attempts = attempts + 1,
    http_status = $3,
    last_error = $4,
    last_attempt_at = $5,
    next_retry_at = $6,
    updated_at = $5
WHERE id = $1;

-- name: ListDeliveryTargetsForStatus :many
SELECT DISTINCT ON (COALESCE(NULLIF(p.shared_inbox_url, ''), p.inbox_url))
    p.id AS profile_id,
    COALESCE(NULLIF(p.shared_inbox_url, ''), p.inbox_url)::text AS target_inbox_url,
    COALESCE(p.domain, '')::text AS target_domain
FROM followers f
JOIN profiles p ON p.id = f.profile_id
LEFT JOIN ap_domain_blocks db ON db.domain = p.domain AND db.policy = 'suspend'
LEFT JOIN ap_user_blocks ub ON ub.blocker_profile_id = f.following_profile_id
    AND ub.blocked_profile_id = p.id
    AND ub.block_type = 'block'
WHERE f.following_profile_id = $1
  AND f.approved = true
  AND p.local = false
  AND db.id IS NULL
  AND ub.id IS NULL
  AND COALESCE(NULLIF(p.shared_inbox_url, ''), p.inbox_url) IS NOT NULL
  AND COALESCE(NULLIF(p.shared_inbox_url, ''), p.inbox_url) <> ''
ORDER BY COALESCE(NULLIF(p.shared_inbox_url, ''), p.inbox_url), p.id ASC;

-- name: ListPendingDeliveriesDue :many
SELECT d.*, s.profile_id AS sender_profile_id, s.activity AS activity
FROM ap_outbox_delivery d
JOIN ap_statuses s ON s.id = d.ap_status_id
WHERE d.status IN ('pending', 'failed')
  AND (d.next_retry_at IS NULL OR d.next_retry_at <= $1)
  AND s.deleted_at IS NULL
ORDER BY d.next_retry_at ASC NULLS FIRST, d.id ASC
LIMIT $2;

-- name: ListDeliveriesAdmin :many
SELECT d.*
FROM ap_outbox_delivery d
WHERE (sqlc.narg('status')::text IS NULL OR d.status = sqlc.narg('status')::text)
  AND (sqlc.narg('target_domain')::text IS NULL OR d.target_domain = sqlc.narg('target_domain')::text)
ORDER BY d.updated_at DESC, d.id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: CountDeliveriesAdmin :one
SELECT COUNT(*)::bigint
FROM ap_outbox_delivery d
WHERE (sqlc.narg('status')::text IS NULL OR d.status = sqlc.narg('status')::text)
  AND (sqlc.narg('target_domain')::text IS NULL OR d.target_domain = sqlc.narg('target_domain')::text);

-- name: GetDeliveryByID :one
SELECT * FROM ap_outbox_delivery
WHERE id = $1;

-- name: ResetDeliveryForRetry :exec
UPDATE ap_outbox_delivery
SET status = 'pending',
    next_retry_at = $2,
    updated_at = $2
WHERE id = $1;

-- name: ResetAllFailedDeliveries :execrows
UPDATE ap_outbox_delivery
SET status = 'pending',
    next_retry_at = $1,
    updated_at = $1
WHERE status IN ('failed', 'dead_letter');

-- name: DeleteDeadLetterDeliveries :execrows
DELETE FROM ap_outbox_delivery
WHERE status = 'dead_letter';

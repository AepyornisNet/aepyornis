-- name: ListDomainBlocks :many
SELECT * FROM ap_domain_blocks
ORDER BY domain ASC;

-- name: GetDomainBlockByDomain :one
SELECT * FROM ap_domain_blocks
WHERE domain = $1;

-- name: GetDomainBlockByID :one
SELECT * FROM ap_domain_blocks
WHERE id = $1;

-- name: UpsertDomainBlock :one
INSERT INTO ap_domain_blocks (
    created_at, updated_at, domain, policy, public_comment, private_comment, created_by_user_id
) VALUES (
    $1, $1, $2, $3, $4, $5, $6
)
ON CONFLICT (domain) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    policy = EXCLUDED.policy,
    public_comment = EXCLUDED.public_comment,
    private_comment = EXCLUDED.private_comment,
    created_by_user_id = COALESCE(EXCLUDED.created_by_user_id, ap_domain_blocks.created_by_user_id)
RETURNING *;

-- name: DeleteDomainBlock :execrows
DELETE FROM ap_domain_blocks
WHERE id = $1;

-- name: ListUserBlocks :many
SELECT * FROM ap_user_blocks
WHERE blocker_profile_id = $1
  AND (sqlc.narg('block_type')::text IS NULL OR block_type = sqlc.narg('block_type')::text)
ORDER BY created_at DESC, id DESC;

-- name: UpsertUserBlock :one
INSERT INTO ap_user_blocks (
    created_at, blocker_profile_id, blocked_profile_id, block_type
) VALUES (
    $1, $2, $3, $4
)
ON CONFLICT (blocker_profile_id, blocked_profile_id, block_type) DO UPDATE SET
    created_at = ap_user_blocks.created_at
RETURNING *;

-- name: DeleteUserBlock :execrows
DELETE FROM ap_user_blocks
WHERE blocker_profile_id = $1
  AND blocked_profile_id = $2
  AND (sqlc.narg('block_type')::text IS NULL OR block_type = sqlc.narg('block_type')::text);

-- name: IsUserBlockedOrMuted :one
SELECT EXISTS (
    SELECT 1 FROM ap_user_blocks
    WHERE blocker_profile_id = $1
      AND blocked_profile_id = $2
)::boolean;

-- name: InsertInboxEvent :one
INSERT INTO ap_inbox_events (
    received_at, activity_id, actor_iri, actor_domain, activity_type, object_id, status, error_message
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (activity_id) DO NOTHING
RETURNING id;

-- name: UpdateInboxEventStatus :exec
UPDATE ap_inbox_events
SET status = $2,
    error_message = $3
WHERE id = $1;

-- name: ListInboxEvents :many
SELECT * FROM ap_inbox_events
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('actor_domain')::text IS NULL OR actor_domain = sqlc.narg('actor_domain')::text)
ORDER BY received_at DESC, id DESC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

-- name: CountInboxEvents :one
SELECT COUNT(*)::bigint
FROM ap_inbox_events
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('actor_domain')::text IS NULL OR actor_domain = sqlc.narg('actor_domain')::text);

-- name: ListFederatedInstances :many
SELECT
    p.domain::text AS domain,
    COUNT(DISTINCT p.id)::bigint AS actors_count,
    COALESCE(MAX(p.last_fetched_at), MAX(p.updated_at))::timestamptz AS last_seen_at,
    COALESCE(MAX(db.policy), '')::text AS policy,
    COALESCE(MAX(db.id), 0)::bigint AS domain_block_id,
    COALESCE(SUM(CASE WHEN d.status = 'delivered' THEN 1 ELSE 0 END), 0)::bigint AS delivered_count,
    COALESCE(SUM(CASE WHEN d.status IN ('failed', 'dead_letter') THEN 1 ELSE 0 END), 0)::bigint AS failed_count
FROM profiles p
LEFT JOIN ap_domain_blocks db ON db.domain = p.domain
LEFT JOIN ap_outbox_delivery d ON d.target_domain = p.domain
WHERE p.local = false
  AND p.domain IS NOT NULL
  AND p.domain <> ''
  AND (sqlc.narg('search')::text IS NULL OR p.domain ILIKE '%' || sqlc.narg('search')::text || '%')
GROUP BY p.domain
ORDER BY actors_count DESC, p.domain ASC
LIMIT sqlc.arg('limit_rows') OFFSET sqlc.arg('offset_rows');

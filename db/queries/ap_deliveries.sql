-- name: InsertAPStatusDelivery :exec
INSERT INTO ap_outbox_delivery (
    created_at, updated_at, ap_status_id, profile_id, delivered_at
) VALUES (
    $1, $2, $3, $4, $5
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

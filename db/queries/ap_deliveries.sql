-- name: InsertAPStatusDelivery :exec
INSERT INTO ap_outbox_delivery (
    created_at, updated_at, ap_status_id, profile_id, delivered_at
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (ap_status_id, profile_id) DO NOTHING;

-- name: ListPendingDeliveriesForEntry :many
SELECT p.*
FROM followers f
JOIN profiles p ON p.id = f.profile_id
WHERE f.following_profile_id = $1
  AND f.approved = true
  AND p.inbox_url IS NOT NULL
  AND p.inbox_url <> ''
  AND NOT EXISTS (
      SELECT 1 FROM ap_outbox_delivery d
      WHERE d.ap_status_id = $2
        AND d.profile_id = p.id
  )
ORDER BY p.id ASC;

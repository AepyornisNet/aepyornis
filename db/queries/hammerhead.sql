-- name: GetHammerheadByUserID :one
SELECT id, created_at, updated_at, user_id, hammerhead_user_id, access_token, refresh_token, scope, expires_at
FROM hammerhead_connections
WHERE user_id = $1
LIMIT 1;

-- name: GetHammerheadByHammerheadUserID :one
SELECT id, created_at, updated_at, user_id, hammerhead_user_id, access_token, refresh_token, scope, expires_at
FROM hammerhead_connections
WHERE hammerhead_user_id = $1
LIMIT 1;

-- name: ExistsOtherUserWithHammerheadID :one
SELECT EXISTS (
    SELECT 1
    FROM hammerhead_connections
    WHERE hammerhead_user_id = $1
      AND user_id <> $2
);

-- name: UpsertHammerheadConnection :one
INSERT INTO hammerhead_connections (
    created_at, updated_at, user_id, hammerhead_user_id, access_token, refresh_token, scope, expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (user_id) DO UPDATE
SET updated_at = EXCLUDED.updated_at,
    hammerhead_user_id = EXCLUDED.hammerhead_user_id,
    access_token = EXCLUDED.access_token,
    refresh_token = EXCLUDED.refresh_token,
    scope = EXCLUDED.scope,
    expires_at = EXCLUDED.expires_at
RETURNING id, created_at, updated_at, user_id, hammerhead_user_id, access_token, refresh_token, scope, expires_at;

-- name: DeleteHammerheadByUserID :exec
DELETE FROM hammerhead_connections
WHERE user_id = $1;

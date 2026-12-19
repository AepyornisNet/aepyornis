-- name: GetProfileByID :one
SELECT * FROM profiles
WHERE id = $1
LIMIT 1;

-- name: GetProfileByUserID :one
SELECT * FROM profiles
WHERE user_id = $1
LIMIT 1;

-- name: GetProfilesByUserIDs :many
SELECT * FROM profiles
WHERE user_id = ANY($1::bigint[]);

-- name: GetProfileByURL :one
SELECT * FROM profiles
WHERE url = $1
LIMIT 1;

-- name: GetProfileByUsernameAndDomain :one
SELECT * FROM profiles
WHERE username = $1
  AND domain = $2
LIMIT 1;

-- name: GetFirstProfile :one
SELECT * FROM profiles
ORDER BY id ASC
LIMIT 1;

-- name: CreateProfile :one
INSERT INTO profiles (
    created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
    url, inbox_url, outbox_url, followers_url, shared_inbox_url, following_url, summary,
    avatar_remote_url, public_key, private_key, key_id, manually_approves_followers,
    last_fetched_at, public_key_fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14, $15,
    $16, $17, $18, $19, $20,
    $21, $22
)
RETURNING *;

-- name: UpdateProfile :one
UPDATE profiles
SET updated_at = $2,
    user_id = $3,
    local = $4,
    username = $5,
    domain = $6,
    display_name = $7,
    birthdate = $8,
    url = $9,
    inbox_url = $10,
    outbox_url = $11,
    followers_url = $12,
    shared_inbox_url = $13,
    following_url = $14,
    summary = $15,
    avatar_remote_url = $16,
    public_key = $17,
    private_key = $18,
    key_id = $19,
    manually_approves_followers = $20,
    last_fetched_at = $21,
    public_key_fetched_at = $22
WHERE id = $1
RETURNING *;

-- name: ListRemoteProfilesByDomain :many
SELECT * FROM profiles
WHERE local = false
  AND domain = $1
ORDER BY id ASC
LIMIT $2 OFFSET $3;

-- name: UpdateProfilePublicKey :exec
UPDATE profiles
SET public_key = $2,
    key_id = COALESCE(NULLIF($3, ''), key_id),
    public_key_fetched_at = $4,
    updated_at = $4
WHERE id = $1;

-- name: MarkProfileWorkoutsDirty :exec
UPDATE workouts
SET dirty = true,
    updated_at = $2
WHERE profile_id = $1;

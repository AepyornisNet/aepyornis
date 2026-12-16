-- name: GetProfileByID :one
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
WHERE id = $1
LIMIT 1;

-- name: GetProfileByUserID :one
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
WHERE user_id = $1
LIMIT 1;

-- name: GetProfilesByUserIDs :many
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
WHERE user_id = ANY($1::bigint[]);

-- name: GetProfileByURL :one
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
WHERE url = $1
LIMIT 1;

-- name: GetProfileByUsernameAndDomain :one
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
WHERE username = $1
  AND domain = $2
LIMIT 1;

-- name: GetFirstProfile :one
SELECT id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
       url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
FROM profiles
ORDER BY id ASC
LIMIT 1;

-- name: CreateProfile :one
INSERT INTO profiles (
    created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
    url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8,
    $9, $10, $11, $12, $13, $14, $15
)
RETURNING id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
          url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key;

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
    avatar_remote_url = $13,
    public_key = $14,
    private_key = $15
WHERE id = $1
RETURNING id, created_at, updated_at, user_id, local, username, domain, display_name, birthdate,
          url, inbox_url, outbox_url, followers_url, avatar_remote_url, public_key, private_key;

-- name: MarkProfileWorkoutsDirty :exec
UPDATE workouts
SET dirty = true,
    updated_at = $2
WHERE profile_id = $1;

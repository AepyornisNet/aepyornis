-- name: ListUsers :many
SELECT * FROM users
ORDER BY id ASC;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1
LIMIT 1;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1
LIMIT 1;

-- name: GetUserByUsername :one
SELECT u.*
FROM users u
JOIN profiles p ON p.user_id = u.id
WHERE p.username = $1
  AND (p.domain = '' OR p.domain IS NULL)
LIMIT 1;

-- name: GetUserByIdentity :one
SELECT u.*
FROM users u
JOIN user_identities ui ON ui.user_id = u.id
WHERE ui.provider = $1
  AND ui.instance = $2
  AND ui.provider_subject = $3
LIMIT 1;

-- name: GetUserByAPIKey :one
SELECT * FROM users
WHERE api_key = $1
LIMIT 1;

-- name: SearchActiveAPUsers :many
SELECT u.*
FROM users u
JOIN profiles p ON p.user_id = u.id
WHERE u.active = true
  AND u.activity_pub = true
  AND (LOWER(p.username) LIKE $1 OR LOWER(p.display_name) LIKE $1)
ORDER BY p.username ASC
LIMIT 20;

-- name: CreateUser :one
INSERT INTO users (
    created_at, updated_at, last_version, preferred_units, language, theme, map_style,
    totals_show, tz, auto_import_directory, default_workout_visibility, store_original_file,
    default_metric_preferences, prefer_full_date, api_active, activity_pub, active, admin,
    manually_approves_followers, bio,
    email, password, salt, api_key
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12,
    $13, $14, $15, $16, $17, $18,
    $19, $20,
    $21, $22, $23, $24
)
RETURNING *;

-- name: UpdateUser :one
UPDATE users
SET updated_at = $2,
    last_version = $3,
    preferred_units = $4,
    language = $5,
    theme = $6,
    map_style = $7,
    totals_show = $8,
    tz = $9,
    auto_import_directory = $10,
    default_workout_visibility = $11,
    store_original_file = $12,
    default_metric_preferences = $13,
    prefer_full_date = $14,
    api_active = $15,
    activity_pub = $16,
    active = $17,
    admin = $18,
    manually_approves_followers = $19,
    bio = $20,
    email = $21,
    password = $22,
    salt = $23,
    api_key = $24
WHERE id = $1
RETURNING *;

-- name: DeleteUser :exec
DELETE FROM users
WHERE id = $1;

-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: CountActiveUsers :one
SELECT COUNT(*) FROM users WHERE active = true;

-- name: CountAPIActiveUsers :one
SELECT COUNT(*) FROM users WHERE api_active = true;

-- name: ListAllUserIDs :many
SELECT id FROM users ORDER BY id ASC;

-- name: HasAnyUser :one
SELECT EXISTS (SELECT 1 FROM users);

-- name: ListUsersWithoutAPIKey :many
SELECT id, salt, email
FROM users
WHERE api_key IS NULL OR api_key = ''
ORDER BY id ASC;

-- name: SetUserAPIKey :exec
UPDATE users
SET api_key = $2,
    updated_at = $3
WHERE id = $1;

-- name: InsertDefaultUserNotificationSettings :exec
INSERT INTO user_notification_settings (
    created_at, updated_at, user_id, method, follow_request, workout_like, workout_reply
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (user_id, method) DO NOTHING;

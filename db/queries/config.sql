-- name: GetConfig :one
SELECT id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users
FROM configs
ORDER BY id ASC
LIMIT 1;

-- name: InsertConfig :one
INSERT INTO configs (created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users;

-- name: UpdateConfig :one
UPDATE configs
SET updated_at = $2,
    registration_disabled = $3,
    socials_disabled = $4,
    fediverse_login_enabled = $5,
    auto_activate_users = $6
WHERE id = $1
RETURNING id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users;

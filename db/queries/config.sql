-- name: GetConfig :one
SELECT id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users,
       activity_pub_enabled, activity_pub_authorized_fetch, activity_pub_allowlist_mode, instance_name, instance_description
FROM configs
ORDER BY id ASC
LIMIT 1;

-- name: InsertConfig :one
INSERT INTO configs (
    created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users,
    activity_pub_enabled, activity_pub_authorized_fetch, activity_pub_allowlist_mode, instance_name, instance_description
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11
)
RETURNING id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users,
          activity_pub_enabled, activity_pub_authorized_fetch, activity_pub_allowlist_mode, instance_name, instance_description;

-- name: UpdateConfig :one
UPDATE configs
SET updated_at = $2,
    registration_disabled = $3,
    socials_disabled = $4,
    fediverse_login_enabled = $5,
    auto_activate_users = $6,
    activity_pub_enabled = $7,
    activity_pub_authorized_fetch = $8,
    activity_pub_allowlist_mode = $9,
    instance_name = $10,
    instance_description = $11
WHERE id = $1
RETURNING id, created_at, updated_at, registration_disabled, socials_disabled, fediverse_login_enabled, auto_activate_users,
          activity_pub_enabled, activity_pub_authorized_fetch, activity_pub_allowlist_mode, instance_name, instance_description;

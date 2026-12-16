-- name: CreateNotification :one
INSERT INTO notifications (
    created_at, updated_at, user_id, type, meta, read_at, subject, msg
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: ListUnreadNotifications :many
SELECT * FROM notifications
WHERE user_id = $1 AND read_at IS NULL
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: MarkNotificationAsRead :execrows
UPDATE notifications
SET read_at = $3, updated_at = $3
WHERE user_id = $1 AND id = $2 AND read_at IS NULL;

-- name: MarkAllNotificationsAsRead :execrows
UPDATE notifications
SET read_at = $2, updated_at = $2
WHERE user_id = $1 AND read_at IS NULL;

-- name: ListUserNotificationSettings :many
SELECT * FROM user_notification_settings
WHERE user_id = $1
ORDER BY method ASC NULLS LAST, id ASC;

-- name: GetUserNotificationSettings :one
SELECT * FROM user_notification_settings
WHERE user_id = $1 AND method = $2;

-- name: UpsertUserNotificationSettings :one
INSERT INTO user_notification_settings (
    created_at, updated_at, user_id, method, method_settings,
    follow_request, workout_like, workout_reply
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8
)
ON CONFLICT (user_id, method) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    method_settings = EXCLUDED.method_settings,
    follow_request = EXCLUDED.follow_request,
    workout_like = EXCLUDED.workout_like,
    workout_reply = EXCLUDED.workout_reply
RETURNING *;

-- name: ListWebpushSubscriptionsByUserID :many
SELECT * FROM user_webpush_subscriptions
WHERE user_id = $1
ORDER BY created_at DESC, id DESC;

-- name: UpsertWebpushSubscription :one
INSERT INTO user_webpush_subscriptions (
    user_id, endpoint, p256dh, auth, user_agent, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (user_id, endpoint) DO UPDATE SET
    p256dh = EXCLUDED.p256dh,
    auth = EXCLUDED.auth,
    user_agent = EXCLUDED.user_agent,
    updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: DeleteWebpushSubscription :execrows
DELETE FROM user_webpush_subscriptions
WHERE user_id = $1 AND endpoint = $2;

-- name: DeleteAllWebpushSubscriptionsByUserID :execrows
DELETE FROM user_webpush_subscriptions
WHERE user_id = $1;

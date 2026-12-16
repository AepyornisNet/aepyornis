-- name: CountMeasurementsByUserID :one
SELECT COUNT(*)
FROM measurements
WHERE user_id = $1;

-- name: ListMeasurementsByUserID :many
SELECT id, created_at, updated_at, date, weight, height, steps, ftp, resting_heart_rate, max_heart_rate, user_id
FROM measurements
WHERE user_id = $1
ORDER BY date DESC
LIMIT $2 OFFSET $3;

-- name: ListAllMeasurementsByUserID :many
SELECT id, created_at, updated_at, date, weight, height, steps, ftp, resting_heart_rate, max_heart_rate, user_id
FROM measurements
WHERE user_id = $1
ORDER BY date DESC;

-- name: GetMeasurementByUserIDAndDate :one
SELECT id, created_at, updated_at, date, weight, height, steps, ftp, resting_heart_rate, max_heart_rate, user_id
FROM measurements
WHERE user_id = $1
  AND date = $2
LIMIT 1;

-- name: UpsertMeasurement :one
INSERT INTO measurements (
    created_at, updated_at, date, weight, height, steps, ftp, resting_heart_rate, max_heart_rate, user_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
ON CONFLICT (date, user_id) DO UPDATE
SET updated_at = EXCLUDED.updated_at,
    weight = EXCLUDED.weight,
    height = EXCLUDED.height,
    steps = EXCLUDED.steps,
    ftp = EXCLUDED.ftp,
    resting_heart_rate = EXCLUDED.resting_heart_rate,
    max_heart_rate = EXCLUDED.max_heart_rate
RETURNING id, created_at, updated_at, date, weight, height, steps, ftp, resting_heart_rate, max_heart_rate, user_id;

-- name: DeleteMeasurementByID :exec
DELETE FROM measurements
WHERE id = $1
  AND user_id = $2;

-- name: GetLatestMeasurementValuesAt :one
SELECT
    COALESCE((SELECT m.weight FROM measurements m WHERE m.user_id = $1 AND m.date <= $2 AND m.weight > 0 ORDER BY m.date DESC LIMIT 1), 0)::double precision AS weight,
    COALESCE((SELECT m.height FROM measurements m WHERE m.user_id = $1 AND m.date <= $2 AND m.height > 0 ORDER BY m.date DESC LIMIT 1), 0)::double precision AS height,
    COALESCE((SELECT m.ftp FROM measurements m WHERE m.user_id = $1 AND m.date <= $2 AND m.ftp > 0 ORDER BY m.date DESC LIMIT 1), 0)::double precision AS ftp,
    COALESCE((SELECT m.resting_heart_rate FROM measurements m WHERE m.user_id = $1 AND m.date <= $2 AND m.resting_heart_rate > 0 ORDER BY m.date DESC LIMIT 1), 0)::double precision AS resting_heart_rate,
    COALESCE((SELECT m.max_heart_rate FROM measurements m WHERE m.user_id = $1 AND m.date <= $2 AND m.max_heart_rate > 0 ORDER BY m.date DESC LIMIT 1), 0)::double precision AS max_heart_rate;

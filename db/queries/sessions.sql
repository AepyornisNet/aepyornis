-- name: FindSession :one
SELECT data
FROM sessions
WHERE token = $1
  AND current_timestamp < expiry;

-- name: CommitSession :exec
INSERT INTO sessions (token, data, expiry)
VALUES ($1, $2, $3)
ON CONFLICT (token) DO UPDATE
SET data = EXCLUDED.data,
    expiry = EXCLUDED.expiry;

-- name: DeleteSession :exec
DELETE FROM sessions
WHERE token = $1;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expiry < current_timestamp;

-- name: DeleteAllSessions :exec
DELETE FROM sessions;

-- name: ListActiveSessions :many
SELECT token, data
FROM sessions
WHERE current_timestamp < expiry;

-- name: UpsertFollower :one
INSERT INTO followers (
    created_at, updated_at, profile_id, following_profile_id, approved, approved_at, rejected_at, follow_activity_id, state
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
ON CONFLICT (profile_id, following_profile_id) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    approved = EXCLUDED.approved,
    approved_at = EXCLUDED.approved_at,
    rejected_at = EXCLUDED.rejected_at,
    follow_activity_id = COALESCE(NULLIF(EXCLUDED.follow_activity_id, ''), followers.follow_activity_id),
    state = EXCLUDED.state
RETURNING *;

-- name: GetFollowerByID :one
SELECT * FROM followers
WHERE id = $1;

-- name: GetFollowerPair :one
SELECT * FROM followers
WHERE profile_id = $1 AND following_profile_id = $2;

-- name: ListFollowerRequests :many
SELECT f.*
FROM followers f
WHERE f.following_profile_id = $1
  AND COALESCE(f.approved, false) = false
  AND f.rejected_at IS NULL
ORDER BY f.created_at DESC, f.id DESC;

-- name: ListApprovedFollowers :many
SELECT f.*
FROM followers f
WHERE f.following_profile_id = $1
  AND f.approved = true
ORDER BY f.approved_at DESC NULLS LAST, f.id DESC;

-- name: ListApprovedFollowersPaginated :many
SELECT f.*
FROM followers f
WHERE f.following_profile_id = $1
  AND f.approved = true
ORDER BY f.approved_at DESC NULLS LAST, f.id DESC
LIMIT $2 OFFSET $3;

-- name: ListApprovedFollowing :many
SELECT f.*
FROM followers f
WHERE f.profile_id = $1
  AND f.approved = true
ORDER BY f.approved_at DESC NULLS LAST, f.id DESC;

-- name: ListApprovedFollowingPaginated :many
SELECT f.*
FROM followers f
WHERE f.profile_id = $1
  AND f.approved = true
ORDER BY f.approved_at DESC NULLS LAST, f.id DESC
LIMIT $2 OFFSET $3;

-- name: ListFollowingAllPaginated :many
SELECT f.*
FROM followers f
WHERE f.profile_id = $1
  AND f.state IN ('pending', 'approved')
ORDER BY f.created_at DESC, f.id DESC
LIMIT $2 OFFSET $3;

-- name: ApproveFollowerRequest :one
UPDATE followers
SET approved = true, approved_at = $3, rejected_at = NULL, state = 'approved', updated_at = $3
WHERE profile_id = $1 AND following_profile_id = $2
RETURNING *;

-- name: ApproveFollowerRequestByID :one
UPDATE followers
SET approved = true, approved_at = $3, rejected_at = NULL, state = 'approved', updated_at = $3
WHERE id = $1 AND following_profile_id = $2
RETURNING *;

-- name: RejectFollowerRequest :one
UPDATE followers
SET approved = false, rejected_at = $3, state = 'rejected', updated_at = $3
WHERE profile_id = $1 AND following_profile_id = $2
RETURNING *;

-- name: RejectFollowerRequestByID :one
UPDATE followers
SET approved = false, rejected_at = $3, state = 'rejected', updated_at = $3
WHERE id = $1 AND following_profile_id = $2
RETURNING *;

-- name: DeleteFollower :execrows
DELETE FROM followers
WHERE profile_id = $1 AND following_profile_id = $2;

-- name: DeleteFollowerByIDAndFollowingProfile :execrows
DELETE FROM followers
WHERE id = $1 AND following_profile_id = $2;

-- name: CountApprovedFollowers :one
SELECT COUNT(*)::bigint
FROM followers
WHERE following_profile_id = $1 AND approved = true;

-- name: CountApprovedFollowing :one
SELECT COUNT(*)::bigint
FROM followers
WHERE profile_id = $1 AND approved = true;

-- name: IsFollowingApproved :one
SELECT EXISTS (
    SELECT 1 FROM followers
    WHERE profile_id = $1 AND following_profile_id = $2 AND approved = true
)::boolean;

-- name: IsFollowingActive :one
SELECT EXISTS (
    SELECT 1 FROM followers
    WHERE profile_id = $1 AND following_profile_id = $2 AND rejected_at IS NULL
)::boolean;

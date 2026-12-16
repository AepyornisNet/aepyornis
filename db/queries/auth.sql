-- name: CreateAuthSession :one
INSERT INTO auth_sessions (
    id, created_at, updated_at, user_id, client_id, client_name, device_name,
    user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
    last_used_at, expires_at, revoked_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7,
    $8, $9, $10, $11, $12,
    $13, $14, $15
)
RETURNING id, created_at, updated_at, user_id, client_id, client_name, device_name,
          user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
          last_used_at, expires_at, revoked_at;

-- name: GetAuthSessionByID :one
SELECT id, created_at, updated_at, user_id, client_id, client_name, device_name,
       user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
       last_used_at, expires_at, revoked_at
FROM auth_sessions
WHERE id = $1
LIMIT 1;

-- name: GetAuthSessionByRefreshHash :one
SELECT id, created_at, updated_at, user_id, client_id, client_name, device_name,
       user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
       last_used_at, expires_at, revoked_at
FROM auth_sessions
WHERE refresh_token_hash = $1
LIMIT 1;

-- name: GetAuthSessionByRefreshHashForUpdate :one
SELECT id, created_at, updated_at, user_id, client_id, client_name, device_name,
       user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
       last_used_at, expires_at, revoked_at
FROM auth_sessions
WHERE refresh_token_hash = $1
LIMIT 1
FOR UPDATE;

-- name: RotateAuthSessionRefreshToken :execrows
UPDATE auth_sessions
SET refresh_token_hash = $3,
    last_used_at = $4,
    expires_at = $5,
    updated_at = $4
WHERE id = $1
  AND refresh_token_hash = $2
  AND revoked_at IS NULL;

-- name: RevokeAuthSessionByID :execrows
UPDATE auth_sessions
SET revoked_at = $3,
    updated_at = $3
WHERE id = $1
  AND user_id = $2
  AND revoked_at IS NULL;

-- name: RevokeAuthSessionByFamily :exec
UPDATE auth_sessions
SET revoked_at = $2,
    updated_at = $2
WHERE refresh_token_family = $1
  AND revoked_at IS NULL;

-- name: RevokeAuthSessionByRefreshHash :exec
UPDATE auth_sessions
SET revoked_at = $2,
    updated_at = $2
WHERE refresh_token_hash = $1
  AND revoked_at IS NULL;

-- name: RevokeAllAuthSessionsForUser :exec
UPDATE auth_sessions
SET revoked_at = $2,
    updated_at = $2
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: RevokeAllAuthSessions :exec
UPDATE auth_sessions
SET revoked_at = $1,
    updated_at = $1
WHERE revoked_at IS NULL;

-- name: RevokeAuthSessionsByClientID :exec
UPDATE auth_sessions
SET revoked_at = $2,
    updated_at = $2
WHERE client_id = $1
  AND revoked_at IS NULL;

-- name: ListActiveAuthSessionsByUser :many
SELECT id, created_at, updated_at, user_id, client_id, client_name, device_name,
       user_agent, ip_address, refresh_token_hash, refresh_token_family, scope,
       last_used_at, expires_at, revoked_at
FROM auth_sessions
WHERE user_id = $1
  AND revoked_at IS NULL
  AND expires_at > $2
ORDER BY last_used_at DESC;

-- name: CountActiveAuthSessions :one
SELECT COUNT(*)
FROM auth_sessions
WHERE revoked_at IS NULL
  AND expires_at > $1;

-- name: CountActiveWebSessions :one
SELECT COUNT(*)
FROM auth_sessions
WHERE revoked_at IS NULL
  AND expires_at > $1
  AND (client_id IS NULL OR client_id = '');

-- name: CountActiveOAuthSessions :one
SELECT COUNT(*)
FROM auth_sessions
WHERE revoked_at IS NULL
  AND expires_at > $1
  AND client_id IS NOT NULL
  AND client_id <> '';

-- name: CreateOAuthClient :one
INSERT INTO oauth_clients (
    created_at, updated_at, client_id, client_name, client_uri, redirect_uris,
    scopes, is_public, client_secret_hash
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9
)
RETURNING id, created_at, updated_at, client_id, client_name, client_uri, redirect_uris,
          scopes, is_public, client_secret_hash;

-- name: GetOAuthClientByClientID :one
SELECT id, created_at, updated_at, client_id, client_name, client_uri, redirect_uris,
       scopes, is_public, client_secret_hash
FROM oauth_clients
WHERE client_id = $1
LIMIT 1;

-- name: ListOAuthClientsWithActiveSessionCounts :many
SELECT c.id, c.created_at, c.updated_at, c.client_id, c.client_name, c.client_uri,
       c.redirect_uris, c.scopes, c.is_public, c.client_secret_hash,
       COUNT(s.id) AS active_sessions
FROM oauth_clients c
LEFT JOIN auth_sessions s
    ON s.client_id = c.client_id
   AND s.revoked_at IS NULL
   AND s.expires_at > $1
GROUP BY c.id
ORDER BY c.created_at DESC, c.id DESC;

-- name: CountOAuthClients :one
SELECT COUNT(*) FROM oauth_clients;

-- name: DeleteOAuthClientByClientID :execrows
DELETE FROM oauth_clients
WHERE client_id = $1;

-- name: CreateAuthCode :one
INSERT INTO oauth_authorization_codes (
    created_at, updated_at, code_hash, client_id, user_id, redirect_uri,
    scope, code_challenge, code_challenge_method, expires_at, used_at
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11
)
RETURNING id, created_at, updated_at, code_hash, client_id, user_id, redirect_uri,
          scope, code_challenge, code_challenge_method, expires_at, used_at;

-- name: GetAuthCodeByHashForUpdate :one
SELECT id, created_at, updated_at, code_hash, client_id, user_id, redirect_uri,
       scope, code_challenge, code_challenge_method, expires_at, used_at
FROM oauth_authorization_codes
WHERE code_hash = $1
LIMIT 1
FOR UPDATE;

-- name: ConsumeAuthCode :execrows
UPDATE oauth_authorization_codes
SET used_at = $2,
    updated_at = $2
WHERE id = $1
  AND used_at IS NULL;

-- name: DeleteAuthCodesByClientID :exec
DELETE FROM oauth_authorization_codes
WHERE client_id = $1;

-- name: DeleteAuthCodesByUserID :exec
DELETE FROM oauth_authorization_codes
WHERE user_id = $1;

-- name: DeleteAllAuthCodes :exec
DELETE FROM oauth_authorization_codes;

-- name: GetUserIdentity :one
SELECT id, created_at, updated_at, user_id, provider, instance, provider_subject,
       username, display_name, avatar_url, profile_url
FROM user_identities
WHERE provider = $1
  AND instance = $2
  AND provider_subject = $3
LIMIT 1;

-- name: ListUserIdentitiesByUserID :many
SELECT id, created_at, updated_at, user_id, provider, instance, provider_subject,
       username, display_name, avatar_url, profile_url
FROM user_identities
WHERE user_id = $1
ORDER BY id ASC;

-- name: ListUserIdentitiesByUserIDs :many
SELECT id, created_at, updated_at, user_id, provider, instance, provider_subject,
       username, display_name, avatar_url, profile_url
FROM user_identities
WHERE user_id = ANY($1::bigint[])
ORDER BY id ASC;

-- name: CreateUserIdentity :one
INSERT INTO user_identities (
    created_at, updated_at, user_id, provider, instance, provider_subject,
    username, display_name, avatar_url, profile_url
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10
)
RETURNING id, created_at, updated_at, user_id, provider, instance, provider_subject,
          username, display_name, avatar_url, profile_url;

-- name: DeleteUserIdentity :exec
DELETE FROM user_identities
WHERE id = $1
  AND user_id = $2;

-- name: GetFederatedProviderApp :one
SELECT id, created_at, updated_at, provider, instance, client_id, client_secret, redirect_uri
FROM federated_provider_apps
WHERE provider = $1
  AND instance = $2
LIMIT 1;

-- name: CreateFederatedProviderApp :one
INSERT INTO federated_provider_apps (
    created_at, updated_at, provider, instance, client_id, client_secret, redirect_uri
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING id, created_at, updated_at, provider, instance, client_id, client_secret, redirect_uri;

-- +goose Up
-- 1. configs table
ALTER TABLE configs
    ADD COLUMN IF NOT EXISTS activity_pub_enabled boolean,
    ADD COLUMN IF NOT EXISTS activity_pub_authorized_fetch boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS activity_pub_allowlist_mode boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS instance_name text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS instance_description text NOT NULL DEFAULT '';

-- 2. users table
ALTER TABLE users
    ALTER COLUMN activity_pub SET DEFAULT false,
    ADD COLUMN IF NOT EXISTS manually_approves_followers boolean NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS bio text NOT NULL DEFAULT '';
UPDATE users SET activity_pub = false WHERE activity_pub IS NULL;

-- 3. profiles table
ALTER TABLE profiles
    ALTER COLUMN display_name TYPE varchar(255),
    ADD COLUMN IF NOT EXISTS shared_inbox_url text,
    ADD COLUMN IF NOT EXISTS following_url text,
    ADD COLUMN IF NOT EXISTS summary text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS key_id text,
    ADD COLUMN IF NOT EXISTS manually_approves_followers boolean NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS last_fetched_at timestamptz,
    ADD COLUMN IF NOT EXISTS public_key_fetched_at timestamptz;
CREATE UNIQUE INDEX IF NOT EXISTS idx_profiles_user_id_unique ON profiles (user_id) WHERE user_id IS NOT NULL;

-- 4. followers table
ALTER TABLE followers
    ADD COLUMN IF NOT EXISTS follow_activity_id text,
    ADD COLUMN IF NOT EXISTS state varchar(16) NOT NULL DEFAULT 'pending';
UPDATE followers
SET state = CASE
    WHEN approved = true THEN 'approved'
    WHEN rejected_at IS NOT NULL THEN 'rejected'
    ELSE 'pending'
END;
ALTER TABLE followers
    DROP CONSTRAINT IF EXISTS chk_followers_not_self,
    ADD CONSTRAINT chk_followers_not_self CHECK (profile_id <> following_profile_id);
CREATE INDEX IF NOT EXISTS idx_followers_state ON followers (state);

-- 5. ap_statuses table
ALTER TABLE ap_statuses
    ADD COLUMN IF NOT EXISTS workout_id bigint REFERENCES workouts(id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS deleted_at timestamptz,
    ADD COLUMN IF NOT EXISTS remote_attachment_url text;

UPDATE ap_statuses s
SET workout_id = ow.workout_id
FROM ap_outbox_workout ow
WHERE s.ap_status_workout_id = ow.id AND s.workout_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_ap_statuses_workout_id ON ap_statuses (workout_id);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_to_gin ON ap_statuses USING GIN ("to");
CREATE INDEX IF NOT EXISTS idx_ap_statuses_cc_gin ON ap_statuses USING GIN (cc);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_statuses_route_segment_unique
    ON ap_statuses (route_segment_id)
    WHERE route_segment_id IS NOT NULL AND status_type = 'route_segment' AND deleted_at IS NULL;

-- 6. ap_outbox_delivery table
ALTER TABLE ap_outbox_delivery
    ALTER COLUMN delivered_at DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS target_inbox_url text,
    ADD COLUMN IF NOT EXISTS target_domain text,
    ADD COLUMN IF NOT EXISTS status varchar(16) NOT NULL DEFAULT 'delivered',
    ADD COLUMN IF NOT EXISTS attempts integer NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS http_status integer,
    ADD COLUMN IF NOT EXISTS last_error text,
    ADD COLUMN IF NOT EXISTS last_attempt_at timestamptz,
    ADD COLUMN IF NOT EXISTS next_retry_at timestamptz;

UPDATE ap_outbox_delivery d
SET target_inbox_url = COALESCE(NULLIF(p.shared_inbox_url, ''), NULLIF(p.inbox_url, ''), NULLIF(p.url, ''), 'unknown:' || d.id::text),
    target_domain = COALESCE(p.domain, '')
FROM profiles p
WHERE d.profile_id = p.id AND d.target_inbox_url IS NULL;

UPDATE ap_outbox_delivery
SET target_inbox_url = 'unknown:' || id::text, target_domain = ''
WHERE target_inbox_url IS NULL;

ALTER TABLE ap_outbox_delivery
    ALTER COLUMN target_inbox_url SET NOT NULL,
    ALTER COLUMN status SET DEFAULT 'pending',
    ALTER COLUMN attempts SET DEFAULT 0;

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_delivery_status_inbox
    ON ap_outbox_delivery (ap_status_id, target_inbox_url);
CREATE INDEX IF NOT EXISTS idx_ap_delivery_status_retry
    ON ap_outbox_delivery (status, next_retry_at);
CREATE INDEX IF NOT EXISTS idx_ap_delivery_target_domain
    ON ap_outbox_delivery (target_domain);

-- 7. ap_status_likes table
ALTER TABLE ap_status_likes
    ADD COLUMN IF NOT EXISTS activity_id text;
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_status_likes_activity_id
    ON ap_status_likes (activity_id) WHERE activity_id IS NOT NULL AND activity_id <> '';

-- 8. workouts table
ALTER TABLE workouts
    ADD COLUMN IF NOT EXISTS is_remote boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS remote_ap_status_id bigint REFERENCES ap_statuses(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS remote_url text,
    ADD COLUMN IF NOT EXISTS remote_fit_url text;
CREATE INDEX IF NOT EXISTS idx_workouts_is_remote ON workouts (is_remote);
CREATE UNIQUE INDEX IF NOT EXISTS idx_workouts_remote_ap_status_id
    ON workouts (remote_ap_status_id) WHERE remote_ap_status_id IS NOT NULL;

-- 9. route_segments table
ALTER TABLE route_segments
    ADD COLUMN IF NOT EXISTS public_uuid uuid NOT NULL DEFAULT gen_random_uuid(),
    ADD COLUMN IF NOT EXISTS is_remote boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS remote_iri text,
    ADD COLUMN IF NOT EXISTS remote_url text,
    ADD COLUMN IF NOT EXISTS ap_status_id bigint REFERENCES ap_statuses(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS subcategory text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS estimated_duration double precision NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tags text[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS cover_image bytea,
    ADD COLUMN IF NOT EXISTS cover_image_content_type text NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_route_segments_public_uuid ON route_segments (public_uuid);
CREATE UNIQUE INDEX IF NOT EXISTS idx_route_segments_remote_iri
    ON route_segments (remote_iri) WHERE remote_iri IS NOT NULL AND remote_iri <> '';

-- 10. moderation & observability tables
CREATE TABLE IF NOT EXISTS ap_domain_blocks (
    id bigserial PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT NOW(),
    updated_at timestamptz NOT NULL DEFAULT NOW(),
    domain varchar(255) NOT NULL UNIQUE,
    policy varchar(32) NOT NULL,
    public_comment text NOT NULL DEFAULT '',
    private_comment text NOT NULL DEFAULT '',
    created_by_user_id bigint REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS ap_user_blocks (
    id bigserial PRIMARY KEY,
    created_at timestamptz NOT NULL DEFAULT NOW(),
    blocker_profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    blocked_profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    block_type varchar(16) NOT NULL DEFAULT 'block',
    CONSTRAINT chk_ap_user_blocks_not_self CHECK (blocker_profile_id <> blocked_profile_id),
    CONSTRAINT uq_ap_user_blocks UNIQUE (blocker_profile_id, blocked_profile_id, block_type)
);
CREATE INDEX IF NOT EXISTS idx_ap_user_blocks_blocker ON ap_user_blocks (blocker_profile_id);

CREATE TABLE IF NOT EXISTS ap_inbox_events (
    id bigserial PRIMARY KEY,
    received_at timestamptz NOT NULL DEFAULT NOW(),
    activity_id text NOT NULL,
    actor_iri text NOT NULL,
    actor_domain text NOT NULL DEFAULT '',
    activity_type varchar(64) NOT NULL,
    object_id text NOT NULL DEFAULT '',
    status varchar(16) NOT NULL,
    error_message text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_inbox_events_activity_id ON ap_inbox_events (activity_id);
CREATE INDEX IF NOT EXISTS idx_ap_inbox_events_received_at ON ap_inbox_events (received_at DESC);
CREATE INDEX IF NOT EXISTS idx_ap_inbox_events_actor_domain ON ap_inbox_events (actor_domain);

-- +goose Down
DROP TABLE IF EXISTS ap_inbox_events;
DROP TABLE IF EXISTS ap_user_blocks;
DROP TABLE IF EXISTS ap_domain_blocks;

DROP INDEX IF EXISTS idx_route_segments_remote_iri;
DROP INDEX IF EXISTS idx_route_segments_public_uuid;
ALTER TABLE route_segments
    DROP COLUMN IF EXISTS cover_image_content_type,
    DROP COLUMN IF EXISTS cover_image,
    DROP COLUMN IF EXISTS tags,
    DROP COLUMN IF EXISTS estimated_duration,
    DROP COLUMN IF EXISTS subcategory,
    DROP COLUMN IF EXISTS ap_status_id,
    DROP COLUMN IF EXISTS remote_url,
    DROP COLUMN IF EXISTS remote_iri,
    DROP COLUMN IF EXISTS is_remote,
    DROP COLUMN IF EXISTS public_uuid;

DROP INDEX IF EXISTS idx_workouts_remote_ap_status_id;
DROP INDEX IF EXISTS idx_workouts_is_remote;
ALTER TABLE workouts
    DROP COLUMN IF EXISTS remote_fit_url,
    DROP COLUMN IF EXISTS remote_url,
    DROP COLUMN IF EXISTS remote_ap_status_id,
    DROP COLUMN IF EXISTS is_remote;

DROP INDEX IF EXISTS idx_ap_status_likes_activity_id;
ALTER TABLE ap_status_likes
    DROP COLUMN IF EXISTS activity_id;

DROP INDEX IF EXISTS idx_ap_delivery_target_domain;
DROP INDEX IF EXISTS idx_ap_delivery_status_retry;
DROP INDEX IF EXISTS idx_ap_delivery_status_inbox;
ALTER TABLE ap_outbox_delivery
    DROP COLUMN IF EXISTS next_retry_at,
    DROP COLUMN IF EXISTS last_attempt_at,
    DROP COLUMN IF EXISTS last_error,
    DROP COLUMN IF EXISTS http_status,
    DROP COLUMN IF EXISTS attempts,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS target_domain,
    DROP COLUMN IF EXISTS target_inbox_url;

DROP INDEX IF EXISTS idx_ap_statuses_route_segment_unique;
DROP INDEX IF EXISTS idx_ap_statuses_cc_gin;
DROP INDEX IF EXISTS idx_ap_statuses_to_gin;
DROP INDEX IF EXISTS idx_ap_statuses_workout_id;
ALTER TABLE ap_statuses
    DROP COLUMN IF EXISTS remote_attachment_url,
    DROP COLUMN IF EXISTS deleted_at,
    DROP COLUMN IF EXISTS workout_id;

DROP INDEX IF EXISTS idx_followers_state;
ALTER TABLE followers
    DROP CONSTRAINT IF EXISTS chk_followers_not_self,
    DROP COLUMN IF EXISTS state,
    DROP COLUMN IF EXISTS follow_activity_id;

DROP INDEX IF EXISTS idx_profiles_user_id_unique;
ALTER TABLE profiles
    DROP COLUMN IF EXISTS public_key_fetched_at,
    DROP COLUMN IF EXISTS last_fetched_at,
    DROP COLUMN IF EXISTS manually_approves_followers,
    DROP COLUMN IF EXISTS key_id,
    DROP COLUMN IF EXISTS summary,
    DROP COLUMN IF EXISTS following_url,
    DROP COLUMN IF EXISTS shared_inbox_url;

ALTER TABLE users
    DROP COLUMN IF EXISTS bio,
    DROP COLUMN IF EXISTS manually_approves_followers;

ALTER TABLE configs
    DROP COLUMN IF EXISTS instance_description,
    DROP COLUMN IF EXISTS instance_name,
    DROP COLUMN IF EXISTS activity_pub_allowlist_mode,
    DROP COLUMN IF EXISTS activity_pub_authorized_fetch,
    DROP COLUMN IF EXISTS activity_pub_enabled;

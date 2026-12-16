-- +goose Up

-- 1. Rename GORM-mangled OAuth tables and their indexes.
ALTER TABLE o_auth_clients RENAME TO oauth_clients;
ALTER TABLE o_auth_authorization_codes RENAME TO oauth_authorization_codes;

ALTER INDEX IF EXISTS idx_o_auth_clients_client_id RENAME TO idx_oauth_clients_client_id;
ALTER INDEX IF EXISTS idx_o_auth_authorization_codes_client_id RENAME TO idx_oauth_authorization_codes_client_id;
ALTER INDEX IF EXISTS idx_o_auth_authorization_codes_code_hash RENAME TO idx_oauth_authorization_codes_code_hash;
ALTER INDEX IF EXISTS idx_o_auth_authorization_codes_expires_at RENAME TO idx_oauth_authorization_codes_expires_at;
ALTER INDEX IF EXISTS idx_o_auth_authorization_codes_user_id RENAME TO idx_oauth_authorization_codes_user_id;

-- 2. Convert legacy text/bytea JSON columns to jsonb, preserving existing data.
ALTER TABLE users
    ALTER COLUMN preferred_units TYPE jsonb
    USING CASE
        WHEN preferred_units IS NULL OR btrim(preferred_units) = '' THEN '{}'::jsonb
        ELSE preferred_units::jsonb
    END;

ALTER TABLE equipment
    ALTER COLUMN default_for TYPE jsonb
    USING CASE
        WHEN default_for IS NULL OR btrim(default_for) = '' THEN '[]'::jsonb
        ELSE default_for::jsonb
    END;

ALTER TABLE workouts
    ALTER COLUMN extra_metrics TYPE jsonb
    USING CASE
        WHEN extra_metrics IS NULL OR btrim(extra_metrics) = '' THEN '[]'::jsonb
        ELSE extra_metrics::jsonb
    END;

ALTER TABLE workout_geo_meta
    ALTER COLUMN address TYPE jsonb
    USING CASE
        WHEN address IS NULL OR btrim(address) = '' THEN NULL
        ELSE address::jsonb
    END,
    ALTER COLUMN center TYPE jsonb
    USING CASE
        WHEN center IS NULL OR btrim(center) = '' THEN '{}'::jsonb
        ELSE center::jsonb
    END;

ALTER TABLE workout_climbs
    ALTER COLUMN start TYPE jsonb
    USING CASE
        WHEN start IS NULL OR btrim(start) = '' THEN '{}'::jsonb
        ELSE start::jsonb
    END,
    ALTER COLUMN "end" TYPE jsonb
    USING CASE
        WHEN "end" IS NULL OR btrim("end") = '' THEN '{}'::jsonb
        ELSE "end"::jsonb
    END;

ALTER TABLE route_segments
    ALTER COLUMN geo_address TYPE jsonb
    USING CASE
        WHEN geo_address IS NULL OR btrim(geo_address) = '' THEN NULL
        ELSE geo_address::jsonb
    END,
    ALTER COLUMN center TYPE jsonb
    USING CASE
        WHEN center IS NULL OR btrim(center) = '' THEN '{}'::jsonb
        ELSE center::jsonb
    END;

ALTER TABLE user_notification_settings
    ALTER COLUMN method_settings TYPE jsonb
    USING CASE
        WHEN method_settings IS NULL OR octet_length(method_settings) = 0 THEN NULL
        ELSE convert_from(method_settings, 'UTF8')::jsonb
    END;

-- 3. Convert GORM numeric float columns to double precision.
ALTER TABLE measurements
    ALTER COLUMN weight TYPE double precision USING weight::double precision,
    ALTER COLUMN height TYPE double precision USING height::double precision,
    ALTER COLUMN steps TYPE double precision USING steps::double precision,
    ALTER COLUMN ftp TYPE double precision USING ftp::double precision,
    ALTER COLUMN resting_heart_rate TYPE double precision USING resting_heart_rate::double precision,
    ALTER COLUMN max_heart_rate TYPE double precision USING max_heart_rate::double precision;

ALTER TABLE route_segment_matches
    ALTER COLUMN distance TYPE double precision USING distance::double precision;

ALTER TABLE route_segments
    ALTER COLUMN total_distance TYPE double precision USING total_distance::double precision,
    ALTER COLUMN min_elevation TYPE double precision USING min_elevation::double precision,
    ALTER COLUMN max_elevation TYPE double precision USING max_elevation::double precision,
    ALTER COLUMN total_up TYPE double precision USING total_up::double precision,
    ALTER COLUMN total_down TYPE double precision USING total_down::double precision;

ALTER TABLE workout_climbs
    ALTER COLUMN gain TYPE double precision USING gain::double precision,
    ALTER COLUMN length TYPE double precision USING length::double precision,
    ALTER COLUMN avg_slope TYPE double precision USING avg_slope::double precision;

ALTER TABLE workout_interval_records
    ALTER COLUMN target_distance TYPE double precision USING target_distance::double precision,
    ALTER COLUMN distance TYPE double precision USING distance::double precision,
    ALTER COLUMN duration_seconds TYPE double precision USING duration_seconds::double precision,
    ALTER COLUMN average TYPE double precision USING average::double precision;

ALTER TABLE workout_laps
    ALTER COLUMN total_distance TYPE double precision USING total_distance::double precision;

ALTER TABLE workout_records
    ALTER COLUMN elevation TYPE double precision USING elevation::double precision,
    ALTER COLUMN distance TYPE double precision USING distance::double precision,
    ALTER COLUMN distance2_d TYPE double precision USING distance2_d::double precision,
    ALTER COLUMN total_distance TYPE double precision USING total_distance::double precision,
    ALTER COLUMN total_distance2_d TYPE double precision USING total_distance2_d::double precision,
    ALTER COLUMN slope_grade TYPE double precision USING slope_grade::double precision;

ALTER TABLE workout_stats
    ALTER COLUMN min_elevation TYPE double precision USING min_elevation::double precision,
    ALTER COLUMN max_elevation TYPE double precision USING max_elevation::double precision,
    ALTER COLUMN total_up TYPE double precision USING total_up::double precision,
    ALTER COLUMN total_down TYPE double precision USING total_down::double precision,
    ALTER COLUMN average_slope TYPE double precision USING average_slope::double precision,
    ALTER COLUMN min_slope TYPE double precision USING min_slope::double precision,
    ALTER COLUMN max_slope TYPE double precision USING max_slope::double precision,
    ALTER COLUMN average_speed TYPE double precision USING average_speed::double precision,
    ALTER COLUMN average_speed_no_pause TYPE double precision USING average_speed_no_pause::double precision,
    ALTER COLUMN min_speed TYPE double precision USING min_speed::double precision,
    ALTER COLUMN max_speed TYPE double precision USING max_speed::double precision,
    ALTER COLUMN average_cadence TYPE double precision USING average_cadence::double precision,
    ALTER COLUMN min_cadence TYPE double precision USING min_cadence::double precision,
    ALTER COLUMN max_cadence TYPE double precision USING max_cadence::double precision,
    ALTER COLUMN average_heart_rate TYPE double precision USING average_heart_rate::double precision,
    ALTER COLUMN min_heart_rate TYPE double precision USING min_heart_rate::double precision,
    ALTER COLUMN max_heart_rate TYPE double precision USING max_heart_rate::double precision,
    ALTER COLUMN average_respiration_rate TYPE double precision USING average_respiration_rate::double precision,
    ALTER COLUMN min_respiration_rate TYPE double precision USING min_respiration_rate::double precision,
    ALTER COLUMN max_respiration_rate TYPE double precision USING max_respiration_rate::double precision,
    ALTER COLUMN average_power TYPE double precision USING average_power::double precision,
    ALTER COLUMN min_power TYPE double precision USING min_power::double precision,
    ALTER COLUMN max_power TYPE double precision USING max_power::double precision,
    ALTER COLUMN average_temperature TYPE double precision USING average_temperature::double precision,
    ALTER COLUMN min_temperature TYPE double precision USING min_temperature::double precision,
    ALTER COLUMN max_temperature TYPE double precision USING max_temperature::double precision;

ALTER TABLE workouts
    ALTER COLUMN total_distance TYPE double precision USING total_distance::double precision,
    ALTER COLUMN total_distance2_d TYPE double precision USING total_distance2_d::double precision,
    ALTER COLUMN total_weight TYPE double precision USING total_weight::double precision;

-- 4. Drop duplicate spatial index and fix duplicate-column index on ap_outbox_workout.
DROP INDEX IF EXISTS idx_route_segments_points_gist;
DROP INDEX IF EXISTS idx_ap_outbox_workout_profile_workout;
CREATE UNIQUE INDEX idx_ap_outbox_workout_profile_workout ON ap_outbox_workout (profile_id, workout_id);

-- 5. Tighten sessions table for scs.Store.
DELETE FROM sessions WHERE data IS NULL OR expiry IS NULL;
ALTER TABLE sessions
    ALTER COLUMN token TYPE text,
    ALTER COLUMN data SET NOT NULL,
    ALTER COLUMN expiry SET NOT NULL;

-- 6. Clean orphaned rows and add missing foreign keys and unique constraints.
DELETE FROM user_webpush_subscriptions
WHERE user_id NOT IN (SELECT id FROM users);

DELETE FROM user_webpush_subscriptions a
USING user_webpush_subscriptions b
WHERE a.id < b.id
  AND a.user_id = b.user_id
  AND a.endpoint = b.endpoint;

ALTER TABLE user_webpush_subscriptions DROP CONSTRAINT IF EXISTS fk_user_webpush_subscriptions_user;
ALTER TABLE user_webpush_subscriptions
    ADD CONSTRAINT fk_user_webpush_subscriptions_user
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_webpush_subscriptions_user_endpoint
    ON user_webpush_subscriptions (user_id, endpoint);

DELETE FROM workout_interval_records
WHERE workout_id IS NULL OR workout_id NOT IN (SELECT id FROM workouts);

ALTER TABLE workout_interval_records
    ALTER COLUMN workout_id SET NOT NULL;

ALTER TABLE workout_interval_records DROP CONSTRAINT IF EXISTS fk_workout_interval_records_workout;
ALTER TABLE workout_interval_records
    ADD CONSTRAINT fk_workout_interval_records_workout
    FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE CASCADE;

DELETE FROM user_notification_settings a
USING user_notification_settings b
WHERE a.id < b.id
  AND a.user_id = b.user_id
  AND a.method IS NOT DISTINCT FROM b.method;

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_notification_settings_user_method
    ON user_notification_settings (user_id, method);

-- Ensure route segment FKs cascade on delete.
DELETE FROM route_segments
WHERE profile_id IS NULL OR profile_id NOT IN (SELECT id FROM profiles);

ALTER TABLE route_segments
    ALTER COLUMN profile_id SET NOT NULL;

ALTER TABLE route_segments DROP CONSTRAINT IF EXISTS fk_route_segments_profile;
ALTER TABLE route_segments
    ADD CONSTRAINT fk_route_segments_profile
    FOREIGN KEY (profile_id) REFERENCES profiles(id) ON DELETE CASCADE;

ALTER TABLE route_segment_matches DROP CONSTRAINT IF EXISTS fk_route_segments_route_segment_matches;
ALTER TABLE route_segment_matches
    ADD CONSTRAINT fk_route_segments_route_segment_matches
    FOREIGN KEY (route_segment_id) REFERENCES route_segments(id) ON DELETE CASCADE;

-- Enforce unique local profile usernames when domain is NULL.
CREATE UNIQUE INDEX IF NOT EXISTS idx_profiles_local_username
    ON profiles (username)
    WHERE domain IS NULL;

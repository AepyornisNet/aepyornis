-- +goose Up

CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE IF NOT EXISTS configs (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    registration_disabled boolean,
    socials_disabled boolean,
    fediverse_login_enabled boolean,
    auto_activate_users boolean
);

CREATE TABLE IF NOT EXISTS users (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    last_version text,
    preferred_units text,
    language text,
    theme text,
    map_style text,
    totals_show text,
    tz text,
    auto_import_directory text,
    default_workout_visibility text,
    store_original_file boolean DEFAULT true,
    default_metric_preferences jsonb,
    prefer_full_date boolean,
    api_active boolean,
    activity_pub boolean,
    active boolean,
    admin boolean,
    email character varying,
    password character varying(128),
    salt character varying(16) NOT NULL,
    api_key character varying(32)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_nonempty
    ON users (email)
    WHERE email IS NOT NULL AND (email)::text <> ''::text;

CREATE TABLE IF NOT EXISTS profiles (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint REFERENCES users(id) ON DELETE CASCADE,
    local boolean,
    username character varying(128) NOT NULL,
    domain character varying(255),
    display_name character varying(64) NOT NULL,
    birthdate date,
    url text,
    inbox_url text,
    outbox_url text,
    followers_url text,
    avatar_remote_url text,
    public_key text,
    private_key text
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_profiles_url ON profiles (url);
CREATE UNIQUE INDEX IF NOT EXISTS idx_profiles_username_domain ON profiles (username, domain);

CREATE TABLE IF NOT EXISTS user_identities (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider character varying(64) NOT NULL,
    instance character varying(255) NOT NULL,
    provider_subject character varying(255) NOT NULL,
    username character varying(255),
    display_name character varying(255),
    avatar_url text,
    profile_url text
);

CREATE INDEX IF NOT EXISTS idx_user_identities_user_id ON user_identities (user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_identity_provider_subject ON user_identities (provider, instance, provider_subject);

CREATE TABLE IF NOT EXISTS o_auth_clients (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    client_id character varying(128) NOT NULL,
    client_name character varying(255) NOT NULL,
    client_uri text,
    redirect_uris jsonb NOT NULL,
    scopes text NOT NULL,
    is_public boolean DEFAULT true NOT NULL,
    client_secret_hash character varying(128)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_o_auth_clients_client_id ON o_auth_clients (client_id);

CREATE TABLE IF NOT EXISTS o_auth_authorization_codes (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    code_hash character varying(128) NOT NULL,
    client_id character varying(128) NOT NULL,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    redirect_uri text NOT NULL,
    scope text NOT NULL,
    code_challenge character varying(255) NOT NULL,
    code_challenge_method character varying(16) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone
);

CREATE INDEX IF NOT EXISTS idx_o_auth_authorization_codes_client_id ON o_auth_authorization_codes (client_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_o_auth_authorization_codes_code_hash ON o_auth_authorization_codes (code_hash);
CREATE INDEX IF NOT EXISTS idx_o_auth_authorization_codes_expires_at ON o_auth_authorization_codes (expires_at);
CREATE INDEX IF NOT EXISTS idx_o_auth_authorization_codes_user_id ON o_auth_authorization_codes (user_id);

CREATE TABLE IF NOT EXISTS auth_sessions (
    id character varying(64) PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id character varying(128),
    client_name character varying(255),
    device_name character varying(255),
    user_agent text,
    ip_address character varying(64),
    refresh_token_hash character varying(128) NOT NULL,
    refresh_token_family character varying(64) NOT NULL,
    scope text NOT NULL,
    last_used_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone
);

CREATE INDEX IF NOT EXISTS idx_auth_sessions_client_id ON auth_sessions (client_id);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires_at ON auth_sessions (expires_at);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_refresh_token_family ON auth_sessions (refresh_token_family);
CREATE UNIQUE INDEX IF NOT EXISTS idx_auth_sessions_refresh_token_hash ON auth_sessions (refresh_token_hash);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_revoked_at ON auth_sessions (revoked_at);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_user_id ON auth_sessions (user_id);

CREATE TABLE IF NOT EXISTS federated_provider_apps (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    provider character varying(64) NOT NULL,
    instance character varying(255) NOT NULL,
    client_id text NOT NULL,
    client_secret text NOT NULL,
    redirect_uri text NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_federated_provider_instance ON federated_provider_apps (provider, instance);

CREATE TABLE IF NOT EXISTS equipment (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    name text NOT NULL,
    description text,
    default_for text,
    profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    active boolean DEFAULT true,
    notes text
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_equipment_name ON equipment (name);
CREATE INDEX IF NOT EXISTS idx_equipment_profile_id ON equipment (profile_id);

CREATE TABLE IF NOT EXISTS measurements (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    date date NOT NULL,
    weight numeric,
    height numeric,
    steps numeric,
    ftp numeric,
    resting_heart_rate numeric,
    max_heart_rate numeric,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_measurements_date ON measurements (date);
CREATE INDEX IF NOT EXISTS idx_measurements_user_id ON measurements (user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_user_date ON measurements (date, user_id);

CREATE TABLE IF NOT EXISTS notifications (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type text,
    meta jsonb,
    read_at timestamp with time zone,
    subject text,
    msg text
);

CREATE TABLE IF NOT EXISTS user_notification_settings (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    method text,
    method_settings bytea,
    follow_request boolean DEFAULT true,
    workout_like boolean DEFAULT true,
    workout_reply boolean DEFAULT true
);

CREATE TABLE IF NOT EXISTS user_webpush_subscriptions (
    id bigserial PRIMARY KEY,
    user_id bigint NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    user_agent text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);

CREATE INDEX IF NOT EXISTS idx_user_webpush_subscriptions_user_id ON user_webpush_subscriptions (user_id);

CREATE TABLE IF NOT EXISTS hammerhead_connections (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    hammerhead_user_id character varying(64) NOT NULL,
    access_token text NOT NULL,
    refresh_token text NOT NULL,
    scope character varying(256) NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_hammerhead_connections_hammerhead_user_id ON hammerhead_connections (hammerhead_user_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_hammerhead_connections_user_id ON hammerhead_connections (user_id);

CREATE TABLE IF NOT EXISTS workout_stats (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    min_elevation numeric,
    max_elevation numeric,
    total_up numeric,
    total_down numeric,
    average_slope numeric,
    min_slope numeric,
    max_slope numeric,
    average_speed numeric,
    average_speed_no_pause numeric,
    min_speed numeric,
    max_speed numeric,
    average_cadence numeric,
    min_cadence numeric,
    max_cadence numeric,
    average_heart_rate numeric,
    min_heart_rate numeric,
    max_heart_rate numeric,
    average_respiration_rate numeric,
    min_respiration_rate numeric,
    max_respiration_rate numeric,
    average_power numeric,
    min_power numeric,
    max_power numeric,
    average_temperature numeric,
    min_temperature numeric,
    max_temperature numeric
);

CREATE TABLE IF NOT EXISTS workouts (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    date timestamp with time zone NOT NULL,
    date_end timestamp with time zone,
    visibility text,
    store_original_file boolean DEFAULT true,
    metric_preferences jsonb,
    name text NOT NULL,
    creator text,
    notes text,
    type text,
    sub_type text,
    custom_type text,
    stats_id bigint REFERENCES workout_stats(id) ON UPDATE CASCADE ON DELETE CASCADE,
    total_distance numeric,
    total_distance2_d numeric,
    total_duration bigint,
    pause_duration bigint,
    total_repetitions bigint,
    total_weight numeric,
    extra_metrics text,
    locked boolean,
    dirty boolean
);

CREATE INDEX IF NOT EXISTS idx_workouts_profile_id ON workouts (profile_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_start_user ON workouts (profile_id, date);

CREATE TABLE IF NOT EXISTS workout_equipment (
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    equipment_id bigint NOT NULL REFERENCES equipment(id) ON DELETE CASCADE,
    PRIMARY KEY (workout_id, equipment_id)
);

CREATE TABLE IF NOT EXISTS workout_files (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    filename text,
    content bytea,
    checksum bytea NOT NULL,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_files_checksum ON workout_files (checksum);
CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_files_workout_id ON workout_files (workout_id);

CREATE TABLE IF NOT EXISTS workout_geo_meta (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    address text,
    address_string text,
    center text,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_geo_meta_workout_id ON workout_geo_meta (workout_id);

CREATE TABLE IF NOT EXISTS workout_interval_records (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    workout_id bigint,
    label character varying(64),
    target_distance numeric,
    distance numeric,
    duration_seconds numeric,
    average numeric,
    type character varying(16) DEFAULT 'speed'::character varying NOT NULL,
    start_index bigint,
    end_index bigint
);

CREATE INDEX IF NOT EXISTS idx_workout_target ON workout_interval_records (workout_id, target_distance, type);

CREATE TABLE IF NOT EXISTS workout_laps (
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    sort_order bigint NOT NULL,
    stats_id bigint REFERENCES workout_stats(id) ON UPDATE CASCADE ON DELETE CASCADE,
    start timestamp with time zone,
    stop timestamp with time zone,
    total_distance numeric,
    total_duration bigint,
    pause_duration bigint,
    PRIMARY KEY (workout_id, sort_order)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_laps_parent_order ON workout_laps (workout_id, sort_order);

CREATE TABLE IF NOT EXISTS workout_climbs (
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    sort_order bigint NOT NULL,
    index bigint,
    type text,
    start_idx bigint,
    start text,
    end_idx bigint,
    "end" text,
    gain numeric,
    length numeric,
    avg_slope numeric,
    duration bigint,
    category text,
    PRIMARY KEY (workout_id, sort_order)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_climbs_parent_order ON workout_climbs (workout_id, sort_order);

CREATE TABLE IF NOT EXISTS workout_records (
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    sort_order bigint NOT NULL,
    "time" timestamp with time zone,
    extra_metrics jsonb,
    point geometry(Point,4326),
    elevation numeric,
    distance numeric,
    distance2_d numeric,
    total_distance numeric,
    total_distance2_d numeric,
    duration bigint,
    total_duration bigint,
    slope_grade numeric,
    pause boolean,
    PRIMARY KEY (workout_id, sort_order)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_records_parent_order ON workout_records (workout_id, sort_order);
CREATE INDEX IF NOT EXISTS idx_workout_records_point ON workout_records USING gist (point);

CREATE TABLE IF NOT EXISTS workout_events (
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    sort_order bigint NOT NULL,
    "timestamp" timestamp with time zone,
    start_timestamp timestamp with time zone,
    event character varying(64),
    event_type character varying(64),
    event_group smallint,
    payload jsonb,
    PRIMARY KEY (workout_id, sort_order)
);

CREATE INDEX IF NOT EXISTS idx_workout_events_event ON workout_events (event);
CREATE INDEX IF NOT EXISTS idx_workout_events_event_type ON workout_events (event_type);
CREATE UNIQUE INDEX IF NOT EXISTS idx_workout_events_parent_order ON workout_events (workout_id, sort_order);
CREATE INDEX IF NOT EXISTS idx_workout_events_timestamp ON workout_events ("timestamp");

CREATE TABLE IF NOT EXISTS workout_attachments (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    kind character varying(64) DEFAULT 'image'::character varying NOT NULL,
    filename character varying(255) NOT NULL,
    content bytea NOT NULL,
    checksum bytea NOT NULL,
    content_type character varying(128) DEFAULT 'image/png'::character varying NOT NULL,
    sort_order bigint DEFAULT 0 NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_workout_attachments_kind ON workout_attachments (kind);
CREATE INDEX IF NOT EXISTS idx_workout_attachments_workout_sort ON workout_attachments (workout_id, sort_order);

CREATE TABLE IF NOT EXISTS route_segments (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    profile_id bigint NOT NULL,
    category text,
    visibility text DEFAULT 'public'::text NOT NULL,
    description text,
    difficulty text,
    geo_address text,
    name text NOT NULL,
    notes text,
    address_string text,
    filename text,
    points geometry(LineString,4326),
    content bytea,
    checksum bytea NOT NULL,
    center text,
    total_distance numeric,
    min_elevation numeric,
    max_elevation numeric,
    total_up numeric,
    total_down numeric,
    bidirectional boolean,
    circular boolean,
    dirty boolean,
    CONSTRAINT fk_route_segments_profile FOREIGN KEY (profile_id) REFERENCES profiles(id)
);

CREATE INDEX IF NOT EXISTS idx_route_segments_category ON route_segments (category);
CREATE UNIQUE INDEX IF NOT EXISTS idx_route_segments_checksum ON route_segments (checksum);
CREATE INDEX IF NOT EXISTS idx_route_segments_difficulty ON route_segments (difficulty);
CREATE INDEX IF NOT EXISTS idx_route_segments_points ON route_segments USING gist (points);
CREATE INDEX IF NOT EXISTS idx_route_segments_profile_id ON route_segments (profile_id);
CREATE INDEX IF NOT EXISTS idx_route_segments_total_distance ON route_segments (total_distance);
CREATE INDEX IF NOT EXISTS idx_route_segments_total_up ON route_segments (total_up);
CREATE INDEX IF NOT EXISTS idx_route_segments_visibility ON route_segments (visibility);

CREATE TABLE IF NOT EXISTS route_segment_matches (
    id bigserial PRIMARY KEY,
    route_segment_id bigint NOT NULL,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    first_id bigint,
    last_id bigint,
    distance numeric,
    duration bigint,
    CONSTRAINT fk_route_segments_route_segment_matches FOREIGN KEY (route_segment_id) REFERENCES route_segments(id)
);

CREATE INDEX IF NOT EXISTS idx_route_segment_matches_route_segment_id ON route_segment_matches (route_segment_id);
CREATE INDEX IF NOT EXISTS idx_route_segment_matches_segment_workout ON route_segment_matches (route_segment_id, workout_id);
CREATE INDEX IF NOT EXISTS idx_route_segment_matches_workout_id ON route_segment_matches (workout_id);

CREATE TABLE IF NOT EXISTS followers (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    following_profile_id bigint NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    approved boolean DEFAULT false,
    approved_at timestamp with time zone,
    rejected_at timestamp with time zone
);

CREATE INDEX IF NOT EXISTS idx_followers_approved ON followers (approved);
CREATE INDEX IF NOT EXISTS idx_followers_following_profile_id ON followers (following_profile_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_followers_profile_following ON followers (profile_id, following_profile_id);
CREATE INDEX IF NOT EXISTS idx_followers_profile_id ON followers (profile_id);

CREATE TABLE IF NOT EXISTS ap_outbox_workout (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    profile_id bigint REFERENCES profiles(id) ON DELETE CASCADE,
    workout_id bigint NOT NULL REFERENCES workouts(id) ON DELETE CASCADE,
    fit_filename character varying(255) NOT NULL,
    fit_content bytea NOT NULL,
    fit_checksum bytea NOT NULL,
    fit_content_type character varying(128) DEFAULT 'application/vnd.ant.fit'::character varying NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_outbox_workout_profile_workout ON ap_outbox_workout (profile_id, profile_id, workout_id);

CREATE TABLE IF NOT EXISTS ap_statuses (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    public_uuid uuid NOT NULL,
    profile_id bigint REFERENCES profiles(id) ON DELETE CASCADE,
    ap_status_workout_id bigint REFERENCES ap_outbox_workout(id) ON DELETE SET NULL,
    route_segment_id bigint REFERENCES route_segments(id) ON DELETE SET NULL,
    status_type character varying(64) NOT NULL,
    origin character varying(16) DEFAULT 'local'::character varying NOT NULL,
    activity_id text NOT NULL,
    object_id text NOT NULL,
    in_reply_to_object_id text,
    activity jsonb NOT NULL,
    payload jsonb,
    content text,
    summary text,
    "to" jsonb,
    cc jsonb,
    bcc jsonb,
    published_at timestamp with time zone
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_statuses_activity_id ON ap_statuses (activity_id);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_ap_status_workout_id ON ap_statuses (ap_status_workout_id);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_in_reply_to_object_id ON ap_statuses (in_reply_to_object_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_statuses_object_id ON ap_statuses (object_id);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_origin ON ap_statuses (origin);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_profile_published ON ap_statuses (profile_id, published_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_statuses_public_uuid ON ap_statuses (public_uuid);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_route_segment_id ON ap_statuses (route_segment_id);
CREATE INDEX IF NOT EXISTS idx_ap_statuses_status_type ON ap_statuses (status_type);

CREATE TABLE IF NOT EXISTS ap_outbox_delivery (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    ap_status_id bigint NOT NULL REFERENCES ap_statuses(id) ON DELETE CASCADE,
    profile_id bigint REFERENCES profiles(id) ON DELETE CASCADE,
    delivered_at timestamp with time zone NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ap_outbox_delivery_delivered_at ON ap_outbox_delivery (delivered_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_outbox_delivery_entry_profile ON ap_outbox_delivery (ap_status_id, profile_id);

CREATE TABLE IF NOT EXISTS ap_status_likes (
    id bigserial PRIMARY KEY,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    status_id bigint NOT NULL REFERENCES ap_statuses(id) ON DELETE CASCADE,
    profile_id bigint REFERENCES profiles(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_ap_status_like_status_profile ON ap_status_likes (status_id, profile_id);

CREATE TABLE IF NOT EXISTS gue_jobs (
    job_id text PRIMARY KEY,
    priority smallint NOT NULL,
    run_at timestamp with time zone NOT NULL,
    job_type text NOT NULL,
    args bytea NOT NULL,
    error_count integer DEFAULT 0 NOT NULL,
    last_error text,
    queue text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_gue_jobs_selector ON gue_jobs (queue, run_at, priority);

CREATE TABLE IF NOT EXISTS sessions (
    token character varying(43) PRIMARY KEY,
    data bytea,
    expiry timestamp with time zone
);

CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions (expiry);

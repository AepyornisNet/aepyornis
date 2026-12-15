CREATE EXTENSION IF NOT EXISTS postgis SCHEMA public;
--
-- PostgreSQL database dump
--


-- Dumped from database version 17.10
-- Dumped by pg_dump version 17.10

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SET search_path TO public;
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--



--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--



SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: ap_outbox_delivery; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ap_outbox_delivery (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    ap_status_id bigint NOT NULL,
    profile_id bigint,
    delivered_at timestamp with time zone NOT NULL
);


--
-- Name: ap_outbox_delivery_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ap_outbox_delivery_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: ap_outbox_delivery_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.ap_outbox_delivery_id_seq OWNED BY public.ap_outbox_delivery.id;


--
-- Name: ap_outbox_workout; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ap_outbox_workout (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    profile_id bigint,
    workout_id bigint NOT NULL,
    fit_filename character varying(255) NOT NULL,
    fit_content bytea NOT NULL,
    fit_checksum bytea NOT NULL,
    fit_content_type character varying(128) DEFAULT 'application/vnd.ant.fit'::character varying NOT NULL
);


--
-- Name: ap_outbox_workout_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ap_outbox_workout_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: ap_outbox_workout_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.ap_outbox_workout_id_seq OWNED BY public.ap_outbox_workout.id;


--
-- Name: ap_status_likes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ap_status_likes (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    status_id bigint NOT NULL,
    profile_id bigint
);


--
-- Name: ap_status_likes_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ap_status_likes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: ap_status_likes_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.ap_status_likes_id_seq OWNED BY public.ap_status_likes.id;


--
-- Name: ap_statuses; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ap_statuses (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    public_uuid uuid NOT NULL,
    profile_id bigint,
    ap_status_workout_id bigint,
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
    published_at timestamp with time zone,
    route_segment_id bigint
);


--
-- Name: ap_statuses_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ap_statuses_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: ap_statuses_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.ap_statuses_id_seq OWNED BY public.ap_statuses.id;


--
-- Name: auth_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_sessions (
    id character varying(64) NOT NULL,
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    user_id bigint NOT NULL,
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


--
-- Name: configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.configs (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    registration_disabled boolean,
    socials_disabled boolean,
    fediverse_login_disabled boolean,
    fediverse_login_enabled boolean,
    auto_activate_users boolean
);


--
-- Name: configs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.configs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: configs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.configs_id_seq OWNED BY public.configs.id;


--
-- Name: equipment; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.equipment (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    name text NOT NULL,
    description text,
    default_for text,
    profile_id bigint NOT NULL,
    active boolean DEFAULT true,
    notes text
);


--
-- Name: equipment_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.equipment_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: equipment_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.equipment_id_seq OWNED BY public.equipment.id;


--
-- Name: federated_provider_apps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.federated_provider_apps (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    provider character varying(64) NOT NULL,
    instance character varying(255) NOT NULL,
    client_id text NOT NULL,
    client_secret text NOT NULL,
    redirect_uri text NOT NULL
);


--
-- Name: federated_provider_apps_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.federated_provider_apps_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: federated_provider_apps_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.federated_provider_apps_id_seq OWNED BY public.federated_provider_apps.id;


--
-- Name: followers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.followers (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    profile_id bigint NOT NULL,
    following_profile_id bigint NOT NULL,
    approved boolean DEFAULT false,
    approved_at timestamp with time zone,
    rejected_at timestamp with time zone
);


--
-- Name: followers_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.followers_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: followers_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.followers_id_seq OWNED BY public.followers.id;


--
-- Name: gue_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gue_jobs (
    job_id text NOT NULL,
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


--
-- Name: hammerhead_connections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.hammerhead_connections (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    hammerhead_user_id character varying(64) NOT NULL,
    access_token text NOT NULL,
    refresh_token text NOT NULL,
    scope character varying(256) NOT NULL,
    expires_at timestamp with time zone NOT NULL
);


--
-- Name: hammerhead_connections_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.hammerhead_connections_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: hammerhead_connections_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.hammerhead_connections_id_seq OWNED BY public.hammerhead_connections.id;


--
-- Name: measurements; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.measurements (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    date date NOT NULL,
    weight numeric,
    height numeric,
    steps numeric,
    ftp numeric,
    resting_heart_rate numeric,
    max_heart_rate numeric,
    user_id bigint NOT NULL
);


--
-- Name: measurements_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.measurements_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: measurements_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.measurements_id_seq OWNED BY public.measurements.id;


--
-- Name: notifications; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notifications (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    type text,
    meta jsonb,
    read_at timestamp with time zone,
    subject text,
    msg text
);


--
-- Name: notifications_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.notifications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: notifications_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.notifications_id_seq OWNED BY public.notifications.id;


--
-- Name: o_auth_authorization_codes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.o_auth_authorization_codes (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    code_hash character varying(128) NOT NULL,
    client_id character varying(128) NOT NULL,
    user_id bigint NOT NULL,
    redirect_uri text NOT NULL,
    scope text NOT NULL,
    code_challenge character varying(255) NOT NULL,
    code_challenge_method character varying(16) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_at timestamp with time zone
);


--
-- Name: o_auth_authorization_codes_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.o_auth_authorization_codes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: o_auth_authorization_codes_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.o_auth_authorization_codes_id_seq OWNED BY public.o_auth_authorization_codes.id;


--
-- Name: o_auth_clients; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.o_auth_clients (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    client_id character varying(128) NOT NULL,
    client_name character varying(255) NOT NULL,
    client_uri text,
    redirect_uris jsonb NOT NULL,
    scopes text NOT NULL,
    is_public boolean DEFAULT true NOT NULL,
    client_secret_hash character varying(128)
);


--
-- Name: o_auth_clients_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.o_auth_clients_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: o_auth_clients_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.o_auth_clients_id_seq OWNED BY public.o_auth_clients.id;


--
-- Name: profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profiles (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    user_id bigint,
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


--
-- Name: profiles_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.profiles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: profiles_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.profiles_id_seq OWNED BY public.profiles.id;


--
-- Name: route_segment_matches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_segment_matches (
    route_segment_id bigint NOT NULL,
    workout_id bigint NOT NULL,
    first_id bigint,
    last_id bigint,
    distance numeric,
    duration bigint,
    id bigint NOT NULL
);


--
-- Name: route_segment_matches_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.route_segment_matches_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: route_segment_matches_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.route_segment_matches_id_seq OWNED BY public.route_segment_matches.id;


--
-- Name: route_segments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_segments (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    geo_address text,
    name text NOT NULL,
    notes text,
    address_string text,
    filename text,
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
    points public.geometry(LineString,4326),
    profile_id bigint,
    category text,
    visibility text DEFAULT 'public'::text NOT NULL,
    description text,
    difficulty text
);


--
-- Name: route_segments_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.route_segments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: route_segments_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.route_segments_id_seq OWNED BY public.route_segments.id;


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version bigint NOT NULL,
    description text NOT NULL,
    applied_at timestamp with time zone NOT NULL
);


--
-- Name: sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sessions (
    token character varying(43) NOT NULL,
    data bytea,
    expiry timestamp with time zone
);


--
-- Name: user_identities; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_identities (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    provider character varying(64) NOT NULL,
    instance character varying(255) NOT NULL,
    provider_subject character varying(255) NOT NULL,
    username character varying(255),
    display_name character varying(255),
    avatar_url text,
    profile_url text
);


--
-- Name: user_identities_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.user_identities_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: user_identities_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.user_identities_id_seq OWNED BY public.user_identities.id;


--
-- Name: user_notification_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_notification_settings (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    method text,
    method_settings bytea,
    follow_request boolean DEFAULT true,
    workout_like boolean DEFAULT true,
    workout_reply boolean DEFAULT true
);


--
-- Name: user_notification_settings_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.user_notification_settings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: user_notification_settings_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.user_notification_settings_id_seq OWNED BY public.user_notification_settings.id;


--
-- Name: user_webpush_subscriptions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_webpush_subscriptions (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    user_agent text,
    created_at timestamp with time zone,
    updated_at timestamp with time zone
);


--
-- Name: user_webpush_subscriptions_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.user_webpush_subscriptions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: user_webpush_subscriptions_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.user_webpush_subscriptions_id_seq OWNED BY public.user_webpush_subscriptions.id;


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    last_version text,
    preferred_units text,
    language text,
    theme text,
    map_style text,
    totals_show text,
    tz text,
    auto_import_directory text,
    default_workout_visibility text,
    prefer_full_date boolean,
    api_active boolean,
    activity_pub boolean,
    active boolean,
    admin boolean,
    email character varying,
    password character varying(128),
    salt character varying(16) NOT NULL,
    api_key character varying(32),
    store_original_file boolean DEFAULT true,
    default_metric_preferences jsonb
);


--
-- Name: users_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: users_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.users_id_seq OWNED BY public.users.id;


--
-- Name: workout_attachments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_attachments (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    workout_id bigint NOT NULL,
    kind character varying(64) DEFAULT 'image'::character varying NOT NULL,
    filename character varying(255) NOT NULL,
    content bytea NOT NULL,
    checksum bytea NOT NULL,
    content_type character varying(128) DEFAULT 'image/png'::character varying NOT NULL,
    sort_order bigint DEFAULT 0 NOT NULL
);


--
-- Name: workout_attachments_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workout_attachments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workout_attachments_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workout_attachments_id_seq OWNED BY public.workout_attachments.id;


--
-- Name: workout_climbs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_climbs (
    workout_id bigint NOT NULL,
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
    category text
);


--
-- Name: workout_equipment; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_equipment (
    workout_id bigint NOT NULL,
    equipment_id bigint NOT NULL
);


--
-- Name: workout_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_events (
    workout_id bigint NOT NULL,
    sort_order bigint NOT NULL,
    "timestamp" timestamp with time zone,
    start_timestamp timestamp with time zone,
    event character varying(64),
    event_type character varying(64),
    event_group smallint,
    payload jsonb
);


--
-- Name: workout_files; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_files (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    filename text,
    content bytea,
    checksum bytea NOT NULL,
    workout_id bigint NOT NULL
);


--
-- Name: workout_files_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workout_files_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workout_files_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workout_files_id_seq OWNED BY public.workout_files.id;


--
-- Name: workout_geo_meta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_geo_meta (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    address text,
    address_string text,
    center text,
    workout_id bigint NOT NULL
);


--
-- Name: workout_geo_meta_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workout_geo_meta_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workout_geo_meta_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workout_geo_meta_id_seq OWNED BY public.workout_geo_meta.id;


--
-- Name: workout_interval_records; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_interval_records (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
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


--
-- Name: workout_interval_records_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workout_interval_records_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workout_interval_records_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workout_interval_records_id_seq OWNED BY public.workout_interval_records.id;


--
-- Name: workout_laps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_laps (
    workout_id bigint NOT NULL,
    sort_order bigint NOT NULL,
    stats_id bigint,
    start timestamp with time zone,
    stop timestamp with time zone,
    total_distance numeric,
    total_duration bigint,
    pause_duration bigint
);


--
-- Name: workout_records; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_records (
    workout_id bigint NOT NULL,
    sort_order bigint NOT NULL,
    "time" timestamp with time zone,
    extra_metrics jsonb,
    elevation numeric,
    distance numeric,
    distance2_d numeric,
    total_distance numeric,
    total_distance2_d numeric,
    duration bigint,
    total_duration bigint,
    slope_grade numeric,
    pause boolean,
    point public.geometry(Point,4326)
);


--
-- Name: workout_stats; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workout_stats (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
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


--
-- Name: workout_stats_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workout_stats_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workout_stats_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workout_stats_id_seq OWNED BY public.workout_stats.id;


--
-- Name: workouts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workouts (
    created_at timestamp with time zone,
    updated_at timestamp with time zone,
    id bigint NOT NULL,
    profile_id bigint NOT NULL,
    date timestamp with time zone NOT NULL,
    date_end timestamp with time zone,
    visibility text,
    name text NOT NULL,
    creator text,
    notes text,
    type text,
    sub_type text,
    custom_type text,
    stats_id bigint,
    total_distance numeric,
    total_distance2_d numeric,
    total_duration bigint,
    pause_duration bigint,
    total_repetitions bigint,
    total_weight numeric,
    extra_metrics text,
    locked boolean,
    dirty boolean,
    store_original_file boolean DEFAULT true,
    metric_preferences jsonb
);


--
-- Name: workouts_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workouts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workouts_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workouts_id_seq OWNED BY public.workouts.id;


--
-- Name: ap_outbox_delivery id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_delivery ALTER COLUMN id SET DEFAULT nextval('public.ap_outbox_delivery_id_seq'::regclass);


--
-- Name: ap_outbox_workout id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_workout ALTER COLUMN id SET DEFAULT nextval('public.ap_outbox_workout_id_seq'::regclass);


--
-- Name: ap_status_likes id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_status_likes ALTER COLUMN id SET DEFAULT nextval('public.ap_status_likes_id_seq'::regclass);


--
-- Name: ap_statuses id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_statuses ALTER COLUMN id SET DEFAULT nextval('public.ap_statuses_id_seq'::regclass);


--
-- Name: configs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.configs ALTER COLUMN id SET DEFAULT nextval('public.configs_id_seq'::regclass);


--
-- Name: equipment id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.equipment ALTER COLUMN id SET DEFAULT nextval('public.equipment_id_seq'::regclass);


--
-- Name: federated_provider_apps id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.federated_provider_apps ALTER COLUMN id SET DEFAULT nextval('public.federated_provider_apps_id_seq'::regclass);


--
-- Name: followers id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.followers ALTER COLUMN id SET DEFAULT nextval('public.followers_id_seq'::regclass);


--
-- Name: hammerhead_connections id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.hammerhead_connections ALTER COLUMN id SET DEFAULT nextval('public.hammerhead_connections_id_seq'::regclass);


--
-- Name: measurements id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.measurements ALTER COLUMN id SET DEFAULT nextval('public.measurements_id_seq'::regclass);


--
-- Name: notifications id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications ALTER COLUMN id SET DEFAULT nextval('public.notifications_id_seq'::regclass);


--
-- Name: o_auth_authorization_codes id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.o_auth_authorization_codes ALTER COLUMN id SET DEFAULT nextval('public.o_auth_authorization_codes_id_seq'::regclass);


--
-- Name: o_auth_clients id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.o_auth_clients ALTER COLUMN id SET DEFAULT nextval('public.o_auth_clients_id_seq'::regclass);


--
-- Name: profiles id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profiles ALTER COLUMN id SET DEFAULT nextval('public.profiles_id_seq'::regclass);


--
-- Name: route_segment_matches id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segment_matches ALTER COLUMN id SET DEFAULT nextval('public.route_segment_matches_id_seq'::regclass);


--
-- Name: route_segments id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segments ALTER COLUMN id SET DEFAULT nextval('public.route_segments_id_seq'::regclass);


--
-- Name: user_identities id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_identities ALTER COLUMN id SET DEFAULT nextval('public.user_identities_id_seq'::regclass);


--
-- Name: user_notification_settings id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_notification_settings ALTER COLUMN id SET DEFAULT nextval('public.user_notification_settings_id_seq'::regclass);


--
-- Name: user_webpush_subscriptions id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_webpush_subscriptions ALTER COLUMN id SET DEFAULT nextval('public.user_webpush_subscriptions_id_seq'::regclass);


--
-- Name: users id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users ALTER COLUMN id SET DEFAULT nextval('public.users_id_seq'::regclass);


--
-- Name: workout_attachments id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_attachments ALTER COLUMN id SET DEFAULT nextval('public.workout_attachments_id_seq'::regclass);


--
-- Name: workout_files id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_files ALTER COLUMN id SET DEFAULT nextval('public.workout_files_id_seq'::regclass);


--
-- Name: workout_geo_meta id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_geo_meta ALTER COLUMN id SET DEFAULT nextval('public.workout_geo_meta_id_seq'::regclass);


--
-- Name: workout_interval_records id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_interval_records ALTER COLUMN id SET DEFAULT nextval('public.workout_interval_records_id_seq'::regclass);


--
-- Name: workout_stats id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_stats ALTER COLUMN id SET DEFAULT nextval('public.workout_stats_id_seq'::regclass);


--
-- Name: workouts id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workouts ALTER COLUMN id SET DEFAULT nextval('public.workouts_id_seq'::regclass);


--
-- Name: ap_outbox_delivery ap_outbox_delivery_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_delivery
    ADD CONSTRAINT ap_outbox_delivery_pkey PRIMARY KEY (id);


--
-- Name: ap_outbox_workout ap_outbox_workout_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_workout
    ADD CONSTRAINT ap_outbox_workout_pkey PRIMARY KEY (id);


--
-- Name: ap_status_likes ap_status_likes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_status_likes
    ADD CONSTRAINT ap_status_likes_pkey PRIMARY KEY (id);


--
-- Name: ap_statuses ap_statuses_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_statuses
    ADD CONSTRAINT ap_statuses_pkey PRIMARY KEY (id);


--
-- Name: auth_sessions auth_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_sessions
    ADD CONSTRAINT auth_sessions_pkey PRIMARY KEY (id);


--
-- Name: configs configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.configs
    ADD CONSTRAINT configs_pkey PRIMARY KEY (id);


--
-- Name: equipment equipment_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.equipment
    ADD CONSTRAINT equipment_pkey PRIMARY KEY (id);


--
-- Name: federated_provider_apps federated_provider_apps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.federated_provider_apps
    ADD CONSTRAINT federated_provider_apps_pkey PRIMARY KEY (id);


--
-- Name: followers followers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.followers
    ADD CONSTRAINT followers_pkey PRIMARY KEY (id);


--
-- Name: gue_jobs gue_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gue_jobs
    ADD CONSTRAINT gue_jobs_pkey PRIMARY KEY (job_id);


--
-- Name: hammerhead_connections hammerhead_connections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.hammerhead_connections
    ADD CONSTRAINT hammerhead_connections_pkey PRIMARY KEY (id);


--
-- Name: measurements measurements_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.measurements
    ADD CONSTRAINT measurements_pkey PRIMARY KEY (id);


--
-- Name: notifications notifications_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);


--
-- Name: o_auth_authorization_codes o_auth_authorization_codes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.o_auth_authorization_codes
    ADD CONSTRAINT o_auth_authorization_codes_pkey PRIMARY KEY (id);


--
-- Name: o_auth_clients o_auth_clients_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.o_auth_clients
    ADD CONSTRAINT o_auth_clients_pkey PRIMARY KEY (id);


--
-- Name: profiles profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profiles
    ADD CONSTRAINT profiles_pkey PRIMARY KEY (id);


--
-- Name: route_segment_matches route_segment_matches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segment_matches
    ADD CONSTRAINT route_segment_matches_pkey PRIMARY KEY (id);


--
-- Name: route_segments route_segments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segments
    ADD CONSTRAINT route_segments_pkey PRIMARY KEY (id);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (token);


--
-- Name: user_identities user_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_identities
    ADD CONSTRAINT user_identities_pkey PRIMARY KEY (id);


--
-- Name: user_notification_settings user_notification_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_notification_settings
    ADD CONSTRAINT user_notification_settings_pkey PRIMARY KEY (id);


--
-- Name: user_webpush_subscriptions user_webpush_subscriptions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_webpush_subscriptions
    ADD CONSTRAINT user_webpush_subscriptions_pkey PRIMARY KEY (id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: workout_attachments workout_attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_attachments
    ADD CONSTRAINT workout_attachments_pkey PRIMARY KEY (id);


--
-- Name: workout_climbs workout_climbs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_climbs
    ADD CONSTRAINT workout_climbs_pkey PRIMARY KEY (workout_id, sort_order);


--
-- Name: workout_equipment workout_equipment_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_equipment
    ADD CONSTRAINT workout_equipment_pkey PRIMARY KEY (workout_id, equipment_id);


--
-- Name: workout_events workout_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_events
    ADD CONSTRAINT workout_events_pkey PRIMARY KEY (workout_id, sort_order);


--
-- Name: workout_files workout_files_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_files
    ADD CONSTRAINT workout_files_pkey PRIMARY KEY (id);


--
-- Name: workout_geo_meta workout_geo_meta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_geo_meta
    ADD CONSTRAINT workout_geo_meta_pkey PRIMARY KEY (id);


--
-- Name: workout_interval_records workout_interval_records_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_interval_records
    ADD CONSTRAINT workout_interval_records_pkey PRIMARY KEY (id);


--
-- Name: workout_laps workout_laps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_laps
    ADD CONSTRAINT workout_laps_pkey PRIMARY KEY (workout_id, sort_order);


--
-- Name: workout_records workout_records_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_records
    ADD CONSTRAINT workout_records_pkey PRIMARY KEY (workout_id, sort_order);


--
-- Name: workout_stats workout_stats_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_stats
    ADD CONSTRAINT workout_stats_pkey PRIMARY KEY (id);


--
-- Name: workouts workouts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workouts
    ADD CONSTRAINT workouts_pkey PRIMARY KEY (id);


--
-- Name: idx_ap_outbox_delivery_delivered_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_outbox_delivery_delivered_at ON public.ap_outbox_delivery USING btree (delivered_at);


--
-- Name: idx_ap_outbox_delivery_entry_profile; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_outbox_delivery_entry_profile ON public.ap_outbox_delivery USING btree (ap_status_id, profile_id);


--
-- Name: idx_ap_outbox_workout_profile_workout; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_outbox_workout_profile_workout ON public.ap_outbox_workout USING btree (profile_id, profile_id, workout_id);


--
-- Name: idx_ap_status_like_status_profile; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_status_like_status_profile ON public.ap_status_likes USING btree (status_id, profile_id);


--
-- Name: idx_ap_statuses_activity_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_statuses_activity_id ON public.ap_statuses USING btree (activity_id);


--
-- Name: idx_ap_statuses_ap_status_workout_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_ap_status_workout_id ON public.ap_statuses USING btree (ap_status_workout_id);


--
-- Name: idx_ap_statuses_in_reply_to_object_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_in_reply_to_object_id ON public.ap_statuses USING btree (in_reply_to_object_id);


--
-- Name: idx_ap_statuses_object_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_statuses_object_id ON public.ap_statuses USING btree (object_id);


--
-- Name: idx_ap_statuses_origin; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_origin ON public.ap_statuses USING btree (origin);


--
-- Name: idx_ap_statuses_profile_published; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_profile_published ON public.ap_statuses USING btree (profile_id, published_at);


--
-- Name: idx_ap_statuses_public_uuid; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_ap_statuses_public_uuid ON public.ap_statuses USING btree (public_uuid);


--
-- Name: idx_ap_statuses_route_segment_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_route_segment_id ON public.ap_statuses USING btree (route_segment_id);


--
-- Name: idx_ap_statuses_status_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ap_statuses_status_type ON public.ap_statuses USING btree (status_type);


--
-- Name: idx_auth_sessions_client_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_client_id ON public.auth_sessions USING btree (client_id);


--
-- Name: idx_auth_sessions_expires_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_expires_at ON public.auth_sessions USING btree (expires_at);


--
-- Name: idx_auth_sessions_refresh_token_family; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_refresh_token_family ON public.auth_sessions USING btree (refresh_token_family);


--
-- Name: idx_auth_sessions_refresh_token_hash; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_auth_sessions_refresh_token_hash ON public.auth_sessions USING btree (refresh_token_hash);


--
-- Name: idx_auth_sessions_revoked_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_revoked_at ON public.auth_sessions USING btree (revoked_at);


--
-- Name: idx_auth_sessions_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_user_id ON public.auth_sessions USING btree (user_id);


--
-- Name: idx_equipment_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_equipment_name ON public.equipment USING btree (name);


--
-- Name: idx_equipment_profile_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_equipment_profile_id ON public.equipment USING btree (profile_id);


--
-- Name: idx_federated_provider_instance; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_federated_provider_instance ON public.federated_provider_apps USING btree (provider, instance);


--
-- Name: idx_followers_approved; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_followers_approved ON public.followers USING btree (approved);


--
-- Name: idx_followers_following_profile_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_followers_following_profile_id ON public.followers USING btree (following_profile_id);


--
-- Name: idx_followers_profile_following; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_followers_profile_following ON public.followers USING btree (profile_id, following_profile_id);


--
-- Name: idx_followers_profile_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_followers_profile_id ON public.followers USING btree (profile_id);


--
-- Name: idx_gue_jobs_selector; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gue_jobs_selector ON public.gue_jobs USING btree (queue, run_at, priority);


--
-- Name: idx_hammerhead_connections_hammerhead_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_hammerhead_connections_hammerhead_user_id ON public.hammerhead_connections USING btree (hammerhead_user_id);


--
-- Name: idx_hammerhead_connections_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_hammerhead_connections_user_id ON public.hammerhead_connections USING btree (user_id);


--
-- Name: idx_measurements_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_measurements_date ON public.measurements USING btree (date);


--
-- Name: idx_measurements_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_measurements_user_id ON public.measurements USING btree (user_id);


--
-- Name: idx_o_auth_authorization_codes_client_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_o_auth_authorization_codes_client_id ON public.o_auth_authorization_codes USING btree (client_id);


--
-- Name: idx_o_auth_authorization_codes_code_hash; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_o_auth_authorization_codes_code_hash ON public.o_auth_authorization_codes USING btree (code_hash);


--
-- Name: idx_o_auth_authorization_codes_expires_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_o_auth_authorization_codes_expires_at ON public.o_auth_authorization_codes USING btree (expires_at);


--
-- Name: idx_o_auth_authorization_codes_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_o_auth_authorization_codes_user_id ON public.o_auth_authorization_codes USING btree (user_id);


--
-- Name: idx_o_auth_clients_client_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_o_auth_clients_client_id ON public.o_auth_clients USING btree (client_id);


--
-- Name: idx_profiles_url; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_profiles_url ON public.profiles USING btree (url);


--
-- Name: idx_profiles_username_domain; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_profiles_username_domain ON public.profiles USING btree (username, domain);


--
-- Name: idx_route_segment_matches_route_segment_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segment_matches_route_segment_id ON public.route_segment_matches USING btree (route_segment_id);


--
-- Name: idx_route_segment_matches_segment_workout; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segment_matches_segment_workout ON public.route_segment_matches USING btree (route_segment_id, workout_id);


--
-- Name: idx_route_segment_matches_workout_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segment_matches_workout_id ON public.route_segment_matches USING btree (workout_id);


--
-- Name: idx_route_segments_category; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_category ON public.route_segments USING btree (category);


--
-- Name: idx_route_segments_checksum; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_route_segments_checksum ON public.route_segments USING btree (checksum);


--
-- Name: idx_route_segments_difficulty; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_difficulty ON public.route_segments USING btree (difficulty);


--
-- Name: idx_route_segments_points; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_points ON public.route_segments USING gist (points);


--
-- Name: idx_route_segments_points_gist; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_points_gist ON public.route_segments USING gist (points);


--
-- Name: idx_route_segments_profile_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_profile_id ON public.route_segments USING btree (profile_id);


--
-- Name: idx_route_segments_total_distance; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_total_distance ON public.route_segments USING btree (total_distance);


--
-- Name: idx_route_segments_total_up; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_total_up ON public.route_segments USING btree (total_up);


--
-- Name: idx_route_segments_visibility; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_segments_visibility ON public.route_segments USING btree (visibility);


--
-- Name: idx_sessions_expiry; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_expiry ON public.sessions USING btree (expiry);


--
-- Name: idx_start_user; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_start_user ON public.workouts USING btree (profile_id, date);


--
-- Name: idx_user_date; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_user_date ON public.measurements USING btree (date, user_id);


--
-- Name: idx_user_identities_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_identities_user_id ON public.user_identities USING btree (user_id);


--
-- Name: idx_user_identity_provider_subject; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_user_identity_provider_subject ON public.user_identities USING btree (provider, instance, provider_subject);


--
-- Name: idx_user_webpush_subscriptions_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_webpush_subscriptions_user_id ON public.user_webpush_subscriptions USING btree (user_id);


--
-- Name: idx_users_email_nonempty; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_email_nonempty ON public.users USING btree (email) WHERE ((email IS NOT NULL) AND ((email)::text <> ''::text));


--
-- Name: idx_workout_attachments_kind; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_attachments_kind ON public.workout_attachments USING btree (kind);


--
-- Name: idx_workout_attachments_workout_sort; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_attachments_workout_sort ON public.workout_attachments USING btree (workout_id, sort_order);


--
-- Name: idx_workout_climbs_parent_order; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_climbs_parent_order ON public.workout_climbs USING btree (workout_id, sort_order);


--
-- Name: idx_workout_events_event; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_events_event ON public.workout_events USING btree (event);


--
-- Name: idx_workout_events_event_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_events_event_type ON public.workout_events USING btree (event_type);


--
-- Name: idx_workout_events_parent_order; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_events_parent_order ON public.workout_events USING btree (workout_id, sort_order);


--
-- Name: idx_workout_events_timestamp; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_events_timestamp ON public.workout_events USING btree ("timestamp");


--
-- Name: idx_workout_files_checksum; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_files_checksum ON public.workout_files USING btree (checksum);


--
-- Name: idx_workout_files_workout_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_files_workout_id ON public.workout_files USING btree (workout_id);


--
-- Name: idx_workout_geo_meta_workout_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_geo_meta_workout_id ON public.workout_geo_meta USING btree (workout_id);


--
-- Name: idx_workout_laps_parent_order; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_laps_parent_order ON public.workout_laps USING btree (workout_id, sort_order);


--
-- Name: idx_workout_records_parent_order; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workout_records_parent_order ON public.workout_records USING btree (workout_id, sort_order);


--
-- Name: idx_workout_records_point; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_records_point ON public.workout_records USING gist (point);


--
-- Name: idx_workout_target; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workout_target ON public.workout_interval_records USING btree (workout_id, target_distance, type);


--
-- Name: idx_workouts_profile_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workouts_profile_id ON public.workouts USING btree (profile_id);


--
-- Name: ap_outbox_delivery fk_ap_outbox_delivery_ap_status; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_delivery
    ADD CONSTRAINT fk_ap_outbox_delivery_ap_status FOREIGN KEY (ap_status_id) REFERENCES public.ap_statuses(id) ON DELETE CASCADE;


--
-- Name: ap_outbox_delivery fk_ap_outbox_delivery_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_delivery
    ADD CONSTRAINT fk_ap_outbox_delivery_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: ap_outbox_workout fk_ap_outbox_workout_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_workout
    ADD CONSTRAINT fk_ap_outbox_workout_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: ap_outbox_workout fk_ap_outbox_workout_workout; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_outbox_workout
    ADD CONSTRAINT fk_ap_outbox_workout_workout FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: ap_status_likes fk_ap_status_likes_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_status_likes
    ADD CONSTRAINT fk_ap_status_likes_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: ap_status_likes fk_ap_status_likes_status; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_status_likes
    ADD CONSTRAINT fk_ap_status_likes_status FOREIGN KEY (status_id) REFERENCES public.ap_statuses(id) ON DELETE CASCADE;


--
-- Name: ap_statuses fk_ap_statuses_ap_status_workout; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_statuses
    ADD CONSTRAINT fk_ap_statuses_ap_status_workout FOREIGN KEY (ap_status_workout_id) REFERENCES public.ap_outbox_workout(id) ON DELETE SET NULL;


--
-- Name: ap_statuses fk_ap_statuses_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_statuses
    ADD CONSTRAINT fk_ap_statuses_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: ap_statuses fk_ap_statuses_route_segment; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ap_statuses
    ADD CONSTRAINT fk_ap_statuses_route_segment FOREIGN KEY (route_segment_id) REFERENCES public.route_segments(id) ON DELETE SET NULL;


--
-- Name: followers fk_followers_following_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.followers
    ADD CONSTRAINT fk_followers_following_profile FOREIGN KEY (following_profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: followers fk_followers_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.followers
    ADD CONSTRAINT fk_followers_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: o_auth_authorization_codes fk_o_auth_authorization_codes_user; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.o_auth_authorization_codes
    ADD CONSTRAINT fk_o_auth_authorization_codes_user FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: equipment fk_profiles_equipment; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.equipment
    ADD CONSTRAINT fk_profiles_equipment FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: workouts fk_profiles_workouts; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workouts
    ADD CONSTRAINT fk_profiles_workouts FOREIGN KEY (profile_id) REFERENCES public.profiles(id) ON DELETE CASCADE;


--
-- Name: route_segments fk_route_segments_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segments
    ADD CONSTRAINT fk_route_segments_profile FOREIGN KEY (profile_id) REFERENCES public.profiles(id);


--
-- Name: route_segment_matches fk_route_segments_route_segment_matches; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segment_matches
    ADD CONSTRAINT fk_route_segments_route_segment_matches FOREIGN KEY (route_segment_id) REFERENCES public.route_segments(id);


--
-- Name: auth_sessions fk_users_auth_sessions; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_sessions
    ADD CONSTRAINT fk_users_auth_sessions FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: hammerhead_connections fk_users_hammerhead_connections; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.hammerhead_connections
    ADD CONSTRAINT fk_users_hammerhead_connections FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: user_identities fk_users_identities; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_identities
    ADD CONSTRAINT fk_users_identities FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: measurements fk_users_measurements; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.measurements
    ADD CONSTRAINT fk_users_measurements FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: user_notification_settings fk_users_notification_settings; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_notification_settings
    ADD CONSTRAINT fk_users_notification_settings FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: notifications fk_users_notifications; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT fk_users_notifications FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: profiles fk_users_profile; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profiles
    ADD CONSTRAINT fk_users_profile FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: workout_equipment fk_workout_equipment_equipment; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_equipment
    ADD CONSTRAINT fk_workout_equipment_equipment FOREIGN KEY (equipment_id) REFERENCES public.equipment(id) ON DELETE CASCADE;


--
-- Name: workout_equipment fk_workout_equipment_workout; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_equipment
    ADD CONSTRAINT fk_workout_equipment_workout FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_laps fk_workout_laps_stats; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_laps
    ADD CONSTRAINT fk_workout_laps_stats FOREIGN KEY (stats_id) REFERENCES public.workout_stats(id) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- Name: workout_attachments fk_workouts_attachments; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_attachments
    ADD CONSTRAINT fk_workouts_attachments FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_climbs fk_workouts_climbs; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_climbs
    ADD CONSTRAINT fk_workouts_climbs FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_geo_meta fk_workouts_data; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_geo_meta
    ADD CONSTRAINT fk_workouts_data FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_events fk_workouts_events; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_events
    ADD CONSTRAINT fk_workouts_events FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_files fk_workouts_file; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_files
    ADD CONSTRAINT fk_workouts_file FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_laps fk_workouts_laps; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_laps
    ADD CONSTRAINT fk_workouts_laps FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workout_records fk_workouts_records; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workout_records
    ADD CONSTRAINT fk_workouts_records FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: route_segment_matches fk_workouts_route_segment_matches; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_segment_matches
    ADD CONSTRAINT fk_workouts_route_segment_matches FOREIGN KEY (workout_id) REFERENCES public.workouts(id) ON DELETE CASCADE;


--
-- Name: workouts fk_workouts_stats; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workouts
    ADD CONSTRAINT fk_workouts_stats FOREIGN KEY (stats_id) REFERENCES public.workout_stats(id) ON UPDATE CASCADE ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--



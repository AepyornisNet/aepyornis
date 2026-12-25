/**
 * User domain models
 */

export type Profile = {
  id: number;
  username: string;
  display_name?: string;
  user_id?: number;
};

export type UserIdentity = {
  id: number;
  provider: string;
  instance: string;
  username: string;
  display_name: string;
  avatar_url: string;
  profile_url: string;
  created_at: string;
};

export type UserProfile = {
  id: number;
  email: string;
  username: string;
  domain?: string;
  name: string;
  icon_url?: string;
  birthdate?: string;
  activity_pub: boolean;
  manually_approves_followers?: boolean;
  bio?: string;
  actor_iri?: string;
  has_ap_keys?: boolean;
  public_key_fingerprint?: string;
  active: boolean;
  admin: boolean;
  has_password?: boolean;
  workouts_count?: number;
  last_version: string;
  created_at: string;
  updated_at: string;
  profile: ProfileSettings;
  identities?: UserIdentity[];
};

export type AppInfo = {
  version: string;
  version_sha: string;
  registration_disabled: boolean;
  socials_disabled: boolean;
  auto_import_enabled: boolean;
  activity_pub_active: boolean;
  instance_name?: string;
  instance_description?: string;
  fediverse_login_enabled?: boolean;
  auto_activate_users?: boolean;
  oauth_issuer?: string;
  notification_providers: NotificationProvider[];
  webpush_public_key?: string;
  legal_notice_languages?: string[];
  privacy_languages?: string[];
};

export type UserPreferredUnits = {
  speed: string;
  distance: string;
  elevation: string;
  weight: string;
  height: string;
};

export type NotificationProvider = 'database' | 'mail' | 'webpush';

export type UserWebpushSubscription = {
  id: number;
  user_id: number;
  endpoint: string;
  user_agent?: string;
  created_at: string;
  updated_at?: string;
};

export type NotificationType = 'follow_request' | 'workout_like' | 'workout_reply';

export type MetricKey =
  'heart-rate' | 'cadence' | 'speed' | 'power' | 'temperature' | 'elevation' | 'respiration-rate';

export type MetricVisibility = '' | 'followers' | 'public';

export type MetricPreference = {
  store: boolean;
  visibility: MetricVisibility;
};

export type MetricPreferences = Record<MetricKey, MetricPreference>;

export const ALL_METRIC_KEYS: MetricKey[] = [
  'heart-rate',
  'cadence',
  'speed',
  'power',
  'temperature',
  'elevation',
  'respiration-rate',
];

export function defaultMetricPreferences(): MetricPreferences {
  return {
    'heart-rate': { store: true, visibility: '' },
    cadence: { store: true, visibility: 'public' },
    speed: { store: true, visibility: 'public' },
    power: { store: true, visibility: 'public' },
    temperature: { store: true, visibility: 'public' },
    elevation: { store: true, visibility: 'public' },
    'respiration-rate': { store: true, visibility: '' },
  };
}

export function normalizeMetricPreferences(
  prefs?: Partial<MetricPreferences> | null,
): MetricPreferences {
  const base = defaultMetricPreferences();
  if (!prefs) {
    return base;
  }
  for (const key of ALL_METRIC_KEYS) {
    const val = prefs[key];
    if (val) {
      base[key] = {
        store: val.store ?? true,
        visibility: val.visibility ?? base[key].visibility,
      };
    }
  }
  return base;
}

export function hasUnstoredWithOriginalFile(
  storeOriginal: boolean,
  prefs?: Partial<MetricPreferences> | null,
): boolean {
  if (!storeOriginal) {
    return false;
  }
  const normalized = normalizeMetricPreferences(prefs);
  return ALL_METRIC_KEYS.some((k) => !normalized[k].store);
}

export type ProfileSettings = {
  preferred_units: UserPreferredUnits;
  language: string;
  theme: string;
  map_style?: string;
  totals_show: string;
  timezone: string;
  auto_import_directory: string;
  default_workout_visibility: '' | 'followers' | 'public';
  store_original_file?: boolean;
  default_metric_preferences?: MetricPreferences;
  api_active: boolean;
  api_key?: string;
  prefer_full_date: boolean;
};

export type FullUserProfile = {
  id: number;
  email: string;
  username: string;
  name: string;
  icon_url?: string;
  birthdate?: string;
  activity_pub: boolean;
  manually_approves_followers?: boolean;
  bio?: string;
  actor_iri?: string;
  has_ap_keys?: boolean;
  public_key_fingerprint?: string;
  active: boolean;
  admin: boolean;
  last_version: string;
  created_at: string;
  updated_at: string;
  profile: ProfileSettings;
};

export type UserUpdateRequest = {
  name: string;
  email: string;
  username?: string;
  admin: boolean;
  active: boolean;
  password?: string;
};

export type ProfileUpdateRequest = {
  name: string;
  icon_url?: string;
  birthdate?: string;
  preferred_units: UserPreferredUnits;
  language: string;
  theme: string;
  map_style?: string;
  totals_show: string;
  timezone: string;
  auto_import_directory: string;
  api_active: boolean;
  default_workout_visibility: '' | 'followers' | 'public';
  store_original_file?: boolean;
  default_metric_preferences?: MetricPreferences;
  prefer_full_date: boolean;
};

export type ProfileChangePasswordRequest = {
  current_password: string;
  new_password: string;
};

export type AppConfig = {
  registration_disabled: boolean;
  socials_disabled: boolean;
  fediverse_login_enabled?: boolean;
  auto_activate_users?: boolean;
};

export type AdminUserCreateRequest = {
  username: string;
  name?: string;
  email?: string;
  password?: string;
  admin: boolean;
  active: boolean;
};

export type AdminJobError = {
  job_type: string;
  error_count: number;
  last_error: string;
  run_at: string;
};

export type AdminOverview = {
  users_count: number;
  active_users_count: number;
  pending_users_count: number;
  workouts_count: number;
  route_segments_count: number;
  oauth_clients_count: number;
  active_sessions_count: number;
  pending_jobs_count: number;
  failed_jobs_count: number;
  failed_jobs?: AdminJobError[];
  activity_pub_outbox_count: number;
  activity_pub_pending_deliveries: number;
  activity_pub_failed_deliveries?: number;
  activity_pub_dead_letter_deliveries?: number;
  version: string;
  version_sha: string;
  host: string;
  database_driver: string;
  activity_pub_active: boolean;
  auto_import_enabled: boolean;
  fediverse_login_enabled: boolean;
  registration_disabled: boolean;
  auto_activate_users: boolean;
  notification_providers: string[];
};

export type AdminOAuthClient = {
  client_id: string;
  client_name: string;
  client_uri?: string;
  redirect_uris: string[];
  scopes: string;
  created_at: string;
  active_sessions_count: number;
};

export type AdminSecurityStatus = {
  active_web_sessions: number;
  active_oauth_sessions: number;
  active_api_key_users: number;
};

export type FollowRequest = {
  id: number;
  profile_id?: number;
  username?: string;
  display_name?: string;
  handle?: string;
  actor_iri: string;
  avatar_url?: string;
  is_external?: boolean;
  created_at: string;
};

export type FollowingEntry = {
  id: number;
  state: 'pending' | 'approved' | 'rejected' | string;
  approved: boolean;
  approved_at?: string;
  created_at: string;
  profile?: UserSummary;
};

export type ProfileBlock = {
  id: number;
  created_at: string;
  blocked_profile_id: number;
  block_type: 'block' | 'mute';
  profile?: UserSummary;
};

export type HammerheadConnectionStatus = {
  connected: boolean;
  hammerhead_user_id?: string;
};

export type ActivityPubProfileSummary = {
  id: number;
  username: string;
  name: string;
  handle: string;
  actor_url: string;
  actor_iri?: string;
  remote_url?: string;
  bio?: string;
  icon_url: string;
  is_external: boolean;
  is_own: boolean;
  is_following: boolean;
  follow_status?: 'none' | 'pending' | 'approved' | string;
  is_blocked?: boolean;
  is_muted?: boolean;
  manually_approves_followers?: boolean;
  posts_count: number;
  followers_count: number;
  following_count: number;
  member_since: string;
};

export type UserSummary = {
  id: number;
  username: string;
  name: string;
  handle: string;
  actor_url: string;
  icon_url: string;
  is_external: boolean;
  is_own: boolean;
  is_following: boolean;
};

export type ActivityPubActor = {
  id: string;
  name?: string;
  preferredUsername?: string;
  published?: string;
  icon?: string | { url?: string };
};

export type AdminFederationOverview = {
  local_ap_users: number;
  remote_profiles: number;
  known_instances: number;
  domain_blocks_count: number;
  deliveries_pending: number;
  deliveries_delivered: number;
  deliveries_failed: number;
  deliveries_dead_letter: number;
  inbox_events_24h: number;
  inbox_errors_24h: number;
  activity_pub_enabled: boolean;
  activity_pub_authorized_fetch: boolean;
  activity_pub_allowlist_mode: boolean;
  instance_name: string;
  instance_description: string;
};

export type AdminFederatedInstance = {
  domain: string;
  actors_count: number;
  delivered_count: number;
  failed_count: number;
  last_seen_at?: string;
  policy?: string;
  public_comment?: string;
};

export type AdminDomainBlock = {
  id: number;
  domain: string;
  policy: 'suspend' | 'silence' | 'reject_media' | 'allow';
  public_comment: string;
  private_comment: string;
  created_by_user_id?: number;
  created_at: string;
  updated_at: string;
};

export type AdminAPDelivery = {
  id: number;
  ap_status_id: number;
  status_type?: string;
  target_inbox_url: string;
  target_domain: string;
  status: string;
  attempts: number;
  http_status?: number;
  last_error?: string;
  last_attempt_at?: string;
  next_retry_at?: string;
  delivered_at?: string;
  created_at: string;
};

export type AdminInboxEvent = {
  id: number;
  activity_id: string;
  activity_type: string;
  actor_iri: string;
  actor_domain: string;
  object_id?: string;
  status: string;
  error_message?: string;
  created_at: string;
};

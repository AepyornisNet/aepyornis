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
  active: boolean;
  admin: boolean;
  has_password?: boolean;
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
  fediverse_login_enabled?: boolean;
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

export type ProfileSettings = {
  preferred_units: UserPreferredUnits;
  language: string;
  theme: string;
  map_style?: string;
  totals_show: string;
  timezone: string;
  auto_import_directory: string;
  default_workout_visibility: '' | 'followers' | 'public';
  api_active: boolean;
  api_key?: string;
  prefer_full_date: boolean;
};

export type FullUserProfile = {
  id: number;
  email: string;
  username: string;
  name: string;
  birthdate?: string;
  activity_pub: boolean;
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
  prefer_full_date: boolean;
};

export type ProfileChangePasswordRequest = {
  current_password: string;
  new_password: string;
};

export type AppConfig = {
  registration_disabled: boolean;
  socials_disabled: boolean;
};

export type FollowRequest = {
  id: number;
  actor_iri: string;
  created_at: string;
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
  icon_url: string;
  is_external: boolean;
  is_own: boolean;
  is_following: boolean;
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

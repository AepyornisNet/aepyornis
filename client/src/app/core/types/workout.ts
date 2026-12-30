/**
 * Workout domain models
 */

import { PaginationParams } from './api-response';
import { Like } from './like';
import { MetricPreferences, UserSummary } from './user';

export type Workout = {
  id: number;
  public_uuid: string;
  date: string;
  dirty: boolean;
  name: string;
  creator: string;
  notes: string;
  type: string;
  sub_type?: string;
  custom_type?: string;
  profile_id: number;
  user?: UserSummary;
  visibility?: '' | 'followers' | 'public';
  store_original_file?: boolean;
  metric_preferences?: MetricPreferences;
  locked: boolean;
  created_at: string;
  updated_at: string;
  has_file: boolean;
  has_tracks: boolean;
  has_location_data: boolean;
  activity_pub_published: boolean;
  is_remote?: boolean;
  remote_url?: string;
  likes_count: number;
  liked_by_me: boolean;
  replies_count: number;
  recent_likes?: Like[];
  attachments?: WorkoutAttachment[];

  // Optional map data
  address_string?: string | null;
  total_distance?: number;
  total_duration?: number;
  total_weight?: number;
  total_repetitions?: number;
  total_up?: number;
  total_down?: number;
  average_speed?: number;
  average_speed_no_pause?: number;
  max_speed?: number;
  min_elevation?: number;
  max_elevation?: number;
  pause_duration?: number;
  average_cadence?: number;
  max_cadence?: number;
  average_heart_rate?: number;
  max_heart_rate?: number;
  average_power?: number;
  max_power?: number;
};

export type WorkoutPreview = {
  filename: string;
  name: string;
  type: string;
  date: string;
  total_distance: number;
  total_duration: number;
  pause_duration?: number;
  total_up: number;
  total_down: number;
  min_elevation?: number;
  max_elevation?: number;
  average_speed: number;
  average_speed_no_pause?: number;
  max_speed?: number;
  average_heart_rate?: number;
  max_heart_rate?: number;
  average_power?: number;
  max_power?: number;
  average_cadence?: number;
  total_repetitions?: number;
  total_weight?: number;
  coordinates: [number, number][];
  has_gps: boolean;
  record_count: number;
  is_duplicate: boolean;
  existing_workout_id?: number;
  existing_workout_uuid?: string;
  existing_workout_name?: string;
};

export type WorkoutAttachment = {
  id: number;
  kind: string;
  filename: string;
  content_type: string;
  order: number;
  url: string;
};

export type WorkoutDetail = {
  equipment?: Equipment[];
  records?: WorkoutRecords;
  map_data?: MapData;
  climbs?: ClimbSegment[];
  events?: WorkoutEvent[];
  route_segment_matches?: RouteSegmentMatch[];
  interval_bests?: WorkoutIntervalRecord[];
  interval_power_bests?: WorkoutIntervalRecord[];
  laps?: WorkoutLap[];
  planned_workout?: PlannedWorkout;
} & Workout;

export type PlannedWorkout = {
  name?: string;
  description?: string;
  sport?: string;
  sub_sport?: string;
  ftp?: number;
  max_heart_rate?: number;
  threshold_heart_rate?: number;
  compliance?: PlannedWorkoutCompliance;
  steps: PlannedWorkoutStepExecution[];
};

export type PlannedWorkoutCompliance = {
  in_target_percent: number;
  below_target_percent: number;
  above_target_percent: number;
  total_targeted_duration: number;
  targeted_steps_count: number;
  completed_steps_count: number;
};

export type PlannedWorkoutTarget = {
  type: string;
  unit?: string;
  zone?: number;
  low?: number | null;
  high?: number | null;
  resolved_low?: number | null;
  resolved_high?: number | null;
  resolved_unit?: string;
};

export type PlannedWorkoutStepExecution = {
  index: number;
  step_index: number;
  name?: string;
  notes?: string;
  intensity?: string;
  duration_type: string;
  planned_duration?: number | null;
  planned_distance?: number | null;
  target?: PlannedWorkoutTarget;
  secondary_target?: PlannedWorkoutTarget;
  start_index?: number | null;
  end_index?: number | null;
  start_time?: string | null;
  end_time?: string | null;
  actual_duration: number;
  actual_distance: number;
  actual_average?: number | null;
  status: 'in_target' | 'below' | 'above' | 'open' | 'skipped';
  in_target_percent?: number | null;
  below_target_percent?: number | null;
  above_target_percent?: number | null;
};

export type MapData = {
  center: MapCenter;
};

export type WorkoutRecords = {
  extra_metrics?: string[];
  details?: MapDataDetails;
};

export type MapCenter = {
  tz: string;
  lat: number;
  lng: number;
};

export type MapDataDetails = {
  position: [number, number][]; // [[lat, lng], ...]
  time: string[];
  distance: number[]; // in meters
  duration: number[]; // in seconds
  speed: number[]; // in m/s
  slope: number[];
  elevation: number[];

  extra_metrics?: Record<string, (number | null)[]>;
  zone_ranges?: ZoneRangeMap;
};

export type ZoneRangeDefinition = {
  zone: number;
  min: number | null;
  max?: number | null;
};

export type ZoneRangeMap = {
  'heart-rate'?: ZoneRangeDefinition[];
  power?: ZoneRangeDefinition[];
};

export type WorkoutLap = {
  start: string;
  stop: string;
  total_distance: number;
  total_duration: number;
  pause_duration: number;
  min_elevation: number;
  max_elevation: number;
  total_up: number;
  total_down: number;
  average_speed: number;
  average_speed_no_pause: number;
  max_speed: number;
  average_pace?: number;
  average_cadence: number;
  max_cadence: number;
  average_heart_rate: number;
  max_heart_rate: number;
  average_power: number;
  max_power: number;
  workout_step_index?: number;
  intensity?: string;
};

export type WorkoutBreakdownItem = {
  start_index: number;
  end_index: number;
  distance: number;
  duration: number;
  min_elevation: number;
  max_elevation: number;
  total_up: number;
  total_down: number;
  average_speed: number;
  average_speed_no_pause: number;
  average_pace?: number;
  max_speed: number;
  average_cadence: number;
  max_cadence: number;
  average_heart_rate: number;
  max_heart_rate: number;
  average_power: number;
  max_power: number;
  is_best?: boolean;
  is_worst?: boolean;
};

export type WorkoutBreakdown = {
  mode: 'laps' | 'unit';
  items?: WorkoutBreakdownItem[];
};

export type WorkoutRangeStats = {
  start_index: number;
  end_index: number;

  distance: number;
  duration: number;
  moving_duration: number;
  pause_duration: number;

  min_elevation: number;
  max_elevation: number;
  total_up: number;
  total_down: number;

  average_slope: number;
  min_slope: number;
  max_slope: number;

  average_speed: number;
  average_speed_no_pause: number;
  min_speed: number;
  max_speed: number;

  average_cadence?: number;
  min_cadence?: number;
  max_cadence?: number;

  average_heart_rate?: number;
  min_heart_rate?: number;
  max_heart_rate?: number;

  average_respiration_rate?: number;
  min_respiration_rate?: number;
  max_respiration_rate?: number;

  average_power?: number;
  min_power?: number;
  max_power?: number;

  average_temperature?: number;
  min_temperature?: number;
  max_temperature?: number;
};

export type ClimbSegment = {
  index: number;
  type: string;
  start_distance: number;
  length: number;
  elevation: number;
  avg_slope: number;
  category: string;
  start_index: number;
  end_index: number;
  duration: number;
};

export type RouteSegmentMatch = {
  id?: number;
  route_segment_id: number;
  workout_id: number;
  distance: number;
  duration: number;
  start_index: number;
  end_index: number;
  route_segment: RouteSegmentInfo;
};

export type RouteSegmentInfo = {
  id: number;
  name: string;
  notes?: string;
  category?: string;
  filename: string;
  total_distance: number;
  min_elevation: number;
  max_elevation: number;
  total_up: number;
  total_down: number;
  bidirectional: boolean;
  circular: boolean;
  match_count: number;
  created_at: string;
  updated_at: string;
};

export type WorkoutIntervalRecord = {
  label: string;
  target_distance?: number;
  target_duration?: number;
  distance: number;
  duration_seconds: number;
  average_speed?: number;
  average_power?: number;
  start_index?: number;
  end_index?: number;
  rank: number;
};

export type WorkoutEvent = {
  timestamp: string;
  start_timestamp: string;
  event: string;
  event_type: string;
  event_group: number;
  payload?: Record<string, unknown>;
};

export type Equipment = {
  id: number;
  name: string;
  description?: string;
  notes?: string;
  active: boolean;
  default_for?: string[];
  profile_id: number;
  created_at: string;
  updated_at: string;
};

export type Totals = {
  workout_type: string;
  workouts: number;
  distance: number;
  duration: number; // in seconds
  up: number;
  down: number;
};

export type RecordEntry = {
  value: number;
  workout_id: number;
  date: string;
};

export type DistanceRecordEntry = {
  label: string;
  target_distance?: number;
  target_duration?: number;
  distance: number;
  duration_seconds: number;
  average_speed: number;
  average_power?: number;
  workout_id: number;
  date: string;
  start_index?: number;
  end_index?: number;
};

export type PowerRecordEntry = {
  label: string;
  target_duration: number;
  distance: number;
  duration_seconds: number;
  average_power: number;
  average_speed: number;
  workout_id: number;
  date: string;
  start_index?: number;
  end_index?: number;
};

export type ClimbRecordEntry = {
  elevation_gain: number;
  distance: number;
  average_slope: number;
  workout_id: number;
  date: string;
  start_index?: number;
  end_index?: number;
};

export type WorkoutRecord = {
  workout_type: string;
  active: boolean;
  distance?: RecordEntry;
  average_speed?: RecordEntry;
  average_speed_no_pause?: RecordEntry;
  max_speed?: RecordEntry;
  duration?: RecordEntry;
  total_up?: RecordEntry;
  distance_records?: DistanceRecordEntry[];
  power_records?: PowerRecordEntry[];
  biggest_climb?: ClimbRecordEntry;
};

export type CalendarEvent = {
  title: string;
  start: string;
  end: string;
  url: string;
};

export type WorkoutListParams = PaginationParams & {
  type?: string;
  sub_type?: string;
  active?: boolean;
  since?: string;
  order_by?: string;
  order_dir?: string;
};

export type WorkoutReply = {
  id: number;
  object_iri: string;
  user_id?: number;
  user?: UserSummary;
  actor_iri?: string;
  actor_name?: string;
  avatar_url?: string;
  content: string;
  created_at: string;
  published_at?: string;
};

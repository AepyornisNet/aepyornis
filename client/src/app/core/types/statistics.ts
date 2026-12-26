/**
 * Statistics domain models
 */

export type Statistics = {
  user_id: number;
  bucket_format: string;
  buckets: Record<string, StatisticBuckets>;
};

export type StatisticBuckets = {
  workout_type: string;
  local_workout_type: string;
  buckets: Record<string, StatisticData>;
};

export type StatisticData = {
  bucket: string;
  workouts: number;
  duration_seconds: number;
  distance: number;
  up: number;
  down: number;
  repetitions: number;
  weight: number;
  average_speed: number;
  average_speed_no_pause: number;
  max_speed: number;
  average_heart_rate: number;
  average_power: number;
  average_cadence: number;
  duration: number;
};

export type StatisticsParams = {
  since?: string;
  per?: string;
  workout_type?: string;
};

export type PeriodSummary = {
  workouts: number;
  distance: number;
  duration_seconds: number;
  up: number;
  active_days: number;
};

export type DailyActivityPoint = {
  date: string;
  workouts: number;
  distance: number;
  duration_seconds: number;
  up: number;
};

export type WeekdaySummary = {
  weekday: number; // 0 = Monday .. 6 = Sunday
  workouts: number;
  distance: number;
  duration_seconds: number;
  up: number;
};

export type YearlyMonthPoint = {
  month: number;
  workouts: number;
  distance: number;
  duration_seconds: number;
  up: number;
};

export type YearlyComparisonSeries = {
  year: number;
  months: YearlyMonthPoint[];
};

export type ActiveEquipmentUsage = {
  id: number;
  name: string;
  workouts: number;
  distance: number;
  duration_seconds: number;
};

export type StatisticsInsights = {
  current: PeriodSummary;
  previous?: PeriodSummary;
  current_streak_days: number;
  longest_streak_days: number;
  daily_activity: DailyActivityPoint[];
  weekday_totals: WeekdaySummary[];
  yearly_comparison: YearlyComparisonSeries[];
  active_equipment: ActiveEquipmentUsage[];
};

export type GeoJsonFeature = {
  type: string;
  geometry: {
    type: string;
    coordinates: number[];
  };
  properties?: Record<string, unknown>;
};

export type GeoJsonFeatureCollection = {
  type: string;
  features: GeoJsonFeature[];
};

export type HeatmapCoordinateList = [number, number, number][];

export type HeatmapTrack = {
  id: number;
  public_uuid?: string;
  name: string;
  type: string;
  sub_type?: string;
  date: string;
  total_distance: number;
  total_duration: number;
  polyline: string;
};

export type WorkoutPopupData = {
  id: number;
  name: string;
  date: string;
  type: string;
  custom_type?: string;
  locked: boolean;

  // Type-specific fields
  total_distance?: number;
  total_duration?: number;
  total_repetitions?: number;
  repetition_frequency_per_min?: number;
  total_weight?: number;
  average_speed?: number;
};

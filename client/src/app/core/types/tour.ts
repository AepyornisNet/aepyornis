/**
 * Tour domain models
 */

export type TourVisibility = '' | 'followers' | 'public';

export type Tour = {
  id: number;
  name: string;
  description?: string;
  visibility: TourVisibility;
  workout_count: number;
  profile_id: number;
  created_at: string;
  updated_at: string;
  stats?: TourStats;
};

export type TourStats = {
  workout_count: number;
  total_distance: number;
  total_duration: number;
  total_up: number;
  total_down: number;
  first_date?: string;
  last_date?: string;
};

export type TourStatistics = {
  tour_count: number;
  workout_count: number;
  total_distance: number;
  total_duration: number;
  total_up: number;
  total_down: number;
};

export type TourRequest = {
  name: string;
  description?: string;
  visibility?: TourVisibility;
};

export type TourDetail = {
  results: Tour;
  workouts: import('./workout').Workout[];
};

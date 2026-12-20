/**
 * Route segment domain models
 */

export type RouteSegmentDifficulty = 'easy' | 'moderate' | 'difficult' | '';

export type RouteSegmentMatch = {
  id?: number;
  workout_id: number;
  workout_name: string;
  workout_date?: string;
  profile_id?: number;
  profile_name?: string;
  user_id?: number;
  user_name?: string;
  distance: number;
  duration: number;
  average_speed: number;
};

export type CourseRecordInfo = {
  workout_id: number;
  workout_name: string;
  profile_id: number;
  profile_name: string;
  duration: number;
  speed: number;
};

export type RouteSegmentStats = {
  total_efforts: number;
  unique_athletes: number;
  avg_duration: number;
  avg_speed: number;
  course_record?: CourseRecordInfo;
};

export type RouteSegment = {
  id: number;
  public_uuid: string;
  profile_id: number;
  profile_name?: string;
  profile_username?: string;
  profile_handle?: string;
  profile_avatar_url?: string;
  name: string;
  notes?: string;
  category?: string;
  visibility: 'public' | 'followers' | '' | 'private';
  description?: string;
  difficulty?: RouteSegmentDifficulty;
  address_string?: string | null;
  filename: string;
  total_distance: number;
  min_elevation: number;
  max_elevation: number;
  total_up: number;
  total_down: number;
  bidirectional: boolean;
  circular: boolean;
  subcategory?: string;
  tags?: string[];
  estimated_duration?: number;
  is_remote?: boolean;
  remote_url?: string;
  match_count: number;
  like_count?: number;
  has_liked?: boolean;
  reply_count?: number;
  can_edit?: boolean;
  can_delete?: boolean;
  created_at: string;
  updated_at: string;
};

export type RouteSegmentFilterParams = {
  q?: string;
  category?: string;
  difficulty?: RouteSegmentDifficulty;
  min_distance?: number;
  max_distance?: number;
  min_elevation_gain?: number;
  max_elevation_gain?: number;
  bidirectional?: boolean;
  circular?: boolean;
  owner?: 'all' | 'mine';
  handle?: string;
  order_by?: 'created_at' | 'total_distance' | 'total_up' | 'name';
  order_dir?: 'asc' | 'desc';
};

export type RouteSegmentListParams = {
  page?: number;
  per_page?: number;
} & RouteSegmentFilterParams;

export type RouteSegmentMapParams = {
  min_lat?: number;
  min_lng?: number;
  max_lat?: number;
  max_lng?: number;
  zoom?: number;
} & RouteSegmentFilterParams;

export type RouteSegmentMapFeatureProperties = {
  id: number;
  name: string;
  category?: string;
  difficulty?: RouteSegmentDifficulty;
  address_string?: string;
  total_distance: number;
  total_up: number;
  bidirectional: boolean;
  circular: boolean;
};

export type RouteSegmentGeoJSONFeature = {
  type: 'Feature';
  id?: number | string;
  geometry:
    | {
        type: 'Point';
        coordinates: [number, number];
      }
    | {
        type: 'LineString';
        coordinates: [number, number][];
      };
  properties: RouteSegmentMapFeatureProperties;
};

export type RouteSegmentGeoJSON = {
  type: 'FeatureCollection';
  features: RouteSegmentGeoJSONFeature[];
};

export type MapPoint = {
  lat: number;
  lng: number;
  elevation?: number;
  total_distance?: number;
};

export type RouteSegmentDetail = {
  points: MapPoint[];
  matches: RouteSegmentMatch[];
  stats?: RouteSegmentStats;
  center: {
    lat: number;
    lng: number;
  };
  address_string?: string | null;
} & RouteSegment;

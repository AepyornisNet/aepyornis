import { inject, Injectable } from '@angular/core';
import { HttpClient, HttpParams, HttpResponse } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../core/types/api-response';
import {
  ActivityPubActor,
  ActivityPubProfileSummary,
  AdminAPDelivery,
  AdminDomainBlock,
  AdminFederatedInstance,
  AdminFederationOverview,
  AdminInboxEvent,
  AdminOAuthClient,
  AdminOverview,
  AdminSecurityStatus,
  AdminUserCreateRequest,
  AppConfig,
  AppInfo,
  FollowingEntry,
  FollowRequest,
  FullUserProfile,
  HammerheadConnectionStatus,
  MetricPreferences,
  ProfileBlock,
  ProfileChangePasswordRequest,
  ProfileUpdateRequest,
  UserProfile,
  UserSummary,
  UserUpdateRequest,
  UserWebpushSubscription,
} from '../../core/types/user';
import {
  CalendarEvent,
  ClimbRecordEntry,
  DistanceRecordEntry,
  Totals,
  Workout,
  WorkoutAttachment,
  WorkoutBreakdown,
  WorkoutDetail,
  WorkoutListParams,
  WorkoutRangeStats,
  WorkoutRecord,
  WorkoutReply,
} from '../../core/types/workout';
import { Measurement } from '../../core/types/measurement';
import { Equipment } from '../../core/types/equipment';
import {
  RouteSegment,
  RouteSegmentDetail,
  RouteSegmentDifficulty,
  RouteSegmentFilterParams,
  RouteSegmentGeoJSON,
  RouteSegmentListParams,
  RouteSegmentMapParams,
  RouteSegmentMatch,
} from '../../core/types/route-segment';
import {
  GeoJsonFeatureCollection,
  HeatmapCoordinateList,
  Statistics,
  StatisticsParams,
} from '../../core/types/statistics';
import {
  AuthSession,
  FediverseStartRequest,
  FediverseStartResponse,
  OAuthAuthorizeApproveRequest,
  OAuthAuthorizeApproveResponse,
  OAuthClientInfo,
  RegisterRequest,
  SignInRequest,
} from '../../core/types/auth';
import {
  Notification,
  UserNotificationSettings,
  UserNotificationSettingsUpdate,
} from '../types/notification';
import { Like } from '../types/like';

@Injectable({
  providedIn: 'root',
})
export class Api {
  private http = inject(HttpClient);

  private baseUrl = '/api/v2';

  // Auth endpoints
  public signIn(payload: SignInRequest): Observable<APIResponse<UserProfile>> {
    return this.http.post<APIResponse<UserProfile>>(`${this.baseUrl}/auth/signin`, payload);
  }

  public register(payload: RegisterRequest): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/auth/register`,
      payload,
    );
  }

  public signOut(): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(`${this.baseUrl}/auth/signout`, {});
  }

  public refreshToken(): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(`${this.baseUrl}/auth/refresh`, {});
  }

  public getAuthSessions(): Observable<APIResponse<AuthSession[]>> {
    return this.http.get<APIResponse<AuthSession[]>>(`${this.baseUrl}/auth/sessions`);
  }

  public revokeAuthSession(sessionId: string): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/auth/sessions/${encodeURIComponent(sessionId)}`,
    );
  }

  public startFediverseAuth(
    payload: FediverseStartRequest,
  ): Observable<APIResponse<FediverseStartResponse>> {
    return this.http.post<APIResponse<FediverseStartResponse>>(
      `${this.baseUrl}/auth/fediverse/start`,
      payload,
    );
  }

  public linkFediverseAccount(
    handleOrDomain: string,
  ): Observable<APIResponse<FediverseStartResponse>> {
    return this.http.post<APIResponse<FediverseStartResponse>>(
      `${this.baseUrl}/auth/fediverse/link`,
      { handle_or_domain: handleOrDomain, link_account: true },
    );
  }

  public unlinkIdentity(identityId: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/auth/identities/${identityId}`,
    );
  }

  public getOAuthClientInfo(clientId: string): Observable<APIResponse<OAuthClientInfo>> {
    const params = new HttpParams().set('client_id', clientId);
    return this.http.get<APIResponse<OAuthClientInfo>>(`${this.baseUrl}/oauth/client`, { params });
  }

  public approveOAuthAuthorize(
    payload: OAuthAuthorizeApproveRequest,
  ): Observable<APIResponse<OAuthAuthorizeApproveResponse>> {
    return this.http.post<APIResponse<OAuthAuthorizeApproveResponse>>(
      `${this.baseUrl}/oauth/authorize`,
      payload,
    );
  }

  public whoami(): Observable<APIResponse<UserProfile>> {
    return this.http.get<APIResponse<UserProfile>>(`${this.baseUrl}/whoami`);
  }

  public getNotifications(
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<Notification>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<Notification>>(`${this.baseUrl}/notifications`, {
      params: httpParams,
    });
  }

  public getNotificationSettings(): Observable<APIResponse<UserNotificationSettings[]>> {
    return this.http.get<APIResponse<UserNotificationSettings[]>>(
      `${this.baseUrl}/notifications/settings`,
    );
  }

  public updateNotificationSettings(
    method: string,
    payload: UserNotificationSettingsUpdate,
  ): Observable<APIResponse<UserNotificationSettings>> {
    return this.http.post<APIResponse<UserNotificationSettings>>(
      `${this.baseUrl}/notifications/${method}`,
      payload,
    );
  }

  public getWebpushSubscriptions(): Observable<APIResponse<UserWebpushSubscription[]>> {
    return this.http.get<APIResponse<UserWebpushSubscription[]>>(
      `${this.baseUrl}/notifications/webpush/subscriptions`,
    );
  }

  public subscribeWebpush(payload: {
    endpoint: string;
    keys: { auth: string; p256dh: string };
    user_agent?: string;
  }): Observable<APIResponse<UserWebpushSubscription>> {
    return this.http.post<APIResponse<UserWebpushSubscription>>(
      `${this.baseUrl}/notifications/webpush/subscribe`,
      payload,
    );
  }

  public unsubscribeWebpush(endpoint?: string): Observable<APIResponse<{ success: boolean }>> {
    return this.http.post<APIResponse<{ success: boolean }>>(
      `${this.baseUrl}/notifications/webpush/unsubscribe`,
      { endpoint: endpoint ?? '' },
    );
  }

  public markNotificationsAsRead(ids?: number[]): Observable<APIResponse<{ success: boolean }>> {
    return this.http.post<APIResponse<{ success: boolean }>>(`${this.baseUrl}/notifications/read`, {
      ids: ids ?? [],
    });
  }

  public getAppInfo(): Observable<APIResponse<AppInfo>> {
    return this.http.get<APIResponse<AppInfo>>(`${this.baseUrl}/app-info`);
  }

  // Workouts endpoints
  public getWorkouts(params?: WorkoutListParams): Observable<PaginatedAPIResponse<Workout>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.type) {
      httpParams = httpParams.set('type', params.type);
    }
    if (params?.sub_type) {
      httpParams = httpParams.set('sub_type', params.sub_type);
    }
    if (params?.active !== undefined) {
      httpParams = httpParams.set('active', params.active ? 'true' : 'false');
    }
    if (params?.since) {
      httpParams = httpParams.set('since', params.since);
    }
    if (params?.order_by) {
      httpParams = httpParams.set('order_by', params.order_by);
    }
    if (params?.order_dir) {
      httpParams = httpParams.set('order_dir', params.order_dir);
    }
    return this.http.get<PaginatedAPIResponse<Workout>>(`${this.baseUrl}/workouts`, {
      params: httpParams,
    });
  }

  public getWorkout(id: number | string): Observable<APIResponse<WorkoutDetail>> {
    return this.http.get<APIResponse<WorkoutDetail>>(`${this.baseUrl}/workouts/${id}`);
  }

  public getWorkoutBreakdown(
    id: number | string,
    params?: { count?: number; mode?: 'auto' | 'laps' | 'unit' | string },
  ): Observable<APIResponse<WorkoutBreakdown>> {
    let httpParams = new HttpParams();

    if (params?.count) {
      httpParams = httpParams.set('count', params.count.toString());
    }

    if (params?.mode) {
      httpParams = httpParams.set('mode', params.mode);
    }

    return this.http.get<APIResponse<WorkoutBreakdown>>(
      `${this.baseUrl}/workouts/${id}/breakdown`,
      { params: httpParams },
    );
  }

  public getWorkoutRangeStats(
    id: number | string,
    params?: { start_index?: number; end_index?: number },
  ): Observable<APIResponse<WorkoutRangeStats>> {
    let httpParams = new HttpParams();

    if (params?.start_index !== undefined) {
      httpParams = httpParams.set('start_index', params.start_index.toString());
    }

    if (params?.end_index !== undefined) {
      httpParams = httpParams.set('end_index', params.end_index.toString());
    }

    return this.http.get<APIResponse<WorkoutRangeStats>>(
      `${this.baseUrl}/workouts/${id}/stats-range`,
      { params: httpParams },
    );
  }

  public getRecentWorkouts(
    limit?: number,
    offset?: number,
    scope?: 'following' | 'global',
    handle?: string,
  ): Observable<APIResponse<Workout[]>> {
    let httpParams = new HttpParams();
    if (limit) {
      httpParams = httpParams.set('limit', limit.toString());
    }
    if (offset !== undefined) {
      httpParams = httpParams.set('offset', offset.toString());
    }
    if (scope) {
      httpParams = httpParams.set('scope', scope);
    }
    if (handle) {
      httpParams = httpParams.set('handle', handle);
    }
    return this.http.get<APIResponse<Workout[]>>(`${this.baseUrl}/workouts/recent`, {
      params: httpParams,
    });
  }

  public getWorkoutFilterOptions(): Observable<
    APIResponse<{ types: string[]; sub_types_by_type: Record<string, string[]> }>
  > {
    return this.http.get<
      APIResponse<{ types: string[]; sub_types_by_type: Record<string, string[]> }>
    >(`${this.baseUrl}/workouts/filter-options`);
  }

  public createWorkoutFromFile(formData: FormData): Observable<APIResponse<Workout[]>> {
    return this.http.post<APIResponse<Workout[]>>(`${this.baseUrl}/workouts`, formData);
  }

  public createWorkoutManual(workout: {
    name: string;
    date: string;
    timezone: string;
    location?: string;
    duration_hours?: number;
    duration_minutes?: number;
    duration_seconds?: number;
    distance?: number;
    repetitions?: number;
    weight?: number;
    notes?: string;
    type: string;
    visibility?: '' | 'followers' | 'public';
    custom_type?: string;
    equipment_ids?: number[];
  }): Observable<APIResponse<Workout>> {
    return this.http.post<APIResponse<Workout>>(`${this.baseUrl}/workouts`, workout);
  }

  public updateWorkout(
    id: number,
    workout: {
      name?: string;
      date?: string;
      timezone?: string;
      location?: string;
      duration_hours?: number;
      duration_minutes?: number;
      duration_seconds?: number;
      distance?: number;
      repetitions?: number;
      weight?: number;
      notes?: string;
      type?: string;
      visibility?: '' | 'followers' | 'public';
      store_original_file?: boolean;
      metric_preferences?: MetricPreferences;
      purge_disabled_data?: boolean;
      custom_type?: string;
      equipment_ids?: number[];
    },
  ): Observable<APIResponse<Workout>> {
    return this.http.put<APIResponse<Workout>>(`${this.baseUrl}/workouts/${id}`, workout);
  }

  public deleteWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(`${this.baseUrl}/workouts/${id}`);
  }

  public downloadWorkoutsZip(ids: number[]): Observable<Blob> {
    const params = ids.map((id) => `ids=${id}`).join('&');
    return this.http.get(`${this.baseUrl}/workouts/download-zip?${params}`, {
      responseType: 'blob',
    });
  }

  public addEquipmentToWorkouts(
    workoutIds: number[],
    equipmentIds: number[],
  ): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/add-equipment`,
      {
        workout_ids: workoutIds,
        equipment_ids: equipmentIds,
      },
    );
  }

  public toggleWorkoutLock(id: number): Observable<APIResponse<Workout>> {
    return this.http.post<APIResponse<Workout>>(`${this.baseUrl}/workouts/${id}/toggle-lock`, {});
  }

  public refreshWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/${id}/refresh`,
      {},
    );
  }

  public republishWorkout(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/workouts/${id}/republish`,
      {},
    );
  }

  public uploadWorkoutAttachments(
    workoutId: number,
    files: File[],
  ): Observable<APIResponse<WorkoutAttachment[]>> {
    const formData = new FormData();
    files.forEach((file) => formData.append('file', file));
    return this.http.post<APIResponse<WorkoutAttachment[]>>(
      `${this.baseUrl}/workouts/${workoutId}/attachments`,
      formData,
    );
  }

  public deleteWorkoutAttachment(
    workoutId: number,
    attachmentId: number,
  ): Observable<APIResponse<WorkoutAttachment[]>> {
    return this.http.delete<APIResponse<WorkoutAttachment[]>>(
      `${this.baseUrl}/workouts/${workoutId}/attachments/${attachmentId}`,
    );
  }

  public likeWorkout(
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> {
    return this.http.post<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>>(
      `${this.baseUrl}/workouts/${id}/like`,
      {},
    );
  }

  public unlikeWorkout(
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> {
    return this.http.delete<
      APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>
    >(`${this.baseUrl}/workouts/${id}/like`);
  }

  public getWorkoutLikes(workoutId: number | string): Observable<APIResponse<Like[]>> {
    return this.http.get<APIResponse<Like[]>>(`${this.baseUrl}/workouts/${workoutId}/likes`);
  }

  public createReply(
    workoutId: number | string,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.post<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies`,
      { content },
    );
  }

  public updateReply(
    workoutId: number | string,
    replyId: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.put<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies/${replyId}`,
      { content },
    );
  }

  public deleteReply(workoutId: number | string, replyId: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/workouts/${workoutId}/replies/${replyId}`);
  }

  public getWorkoutReplies(
    workoutId: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }

    return this.http.get<PaginatedAPIResponse<WorkoutReply>>(
      `${this.baseUrl}/workouts/${workoutId}/replies`,
      { params: httpParams },
    );
  }

  public downloadWorkout(id: number | string): Observable<HttpResponse<Blob>> {
    return this.http.get(`${this.baseUrl}/workouts/${id}/download`, {
      observe: 'response',
      responseType: 'blob',
    });
  }

  // Measurements endpoints
  public getMeasurements(params?: PaginationParams): Observable<PaginatedAPIResponse<Measurement>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<Measurement>>(`${this.baseUrl}/measurements`, {
      params: httpParams,
    });
  }

  public createOrUpdateMeasurement(measurement: {
    date: string;
    weight?: number;
    height?: number;
    steps?: number;
    ftp?: number;
    resting_heart_rate?: number;
    max_heart_rate?: number;
  }): Observable<APIResponse<Measurement>> {
    return this.http.post<APIResponse<Measurement>>(`${this.baseUrl}/measurements`, measurement);
  }

  public deleteMeasurement(date: string): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/measurements/${date}`);
  }

  // Equipment endpoints
  public getEquipment(params?: PaginationParams): Observable<PaginatedAPIResponse<Equipment>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<Equipment>>(`${this.baseUrl}/equipment`, {
      params: httpParams,
    });
  }

  public getEquipmentById(id: number): Observable<APIResponse<Equipment>> {
    return this.http.get<APIResponse<Equipment>>(`${this.baseUrl}/equipment/${id}`);
  }

  public createEquipment(equipment: Partial<Equipment>): Observable<APIResponse<Equipment>> {
    return this.http.post<APIResponse<Equipment>>(`${this.baseUrl}/equipment`, equipment);
  }

  public updateEquipment(
    id: number,
    equipment: Partial<Equipment>,
  ): Observable<APIResponse<Equipment>> {
    return this.http.put<APIResponse<Equipment>>(`${this.baseUrl}/equipment/${id}`, equipment);
  }

  public deleteEquipment(id: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/equipment/${id}`);
  }

  // Route segments endpoints
  private appendRouteSegmentFilterParams(
    httpParams: HttpParams,
    params?: RouteSegmentFilterParams,
  ): HttpParams {
    if (!params) {
      return httpParams;
    }
    if (params.q) {
      httpParams = httpParams.set('q', params.q);
    }
    if (params.category) {
      httpParams = httpParams.set('category', params.category);
    }
    if (params.difficulty) {
      httpParams = httpParams.set('difficulty', params.difficulty);
    }
    if (params.min_distance !== undefined) {
      httpParams = httpParams.set('min_distance', params.min_distance.toString());
    }
    if (params.max_distance !== undefined) {
      httpParams = httpParams.set('max_distance', params.max_distance.toString());
    }
    if (params.min_elevation_gain !== undefined) {
      httpParams = httpParams.set('min_elevation_gain', params.min_elevation_gain.toString());
    }
    if (params.max_elevation_gain !== undefined) {
      httpParams = httpParams.set('max_elevation_gain', params.max_elevation_gain.toString());
    }
    if (params.bidirectional !== undefined) {
      httpParams = httpParams.set('bidirectional', params.bidirectional.toString());
    }
    if (params.circular !== undefined) {
      httpParams = httpParams.set('circular', params.circular.toString());
    }
    if (params.owner) {
      httpParams = httpParams.set('owner', params.owner);
    }
    if (params.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }
    if (params.order_by) {
      httpParams = httpParams.set('order_by', params.order_by);
    }
    if (params.order_dir) {
      httpParams = httpParams.set('order_dir', params.order_dir);
    }
    return httpParams;
  }

  public getRouteSegments(
    params?: RouteSegmentListParams,
  ): Observable<PaginatedAPIResponse<RouteSegment>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    httpParams = this.appendRouteSegmentFilterParams(httpParams, params);
    return this.http.get<PaginatedAPIResponse<RouteSegment>>(`${this.baseUrl}/route-segments`, {
      params: httpParams,
    });
  }

  public getRouteSegmentsMap(
    params?: RouteSegmentMapParams,
  ): Observable<APIResponse<RouteSegmentGeoJSON>> {
    let httpParams = new HttpParams();
    if (params?.min_lat !== undefined) {
      httpParams = httpParams.set('min_lat', params.min_lat.toString());
    }
    if (params?.min_lng !== undefined) {
      httpParams = httpParams.set('min_lng', params.min_lng.toString());
    }
    if (params?.max_lat !== undefined) {
      httpParams = httpParams.set('max_lat', params.max_lat.toString());
    }
    if (params?.max_lng !== undefined) {
      httpParams = httpParams.set('max_lng', params.max_lng.toString());
    }
    if (params?.zoom !== undefined) {
      httpParams = httpParams.set('zoom', params.zoom.toString());
    }
    httpParams = this.appendRouteSegmentFilterParams(httpParams, params);
    return this.http.get<APIResponse<RouteSegmentGeoJSON>>(`${this.baseUrl}/route-segments/map`, {
      params: httpParams,
    });
  }

  public getRouteSegment(id: number | string): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.get<APIResponse<RouteSegmentDetail>>(`${this.baseUrl}/route-segments/${id}`);
  }

  public createRouteSegment(formData: FormData): Observable<APIResponse<RouteSegment[]>> {
    return this.http.post<APIResponse<RouteSegment[]>>(`${this.baseUrl}/route-segments`, formData);
  }

  public createRouteSegmentFromWorkout(
    workoutId: number,
    params: {
      name: string;
      start: number;
      end: number;
      category?: string;
      visibility?: 'public' | 'followers' | '' | 'private';
      description?: string;
      difficulty?: RouteSegmentDifficulty;
      notes?: string;
      bidirectional?: boolean;
      circular?: boolean;
    },
  ): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.post<APIResponse<RouteSegmentDetail>>(
      `${this.baseUrl}/workouts/${workoutId}/route-segment`,
      params,
    );
  }

  public updateRouteSegment(
    id: number,
    params: {
      name: string;
      notes?: string;
      category?: string;
      visibility?: 'public' | 'followers' | '' | 'private';
      description?: string;
      difficulty?: RouteSegmentDifficulty;
      bidirectional?: boolean;
      circular?: boolean;
    },
  ): Observable<APIResponse<RouteSegmentDetail>> {
    return this.http.put<APIResponse<RouteSegmentDetail>>(
      `${this.baseUrl}/route-segments/${id}`,
      params,
    );
  }

  public deleteRouteSegment(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}`,
    );
  }

  public refreshRouteSegment(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}/refresh`,
      {},
    );
  }

  public findRouteSegmentMatches(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/route-segments/${id}/matches`,
      {},
    );
  }

  public downloadRouteSegment(id: number | string): Observable<Blob> {
    return this.http.get(`${this.baseUrl}/route-segments/${id}/download`, {
      responseType: 'blob',
    });
  }

  public getRouteSegmentMatches(
    id: number | string,
    params?: { page?: number; per_page?: number; sort?: string },
  ): Observable<PaginatedAPIResponse<RouteSegmentMatch>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.sort) {
      httpParams = httpParams.set('sort', params.sort);
    }
    return this.http.get<PaginatedAPIResponse<RouteSegmentMatch>>(
      `${this.baseUrl}/route-segments/${id}/matches`,
      { params: httpParams },
    );
  }

  public likeRouteSegment(
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> {
    return this.http.post<APIResponse<{ liked: boolean; like_count: number }>>(
      `${this.baseUrl}/route-segments/${id}/like`,
      {},
    );
  }

  public unlikeRouteSegment(
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> {
    return this.http.delete<APIResponse<{ liked: boolean; like_count: number }>>(
      `${this.baseUrl}/route-segments/${id}/like`,
    );
  }

  public getRouteSegmentLikes(id: number | string): Observable<APIResponse<Like[]>> {
    return this.http.get<APIResponse<Like[]>>(`${this.baseUrl}/route-segments/${id}/likes`);
  }

  public getRouteSegmentPreviewUrl(id: number | string): string {
    return `${this.baseUrl}/route-segments/${id}/preview`;
  }

  public getRouteSegmentReplies(
    id: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<WorkoutReply>>(
      `${this.baseUrl}/route-segments/${id}/replies`,
      { params: httpParams },
    );
  }

  public createRouteSegmentReply(
    id: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> {
    return this.http.post<APIResponse<WorkoutReply>>(
      `${this.baseUrl}/route-segments/${id}/replies`,
      { content },
    );
  }

  public deleteRouteSegmentReply(id: number, replyId: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/route-segments/${id}/replies/${replyId}`);
  }

  // Dashboard endpoints
  public getTotals(handle?: string): Observable<APIResponse<Totals[]>> {
    let httpParams = new HttpParams();
    if (handle) {
      httpParams = httpParams.set('handle', handle);
    }

    return this.http.get<APIResponse<Totals[]>>(`${this.baseUrl}/totals`, {
      params: httpParams,
    });
  }

  public getRecords(handle?: string): Observable<APIResponse<WorkoutRecord[]>> {
    let httpParams = new HttpParams();
    if (handle) {
      httpParams = httpParams.set('handle', handle);
    }

    return this.http.get<APIResponse<WorkoutRecord[]>>(`${this.baseUrl}/records`, {
      params: httpParams,
    });
  }

  public getDistanceRecordRanking(params: {
    workout_type: string;
    label: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<DistanceRecordEntry>> {
    let httpParams = new HttpParams()
      .set('workout_type', params.workout_type)
      .set('label', params.label);

    if (params.start) {
      httpParams = httpParams.set('start', params.start);
    }

    if (params.end) {
      httpParams = httpParams.set('end', params.end);
    }

    if (params.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }

    if (params.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }

    if (params.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }

    return this.http.get<PaginatedAPIResponse<DistanceRecordEntry>>(
      `${this.baseUrl}/records/ranking`,
      { params: httpParams },
    );
  }

  public getClimbRanking(params: {
    workout_type: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<ClimbRecordEntry>> {
    let httpParams = new HttpParams().set('workout_type', params.workout_type);

    if (params.start) {
      httpParams = httpParams.set('start', params.start);
    }

    if (params.end) {
      httpParams = httpParams.set('end', params.end);
    }

    if (params.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }

    if (params.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }

    if (params.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }

    return this.http.get<PaginatedAPIResponse<ClimbRecordEntry>>(
      `${this.baseUrl}/records/climbs/ranking`,
      { params: httpParams },
    );
  }

  // Profile endpoints
  public getProfile(): Observable<APIResponse<FullUserProfile>> {
    return this.http.get<APIResponse<FullUserProfile>>(`${this.baseUrl}/profile`);
  }

  public updateProfile(profile: ProfileUpdateRequest): Observable<APIResponse<FullUserProfile>> {
    return this.http.put<APIResponse<FullUserProfile>>(`${this.baseUrl}/profile`, profile);
  }

  public uploadProfileAvatar(file: File): Observable<APIResponse<FullUserProfile>> {
    const formData = new FormData();
    formData.append('file', file);
    return this.http.post<APIResponse<FullUserProfile>>(`${this.baseUrl}/profile/avatar`, formData);
  }

  public deleteProfileAvatar(): Observable<APIResponse<FullUserProfile>> {
    return this.http.delete<APIResponse<FullUserProfile>>(`${this.baseUrl}/profile/avatar`);
  }

  public applyMetricPreferences(
    purgeDisabledData: boolean,
  ): Observable<APIResponse<{ updated_workouts: number }>> {
    return this.http.post<APIResponse<{ updated_workouts: number }>>(
      `${this.baseUrl}/profile/apply-metric-preferences`,
      { purge_disabled_data: purgeDisabledData },
    );
  }

  public changePassword(
    payload: ProfileChangePasswordRequest,
  ): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/profile/change-password`,
      payload,
    );
  }

  public resetAPIKey(): Observable<APIResponse<{ api_key: string; message: string }>> {
    return this.http.post<APIResponse<{ api_key: string; message: string }>>(
      `${this.baseUrl}/profile/reset-api-key`,
      {},
    );
  }

  public enableActivityPub(payload?: {
    enabled?: boolean;
    manually_approves_followers?: boolean;
    bio?: string;
  }): Observable<
    APIResponse<{
      activity_pub: boolean;
      manually_approves_followers?: boolean;
      bio?: string;
      message: string;
    }>
  > {
    return this.http.post<
      APIResponse<{
        activity_pub: boolean;
        manually_approves_followers?: boolean;
        bio?: string;
        message: string;
      }>
    >(`${this.baseUrl}/profile/enable-activity-pub`, payload ?? {});
  }

  public updateActivityPubSettings(payload: {
    activity_pub?: boolean;
    manually_approves_followers?: boolean;
    bio?: string;
  }): Observable<APIResponse<FullUserProfile>> {
    return this.http.put<APIResponse<FullUserProfile>>(
      `${this.baseUrl}/profile/activity-pub`,
      payload,
    );
  }

  public getFollowRequests(): Observable<APIResponse<FollowRequest[]>> {
    return this.http.get<APIResponse<FollowRequest[]>>(`${this.baseUrl}/profile/follow-requests`);
  }

  public rejectFollowRequest(id: number): Observable<APIResponse<FollowRequest>> {
    return this.http.post<APIResponse<FollowRequest>>(
      `${this.baseUrl}/profile/follow-requests/${id}/reject`,
      {},
    );
  }

  public getFollowers(
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<FollowRequest>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.q) {
      httpParams = httpParams.set('q', params.q);
    }
    return this.http.get<PaginatedAPIResponse<FollowRequest>>(`${this.baseUrl}/profile/followers`, {
      params: httpParams,
    });
  }

  public removeFollower(id: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/profile/followers/${id}`);
  }

  public getFollowing(
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<FollowingEntry>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.q) {
      httpParams = httpParams.set('q', params.q);
    }
    return this.http.get<PaginatedAPIResponse<FollowingEntry>>(
      `${this.baseUrl}/profile/following`,
      {
        params: httpParams,
      },
    );
  }

  public getBlocks(blockType?: 'block' | 'mute'): Observable<APIResponse<ProfileBlock[]>> {
    let httpParams = new HttpParams();
    if (blockType) {
      httpParams = httpParams.set('block_type', blockType);
    }
    return this.http.get<APIResponse<ProfileBlock[]>>(`${this.baseUrl}/profile/blocks`, {
      params: httpParams,
    });
  }

  public createBlock(payload: {
    profile_id?: number;
    handle?: string;
    block_type: 'block' | 'mute';
  }): Observable<APIResponse<ProfileBlock>> {
    return this.http.post<APIResponse<ProfileBlock>>(`${this.baseUrl}/profile/blocks`, payload);
  }

  public deleteBlock(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/profile/blocks/${id}`,
    );
  }

  public getUserProfileSummary(
    handle?: string,
  ): Observable<APIResponse<ActivityPubProfileSummary>> {
    let httpParams = new HttpParams();
    if (handle) {
      httpParams = httpParams.set('handle', handle);
    }

    return this.http.get<APIResponse<ActivityPubProfileSummary>>(`${this.baseUrl}/user-profile`, {
      params: httpParams,
    });
  }

  public getUserFollowers(params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> {
    let httpParams = new HttpParams();
    if (params?.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }
    if (params?.page !== undefined) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page !== undefined) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<UserSummary>>(
      `${this.baseUrl}/user-profile/followers`,
      { params: httpParams },
    );
  }

  public getUserFollowing(params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> {
    let httpParams = new HttpParams();
    if (params?.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }
    if (params?.page !== undefined) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page !== undefined) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    return this.http.get<PaginatedAPIResponse<UserSummary>>(
      `${this.baseUrl}/user-profile/following`,
      { params: httpParams },
    );
  }

  public searchProfiles(query: string): Observable<APIResponse<ActivityPubProfileSummary[]>> {
    const params = new HttpParams().set('q', query);
    return this.http.get<APIResponse<ActivityPubProfileSummary[]>>(
      `${this.baseUrl}/user-profile/search`,
      { params },
    );
  }

  public getLocalActivityPubActor(username: string): Observable<ActivityPubActor> {
    return this.http.get<ActivityPubActor>(`/ap/users/${encodeURIComponent(username)}`);
  }

  public followUserByHandle(handle: string): Observable<APIResponse<ActivityPubProfileSummary>> {
    const params = new HttpParams().set('handle', handle);
    return this.http.post<APIResponse<ActivityPubProfileSummary>>(
      `${this.baseUrl}/user-profile/follow`,
      {},
      { params },
    );
  }

  public unfollowUserByHandle(handle: string): Observable<APIResponse<ActivityPubProfileSummary>> {
    const params = new HttpParams().set('handle', handle);
    return this.http.post<APIResponse<ActivityPubProfileSummary>>(
      `${this.baseUrl}/user-profile/unfollow`,
      {},
      { params },
    );
  }

  public acceptFollowRequest(id: number): Observable<APIResponse<FollowRequest>> {
    return this.http.post<APIResponse<FollowRequest>>(
      `${this.baseUrl}/profile/follow-requests/${id}/accept`,
      {},
    );
  }

  public refreshAdminUserWorkouts(
    userId: number,
  ): Observable<APIResponse<{ message: string; count: string }>> {
    return this.http.post<APIResponse<{ message: string; count: string }>>(
      `${this.baseUrl}/admin/users/${userId}/refresh-workouts`,
      {},
    );
  }

  public refreshAdminAllWorkouts(): Observable<APIResponse<{ message: string; count: string }>> {
    return this.http.post<APIResponse<{ message: string; count: string }>>(
      `${this.baseUrl}/admin/workouts/refresh`,
      {},
    );
  }

  public getHammerheadConnection(): Observable<APIResponse<HammerheadConnectionStatus>> {
    return this.http.get<APIResponse<HammerheadConnectionStatus>>(
      `${this.baseUrl}/profile/apps/hammerhead`,
    );
  }

  public connectHammerhead(): Observable<APIResponse<{ authorize_url: string }>> {
    return this.http.post<APIResponse<{ authorize_url: string }>>(
      `${this.baseUrl}/profile/apps/hammerhead/connect`,
      {},
    );
  }

  public disconnectHammerhead(): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/profile/apps/hammerhead`,
    );
  }

  // Admin endpoints
  public getAdminOverview(): Observable<APIResponse<AdminOverview>> {
    return this.http.get<APIResponse<AdminOverview>>(`${this.baseUrl}/admin/overview`);
  }

  public getUsers(): Observable<APIResponse<UserProfile[]>> {
    return this.http.get<APIResponse<UserProfile[]>>(`${this.baseUrl}/admin/users`);
  }

  public getUser(id: number): Observable<APIResponse<UserProfile>> {
    return this.http.get<APIResponse<UserProfile>>(`${this.baseUrl}/admin/users/${id}`);
  }

  public createAdminUser(user: AdminUserCreateRequest): Observable<APIResponse<UserProfile>> {
    return this.http.post<APIResponse<UserProfile>>(`${this.baseUrl}/admin/users`, user);
  }

  public updateUser(id: number, user: UserUpdateRequest): Observable<APIResponse<UserProfile>> {
    return this.http.put<APIResponse<UserProfile>>(`${this.baseUrl}/admin/users/${id}`, user);
  }

  public deleteUser(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(`${this.baseUrl}/admin/users/${id}`);
  }

  public revokeAdminUserSessions(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/admin/users/${id}/sessions`,
    );
  }

  public getAdminOAuthClients(): Observable<APIResponse<AdminOAuthClient[]>> {
    return this.http.get<APIResponse<AdminOAuthClient[]>>(`${this.baseUrl}/admin/oauth-clients`);
  }

  public deleteAdminOAuthClient(clientId: string): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/admin/oauth-clients/${encodeURIComponent(clientId)}`,
    );
  }

  public cleanupFailedJobs(): Observable<APIResponse<{ deleted_count: number }>> {
    return this.http.delete<APIResponse<{ deleted_count: number }>>(
      `${this.baseUrl}/admin/jobs/failed`,
    );
  }

  public getAdminSecurityStatus(): Observable<APIResponse<AdminSecurityStatus>> {
    return this.http.get<APIResponse<AdminSecurityStatus>>(`${this.baseUrl}/admin/security`);
  }

  public logoutAllUsers(): Observable<APIResponse<{ revoked_sessions: number }>> {
    return this.http.post<APIResponse<{ revoked_sessions: number }>>(
      `${this.baseUrl}/admin/security/logout-all`,
      {},
    );
  }

  public updateAppConfig(config: AppConfig): Observable<APIResponse<AppInfo>> {
    return this.http.put<APIResponse<AppInfo>>(`${this.baseUrl}/admin/config`, config);
  }

  // Statistics endpoints
  public getStatistics(params?: StatisticsParams): Observable<APIResponse<Statistics>> {
    let httpParams = new HttpParams();
    if (params?.since) {
      httpParams = httpParams.set('since', params.since);
    }
    if (params?.per) {
      httpParams = httpParams.set('per', params.per);
    }
    return this.http.get<APIResponse<Statistics>>(`${this.baseUrl}/statistics`, {
      params: httpParams,
    });
  }

  public getWorkoutsCoordinates(params?: {
    cellSize?: number;
    minLat?: number;
    minLng?: number;
    maxLat?: number;
    maxLng?: number;
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<HeatmapCoordinateList>> {
    let httpParams = new HttpParams();
    if (params?.cellSize !== undefined) {
      httpParams = httpParams.set('cell_size', params.cellSize.toString());
    }
    if (params?.minLat !== undefined) {
      httpParams = httpParams.set('min_lat', params.minLat.toString());
    }
    if (params?.minLng !== undefined) {
      httpParams = httpParams.set('min_lng', params.minLng.toString());
    }
    if (params?.maxLat !== undefined) {
      httpParams = httpParams.set('max_lat', params.maxLat.toString());
    }
    if (params?.maxLng !== undefined) {
      httpParams = httpParams.set('max_lng', params.maxLng.toString());
    }
    if (params?.type) {
      httpParams = httpParams.set('type', params.type);
    }
    if (params?.sub_type) {
      httpParams = httpParams.set('sub_type', params.sub_type);
    }
    if (params?.since) {
      httpParams = httpParams.set('since', params.since);
    }
    if (params?.include_indoor !== undefined) {
      httpParams = httpParams.set('include_indoor', params.include_indoor.toString());
    }
    return this.http.get<APIResponse<HeatmapCoordinateList>>(
      `${this.baseUrl}/workouts/coordinates`,
      {
        params: httpParams,
      },
    );
  }

  public getWorkoutsCenters(params?: {
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<GeoJsonFeatureCollection>> {
    let httpParams = new HttpParams();
    if (params?.type) {
      httpParams = httpParams.set('type', params.type);
    }
    if (params?.sub_type) {
      httpParams = httpParams.set('sub_type', params.sub_type);
    }
    if (params?.since) {
      httpParams = httpParams.set('since', params.since);
    }
    if (params?.include_indoor !== undefined) {
      httpParams = httpParams.set('include_indoor', params.include_indoor.toString());
    }
    return this.http.get<APIResponse<GeoJsonFeatureCollection>>(
      `${this.baseUrl}/workouts/centers`,
      {
        params: httpParams,
      },
    );
  }

  // Calendar endpoints
  public getCalendarEvents(params?: {
    handle?: string;
    start?: string;
    end?: string;
    timeZone?: string;
  }): Observable<APIResponse<CalendarEvent[]>> {
    let httpParams = new HttpParams();
    if (params?.start) {
      httpParams = httpParams.set('start', params.start);
    }
    if (params?.end) {
      httpParams = httpParams.set('end', params.end);
    }
    if (params?.timeZone) {
      httpParams = httpParams.set('timeZone', params.timeZone);
    }
    if (params?.handle) {
      httpParams = httpParams.set('handle', params.handle);
    }
    return this.http.get<APIResponse<CalendarEvent[]>>(`${this.baseUrl}/workouts/calendar`, {
      params: httpParams,
    });
  }

  // Legal endpoints
  public getLegalNotice(lang: string): Observable<string> {
    return this.http.get(`${this.baseUrl}/legal/notice/${lang}`, { responseType: 'text' });
  }

  public getPrivacyPolicy(lang: string): Observable<string> {
    return this.http.get(`${this.baseUrl}/legal/privacy/${lang}`, { responseType: 'text' });
  }

  // Admin Federation & Job Requeue endpoints
  public requeueFailedJobs(): Observable<APIResponse<{ requeued_count: number }>> {
    return this.http.post<APIResponse<{ requeued_count: number }>>(
      `${this.baseUrl}/admin/jobs/requeue`,
      {},
    );
  }

  public rotateUserAPKey(userId: number): Observable<APIResponse<UserProfile>> {
    return this.http.post<APIResponse<UserProfile>>(
      `${this.baseUrl}/admin/users/${userId}/rotate-ap-key`,
      {},
    );
  }

  public getAdminFederationOverview(): Observable<APIResponse<AdminFederationOverview>> {
    return this.http.get<APIResponse<AdminFederationOverview>>(
      `${this.baseUrl}/admin/federation/overview`,
    );
  }

  public getAdminFederationInstances(
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<AdminFederatedInstance>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.q) {
      httpParams = httpParams.set('q', params.q);
    }
    return this.http.get<PaginatedAPIResponse<AdminFederatedInstance>>(
      `${this.baseUrl}/admin/federation/instances`,
      { params: httpParams },
    );
  }

  public getAdminDomainBlocks(): Observable<APIResponse<AdminDomainBlock[]>> {
    return this.http.get<APIResponse<AdminDomainBlock[]>>(
      `${this.baseUrl}/admin/federation/domain-blocks`,
    );
  }

  public createAdminDomainBlock(payload: {
    domain: string;
    policy: string;
    public_comment?: string;
    private_comment?: string;
  }): Observable<APIResponse<AdminDomainBlock>> {
    return this.http.post<APIResponse<AdminDomainBlock>>(
      `${this.baseUrl}/admin/federation/domain-blocks`,
      payload,
    );
  }

  public updateAdminDomainBlock(
    id: number,
    payload: { policy: string; public_comment?: string; private_comment?: string },
  ): Observable<APIResponse<AdminDomainBlock>> {
    return this.http.put<APIResponse<AdminDomainBlock>>(
      `${this.baseUrl}/admin/federation/domain-blocks/${id}`,
      payload,
    );
  }

  public deleteAdminDomainBlock(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.delete<APIResponse<{ message: string }>>(
      `${this.baseUrl}/admin/federation/domain-blocks/${id}`,
    );
  }

  public getAdminDeliveries(
    params?: PaginationParams & { status?: string; domain?: string },
  ): Observable<PaginatedAPIResponse<AdminAPDelivery>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.status) {
      httpParams = httpParams.set('status', params.status);
    }
    if (params?.domain) {
      httpParams = httpParams.set('domain', params.domain);
    }
    return this.http.get<PaginatedAPIResponse<AdminAPDelivery>>(
      `${this.baseUrl}/admin/federation/deliveries`,
      { params: httpParams },
    );
  }

  public retryAdminDelivery(id: number): Observable<APIResponse<{ message: string }>> {
    return this.http.post<APIResponse<{ message: string }>>(
      `${this.baseUrl}/admin/federation/deliveries/${id}/retry`,
      {},
    );
  }

  public retryAllFailedAdminDeliveries(): Observable<APIResponse<{ requeued_count: number }>> {
    return this.http.post<APIResponse<{ requeued_count: number }>>(
      `${this.baseUrl}/admin/federation/deliveries/retry-failed`,
      {},
    );
  }

  public purgeDeadLetterAdminDeliveries(): Observable<APIResponse<{ deleted_count: number }>> {
    return this.http.delete<APIResponse<{ deleted_count: number }>>(
      `${this.baseUrl}/admin/federation/deliveries/dead-letter`,
    );
  }

  public getAdminInboxEvents(
    params?: PaginationParams & { status?: string; domain?: string },
  ): Observable<PaginatedAPIResponse<AdminInboxEvent>> {
    let httpParams = new HttpParams();
    if (params?.page) {
      httpParams = httpParams.set('page', params.page.toString());
    }
    if (params?.per_page) {
      httpParams = httpParams.set('per_page', params.per_page.toString());
    }
    if (params?.status) {
      httpParams = httpParams.set('status', params.status);
    }
    if (params?.domain) {
      httpParams = httpParams.set('domain', params.domain);
    }
    return this.http.get<PaginatedAPIResponse<AdminInboxEvent>>(
      `${this.baseUrl}/admin/federation/inbox-events`,
      { params: httpParams },
    );
  }
}

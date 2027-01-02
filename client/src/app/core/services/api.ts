import { inject, Service } from '@angular/core';
import { HttpResponse } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../types/api-response';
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
  ProfileBlock,
  ProfileChangePasswordRequest,
  ProfileUpdateRequest,
  UserProfile,
  UserSummary,
  UserUpdateRequest,
  UserWebpushSubscription,
} from '../types/user';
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
} from '../types/workout';
import { Measurement } from '../types/measurement';
import { Equipment } from '../types/equipment';
import {
  RouteSegment,
  RouteSegmentDetail,
  RouteSegmentDifficulty,
  RouteSegmentGeoJSON,
  RouteSegmentListParams,
  RouteSegmentMapParams,
  RouteSegmentMatch,
} from '../types/route-segment';
import {
  GeoJsonFeatureCollection,
  HeatmapCoordinateList,
  HeatmapTrack,
  Statistics,
  StatisticsInsights,
  StatisticsParams,
} from '../types/statistics';
import {
  AuthSession,
  FediverseStartRequest,
  FediverseStartResponse,
  OAuthAuthorizeApproveRequest,
  OAuthAuthorizeApproveResponse,
  OAuthClientInfo,
  RegisterRequest,
  SignInRequest,
} from '../types/auth';
import {
  Notification,
  UserNotificationSettings,
  UserNotificationSettingsUpdate,
} from '../types/notification';
import { Like } from '../types/like';
import {
  AdminApi,
  AuthApi,
  EquipmentApi,
  MeasurementPayload,
  MeasurementsApi,
  NotificationsApi,
  ProfileApi,
  RouteSegmentsApi,
  StatisticsApi,
  ToursApi,
  WorkoutManualCreatePayload,
  WorkoutsApi,
  WorkoutUpdatePayload,
} from './api/index';

export * from './api/index';

/**
 * Facade over domain-specific API services (`core/services/api/*`).
 * Prefer injecting the focused domain API (e.g. `WorkoutsApi`, `EquipmentApi`, `ProfileApi`)
 * in new or refactored code.
 */
@Service()
export class Api {
  public readonly auth = inject(AuthApi);
  public readonly notifications = inject(NotificationsApi);
  public readonly workouts = inject(WorkoutsApi);
  public readonly measurements = inject(MeasurementsApi);
  public readonly equipment = inject(EquipmentApi);
  public readonly routeSegments = inject(RouteSegmentsApi);
  public readonly profile = inject(ProfileApi);
  public readonly statistics = inject(StatisticsApi);
  public readonly tours = inject(ToursApi);
  public readonly admin = inject(AdminApi);

  // Auth & Legal
  public signIn = (payload: SignInRequest): Observable<APIResponse<UserProfile>> =>
    this.auth.signIn(payload);
  public register = (payload: RegisterRequest): Observable<APIResponse<{ message: string }>> =>
    this.auth.register(payload);
  public signOut = (): Observable<APIResponse<{ message: string }>> => this.auth.signOut();
  public refreshToken = (): Observable<APIResponse<{ message: string }>> =>
    this.auth.refreshToken();
  public getAuthSessions = (): Observable<APIResponse<AuthSession[]>> =>
    this.auth.getAuthSessions();
  public revokeAuthSession = (sessionId: string): Observable<APIResponse<{ message: string }>> =>
    this.auth.revokeAuthSession(sessionId);
  public startFediverseAuth = (
    payload: FediverseStartRequest,
  ): Observable<APIResponse<FediverseStartResponse>> => this.auth.startFediverseAuth(payload);
  public linkFediverseAccount = (
    handleOrDomain: string,
  ): Observable<APIResponse<FediverseStartResponse>> =>
    this.auth.linkFediverseAccount(handleOrDomain);
  public unlinkIdentity = (identityId: number): Observable<APIResponse<{ message: string }>> =>
    this.auth.unlinkIdentity(identityId);
  public getOAuthClientInfo = (clientId: string): Observable<APIResponse<OAuthClientInfo>> =>
    this.auth.getOAuthClientInfo(clientId);
  public approveOAuthAuthorize = (
    payload: OAuthAuthorizeApproveRequest,
  ): Observable<APIResponse<OAuthAuthorizeApproveResponse>> =>
    this.auth.approveOAuthAuthorize(payload);
  public whoami = (): Observable<APIResponse<UserProfile>> => this.auth.whoami();
  public getAppInfo = (): Observable<APIResponse<AppInfo>> => this.auth.getAppInfo();
  public getLegalNotice = (lang: string): Observable<string> => this.auth.getLegalNotice(lang);
  public getPrivacyPolicy = (lang: string): Observable<string> => this.auth.getPrivacyPolicy(lang);

  // Notifications
  public getNotifications = (
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<Notification>> => this.notifications.getNotifications(params);
  public getNotificationSettings = (): Observable<APIResponse<UserNotificationSettings[]>> =>
    this.notifications.getNotificationSettings();
  public updateNotificationSettings = (
    method: string,
    payload: UserNotificationSettingsUpdate,
  ): Observable<APIResponse<UserNotificationSettings>> =>
    this.notifications.updateNotificationSettings(method, payload);
  public getWebpushSubscriptions = (): Observable<APIResponse<UserWebpushSubscription[]>> =>
    this.notifications.getWebpushSubscriptions();
  public subscribeWebpush = (payload: {
    endpoint: string;
    keys: { auth: string; p256dh: string };
    user_agent?: string;
  }): Observable<APIResponse<UserWebpushSubscription>> =>
    this.notifications.subscribeWebpush(payload);
  public unsubscribeWebpush = (endpoint?: string): Observable<APIResponse<{ success: boolean }>> =>
    this.notifications.unsubscribeWebpush(endpoint);
  public markNotificationsAsRead = (
    ids?: number[],
  ): Observable<APIResponse<{ success: boolean }>> =>
    this.notifications.markNotificationsAsRead(ids);

  // Workouts
  public getWorkouts = (params?: WorkoutListParams): Observable<PaginatedAPIResponse<Workout>> =>
    this.workouts.getWorkouts(params);
  public getWorkout = (id: number | string): Observable<APIResponse<WorkoutDetail>> =>
    this.workouts.getWorkout(id);
  public getWorkoutBreakdown = (
    id: number | string,
    params?: { count?: number; mode?: 'auto' | 'laps' | 'unit' | string },
  ): Observable<APIResponse<WorkoutBreakdown>> => this.workouts.getWorkoutBreakdown(id, params);
  public getWorkoutRangeStats = (
    id: number | string,
    params?: { start_index?: number; end_index?: number },
  ): Observable<APIResponse<WorkoutRangeStats>> => this.workouts.getWorkoutRangeStats(id, params);
  public getRecentWorkouts = (
    limit?: number,
    offset?: number,
    scope?: 'following' | 'global',
    handle?: string,
  ): Observable<APIResponse<Workout[]>> =>
    this.workouts.getRecentWorkouts(limit, offset, scope, handle);
  public getWorkoutFilterOptions = (): Observable<
    APIResponse<{ types: string[]; sub_types_by_type: Record<string, string[]> }>
  > => this.workouts.getWorkoutFilterOptions();
  public createWorkoutFromFile = (formData: FormData): Observable<APIResponse<Workout[]>> =>
    this.workouts.createWorkoutFromFile(formData);
  public createWorkoutManual = (
    workout: WorkoutManualCreatePayload,
  ): Observable<APIResponse<Workout>> => this.workouts.createWorkoutManual(workout);
  public updateWorkout = (
    id: number,
    workout: WorkoutUpdatePayload,
  ): Observable<APIResponse<Workout>> => this.workouts.updateWorkout(id, workout);
  public deleteWorkout = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.workouts.deleteWorkout(id);
  public downloadWorkoutsZip = (ids: number[]): Observable<Blob> =>
    this.workouts.downloadWorkoutsZip(ids);
  public addEquipmentToWorkouts = (
    workoutIds: number[],
    equipmentIds: number[],
  ): Observable<APIResponse<{ message: string }>> =>
    this.workouts.addEquipmentToWorkouts(workoutIds, equipmentIds);
  public toggleWorkoutLock = (id: number): Observable<APIResponse<Workout>> =>
    this.workouts.toggleWorkoutLock(id);
  public refreshWorkout = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.workouts.refreshWorkout(id);
  public republishWorkout = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.workouts.republishWorkout(id);
  public uploadWorkoutAttachments = (
    workoutId: number,
    files: File[],
  ): Observable<APIResponse<WorkoutAttachment[]>> =>
    this.workouts.uploadWorkoutAttachments(workoutId, files);
  public deleteWorkoutAttachment = (
    workoutId: number,
    attachmentId: number,
  ): Observable<APIResponse<WorkoutAttachment[]>> =>
    this.workouts.deleteWorkoutAttachment(workoutId, attachmentId);
  public likeWorkout = (
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> =>
    this.workouts.likeWorkout(id);
  public unlikeWorkout = (
    id: number,
  ): Observable<APIResponse<{ workout_id: number; likes_count: number; liked: boolean }>> =>
    this.workouts.unlikeWorkout(id);
  public getWorkoutLikes = (workoutId: number | string): Observable<APIResponse<Like[]>> =>
    this.workouts.getWorkoutLikes(workoutId);
  public createReply = (
    workoutId: number | string,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> => this.workouts.createReply(workoutId, content);
  public updateReply = (
    workoutId: number | string,
    replyId: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> =>
    this.workouts.updateReply(workoutId, replyId, content);
  public deleteReply = (workoutId: number | string, replyId: number): Observable<void> =>
    this.workouts.deleteReply(workoutId, replyId);
  public getWorkoutReplies = (
    workoutId: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> =>
    this.workouts.getWorkoutReplies(workoutId, params);
  public downloadWorkout = (id: number | string): Observable<HttpResponse<Blob>> =>
    this.workouts.downloadWorkout(id);
  public getCalendarEvents = (params?: {
    handle?: string;
    start?: string;
    end?: string;
    timeZone?: string;
  }): Observable<APIResponse<CalendarEvent[]>> => this.workouts.getCalendarEvents(params);

  // Measurements
  public getMeasurements = (
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<Measurement>> => this.measurements.getMeasurements(params);
  public createOrUpdateMeasurement = (
    measurement: MeasurementPayload,
  ): Observable<APIResponse<Measurement>> =>
    this.measurements.createOrUpdateMeasurement(measurement);
  public deleteMeasurement = (date: string): Observable<void> =>
    this.measurements.deleteMeasurement(date);

  // Equipment
  public getEquipment = (params?: PaginationParams): Observable<PaginatedAPIResponse<Equipment>> =>
    this.equipment.getEquipment(params);
  public getEquipmentById = (id: number): Observable<APIResponse<Equipment>> =>
    this.equipment.getEquipmentById(id);
  public createEquipment = (equipment: Partial<Equipment>): Observable<APIResponse<Equipment>> =>
    this.equipment.createEquipment(equipment);
  public updateEquipment = (
    id: number,
    equipment: Partial<Equipment>,
  ): Observable<APIResponse<Equipment>> => this.equipment.updateEquipment(id, equipment);
  public deleteEquipment = (id: number): Observable<void> => this.equipment.deleteEquipment(id);

  // Route segments
  public getRouteSegments = (
    params?: RouteSegmentListParams,
  ): Observable<PaginatedAPIResponse<RouteSegment>> => this.routeSegments.getRouteSegments(params);
  public getRouteSegmentsMap = (
    params?: RouteSegmentMapParams,
  ): Observable<APIResponse<RouteSegmentGeoJSON>> => this.routeSegments.getRouteSegmentsMap(params);
  public getRouteSegment = (id: number | string): Observable<APIResponse<RouteSegmentDetail>> =>
    this.routeSegments.getRouteSegment(id);
  public createRouteSegment = (formData: FormData): Observable<APIResponse<RouteSegment[]>> =>
    this.routeSegments.createRouteSegment(formData);
  public createRouteSegmentFromWorkout = (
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
  ): Observable<APIResponse<RouteSegmentDetail>> =>
    this.routeSegments.createRouteSegmentFromWorkout(workoutId, params);
  public updateRouteSegment = (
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
  ): Observable<APIResponse<RouteSegmentDetail>> =>
    this.routeSegments.updateRouteSegment(id, params);
  public deleteRouteSegment = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.routeSegments.deleteRouteSegment(id);
  public refreshRouteSegment = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.routeSegments.refreshRouteSegment(id);
  public findRouteSegmentMatches = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.routeSegments.findRouteSegmentMatches(id);
  public downloadRouteSegment = (id: number | string): Observable<Blob> =>
    this.routeSegments.downloadRouteSegment(id);
  public getRouteSegmentMatches = (
    id: number | string,
    params?: { page?: number; per_page?: number; sort?: string },
  ): Observable<PaginatedAPIResponse<RouteSegmentMatch>> =>
    this.routeSegments.getRouteSegmentMatches(id, params);
  public likeRouteSegment = (
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> =>
    this.routeSegments.likeRouteSegment(id);
  public unlikeRouteSegment = (
    id: number,
  ): Observable<APIResponse<{ liked: boolean; like_count: number }>> =>
    this.routeSegments.unlikeRouteSegment(id);
  public getRouteSegmentLikes = (id: number | string): Observable<APIResponse<Like[]>> =>
    this.routeSegments.getRouteSegmentLikes(id);
  public getRouteSegmentPreviewUrl = (id: number | string): string =>
    this.routeSegments.getRouteSegmentPreviewUrl(id);
  public getRouteSegmentReplies = (
    id: number | string,
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<WorkoutReply>> =>
    this.routeSegments.getRouteSegmentReplies(id, params);
  public createRouteSegmentReply = (
    id: number,
    content: string,
  ): Observable<APIResponse<WorkoutReply>> =>
    this.routeSegments.createRouteSegmentReply(id, content);
  public deleteRouteSegmentReply = (id: number, replyId: number): Observable<void> =>
    this.routeSegments.deleteRouteSegmentReply(id, replyId);

  // Dashboard & Statistics
  public getTotals = (handle?: string): Observable<APIResponse<Totals[]>> =>
    this.statistics.getTotals(handle);
  public getRecords = (handle?: string): Observable<APIResponse<WorkoutRecord[]>> =>
    this.statistics.getRecords(handle);
  public getDistanceRecordRanking = (params: {
    workout_type: string;
    label: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<DistanceRecordEntry>> =>
    this.statistics.getDistanceRecordRanking(params);
  public getClimbRanking = (params: {
    workout_type: string;
    handle?: string;
    start?: string;
    end?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<ClimbRecordEntry>> => this.statistics.getClimbRanking(params);
  public getStatistics = (params?: StatisticsParams): Observable<APIResponse<Statistics>> =>
    this.statistics.getStatistics(params);
  public getStatisticsInsights = (params?: {
    since?: string;
    workout_type?: string;
  }): Observable<APIResponse<StatisticsInsights>> => this.statistics.getStatisticsInsights(params);
  public getWorkoutsCoordinates = (params?: {
    cellSize?: number;
    minLat?: number;
    minLng?: number;
    maxLat?: number;
    maxLng?: number;
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<HeatmapCoordinateList>> =>
    this.statistics.getWorkoutsCoordinates(params);
  public getWorkoutsCenters = (params?: {
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<GeoJsonFeatureCollection>> =>
    this.statistics.getWorkoutsCenters(params);
  public getWorkoutTracks = (params?: {
    type?: string;
    sub_type?: string;
    since?: string;
    include_indoor?: boolean;
  }): Observable<APIResponse<HeatmapTrack[]>> => this.statistics.getWorkoutTracks(params);

  // Profile
  public getProfile = (): Observable<APIResponse<FullUserProfile>> => this.profile.getProfile();
  public updateProfile = (
    profile: ProfileUpdateRequest,
  ): Observable<APIResponse<FullUserProfile>> => this.profile.updateProfile(profile);
  public uploadProfileAvatar = (file: File): Observable<APIResponse<FullUserProfile>> =>
    this.profile.uploadProfileAvatar(file);
  public deleteProfileAvatar = (): Observable<APIResponse<FullUserProfile>> =>
    this.profile.deleteProfileAvatar();
  public applyMetricPreferences = (
    purgeDisabledData: boolean,
  ): Observable<APIResponse<{ updated_workouts: number }>> =>
    this.profile.applyMetricPreferences(purgeDisabledData);
  public changePassword = (
    payload: ProfileChangePasswordRequest,
  ): Observable<APIResponse<{ message: string }>> => this.profile.changePassword(payload);
  public resetAPIKey = (): Observable<APIResponse<{ api_key: string; message: string }>> =>
    this.profile.resetAPIKey();
  public enableActivityPub = (payload?: {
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
  > => this.profile.enableActivityPub(payload);
  public updateActivityPubSettings = (payload: {
    activity_pub?: boolean;
    manually_approves_followers?: boolean;
    bio?: string;
  }): Observable<APIResponse<FullUserProfile>> => this.profile.updateActivityPubSettings(payload);
  public getFollowRequests = (): Observable<APIResponse<FollowRequest[]>> =>
    this.profile.getFollowRequests();
  public acceptFollowRequest = (id: number): Observable<APIResponse<FollowRequest>> =>
    this.profile.acceptFollowRequest(id);
  public rejectFollowRequest = (id: number): Observable<APIResponse<FollowRequest>> =>
    this.profile.rejectFollowRequest(id);
  public getFollowers = (
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<FollowRequest>> => this.profile.getFollowers(params);
  public removeFollower = (id: number): Observable<void> => this.profile.removeFollower(id);
  public getFollowing = (
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<FollowingEntry>> => this.profile.getFollowing(params);
  public getBlocks = (blockType?: 'block' | 'mute'): Observable<APIResponse<ProfileBlock[]>> =>
    this.profile.getBlocks(blockType);
  public createBlock = (payload: {
    profile_id?: number;
    handle?: string;
    block_type: 'block' | 'mute';
  }): Observable<APIResponse<ProfileBlock>> => this.profile.createBlock(payload);
  public deleteBlock = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.profile.deleteBlock(id);
  public getUserProfileSummary = (
    handle?: string,
  ): Observable<APIResponse<ActivityPubProfileSummary>> =>
    this.profile.getUserProfileSummary(handle);
  public getUserFollowers = (params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> => this.profile.getUserFollowers(params);
  public getUserFollowing = (params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> => this.profile.getUserFollowing(params);
  public searchProfiles = (query: string): Observable<APIResponse<ActivityPubProfileSummary[]>> =>
    this.profile.searchProfiles(query);
  public getLocalActivityPubActor = (username: string): Observable<ActivityPubActor> =>
    this.profile.getLocalActivityPubActor(username);
  public followUserByHandle = (
    handle: string,
  ): Observable<APIResponse<ActivityPubProfileSummary>> => this.profile.followUserByHandle(handle);
  public unfollowUserByHandle = (
    handle: string,
  ): Observable<APIResponse<ActivityPubProfileSummary>> =>
    this.profile.unfollowUserByHandle(handle);
  public getHammerheadConnection = (): Observable<APIResponse<HammerheadConnectionStatus>> =>
    this.profile.getHammerheadConnection();
  public connectHammerhead = (): Observable<APIResponse<{ authorize_url: string }>> =>
    this.profile.connectHammerhead();
  public disconnectHammerhead = (): Observable<APIResponse<{ message: string }>> =>
    this.profile.disconnectHammerhead();

  // Admin
  public getAdminOverview = (): Observable<APIResponse<AdminOverview>> =>
    this.admin.getAdminOverview();
  public getUsers = (): Observable<APIResponse<UserProfile[]>> => this.admin.getUsers();
  public getUser = (id: number): Observable<APIResponse<UserProfile>> => this.admin.getUser(id);
  public createAdminUser = (user: AdminUserCreateRequest): Observable<APIResponse<UserProfile>> =>
    this.admin.createAdminUser(user);
  public updateUser = (id: number, user: UserUpdateRequest): Observable<APIResponse<UserProfile>> =>
    this.admin.updateUser(id, user);
  public deleteUser = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.admin.deleteUser(id);
  public revokeAdminUserSessions = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.admin.revokeAdminUserSessions(id);
  public refreshAdminUserWorkouts = (
    userId: number,
  ): Observable<APIResponse<{ message: string; count: string }>> =>
    this.admin.refreshAdminUserWorkouts(userId);
  public refreshAdminAllWorkouts = (): Observable<
    APIResponse<{ message: string; count: string }>
  > => this.admin.refreshAdminAllWorkouts();
  public rotateUserAPKey = (userId: number): Observable<APIResponse<UserProfile>> =>
    this.admin.rotateUserAPKey(userId);
  public getAdminOAuthClients = (): Observable<APIResponse<AdminOAuthClient[]>> =>
    this.admin.getAdminOAuthClients();
  public deleteAdminOAuthClient = (
    clientId: string,
  ): Observable<APIResponse<{ message: string }>> => this.admin.deleteAdminOAuthClient(clientId);
  public cleanupFailedJobs = (): Observable<APIResponse<{ deleted_count: number }>> =>
    this.admin.cleanupFailedJobs();
  public requeueFailedJobs = (): Observable<APIResponse<{ requeued_count: number }>> =>
    this.admin.requeueFailedJobs();
  public getAdminSecurityStatus = (): Observable<APIResponse<AdminSecurityStatus>> =>
    this.admin.getAdminSecurityStatus();
  public logoutAllUsers = (): Observable<APIResponse<{ revoked_sessions: number }>> =>
    this.admin.logoutAllUsers();
  public updateAppConfig = (config: AppConfig): Observable<APIResponse<AppInfo>> =>
    this.admin.updateAppConfig(config);
  public getAdminFederationOverview = (): Observable<APIResponse<AdminFederationOverview>> =>
    this.admin.getAdminFederationOverview();
  public getAdminFederationInstances = (
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<AdminFederatedInstance>> =>
    this.admin.getAdminFederationInstances(params);
  public getAdminDomainBlocks = (): Observable<APIResponse<AdminDomainBlock[]>> =>
    this.admin.getAdminDomainBlocks();
  public createAdminDomainBlock = (payload: {
    domain: string;
    policy: string;
    public_comment?: string;
    private_comment?: string;
  }): Observable<APIResponse<AdminDomainBlock>> => this.admin.createAdminDomainBlock(payload);
  public updateAdminDomainBlock = (
    id: number,
    payload: { policy: string; public_comment?: string; private_comment?: string },
  ): Observable<APIResponse<AdminDomainBlock>> => this.admin.updateAdminDomainBlock(id, payload);
  public deleteAdminDomainBlock = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.admin.deleteAdminDomainBlock(id);
  public getAdminDeliveries = (
    params?: PaginationParams & { status?: string; domain?: string },
  ): Observable<PaginatedAPIResponse<AdminAPDelivery>> => this.admin.getAdminDeliveries(params);
  public retryAdminDelivery = (id: number): Observable<APIResponse<{ message: string }>> =>
    this.admin.retryAdminDelivery(id);
  public retryAllFailedAdminDeliveries = (): Observable<APIResponse<{ requeued_count: number }>> =>
    this.admin.retryAllFailedAdminDeliveries();
  public purgeDeadLetterAdminDeliveries = (): Observable<APIResponse<{ deleted_count: number }>> =>
    this.admin.purgeDeadLetterAdminDeliveries();
  public getAdminInboxEvents = (
    params?: PaginationParams & { status?: string; domain?: string },
  ): Observable<PaginatedAPIResponse<AdminInboxEvent>> => this.admin.getAdminInboxEvents(params);
}

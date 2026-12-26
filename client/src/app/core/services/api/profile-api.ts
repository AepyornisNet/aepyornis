import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import {
  ActivityPubActor,
  ActivityPubProfileSummary,
  FollowingEntry,
  FollowRequest,
  FullUserProfile,
  HammerheadConnectionStatus,
  ProfileBlock,
  ProfileChangePasswordRequest,
  ProfileUpdateRequest,
  UserSummary,
} from '../../types/user';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class ProfileApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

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

  public acceptFollowRequest(id: number): Observable<APIResponse<FollowRequest>> {
    return this.http.post<APIResponse<FollowRequest>>(
      `${this.baseUrl}/profile/follow-requests/${id}/accept`,
      {},
    );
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
    return this.http.get<PaginatedAPIResponse<FollowRequest>>(`${this.baseUrl}/profile/followers`, {
      params: buildHttpParams({ page: params?.page, per_page: params?.per_page, q: params?.q }),
    });
  }

  public removeFollower(id: number): Observable<void> {
    return this.http.delete<void>(`${this.baseUrl}/profile/followers/${id}`);
  }

  public getFollowing(
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<FollowingEntry>> {
    return this.http.get<PaginatedAPIResponse<FollowingEntry>>(
      `${this.baseUrl}/profile/following`,
      {
        params: buildHttpParams({ page: params?.page, per_page: params?.per_page, q: params?.q }),
      },
    );
  }

  public getBlocks(blockType?: 'block' | 'mute'): Observable<APIResponse<ProfileBlock[]>> {
    return this.http.get<APIResponse<ProfileBlock[]>>(`${this.baseUrl}/profile/blocks`, {
      params: buildHttpParams({ block_type: blockType }),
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
    return this.http.get<APIResponse<ActivityPubProfileSummary>>(`${this.baseUrl}/user-profile`, {
      params: buildHttpParams({ handle }),
    });
  }

  public getUserFollowers(params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> {
    return this.http.get<PaginatedAPIResponse<UserSummary>>(
      `${this.baseUrl}/user-profile/followers`,
      {
        params: buildHttpParams({
          handle: params?.handle,
          page: params?.page,
          per_page: params?.per_page,
        }),
      },
    );
  }

  public getUserFollowing(params?: {
    handle?: string;
    page?: number;
    per_page?: number;
  }): Observable<PaginatedAPIResponse<UserSummary>> {
    return this.http.get<PaginatedAPIResponse<UserSummary>>(
      `${this.baseUrl}/user-profile/following`,
      {
        params: buildHttpParams({
          handle: params?.handle,
          page: params?.page,
          per_page: params?.per_page,
        }),
      },
    );
  }

  public searchProfiles(query: string): Observable<APIResponse<ActivityPubProfileSummary[]>> {
    return this.http.get<APIResponse<ActivityPubProfileSummary[]>>(
      `${this.baseUrl}/user-profile/search`,
      {
        params: buildHttpParams({ q: query }, { includeEmptyString: true }),
      },
    );
  }

  public getLocalActivityPubActor(username: string): Observable<ActivityPubActor> {
    return this.http.get<ActivityPubActor>(`/ap/users/${encodeURIComponent(username)}`);
  }

  public followUserByHandle(handle: string): Observable<APIResponse<ActivityPubProfileSummary>> {
    return this.http.post<APIResponse<ActivityPubProfileSummary>>(
      `${this.baseUrl}/user-profile/follow`,
      {},
      { params: buildHttpParams({ handle }) },
    );
  }

  public unfollowUserByHandle(handle: string): Observable<APIResponse<ActivityPubProfileSummary>> {
    return this.http.post<APIResponse<ActivityPubProfileSummary>>(
      `${this.baseUrl}/user-profile/unfollow`,
      {},
      { params: buildHttpParams({ handle }) },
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
}

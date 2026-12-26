import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import {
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
  UserProfile,
  UserUpdateRequest,
} from '../../types/user';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class AdminApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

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

  public rotateUserAPKey(userId: number): Observable<APIResponse<UserProfile>> {
    return this.http.post<APIResponse<UserProfile>>(
      `${this.baseUrl}/admin/users/${userId}/rotate-ap-key`,
      {},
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

  public requeueFailedJobs(): Observable<APIResponse<{ requeued_count: number }>> {
    return this.http.post<APIResponse<{ requeued_count: number }>>(
      `${this.baseUrl}/admin/jobs/requeue`,
      {},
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

  public getAdminFederationOverview(): Observable<APIResponse<AdminFederationOverview>> {
    return this.http.get<APIResponse<AdminFederationOverview>>(
      `${this.baseUrl}/admin/federation/overview`,
    );
  }

  public getAdminFederationInstances(
    params?: PaginationParams & { q?: string },
  ): Observable<PaginatedAPIResponse<AdminFederatedInstance>> {
    return this.http.get<PaginatedAPIResponse<AdminFederatedInstance>>(
      `${this.baseUrl}/admin/federation/instances`,
      {
        params: buildHttpParams({ page: params?.page, per_page: params?.per_page, q: params?.q }),
      },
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
    return this.http.get<PaginatedAPIResponse<AdminAPDelivery>>(
      `${this.baseUrl}/admin/federation/deliveries`,
      {
        params: buildHttpParams({
          page: params?.page,
          per_page: params?.per_page,
          status: params?.status,
          domain: params?.domain,
        }),
      },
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
    return this.http.get<PaginatedAPIResponse<AdminInboxEvent>>(
      `${this.baseUrl}/admin/federation/inbox-events`,
      {
        params: buildHttpParams({
          page: params?.page,
          per_page: params?.per_page,
          status: params?.status,
          domain: params?.domain,
        }),
      },
    );
  }
}

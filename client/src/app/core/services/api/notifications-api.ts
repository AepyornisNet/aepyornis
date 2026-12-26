import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse, PaginatedAPIResponse, PaginationParams } from '../../types/api-response';
import {
  Notification,
  UserNotificationSettings,
  UserNotificationSettingsUpdate,
} from '../../types/notification';
import { UserWebpushSubscription } from '../../types/user';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class NotificationsApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

  public getNotifications(
    params?: PaginationParams,
  ): Observable<PaginatedAPIResponse<Notification>> {
    return this.http.get<PaginatedAPIResponse<Notification>>(`${this.baseUrl}/notifications`, {
      params: buildHttpParams({ page: params?.page, per_page: params?.per_page }),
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
}

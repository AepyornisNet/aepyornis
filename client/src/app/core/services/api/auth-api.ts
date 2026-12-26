import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable } from 'rxjs';
import { APIResponse } from '../../types/api-response';
import {
  AuthSession,
  FediverseStartRequest,
  FediverseStartResponse,
  OAuthAuthorizeApproveRequest,
  OAuthAuthorizeApproveResponse,
  OAuthClientInfo,
  RegisterRequest,
  SignInRequest,
} from '../../types/auth';
import { AppInfo, UserProfile } from '../../types/user';
import { API_BASE_URL, buildHttpParams } from './api-http';

@Injectable({
  providedIn: 'root',
})
export class AuthApi {
  private readonly http = inject(HttpClient);
  private readonly baseUrl = API_BASE_URL;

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
    return this.http.get<APIResponse<OAuthClientInfo>>(`${this.baseUrl}/oauth/client`, {
      params: buildHttpParams({ client_id: clientId }),
    });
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

  public getAppInfo(): Observable<APIResponse<AppInfo>> {
    return this.http.get<APIResponse<AppInfo>>(`${this.baseUrl}/app-info`);
  }

  public getLegalNotice(lang: string): Observable<string> {
    return this.http.get(`${this.baseUrl}/legal/notice/${lang}`, { responseType: 'text' });
  }

  public getPrivacyPolicy(lang: string): Observable<string> {
    return this.http.get(`${this.baseUrl}/legal/privacy/${lang}`, { responseType: 'text' });
  }
}

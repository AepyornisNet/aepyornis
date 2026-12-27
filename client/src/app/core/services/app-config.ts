import { inject, Injectable, signal } from '@angular/core';
import { Api } from './api';
import { AppInfo, NotificationProvider } from '../../core/types/user';
import { PwaUpdateService } from './pwa-update';
import { catchError, map, Observable, of, tap } from 'rxjs';

@Injectable({
  providedIn: 'root',
})
export class AppConfig {
  private api = inject(Api);
  private pwaUpdate = inject(PwaUpdateService);

  private readonly appInfo = signal<AppInfo | null>(null);
  private readonly loading = signal<boolean>(false);

  public getAppInfo(): ReturnType<typeof this.appInfo.asReadonly> {
    return this.appInfo.asReadonly();
  }

  public isLoading(): boolean {
    return this.loading();
  }

  public loadAppInfo(): Observable<AppInfo | null> {
    this.loading.set(true);
    return this.api.getAppInfo().pipe(
      catchError(() => {
        console.error('Failed to load app info');
        return of(null);
      }),
      tap((response) => {
        this.loading.set(false);
        if (response && response.results) {
          this.appInfo.set(response.results);
          this.pwaUpdate.onServerVersion(response.results.version_sha);
        }
      }),
      map((response) => (response ? response.results : null)),
    );
  }

  public isRegistrationDisabled(): boolean {
    return this.appInfo()?.registration_disabled ?? false;
  }

  public isSocialsDisabled(): boolean {
    return this.appInfo()?.socials_disabled ?? false;
  }

  public isAutoImportEnabled(): boolean {
    return this.appInfo()?.auto_import_enabled ?? false;
  }

  public isActivityPubAvailable(): boolean {
    return this.appInfo()?.activity_pub_active ?? false;
  }

  public isFediverseLoginEnabled(): boolean {
    return this.appInfo()?.fediverse_login_enabled ?? false;
  }

  public isAutoActivateUsers(): boolean {
    return this.appInfo()?.auto_activate_users ?? false;
  }

  public getInstanceName(): string {
    return this.appInfo()?.instance_name ?? '';
  }

  public getInstanceDescription(): string {
    return this.appInfo()?.instance_description ?? '';
  }

  public getNotificationProviders(): NotificationProvider[] {
    return this.appInfo()?.notification_providers ?? [];
  }

  public getVersion(): string {
    return this.appInfo()?.version ?? '';
  }

  public getVersionSha(): string {
    return this.appInfo()?.version_sha ?? '';
  }

  public getLegalNoticeLanguages(): string[] {
    return this.appInfo()?.legal_notice_languages ?? [];
  }

  public getPrivacyLanguages(): string[] {
    return this.appInfo()?.privacy_languages ?? [];
  }
}

import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { User } from '../../../../core/services/user';
import { AdminSecurityStatus } from '../../../../core/types/user';

@Component({
  selector: 'app-admin-security',
  imports: [TranslatePipe],
  templateUrl: './security.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminSecurityPage implements OnInit {
  private api = inject(Api);
  private userService = inject(User);
  private router = inject(Router);
  private translate = inject(TranslateService);

  public readonly status = signal<AdminSecurityStatus | null>(null);
  public readonly loading = signal(true);
  public readonly loggingOutAll = signal(false);
  public readonly error = signal<string | null>(null);

  public ngOnInit(): void {
    void this.loadStatus();
  }

  public async loadStatus(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const res = await firstValueFrom(this.api.getAdminSecurityStatus());
      if (res?.results) {
        this.status.set(res.results);
      }
    } catch (err) {
      this.error.set(
        'Failed to load security status: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async logoutEveryone(): Promise<void> {
    const confirmed = window.confirm(
      this.translate.instant(
        'This will sign out all users and revoke all active web and mobile app sessions, including your own. Continue?',
      ),
    );
    if (!confirmed) {
      return;
    }

    this.loggingOutAll.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(this.api.logoutAllUsers());
      this.userService.clearUser();
      await this.router.navigate(['/login']);
    } catch (err) {
      this.error.set(
        'Failed to sign out everyone: ' + (err instanceof Error ? err.message : String(err)),
      );
      this.loggingOutAll.set(false);
    }
  }
}

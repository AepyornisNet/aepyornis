import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { _, TranslatePipe } from '@ngx-translate/core';
import { Api } from '../../../../core/services/api';
import { AppConfig } from '../../../../core/services/app-config';
import { User } from '../../../../core/services/user';
import { AuthSession } from '../../../../core/types/auth';
import { ProfileStore } from '../../services/profile-store';

@Component({
  selector: 'app-profile-apps',
  imports: [DatePipe, FormsModule, TranslatePipe],
  templateUrl: './apps.html',
  styleUrl: './apps.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfileAppsPage implements OnInit {
  protected store = inject(ProfileStore);
  protected appConfig = inject(AppConfig);
  protected userService = inject(User);
  private api = inject(Api);

  public readonly sessions = signal<AuthSession[]>([]);
  public readonly loadingSessions = signal(false);
  public readonly revokingSessionId = signal<string | null>(null);

  public fediverseHandle = '';
  public readonly linkingFediverse = signal(false);
  public readonly unlinkingIdentityId = signal<number | null>(null);
  public readonly authError = signal<string | null>(null);

  public ngOnInit(): void {
    this.store.loadHammerheadConnection();
    this.loadSessions();
  }

  public loadSessions(): void {
    this.loadingSessions.set(true);
    this.api.getAuthSessions().subscribe({
      next: (res) => {
        this.sessions.set(res.results ?? []);
        this.loadingSessions.set(false);
      },
      error: () => {
        this.loadingSessions.set(false);
      },
    });
  }

  public revokeSession(sessionId: string): void {
    this.revokingSessionId.set(sessionId);
    this.authError.set(null);
    this.api.revokeAuthSession(sessionId).subscribe({
      next: () => {
        this.sessions.update((list) => list.filter((s) => s.id !== sessionId));
        this.revokingSessionId.set(null);
      },
      error: (err: HttpErrorResponse) => {
        this.authError.set(err.error?.errors?.[0] || _('Failed to revoke session'));
        this.revokingSessionId.set(null);
      },
    });
  }

  public linkFediverse(): void {
    const handle = this.fediverseHandle.trim();
    if (!handle || this.linkingFediverse()) {
      return;
    }

    this.linkingFediverse.set(true);
    this.authError.set(null);
    this.api.linkFediverseAccount(handle).subscribe({
      next: (res) => {
        if (res?.results?.authorize_url) {
          window.location.assign(res.results.authorize_url);
          return;
        }
        this.linkingFediverse.set(false);
      },
      error: (err: HttpErrorResponse) => {
        this.authError.set(err.error?.errors?.[0] || _('Failed to start Fediverse linking'));
        this.linkingFediverse.set(false);
      },
    });
  }

  public unlinkIdentity(identityId: number): void {
    this.unlinkingIdentityId.set(identityId);
    this.authError.set(null);
    this.api.unlinkIdentity(identityId).subscribe({
      next: () => {
        this.userService.checkAuthStatus().subscribe();
        this.unlinkingIdentityId.set(null);
      },
      error: (err: HttpErrorResponse) => {
        this.authError.set(err.error?.errors?.[0] || _('Failed to unlink account'));
        this.unlinkingIdentityId.set(null);
      },
    });
  }
}

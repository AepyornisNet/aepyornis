import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { disabled, email, form, FormField, FormRoot, required } from '@angular/forms/signals';
import { Api } from '../../../../core/services/api';
import { User } from '../../../../core/services/user';
import { UserProfile } from '../../../../core/types/user';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';

@Component({
  selector: 'app-user-edit',
  imports: [RouterLink, AppIcon, FormField, FormRoot, TranslatePipe],
  templateUrl: './user-edit.html',
  styleUrl: './user-edit.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UserEdit implements OnInit {
  private api = inject(Api);
  private router = inject(Router);
  private route = inject(ActivatedRoute);
  private translate = inject(TranslateService);
  private userService = inject(User);

  public readonly userId = signal<number>(0);
  public readonly user = signal<UserProfile | null>(null);
  public readonly loading = signal(true);
  public readonly saving = signal(false);
  public readonly revokingSessions = signal(false);
  public readonly refreshingWorkouts = signal(false);
  public readonly rotatingKey = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);
  public readonly isSelf = computed(
    () =>
      this.userId() > 0 && this.userId() === (this.userService.getUserInfo()()?.profile?.id ?? 0),
  );

  public readonly userModel = signal({
    email: '',
    username: '',
    name: '',
    password: '',
    active: false,
    admin: false,
    activity_pub: false,
  });

  public readonly userForm = form(
    this.userModel,
    (s) => {
      email(s.email);
      required(s.name);
      disabled(s.active, () => this.isSelf());
      disabled(s.admin, () => this.isSelf());
    },
    {
      submission: {
        action: () => this.saveUser(),
      },
    },
  );

  public ngOnInit(): void {
    const id = this.route.snapshot.paramMap.get('id');
    if (id) {
      this.userId.set(parseInt(id, 10));
      this.loadUser();
    } else {
      this.error.set(this.translate.instant('Invalid user ID'));
      this.loading.set(false);
    }
  }

  public async loadUser(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getUser(this.userId()));
      if (response?.results) {
        this.user.set(response.results);
        this.userModel.set({
          email: response.results.email || '',
          username: response.results.username || '',
          name: response.results.name || '',
          password: '',
          active: Boolean(response.results.active),
          admin: Boolean(response.results.admin),
          activity_pub: Boolean(response.results.activity_pub),
        });
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to load user: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async saveUser(): Promise<void> {
    if (this.userForm().invalid()) {
      return;
    }

    this.saving.set(true);
    this.error.set(null);

    try {
      const formValue = this.userModel();
      const updateData = {
        email: formValue.email,
        ...(formValue.username && { username: formValue.username }),
        name: formValue.name,
        active: formValue.active,
        admin: formValue.admin,
        activity_pub: formValue.activity_pub,
        ...(formValue.password && { password: formValue.password }),
      };

      const response = await firstValueFrom(this.api.updateUser(this.userId(), updateData));
      if (response?.results) {
        this.user.set(response.results);
        this.userModel.update((m) => ({ ...m, password: '' }));
        this.router.navigate(['/admin/accounts']);
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to save user: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.saving.set(false);
    }
  }

  public async rotateAPKey(): Promise<void> {
    if (!confirm(this.translate.instant('Rotate ActivityPub RSA keypair for this user?'))) {
      return;
    }
    this.rotatingKey.set(true);
    this.error.set(null);
    this.successMessage.set(null);
    try {
      const response = await firstValueFrom(this.api.rotateUserAPKey(this.userId()));
      if (response?.results) {
        this.user.set(response.results);
        this.successMessage.set(this.translate.instant('ActivityPub key rotated'));
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to rotate key: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.rotatingKey.set(false);
    }
  }

  public async revokeAllSessions(): Promise<void> {
    this.revokingSessions.set(true);
    this.error.set(null);
    this.successMessage.set(null);

    try {
      await firstValueFrom(this.api.revokeAdminUserSessions(this.userId()));
      this.successMessage.set(this.translate.instant('All active sessions revoked'));
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to revoke sessions: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.revokingSessions.set(false);
    }
  }

  public async refreshUserWorkouts(): Promise<void> {
    if (
      !confirm(
        this.translate.instant(
          'Refresh all workouts for this user? This will recalculate statistics and re-parse stored files.',
        ),
      )
    ) {
      return;
    }

    this.refreshingWorkouts.set(true);
    this.error.set(null);
    this.successMessage.set(null);

    try {
      const response = await firstValueFrom(this.api.refreshAdminUserWorkouts(this.userId()));
      if (response?.results) {
        this.successMessage.set(
          response.results.message ?? this.translate.instant('Workouts will be refreshed soon'),
        );
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to refresh workouts: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.refreshingWorkouts.set(false);
    }
  }
}

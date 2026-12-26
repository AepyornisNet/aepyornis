import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { User } from '../../../../core/services/user';
import { UserProfile } from '../../../../core/types/user';

type AccountFilter = 'all' | 'active' | 'pending' | 'admins';

@Component({
  selector: 'app-admin-accounts',
  imports: [DatePipe, FormsModule, RouterLink, AppIcon, TranslatePipe],
  templateUrl: './accounts.html',
  styleUrl: './accounts.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminAccounts implements OnInit {
  private api = inject(Api);
  private route = inject(ActivatedRoute);
  private userService = inject(User);
  private translate = inject(TranslateService);

  public readonly users = signal<UserProfile[]>([]);
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);
  public readonly deleteConfirm = signal<number | null>(null);
  public readonly togglingUserId = signal<number | null>(null);
  public readonly refreshingUserId = signal<number | null>(null);

  public readonly searchQuery = signal('');
  public readonly statusFilter = signal<AccountFilter>('all');

  public readonly showCreateForm = signal(false);
  public readonly creatingUser = signal(false);
  public newUsername = '';
  public newName = '';
  public newEmail = '';
  public newPassword = '';
  public newActive = true;
  public newAdmin = false;

  public readonly currentUserId = computed(
    () => this.userService.getUserInfo()()?.profile?.id ?? 0,
  );

  public readonly filteredUsers = computed(() => {
    const q = this.searchQuery().trim().toLowerCase();
    const filter = this.statusFilter();

    return this.users().filter((u) => {
      if (filter === 'active' && !u.active) {
        return false;
      }
      if (filter === 'pending' && u.active) {
        return false;
      }
      if (filter === 'admins' && !u.admin) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        u.username.toLowerCase().includes(q) ||
        (u.name || '').toLowerCase().includes(q) ||
        (u.email || '').toLowerCase().includes(q)
      );
    });
  });

  public ngOnInit(): void {
    const filterParam = this.route.snapshot.queryParamMap.get('filter');
    if (filterParam === 'pending' || filterParam === 'active' || filterParam === 'admins') {
      this.statusFilter.set(filterParam);
    }
    void this.loadUsers();
  }

  public async loadUsers(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const usersResponse = await firstValueFrom(this.api.getUsers());
      if (usersResponse?.results) {
        this.users.set(usersResponse.results);
      }
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to load users: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async toggleActive(user: UserProfile): Promise<void> {
    if (user.id === this.currentUserId()) {
      return;
    }
    this.togglingUserId.set(user.id);
    this.error.set(null);

    try {
      const res = await firstValueFrom(
        this.api.updateUser(user.id, {
          name: user.name || user.username,
          email: user.email || '',
          username: user.username,
          admin: user.admin,
          active: !user.active,
        }),
      );
      if (res?.results) {
        this.users.update((list) =>
          list.map((item) =>
            item.id === user.id ? { ...item, active: res.results.active } : item,
          ),
        );
      }
    } catch (err) {
      this.error.set(
        'Failed to update user: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.togglingUserId.set(null);
    }
  }

  public async createUser(): Promise<void> {
    if (!this.newUsername.trim() || this.creatingUser()) {
      return;
    }

    this.creatingUser.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(
        this.api.createAdminUser({
          username: this.newUsername.trim(),
          name: this.newName.trim(),
          email: this.newEmail.trim(),
          password: this.newPassword,
          active: this.newActive,
          admin: this.newAdmin,
        }),
      );
      this.newUsername = '';
      this.newName = '';
      this.newEmail = '';
      this.newPassword = '';
      this.newActive = true;
      this.newAdmin = false;
      this.showCreateForm.set(false);
      await this.loadUsers();
    } catch (err) {
      this.error.set(
        'Failed to create user: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.creatingUser.set(false);
    }
  }

  public confirmDelete(userId: number): void {
    this.deleteConfirm.set(userId);
  }

  public cancelDelete(): void {
    this.deleteConfirm.set(null);
  }

  public async deleteUser(userId: number): Promise<void> {
    this.error.set(null);

    try {
      await firstValueFrom(this.api.deleteUser(userId));
      await this.loadUsers();
      this.deleteConfirm.set(null);
    } catch (err) {
      this.error.set(
        'Failed to delete user: ' + (err instanceof Error ? err.message : String(err)),
      );
      this.deleteConfirm.set(null);
    }
  }

  public async refreshUserWorkouts(user: UserProfile): Promise<void> {
    if (
      !confirm(
        this.translate.instant('Refresh all workouts for {{username}}?', {
          username: user.username,
        }),
      )
    ) {
      return;
    }

    this.refreshingUserId.set(user.id);
    this.error.set(null);
    this.successMessage.set(null);

    try {
      const response = await firstValueFrom(this.api.refreshAdminUserWorkouts(user.id));
      const count = response?.results?.count ?? '0';
      this.successMessage.set(
        this.translate.instant('Scheduled workout refresh for {{username}} ({{count}} workouts)', {
          username: user.username,
          count,
        }),
      );
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to refresh workouts: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.refreshingUserId.set(null);
    }
  }
}

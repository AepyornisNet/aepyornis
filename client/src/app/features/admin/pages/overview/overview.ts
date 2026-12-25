import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { AdminOverview } from '../../../../core/types/user';

@Component({
  selector: 'app-admin-overview',
  imports: [AppIcon, DatePipe, RouterLink, TranslatePipe],
  templateUrl: './overview.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminOverviewPage implements OnInit {
  private api = inject(Api);
  private translate = inject(TranslateService);

  public readonly overview = signal<AdminOverview | null>(null);
  public readonly loading = signal(true);
  public readonly cleaningJobs = signal(false);
  public readonly requeuingJobs = signal(false);
  public readonly refreshingAllWorkouts = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);

  public ngOnInit(): void {
    void this.loadOverview();
  }

  public async loadOverview(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const res = await firstValueFrom(this.api.getAdminOverview());
      if (res?.results) {
        this.overview.set(res.results);
      }
    } catch (err) {
      this.error.set(
        'Failed to load overview: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.loading.set(false);
    }
  }

  public async requeueFailedJobs(): Promise<void> {
    this.requeuingJobs.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(this.api.requeueFailedJobs());
      await this.loadOverview();
    } catch (err) {
      this.error.set(
        'Failed to requeue failed jobs: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.requeuingJobs.set(false);
    }
  }

  public async cleanupFailedJobs(): Promise<void> {
    this.cleaningJobs.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(this.api.cleanupFailedJobs());
      this.overview.update((curr) =>
        curr ? { ...curr, failed_jobs_count: 0, failed_jobs: [] } : curr,
      );
    } catch (err) {
      this.error.set(
        'Failed to cleanup failed jobs: ' + (err instanceof Error ? err.message : String(err)),
      );
    } finally {
      this.cleaningJobs.set(false);
    }
  }

  public async refreshAllWorkouts(): Promise<void> {
    if (
      !confirm(
        this.translate.instant(
          'Refresh all workouts for every user? This may take several minutes.',
        ),
      )
    ) {
      return;
    }

    this.refreshingAllWorkouts.set(true);
    this.error.set(null);
    this.successMessage.set(null);

    try {
      const response = await firstValueFrom(this.api.refreshAdminAllWorkouts());
      const count = response?.results?.count ?? '0';
      this.successMessage.set(
        this.translate.instant('Scheduled refresh for all users ({{count}} workouts)', { count }),
      );
      await this.loadOverview();
    } catch (err) {
      this.error.set(
        this.translate.instant('Failed to refresh workouts: {{message}}', {
          message: err instanceof Error ? err.message : String(err),
        }),
      );
    } finally {
      this.refreshingAllWorkouts.set(false);
    }
  }
}

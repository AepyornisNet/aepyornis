import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { AdminOverview } from '../../../../core/types/user';

@Component({
  selector: 'app-admin-overview',
  imports: [DatePipe, RouterLink, TranslatePipe],
  templateUrl: './overview.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AdminOverviewPage implements OnInit {
  private api = inject(Api);

  public readonly overview = signal<AdminOverview | null>(null);
  public readonly loading = signal(true);
  public readonly cleaningJobs = signal(false);
  public readonly requeuingJobs = signal(false);
  public readonly error = signal<string | null>(null);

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
}

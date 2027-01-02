import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { ToursApi } from '../../../../core/services/api';
import { TourStatistics } from '../../../../core/types/tour';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { formatCompactDuration } from '../../../../core/utils/formatters';

@Component({
  selector: 'app-tour-statistics',
  imports: [AppIcon, FormatDistancePipe, FormatElevationPipe, TranslatePipe],
  templateUrl: './tour-statistics.html',
  styleUrl: './tour-statistics.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourStatisticsPage implements OnInit {
  private api = inject(ToursApi);
  private translate = inject(TranslateService);

  public readonly statistics = signal<TourStatistics | null>(null);
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public ngOnInit(): void {
    void this.load();
  }

  private async load(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getTourStatistics());
      this.statistics.set(response?.results ?? null);
    } catch (err) {
      console.error('Failed to load tour statistics:', err);
      this.error.set(this.translate.instant('Failed to load tour statistics. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }
}

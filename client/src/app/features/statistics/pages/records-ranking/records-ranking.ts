import { DecimalPipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { DistanceRecordEntry } from '../../../../core/types/workout';
import { UserPreferredUnits } from '../../../../core/types/user';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Pagination } from '../../../../core/components/pagination/pagination';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import {
  formatCompactDuration,
  formatDate,
  formatDistance,
  formatElevation,
  formatSpeed,
} from '../../../../core/utils/formatters';
import { computeVisiblePages } from '../../../../core/utils/pagination';

@Component({
  selector: 'app-records-ranking',
  standalone: true,
  imports: [DecimalPipe, RouterLink, AppIcon, Pagination, TranslatePipe],
  templateUrl: './records-ranking.html',
  styleUrl: './records-ranking.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RecordsRankingPage implements OnInit {
  private api = inject(Api);
  private route = inject(ActivatedRoute);
  private translate = inject(TranslateService);

  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);
  public readonly records = signal<DistanceRecordEntry[]>([]);
  public readonly preferredUnits = signal<UserPreferredUnits | null>(null);
  public readonly page = signal(1);
  public readonly totalPages = signal(1);
  public readonly totalCount = signal(0);
  public readonly perPage = 20;
  public readonly sportLabel = getSportLabel;

  public readonly isPowerRanking = computed(() => {
    const list = this.records();
    if (list.length > 0) {
      return typeof list[0].average_power === 'number' && list[0].average_power > 0;
    }
    const lbl = this.label.toLowerCase();
    return lbl.endsWith(' s') || lbl.endsWith(' min') || lbl.endsWith(' hour');
  });

  private readonly visiblePages = computed(() =>
    computeVisiblePages(this.page(), this.totalPages()),
  );

  public workoutType = '';
  public label = '';

  public async ngOnInit(): Promise<void> {
    const workoutType = this.route.snapshot.paramMap.get('workoutType') || '';
    const label = this.route.snapshot.paramMap.get('label') || '';

    this.workoutType = workoutType;
    this.label = decodeURIComponent(label);

    await this.loadData();
  }

  private async loadData(page?: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);
    const targetPage = page ?? this.page();
    this.page.set(targetPage);

    try {
      const [profile, ranking] = await Promise.all([
        firstValueFrom(this.api.getProfile()),
        firstValueFrom(
          this.api.getDistanceRecordRanking({
            workout_type: this.workoutType,
            label: this.label,
            page: targetPage,
            per_page: this.perPage,
          }),
        ),
      ]);

      if (profile?.results?.profile?.preferred_units) {
        this.preferredUnits.set(profile.results.profile.preferred_units);
      }

      this.records.set(ranking.results ?? []);
      this.totalPages.set(ranking.total_pages ?? 1);
      this.totalCount.set(ranking.total_count ?? 0);
    } catch (err) {
      console.error('Failed to load distance ranking', err);
      this.error.set(this.translate.instant('Failed to load ranking. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public rankNumber(index: number): number {
    return (this.page() - 1) * this.perPage + index + 1;
  }

  public paginationSource(): {
    current: () => number;
    total: () => number;
    pages: () => number[];
    hasPrevious: () => boolean;
    hasNext: () => boolean;
    totalCount: () => number;
    previous: () => void;
    goTo: (page: number) => void;
    next: () => void;
  } {
    return {
      current: () => this.page(),
      total: () => this.totalPages(),
      pages: () => this.visiblePages(),
      hasPrevious: () => this.page() > 1,
      hasNext: () => this.page() < this.totalPages(),
      totalCount: () => this.totalCount(),
      previous: (): void => {
        void this.goToPage(this.page() - 1);
      },
      goTo: (p: number): void => {
        void this.goToPage(p);
      },
      next: (): void => {
        void this.goToPage(this.page() + 1);
      },
    };
  }

  private async goToPage(page: number): Promise<void> {
    if (page < 1 || page > this.totalPages()) {
      return;
    }
    await this.loadData(page);
  }

  public formatDistance(meters: number | undefined): string {
    return formatDistance(meters, this.preferredUnits()?.distance ?? 'km');
  }

  public formatElevation(meters: number | undefined): string {
    return formatElevation(meters, this.preferredUnits()?.elevation ?? 'm', '—');
  }

  public formatSpeed(metersPerSecond: number | undefined): string {
    return formatSpeed(metersPerSecond, this.preferredUnits()?.speed ?? 'km/h', undefined, '—');
  }

  public formatDuration(seconds: number | undefined): string {
    return formatCompactDuration(seconds, { showSecondsWhenShort: true });
  }

  public formatDate(date: string | undefined): string {
    return formatDate(date);
  }
}

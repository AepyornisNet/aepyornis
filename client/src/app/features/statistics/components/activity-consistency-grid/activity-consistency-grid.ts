import {
  afterRenderEffect,
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  input,
  signal,
  viewChild,
} from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { DailyActivityPoint } from '../../../../core/types/statistics';
import { formatCompactDuration } from '../../../../core/utils/formatters';

type GridCell = {
  dateKey: string;
  workouts: number;
  distance: number;
  durationSeconds: number;
  level: 0 | 1 | 2 | 3 | 4;
  future: boolean;
};

type MonthLabel = {
  label: string;
  colIndex: number;
};

@Component({
  selector: 'app-activity-consistency-grid',
  imports: [AppIcon, FormatDatePipe, FormatDistancePipe, TranslatePipe],
  templateUrl: './activity-consistency-grid.html',
  styleUrl: './activity-consistency-grid.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ActivityConsistencyGrid {
  private readonly scrollContainer = viewChild<ElementRef<HTMLDivElement>>('scrollContainer');

  public readonly dailyActivity = input.required<DailyActivityPoint[]>();
  public readonly currentStreak = input<number>(0);
  public readonly longestStreak = input<number>(0);
  public readonly since = input<string>('1 year');

  public readonly hoveredCell = signal<GridCell | null>(null);
  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public constructor() {
    afterRenderEffect(() => {
      this.weeksData();
      const el = this.scrollContainer()?.nativeElement;
      if (el) {
        el.scrollLeft = el.scrollWidth;
      }
    });
  }

  public readonly weeksData = computed<{ weeks: GridCell[][]; months: MonthLabel[] }>(() => {
    const byDate = new Map<string, DailyActivityPoint>();
    let maxScore = 0;

    for (const point of this.dailyActivity()) {
      byDate.set(point.date, point);
      const score = point.duration_seconds > 0 ? point.duration_seconds : point.workouts * 1800;
      if (score > maxScore) {
        maxScore = score;
      }
    }

    const today = new Date();
    today.setHours(0, 0, 0, 0);

    const spanDays = this.resolveSpanDays(this.since());
    const start = new Date(today);
    start.setDate(start.getDate() - spanDays + 1);

    // Align start to Monday
    const startDow = (start.getDay() + 6) % 7;
    start.setDate(start.getDate() - startDow);

    // Align end to Sunday of current week
    const end = new Date(today);
    const endDow = (end.getDay() + 6) % 7;
    end.setDate(end.getDate() + (6 - endDow));

    const weeks: GridCell[][] = [];
    const months: MonthLabel[] = [];
    let lastMonth = -1;
    const cursor = new Date(start);

    while (cursor <= end) {
      const colIndex = weeks.length;
      const week: GridCell[] = [];

      for (let d = 0; d < 7; d++) {
        const key = this.toDateKey(cursor);
        const isFuture = cursor > today;
        const point = byDate.get(key);

        if (d === 0 && cursor.getMonth() !== lastMonth && !isFuture) {
          lastMonth = cursor.getMonth();
          months.push({
            label: cursor.toLocaleDateString(undefined, { month: 'short' }),
            colIndex,
          });
        }

        const score = point
          ? point.duration_seconds > 0
            ? point.duration_seconds
            : point.workouts * 1800
          : 0;
        let level: 0 | 1 | 2 | 3 | 4 = 0;
        if (point && point.workouts > 0 && maxScore > 0) {
          const ratio = score / maxScore;
          if (ratio >= 0.75) {
            level = 4;
          } else if (ratio >= 0.5) {
            level = 3;
          } else if (ratio >= 0.25) {
            level = 2;
          } else {
            level = 1;
          }
        }

        week.push({
          dateKey: key,
          workouts: point?.workouts ?? 0,
          distance: point?.distance ?? 0,
          durationSeconds: point?.duration_seconds ?? 0,
          level,
          future: isFuture,
        });

        cursor.setDate(cursor.getDate() + 1);
      }
      weeks.push(week);
    }

    return { weeks, months };
  });

  private resolveSpanDays(since: string): number {
    switch (since) {
      case '7 days':
        return 28;
      case '30 days':
      case '1 month':
        return 56;
      case '3 months':
        return 98;
      case '6 months':
        return 182;
      default:
        return 364;
    }
  }

  private toDateKey(date: Date): string {
    const y = date.getFullYear();
    const m = String(date.getMonth() + 1).padStart(2, '0');
    const d = String(date.getDate()).padStart(2, '0');
    return `${y}-${m}-${d}`;
  }
}

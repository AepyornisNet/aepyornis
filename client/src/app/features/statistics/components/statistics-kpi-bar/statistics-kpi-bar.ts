import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { PeriodSummary } from '../../../../core/types/statistics';
import { formatCompactDuration } from '../../../../core/utils/formatters';

type DeltaBadge = {
  text: string;
  positive: boolean;
  neutral: boolean;
};

@Component({
  selector: 'app-statistics-kpi-bar',
  imports: [AppIcon, FormatDistancePipe, FormatElevationPipe, TranslatePipe],
  templateUrl: './statistics-kpi-bar.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StatisticsKpiBar {
  public readonly current = input.required<PeriodSummary>();
  public readonly previous = input<PeriodSummary | undefined>(undefined);
  public readonly currentStreak = input<number>(0);
  public readonly longestStreak = input<number>(0);

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public readonly workoutsDelta = computed(() =>
    this.computeDelta(this.current().workouts, this.previous()?.workouts),
  );
  public readonly distanceDelta = computed(() =>
    this.computeDelta(this.current().distance, this.previous()?.distance),
  );
  public readonly durationDelta = computed(() =>
    this.computeDelta(this.current().duration_seconds, this.previous()?.duration_seconds),
  );
  public readonly elevationDelta = computed(() =>
    this.computeDelta(this.current().up, this.previous()?.up),
  );
  public readonly activeDaysDelta = computed(() =>
    this.computeDelta(this.current().active_days, this.previous()?.active_days),
  );

  private computeDelta(currentVal: number, previousVal?: number): DeltaBadge | null {
    if (previousVal === undefined || previousVal <= 0) {
      return null;
    }
    const pct = Math.round(((currentVal - previousVal) / previousVal) * 100);
    if (pct === 0) {
      return { text: '0%', positive: true, neutral: true };
    }
    return {
      text: `${pct > 0 ? '+' : ''}${pct}%`,
      positive: pct > 0,
      neutral: false,
    };
  }
}

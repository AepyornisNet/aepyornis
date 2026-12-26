import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { hasIcon } from '../../../../core/types/icon-map';
import { Statistics } from '../../../../core/types/statistics';
import { formatCompactDuration } from '../../../../core/utils/formatters';

type SportBreakdownRow = {
  workoutType: string;
  label: string;
  hasIcon: boolean;
  color: string;
  workouts: number;
  durationSeconds: number;
  distance: number;
  sharePct: number;
};

const SPORT_COLORS: Record<string, string> = {
  running: '#fa7a1c',
  ultra: '#ea580c',
  cycling: '#3b82f6',
  e_biking: '#60a5fa',
  hiking: '#10b981',
  walking: '#34d399',
  mountaineering: '#059669',
  swimming: '#06b6d4',
  kayaking: '#0ea5e9',
  rowing: '#0284c7',
  alpine_skiing: '#a855f7',
  cross_country_skiing: '#c084fc',
  snowboarding: '#9333ea',
  training: '#ec4899',
  fitness_equipment: '#f43f5e',
  hiit: '#e11d48',
};

const FALLBACK_COLORS = ['#fa7a1c', '#3b82f6', '#10b981', '#a855f7', '#06b6d4', '#ec4899'];

@Component({
  selector: 'app-sport-breakdown',
  imports: [AppIcon, FormatDistancePipe, TranslatePipe],
  templateUrl: './sport-breakdown.html',
  styleUrl: './sport-breakdown.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SportBreakdownCard {
  public readonly stats = input.required<Statistics | null>();
  public readonly selectedType = input<string>('');
  public readonly sportSelected = output<string>();

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public readonly rows = computed<SportBreakdownRow[]>(() => {
    const data = this.stats();
    if (!data?.buckets) {
      return [];
    }

    const entries = Object.values(data.buckets);
    const aggregated = entries.map((group, idx) => {
      let workouts = 0;
      let durationSeconds = 0;
      let distance = 0;

      for (const bucket of Object.values(group.buckets)) {
        workouts += bucket.workouts || 0;
        durationSeconds += bucket.duration_seconds || 0;
        distance += bucket.distance || 0;
      }

      return {
        workoutType: group.workout_type,
        label: getSportLabel(group.workout_type) || group.local_workout_type || group.workout_type,
        hasIcon: hasIcon(group.workout_type),
        color: SPORT_COLORS[group.workout_type] ?? FALLBACK_COLORS[idx % FALLBACK_COLORS.length],
        workouts,
        durationSeconds,
        distance,
      };
    });

    const nonEmpty = aggregated
      .filter((row) => row.workouts > 0)
      .sort((a, b) => b.durationSeconds - a.durationSeconds || b.workouts - a.workouts);

    const totalDuration = nonEmpty.reduce((acc, row) => acc + row.durationSeconds, 0);
    const totalWorkouts = nonEmpty.reduce((acc, row) => acc + row.workouts, 0);

    return nonEmpty.map((row) => {
      const share =
        totalDuration > 0
          ? (row.durationSeconds / totalDuration) * 100
          : totalWorkouts > 0
            ? (row.workouts / totalWorkouts) * 100
            : 0;

      return {
        ...row,
        sharePct: Math.round(share),
      };
    });
  });

  public onSelectSport(workoutType: string): void {
    if (this.selectedType() === workoutType) {
      this.sportSelected.emit('');
    } else {
      this.sportSelected.emit(workoutType);
    }
  }
}

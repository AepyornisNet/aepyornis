import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import {
  PlannedWorkout,
  PlannedWorkoutStepExecution,
  PlannedWorkoutTarget,
} from '../../../../core/types/workout';
import { WorkoutDetailCoordinatorService } from '../../services/workout-detail-coordinator.service';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { UnitFormatterService } from '../../../../core/services/unit-formatter';
import { getCadenceUnit } from '../../../../core/utils/formatters';

@Component({
  selector: 'app-workout-planned',
  imports: [TranslatePipe, FormatDistancePipe, FormatDurationPipe],
  templateUrl: './workout-planned.html',
  styleUrl: './workout-planned.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutPlannedComponent {
  private coordinatorService = inject(WorkoutDetailCoordinatorService);
  private unitFormatter = inject(UnitFormatterService);
  private translate = inject(TranslateService);

  public readonly plannedWorkout = input.required<PlannedWorkout>();
  public readonly workoutType = input<string>('');

  public readonly selectedStepIndex = computed<number | null>(() => {
    const selection = this.coordinatorService.selectedInterval();
    const steps = this.plannedWorkout()?.steps;
    if (!selection || !steps?.length) {
      return null;
    }

    const idx = steps.findIndex(
      (step) => step.start_index === selection.startIndex && step.end_index === selection.endIndex,
    );
    return idx >= 0 ? idx : null;
  });

  public selectStep(step: PlannedWorkoutStepExecution, index: number): void {
    if (!this.isFiniteNumber(step.start_index) || !this.isFiniteNumber(step.end_index)) {
      return;
    }

    if (this.selectedStepIndex() === index) {
      this.coordinatorService.clearSelection();
      return;
    }

    this.coordinatorService.selectInterval(step.start_index, step.end_index);
  }

  public isSelectable(step: PlannedWorkoutStepExecution): boolean {
    return this.isFiniteNumber(step.start_index) && this.isFiniteNumber(step.end_index);
  }

  public isFiniteNumber(value: number | null | undefined): value is number {
    return typeof value === 'number' && Number.isFinite(value);
  }

  public stepTitle(step: PlannedWorkoutStepExecution): string {
    if (step.name) {
      return step.name;
    }
    if (step.intensity) {
      return this.intensityLabel(step.intensity);
    }
    return `${this.translate.instant('Step')} ${step.index}`;
  }

  public intensityLabel(intensity: string): string {
    const labels: Record<string, string> = {
      warmup: 'Warmup',
      active: 'Active',
      rest: 'Rest',
      recovery: 'Recovery',
      cooldown: 'Cooldown',
      interval: 'Interval',
      other: 'Other',
    };
    return this.translate.instant(labels[intensity] ?? intensity);
  }

  public intensityClass(intensity?: string): string {
    switch (intensity) {
      case 'warmup':
        return 'intensity-warmup';
      case 'active':
      case 'interval':
        return 'intensity-active';
      case 'rest':
      case 'recovery':
        return 'intensity-rest';
      case 'cooldown':
        return 'intensity-cooldown';
      default:
        return 'intensity-default';
    }
  }

  public formatTarget(target?: PlannedWorkoutTarget): string {
    if (!target || !target.type || target.type === 'open') {
      return this.translate.instant('Open');
    }

    const hasResolved =
      this.isFiniteNumber(target.resolved_low) || this.isFiniteNumber(target.resolved_high);
    const low = hasResolved ? target.resolved_low : target.low;
    const high = hasResolved ? target.resolved_high : target.high;
    const unit = hasResolved && target.resolved_unit ? target.resolved_unit : target.unit;

    if (target.unit === 'zone' && target.zone) {
      const zonePrefix = `${this.translate.instant('Zone')} ${target.zone}`;
      if (hasResolved) {
        return `${zonePrefix} (${this.formatRange(target.type, unit, low, high)})`;
      }
      return zonePrefix;
    }

    if (!this.isFiniteNumber(low) && !this.isFiniteNumber(high)) {
      return target.type;
    }

    const range = this.formatRange(target.type, unit, low, high);
    if (
      hasResolved &&
      (target.unit === 'percent_ftp' || target.unit === 'percent_max_hr') &&
      (this.isFiniteNumber(target.low) || this.isFiniteNumber(target.high))
    ) {
      const pctSuffix = target.unit === 'percent_ftp' ? '% FTP' : '% HR';
      const pctRange = this.formatNumericRange(target.low, target.high, pctSuffix);
      return `${range} (${pctRange})`;
    }

    return range;
  }

  public formatActualValue(step: PlannedWorkoutStepExecution): string {
    if (!this.isFiniteNumber(step.actual_average) || !step.target) {
      return '-';
    }

    return this.formatSingleValue(
      step.target.type,
      step.target.resolved_unit || step.target.unit,
      step.actual_average,
    );
  }

  public statusBadgeClass(status: PlannedWorkoutStepExecution['status']): string {
    switch (status) {
      case 'in_target':
        return 'status-in-target';
      case 'below':
        return 'status-below';
      case 'above':
        return 'status-above';
      default:
        return 'status-neutral';
    }
  }

  public statusLabel(status: PlannedWorkoutStepExecution['status']): string {
    switch (status) {
      case 'in_target':
        return this.translate.instant('In target');
      case 'below':
        return this.translate.instant('Below target');
      case 'above':
        return this.translate.instant('Above target');
      case 'skipped':
        return this.translate.instant('Skipped');
      default:
        return this.translate.instant('Open');
    }
  }

  private formatRange(
    type: string,
    unit: string | undefined,
    low: number | null | undefined,
    high: number | null | undefined,
  ): string {
    if (type === 'speed' && unit === 'm_s') {
      const wType = this.workoutType();
      const lowStr = this.isFiniteNumber(low) ? this.unitFormatter.formatSpeed(low, wType) : null;
      const highStr = this.isFiniteNumber(high)
        ? this.unitFormatter.formatSpeed(high, wType)
        : null;
      if (lowStr && highStr) {
        return `${lowStr} – ${highStr}`;
      }
      if (lowStr) {
        return `≥ ${lowStr}`;
      }
      if (highStr) {
        return `≤ ${highStr}`;
      }
      return '-';
    }

    const suffix = this.unitSuffix(type, unit);
    return this.formatNumericRange(low, high, suffix);
  }

  private formatNumericRange(
    low: number | null | undefined,
    high: number | null | undefined,
    suffix: string,
  ): string {
    const unitPart = suffix ? ` ${suffix}` : '';
    if (this.isFiniteNumber(low) && this.isFiniteNumber(high)) {
      return `${Math.round(low)}–${Math.round(high)}${unitPart}`;
    }
    if (this.isFiniteNumber(low)) {
      return `≥ ${Math.round(low)}${unitPart}`;
    }
    if (this.isFiniteNumber(high)) {
      return `≤ ${Math.round(high)}${unitPart}`;
    }
    return '-';
  }

  private formatSingleValue(type: string, unit: string | undefined, value: number): string {
    if (type === 'speed') {
      return this.unitFormatter.formatSpeed(value, this.workoutType());
    }
    const suffix = this.unitSuffix(type, unit);
    return suffix ? `${Math.round(value)} ${suffix}` : `${Math.round(value)}`;
  }

  private unitSuffix(type: string, unit: string | undefined): string {
    if (unit === 'watts' || (type === 'power' && !unit)) {
      return 'W';
    }
    if (unit === 'percent_ftp') {
      return '% FTP';
    }
    if (unit === 'bpm' || (type === 'heart-rate' && !unit)) {
      return 'bpm';
    }
    if (unit === 'percent_max_hr') {
      return '% HR';
    }
    if (unit === 'rpm') {
      return 'rpm';
    }
    if (unit === 'spm') {
      return 'spm';
    }
    if (type === 'cadence') {
      return getCadenceUnit(this.workoutType());
    }
    return unit ?? '';
  }
}

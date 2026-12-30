import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatTimePipe } from '../../../../core/pipes/format-time.pipe';

export type WorkoutMapPointPopupData = {
  time?: string;
  distance?: number;
  duration?: number;
  speed?: number | null;
  elevation?: number;
  slope?: number | null;
  heartRate?: number | null;
  power?: number | null;
  distanceUnit: string;
  speedUnit: string;
  elevationUnit: string;
};

@Component({
  selector: 'app-workout-map-point-popup',
  templateUrl: './workout-map-point-popup.html',
  imports: [
    FormatSpeedPipe,
    FormatDurationPipe,
    FormatDistancePipe,
    FormatElevationPipe,
    FormatDatePipe,
    FormatTimePipe,
  ],
  styles: [
    `
      :host {
        display: block;
      }
    `,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutMapPointPopupComponent {
  public readonly data = input.required<WorkoutMapPointPopupData>();
  public readonly workoutType = input<string | null | undefined>(undefined);
}

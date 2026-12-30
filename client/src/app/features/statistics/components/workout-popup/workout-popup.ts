import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { WorkoutPopupData } from '../../../../core/types/statistics';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { RouterLink } from '@angular/router';
import { User } from '../../../../core/services/user';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';

/**
 * WorkoutPopup Component
 *
 * Renders a popup card for displaying workout information on the heatmap.
 * Uses structured data from the API to render workout details with proper icons.
 */
@Component({
  selector: 'app-workout-popup',
  imports: [
    AppIcon,
    RouterLink,
    FormatDatePipe,
    FormatDistancePipe,
    FormatDurationPipe,
    FormatSpeedPipe,
  ],
  templateUrl: './workout-popup.html',
  styles: [
    `
      :host {
        display: block;
      }

      app-icon {
        display: inline-flex;
        width: 16px;
        height: 16px;
      }
    `,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutPopup {
  private userService = inject(User);

  /**
   * Workout data to display in the popup
   */
  public readonly data = input.required<WorkoutPopupData>();

  /**
   * Format workout type for display (convert snake_case to Title Case)
   */
  public readonly formatWorkoutType = computed(() => {
    const type = this.data().type;
    return type.replace(/_/g, ' ').replace(/\b\w/g, (l) => l.toUpperCase());
  });

  /**
   * Format weight in kg to kg or lbs
   */
  public readonly formatWeight = computed(() => {
    const kg = this.data().total_weight;
    if (kg === undefined || kg === null) {
      return '';
    }

    const unit = this.weightUnit();
    if (unit === 'lbs') {
      // Convert kg to lbs
      const lbs = kg * 2.20462;
      return lbs.toFixed(1);
    } else {
      return kg.toFixed(1);
    }
  });

  /**
   * Get weight unit from user profile
   */
  public readonly weightUnit = computed(() => {
    const userInfo = this.userService.getUserInfo()();
    return userInfo?.profile?.profile?.preferred_units?.weight || 'kg';
  });
}

import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { FormField, FormRoot } from '@angular/forms/signals';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import {
  ALL_METRIC_KEYS,
  hasUnstoredWithOriginalFile,
  MetricKey,
} from '../../../../core/types/user';
import { ProfileStore } from '../../services/profile-store';

@Component({
  selector: 'app-profile-privacy',
  imports: [FormField, FormRoot, FormsModule, TranslatePipe, AppIcon],
  templateUrl: './privacy.html',
  styleUrl: './privacy.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ProfilePrivacyPage {
  protected store = inject(ProfileStore);
  protected readonly metricKeys = ALL_METRIC_KEYS;

  protected readonly showOriginalFileWarning = computed(() =>
    hasUnstoredWithOriginalFile(
      this.store.storeOriginalFile(),
      this.store.defaultMetricPreferences(),
    ),
  );

  protected metricLabel(key: MetricKey): string {
    switch (key) {
      case 'heart-rate':
        return 'Heart rate';
      case 'cadence':
        return 'Cadence';
      case 'speed':
        return 'Speed';
      case 'power':
        return 'Power';
      case 'temperature':
        return 'Temperature';
      case 'elevation':
        return 'Elevation';
      case 'respiration-rate':
        return 'Respiration rate';
    }
  }

  protected confirmAndApply(purge: boolean): void {
    if (purge) {
      const ok = window.confirm(
        'This will permanently remove disabled metrics and original files (if disabled) from your existing workouts. Continue?',
      );
      if (!ok) {
        return;
      }
    }
    void this.store.applyMetricPreferencesToExistingWorkouts(purge);
  }
}

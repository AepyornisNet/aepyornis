import { computed, inject, Injectable, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../core/services/api';
import {
  MapDataDetails,
  WorkoutAttachment,
  WorkoutDetail,
  WorkoutRecords,
} from '../../../core/types/workout';
import { Like } from '../../../core/types/like';

/**
 * Service responsible for managing workout data and providing common formatting utilities.
 */
@Injectable({
  providedIn: 'root',
})
export class WorkoutDetailDataService {
  private api = inject(Api);
  private translate = inject(TranslateService);

  public readonly workout = signal<WorkoutDetail | null>(null);
  public readonly likes = signal<Like[]>([]);
  public readonly likesLoading = signal(false);
  public readonly likePending = signal(false);
  public readonly loading = signal(false);
  public readonly error = signal<string | null>(null);

  // Computed values
  public readonly hasTrack = computed(() => {
    const w = this.workout();
    return !!(w?.has_location_data ?? w?.has_tracks);
  });

  public readonly hasChartData = computed(() => {
    return this.hasTimeChartData() || this.hasDistanceChartData();
  });

  public readonly workoutRecords = computed<WorkoutRecords | undefined>(() => {
    return this.workout()?.records;
  });

  public readonly recordsDetails = computed<MapDataDetails | undefined>(
    () => this.workoutRecords()?.details,
  );

  public readonly recordsExtraMetrics = computed(() => this.workoutRecords()?.extra_metrics || []);

  public readonly hasTimeChartData = computed(() => {
    const d = this.recordsDetails();
    if (!d || d.time.length === 0) {
      return false;
    }

    return (
      this.hasNonZeroSeries(d.speed) ||
      this.hasNonZeroSeries(d.elevation) ||
      this.hasAnyNumericExtraMetric(d.extra_metrics)
    );
  });

  public readonly hasDistanceChartData = computed(() => {
    const d = this.recordsDetails();
    if (!d || d.time.length === 0 || d.distance.length === 0) {
      return false;
    }

    const hasDistanceValues = d.distance.some((value) => Number.isFinite(value) && value > 0);
    if (!hasDistanceValues) {
      return false;
    }

    return (
      this.hasNonZeroSeries(d.speed) ||
      this.hasNonZeroSeries(d.elevation) ||
      this.hasAnyNumericExtraMetric(d.extra_metrics)
    );
  });

  public readonly hasClimbs = computed(() => {
    const w = this.workout();
    return w?.climbs && w.climbs.length > 0;
  });

  public readonly hasRouteSegmentMatches = computed(() => {
    const w = this.workout();
    return w?.route_segment_matches && w.route_segment_matches.length > 0;
  });

  public readonly hasRecords = computed(() => {
    const w = this.workout();
    return w?.interval_bests && w.interval_bests.length > 0;
  });

  public readonly hasPowerRecords = computed(() => {
    const w = this.workout();
    return w?.interval_power_bests && w.interval_power_bests.length > 0;
  });

  public readonly hasPlannedWorkout = computed(() => {
    const pw = this.workout()?.planned_workout;
    return Boolean(pw && pw.steps && pw.steps.length > 0);
  });

  public readonly extraMetrics = computed(() => {
    return this.recordsExtraMetrics();
  });

  public readonly hasHeartRateDistribution = computed(() => {
    const metrics = this.recordsDetails()?.extra_metrics?.['hr-zone'];
    return Array.isArray(metrics) && metrics.some((value) => typeof value === 'number');
  });

  public readonly hasPowerDistribution = computed(() => {
    const metrics = this.recordsDetails()?.extra_metrics?.['zone'];
    return Array.isArray(metrics) && metrics.some((value) => typeof value === 'number');
  });

  public readonly hasPowerData = computed(() => {
    const metrics = this.recordsDetails()?.extra_metrics?.['power'];
    return Array.isArray(metrics) && metrics.some((value) => typeof value === 'number');
  });

  public readonly hasZoneCharts = computed(
    () => this.hasHeartRateDistribution() || this.hasPowerDistribution(),
  );

  public readonly userPhotos = computed(() =>
    (this.workout()?.attachments ?? []).filter((att) => att.kind === 'image'),
  );

  public async loadWorkout(id: string | number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getWorkout(id));

      if (response) {
        this.workout.set(response.results);
        void this.loadWorkoutLikes(response.results.public_uuid || response.results.id);
      }
    } catch (err) {
      console.error('Failed to load workout:', err);
      this.error.set(this.translate.instant('Failed to load workout. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public async loadWorkoutLikes(workoutId: string | number): Promise<void> {
    if (!workoutId) {
      this.likes.set([]);
      return;
    }

    this.likesLoading.set(true);
    try {
      const response = await firstValueFrom(this.api.getWorkoutLikes(workoutId));
      this.likes.set(response?.results || []);
    } catch (err) {
      console.error('Failed to load workout likes:', err);
      this.likes.set([]);
    } finally {
      this.likesLoading.set(false);
    }
  }

  public setAttachments(attachments: WorkoutAttachment[]): void {
    this.workout.update((current) => (current ? { ...current, attachments } : current));
  }

  public async toggleLike(): Promise<void> {
    const current = this.workout();
    if (!current || this.likePending()) {
      return;
    }

    this.likePending.set(true);
    try {
      const response = current.liked_by_me
        ? await firstValueFrom(this.api.unlikeWorkout(current.id))
        : await firstValueFrom(this.api.likeWorkout(current.id));
      if (response?.results) {
        this.workout.update((w) =>
          w
            ? {
                ...w,
                liked_by_me: response.results.liked,
                likes_count: response.results.likes_count,
              }
            : w,
        );
        void this.loadWorkoutLikes(current.public_uuid || current.id);
      }
    } catch (err) {
      console.error('Failed to toggle workout like:', err);
    } finally {
      this.likePending.set(false);
    }
  }

  public clearWorkout(): void {
    this.workout.set(null);
    this.likes.set([]);
    this.likesLoading.set(false);
    this.loading.set(false);
    this.error.set(null);
  }

  private hasNonZeroSeries(values: (number | null | undefined)[] | undefined): boolean {
    if (!Array.isArray(values)) {
      return false;
    }

    return values.some(
      (value) => typeof value === 'number' && Number.isFinite(value) && Math.abs(value) > 0,
    );
  }

  private hasAnyNumericExtraMetric(
    extraMetrics: Record<string, (number | null)[]> | undefined,
  ): boolean {
    if (!extraMetrics) {
      return false;
    }

    return Object.values(extraMetrics).some(
      (arr) =>
        Array.isArray(arr) &&
        arr.some((value) => typeof value === 'number' && Number.isFinite(value)),
    );
  }
}

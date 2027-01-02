import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ToursApi, WorkoutsApi } from '../../../../core/services/api';
import { Workout } from '../../../../core/types/workout';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { BaseTable } from '../../../../core/components/base-table/base-table';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { getSportLabel } from '../../../../core/i18n/sport-labels';

const PER_PAGE = 10;

@Component({
  selector: 'app-workout-picker',
  imports: [
    AppIcon,
    BaseTable,
    FormatDatePipe,
    FormatDistancePipe,
    FormatDurationPipe,
    TranslatePipe,
  ],
  templateUrl: './workout-picker.html',
  styleUrl: './workout-picker.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutPicker implements OnInit {
  private toursApi = inject(ToursApi);
  private workoutsApi = inject(WorkoutsApi);
  private translate = inject(TranslateService);

  /** The tour to add the selected workouts to */
  public readonly tourId = input.required<number>();

  /** Workout ids that are already part of the tour (not selectable) */
  public readonly existingWorkoutIds = input<Set<number>>(new Set());

  /** Emitted with the added workout ids when the user confirms */
  public readonly workoutsAdded = output<number[]>();

  /** Emitted when the user dismisses the picker */
  public readonly cancelled = output<void>();

  public readonly workouts = signal<Workout[]>([]);
  public readonly selectedIds = signal<Set<number>>(new Set());
  public readonly loading = signal(false);
  public readonly saving = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly currentPage = signal(1);
  public readonly totalPages = signal(0);
  public readonly totalCount = signal(0);

  public readonly hasSelection = computed(() => this.selectedIds().size > 0);
  public readonly selectionCount = computed(() => this.selectedIds().size);
  public readonly visiblePages = computed<number[]>(() => {
    const total = this.totalPages();
    const current = this.currentPage();
    if (total <= 7) {
      return Array.from({ length: total }, (_, i) => i + 1);
    }
    const pages = new Set<number>([1, total, current - 1, current, current + 1]);
    return [...pages].filter((p) => p >= 1 && p <= total).sort((a, b) => a - b);
  });

  public readonly sportLabel = getSportLabel;

  public ngOnInit(): void {
    void this.load(1);
  }

  public goToPage(page: number): void {
    if (page < 1 || page > this.totalPages()) {
      return;
    }
    void this.load(page);
  }

  public isAlreadyInTour(id: number): boolean {
    return this.existingWorkoutIds().has(id);
  }

  public toggleSelection(id: number | string): void {
    const numericId = typeof id === 'number' ? id : Number(id);
    if (Number.isNaN(numericId) || this.isAlreadyInTour(numericId)) {
      return;
    }
    this.selectedIds.update((selected) => {
      const next = new Set(selected);
      if (next.has(numericId)) {
        next.delete(numericId);
      } else {
        next.add(numericId);
      }
      return next;
    });
  }

  public toggleSelectAll(): void {
    const selectableIds = this.workouts()
      .map((w) => w.id)
      .filter((id) => !this.isAlreadyInTour(id));

    const allSelected = selectableIds.every((id) => this.selectedIds().has(id));
    this.selectedIds.update((selected) => {
      const next = new Set(selected);
      if (allSelected) {
        selectableIds.forEach((id) => next.delete(id));
      } else {
        selectableIds.forEach((id) => next.add(id));
      }
      return next;
    });
  }

  public async confirm(): Promise<void> {
    const ids = Array.from(this.selectedIds());
    if (ids.length === 0 || this.saving()) {
      return;
    }

    this.saving.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(this.toursApi.addTourWorkouts(this.tourId(), ids));
      this.workoutsAdded.emit(ids);
    } catch (err) {
      console.error('Failed to add workouts to tour:', err);
      this.error.set(this.translate.instant('Failed to add workouts to tour. Please try again.'));
      this.saving.set(false);
    }
  }

  public cancel(): void {
    this.cancelled.emit();
  }

  private async load(page: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);
    this.currentPage.set(page);

    try {
      const response = await firstValueFrom(
        this.workoutsApi.getWorkouts({
          page,
          per_page: PER_PAGE,
          order_by: 'date',
          order_dir: 'desc',
        }),
      );

      if (response) {
        this.workouts.set(response.results ?? []);
        this.totalPages.set(response.total_pages);
        this.totalCount.set(response.total_count);
      }
    } catch (err) {
      console.error('Failed to load workouts:', err);
      this.error.set(this.translate.instant('Failed to load workouts. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }
}

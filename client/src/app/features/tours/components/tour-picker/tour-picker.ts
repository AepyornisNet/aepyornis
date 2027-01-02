import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  OnInit,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { firstValueFrom } from 'rxjs';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ToursApi } from '../../../../core/services/api';
import { Tour } from '../../../../core/types/tour';

const PER_PAGE = 20;

@Component({
  selector: 'app-tour-picker',
  imports: [FormsModule, TranslatePipe],
  templateUrl: './tour-picker.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourPicker implements OnInit {
  private toursApi = inject(ToursApi);
  private translate = inject(TranslateService);

  /** Workout ids to add to the selected tour */
  public readonly workoutIds = input.required<number[]>();

  /** Emitted when workouts were added to a tour */
  public readonly workoutsAdded = output<void>();

  /** Emitted when the user dismisses the picker */
  public readonly cancelled = output<void>();

  public readonly tours = signal<Tour[]>([]);
  public readonly selectedTourId = signal<number | null>(null);
  public readonly loading = signal(false);
  public readonly saving = signal(false);
  public readonly error = signal<string | null>(null);

  public ngOnInit(): void {
    void this.loadTours();
  }

  public async confirm(): Promise<void> {
    const tourId = this.selectedTourId();
    if (tourId === null || this.saving()) {
      return;
    }

    this.saving.set(true);
    this.error.set(null);

    try {
      await firstValueFrom(this.toursApi.addTourWorkouts(tourId, this.workoutIds()));
      this.workoutsAdded.emit();
    } catch (err) {
      console.error('Failed to add workouts to tour:', err);
      this.error.set(this.translate.instant('Failed to add workouts to tour. Please try again.'));
      this.saving.set(false);
    }
  }

  public cancel(): void {
    this.cancelled.emit();
  }

  private async loadTours(): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(
        this.toursApi.getTours({ page: 1, per_page: PER_PAGE }),
      );
      this.tours.set(response?.results ?? []);
    } catch (err) {
      console.error('Failed to load tours:', err);
      this.error.set(this.translate.instant('Failed to load tours. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }
}

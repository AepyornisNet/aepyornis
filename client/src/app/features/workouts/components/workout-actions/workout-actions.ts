import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';

import { Router, RouterLink } from '@angular/router';
import {
  NgbDropdown,
  NgbDropdownItem,
  NgbDropdownMenu,
  NgbDropdownToggle,
} from '@ng-bootstrap/ng-bootstrap';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { Workout, WorkoutDetail } from '../../../../core/types/workout';
import { TranslatePipe } from '@ngx-translate/core';
import { saveHttpResponse } from '../../../../core/utils/file-saver';

@Component({
  selector: 'app-workout-actions',
  imports: [
    AppIcon,
    TranslatePipe,
    RouterLink,
    NgbDropdown,
    NgbDropdownToggle,
    NgbDropdownMenu,
    NgbDropdownItem,
  ],
  templateUrl: './workout-actions.html',
  styleUrl: './workout-actions.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutActions {
  public readonly workout = input.required<Workout | WorkoutDetail>();
  public readonly hasMapData = input<boolean>(false);

  public readonly workoutUpdated = output<Workout>();
  public readonly workoutDeleted = output<void>();

  protected api = inject(Api);
  protected router = inject(Router);

  public readonly showDeleteConfirm = signal(false);
  public readonly isProcessing = signal(false);
  public readonly errorMessage = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);

  public toggleLock(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.toggleWorkoutLock(this.workout().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        this.workoutUpdated.emit(response.results);
        const message = response.results.locked ? 'Workout locked' : 'Workout unlocked';
        this.successMessage.set(message);
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to toggle lock: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public download(): void {
    if (this.isProcessing() || !this.workout().has_file) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.downloadWorkout(this.workout().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        saveHttpResponse(response, 'workout.gpx');
        this.successMessage.set('Download started');
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to download: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public edit(): void {
    this.router.navigate(['/workouts', this.workout().id, 'edit']);
  }

  public republish(): void {
    if (this.isProcessing() || this.workout().is_remote) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.republishWorkout(this.workout().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        this.successMessage.set(response.results.message);
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to republish: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public refresh(): void {
    if (this.isProcessing() || !this.workout().has_file) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.refreshWorkout(this.workout().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        this.successMessage.set(response.results.message);
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to refresh: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public confirmDelete(): void {
    this.showDeleteConfirm.set(true);
  }

  public cancelDelete(): void {
    this.showDeleteConfirm.set(false);
  }

  public delete(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.deleteWorkout(this.workout().id).subscribe({
      next: () => {
        this.isProcessing.set(false);
        this.showDeleteConfirm.set(false);
        this.workoutDeleted.emit();
        this.router.navigate(['/workouts']);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to delete: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }
}

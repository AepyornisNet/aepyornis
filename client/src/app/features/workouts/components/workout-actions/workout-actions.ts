import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  NgbDropdown,
  NgbDropdownItem,
  NgbDropdownMenu,
  NgbDropdownToggle,
} from '@ng-bootstrap/ng-bootstrap';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { Workout, WorkoutDetail } from '../../../../core/types/workout';
import { createActionRunner } from '../../../../core/utils/feedback';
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
  private translate = inject(TranslateService);
  private readonly actions = createActionRunner();

  public readonly showDeleteConfirm = signal(false);
  public readonly isProcessing = this.actions.isProcessing;
  public readonly errorMessage = this.actions.errorMessage;
  public readonly successMessage = this.actions.successMessage;

  public toggleLock(): void {
    this.actions.run(this.api.toggleWorkoutLock(this.workout().id), {
      onSuccess: (response) => {
        this.workoutUpdated.emit(response.results);
        return this.translate.instant(
          response.results.locked ? 'Workout locked' : 'Workout unlocked',
        );
      },
      errorPrefix: this.translate.instant('Failed to toggle lock'),
    });
  }

  public download(): void {
    if (!this.workout().has_file) {
      return;
    }

    this.actions.run(this.api.downloadWorkout(this.workout().id), {
      onSuccess: (response) => {
        saveHttpResponse(response, 'workout.gpx');
        return this.translate.instant('Download started');
      },
      errorPrefix: this.translate.instant('Failed to download'),
    });
  }

  public edit(): void {
    this.router.navigate(['/workouts', this.workout().id, 'edit']);
  }

  public republish(): void {
    if (this.workout().is_remote) {
      return;
    }

    this.actions.run(this.api.republishWorkout(this.workout().id), {
      onSuccess: (response) => response.results.message,
      errorPrefix: this.translate.instant('Failed to republish'),
    });
  }

  public refresh(): void {
    if (!this.workout().has_file) {
      return;
    }

    this.actions.run(this.api.refreshWorkout(this.workout().id), {
      onSuccess: (response) => response.results.message,
      errorPrefix: this.translate.instant('Failed to refresh'),
    });
  }

  public confirmDelete(): void {
    this.showDeleteConfirm.set(true);
  }

  public cancelDelete(): void {
    this.showDeleteConfirm.set(false);
  }

  public delete(): void {
    this.actions.run(this.api.deleteWorkout(this.workout().id), {
      onSuccess: () => {
        this.showDeleteConfirm.set(false);
        this.workoutDeleted.emit();
        this.router.navigate(['/workouts']);
      },
      errorPrefix: this.translate.instant('Failed to delete'),
    });
  }
}

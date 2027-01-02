import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
  TemplateRef,
  viewChild,
} from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { NgbModal, NgbModalRef } from '@ng-bootstrap/ng-bootstrap';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { ToursApi } from '../../../../core/services/api';
import { Tour, TourStats } from '../../../../core/types/tour';
import { Workout } from '../../../../core/types/workout';
import { HeatmapTrack } from '../../../../core/types/statistics';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { trackColor as coreTrackColor } from '../../../../core/utils/colors';
import { formatCompactDuration } from '../../../../core/utils/formatters';
import { TourMapComponent } from '../../components/tour-map/tour-map';
import { WorkoutPicker } from '../../components/workout-picker/workout-picker';

@Component({
  selector: 'app-tour-detail',
  imports: [
    AppIcon,
    FormatDatePipe,
    FormatDistancePipe,
    FormatElevationPipe,
    RouterLink,
    TourMapComponent,
    TranslatePipe,
    WorkoutPicker,
  ],
  templateUrl: './tour-detail.html',
  styleUrl: './tour-detail.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TourDetailPage implements OnInit {
  private api = inject(ToursApi);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private translate = inject(TranslateService);
  private modalService = inject(NgbModal);

  public readonly addWorkoutsModalTemplate = viewChild<TemplateRef<unknown>>('addWorkoutsModal');
  private activeModalRef?: NgbModalRef;

  public readonly tourId = signal<number | null>(null);
  public readonly existingWorkoutIds = computed(() => new Set(this.workouts().map((w) => w.id)));

  public readonly tour = signal<Tour | null>(null);
  public readonly workouts = signal<Workout[]>([]);
  public readonly tracks = signal<HeatmapTrack[]>([]);
  public readonly loading = signal(true);
  public readonly error = signal<string | null>(null);

  public readonly stats = computed<TourStats | null>(() => this.tour()?.stats ?? null);

  public readonly sportLabel = getSportLabel;

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public trackColor(index: number): string {
    return coreTrackColor(index);
  }

  public ngOnInit(): void {
    const id = Number(this.route.snapshot.paramMap.get('id'));
    if (!Number.isNaN(id)) {
      this.tourId.set(id);
      void this.loadTour(id);
    } else {
      this.loading.set(false);
      this.error.set(this.translate.instant('Tour not found.'));
    }
  }

  public openAddWorkoutsModal(): void {
    const template = this.addWorkoutsModalTemplate();
    if (template) {
      this.activeModalRef = this.modalService.open(template, {
        centered: true,
        size: 'lg',
      });
    }
  }

  public onWorkoutsAdded(): void {
    this.activeModalRef?.close();
    const id = this.tourId();
    if (id !== null) {
      void this.loadTour(id);
    }
  }

  public async removeWorkout(workoutId: number): Promise<void> {
    const id = this.tourId();
    if (id === null) {
      return;
    }

    try {
      await firstValueFrom(this.api.removeTourWorkouts(id, [workoutId]));
      await this.loadTour(id);
    } catch (err) {
      console.error('Failed to remove workout from tour:', err);
      this.error.set(
        this.translate.instant('Failed to remove workout from tour. Please try again.'),
      );
    }
  }

  private async loadTour(id: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const detail = await firstValueFrom(this.api.getTour(id));
      if (detail?.results) {
        this.tour.set(detail.results);
        this.workouts.set(detail.workouts ?? []);
      }

      try {
        const tracksResponse = await firstValueFrom(this.api.getTourTracks(id));
        this.tracks.set(tracksResponse?.results ?? []);
      } catch (err) {
        console.warn('Failed to load tour tracks:', err);
      }
    } catch (err) {
      console.error('Failed to load tour:', err);
      this.error.set(this.translate.instant('Failed to load tour. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public goBack(): void {
    this.router.navigate(['/tours']);
  }
}

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { form, FormField, FormRoot, max, min, required, validate } from '@angular/forms/signals';
import { ActivatedRoute, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { EquipmentApi, ProfileApi, WorkoutsApi } from '../../../../core/services/api';
import { Equipment } from '../../../../core/types/equipment';
import {
  ALL_METRIC_KEYS,
  defaultMetricPreferences,
  hasUnstoredWithOriginalFile,
  MetricKey,
  MetricPreferences,
  MetricVisibility,
  normalizeMetricPreferences,
} from '../../../../core/types/user';
import { WorkoutAttachment } from '../../../../core/types/workout';
import {
  getWorkoutTypeConfig,
  WORKOUT_TYPES,
  WorkoutTypeConfig,
} from '../../../../core/types/workout-types';
import { extractApiError } from '../../../../core/utils/api-error';
import { WorkoutFileUploadForm } from '../../components/workout-file-upload-form/workout-file-upload-form';
import { WorkoutPhotosComponent } from '../../components/workout-photos/workout-photos';

@Component({
  selector: 'app-workout-create',
  imports: [
    AppIcon,
    FormField,
    FormRoot,
    FormsModule,
    TranslatePipe,
    WorkoutFileUploadForm,
    WorkoutPhotosComponent,
  ],
  templateUrl: './workout-create.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutCreate implements OnInit {
  private readonly workoutsApi = inject(WorkoutsApi);
  private readonly equipmentApi = inject(EquipmentApi);
  private readonly profileApi = inject(ProfileApi);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly translate = inject(TranslateService);

  // Create mode tab ('upload' | 'manual')
  public readonly createMode = signal<'upload' | 'manual'>('upload');

  // Edit mode
  public readonly editMode = signal(false);
  public readonly workoutId = signal<number | null>(null);
  public readonly attachments = signal<WorkoutAttachment[]>([]);

  // State
  public readonly loading = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly success = signal<string | null>(null);

  // Equipment list
  public readonly equipment = signal<Equipment[]>([]);

  public readonly defaultVisibility = signal<'' | 'followers' | 'public'>('followers');
  public readonly metricKeys = ALL_METRIC_KEYS;
  public readonly hasOriginalFile = signal(false);
  public readonly storeOriginalFile = signal(true);
  public readonly metricPreferences = signal<MetricPreferences>(defaultMetricPreferences());
  private readonly initialMetricPreferences = signal<MetricPreferences>(defaultMetricPreferences());
  public readonly purgeDisabledData = signal(false);
  public readonly showOriginalFileWarning = computed(() =>
    hasUnstoredWithOriginalFile(this.storeOriginalFile(), this.metricPreferences()),
  );
  public readonly willPurgeOriginalFile = computed(
    () => !this.storeOriginalFile() && this.hasOriginalFile(),
  );
  public readonly newlyDisabledMetricKeys = computed<MetricKey[]>(() => {
    const initial = this.initialMetricPreferences();
    const current = this.metricPreferences();
    return this.metricKeys.filter((key) => initial[key].store && !current[key].store);
  });
  public readonly showPurgeOption = computed(
    () => this.willPurgeOriginalFile() || this.newlyDisabledMetricKeys().length > 0,
  );
  public readonly purgeLabel = computed<string>(() => {
    const purgeFile = this.willPurgeOriginalFile();
    const metrics = this.newlyDisabledMetricKeys()
      .map((key) => this.translate.instant(this.metricLabel(key)))
      .join(', ');

    if (purgeFile && metrics) {
      return this.translate.instant('Permanently purge {{metrics}} and original file on save', {
        metrics,
      });
    }
    if (purgeFile) {
      return this.translate.instant('Permanently purge original file on save');
    }
    return this.translate.instant('Permanently purge {{metrics}} data on save', { metrics });
  });

  public readonly pendingManualPhotos = signal<File[]>([]);

  // Manual form
  private readonly _manualWorkoutType = signal<string>('');
  public readonly manualWorkoutType = computed(() => this._manualWorkoutType());
  public readonly manualFormVisible = computed(() => this._manualWorkoutType() !== '');

  // Computed properties for conditional field display
  public readonly workoutTypeConfig = computed<WorkoutTypeConfig | undefined>(() => {
    const type = this.manualWorkoutType();
    return type ? getWorkoutTypeConfig(type) : undefined;
  });

  public readonly showLocation = computed(() => this.workoutTypeConfig()?.location ?? false);
  public readonly showDistance = computed(() => this.workoutTypeConfig()?.distance ?? false);
  public readonly showDuration = computed(() => this.workoutTypeConfig()?.duration ?? false);
  public readonly showRepetitions = computed(() => this.workoutTypeConfig()?.repetition ?? false);
  public readonly showWeight = computed(() => this.workoutTypeConfig()?.weight ?? false);
  public readonly showCustomType = computed(() => this.manualWorkoutType() === 'other');

  // Available workout types
  public readonly workoutTypes = WORKOUT_TYPES;

  public readonly manualWorkoutModel = signal({
    name: '',
    date: this.getDefaultDateTime(),
    visibility: '' as '' | 'followers' | 'public',
    location: '',
    duration_hours: 0,
    duration_minutes: 0,
    duration_seconds: 0,
    distance: 0,
    repetitions: 0,
    weight: 0,
    notes: '',
    custom_type: '',
    equipment_ids: [] as number[],
  });

  public readonly manualSignalForm = form(
    this.manualWorkoutModel,
    (s) => {
      required(s.name);
      required(s.date);
      required(s.duration_hours);
      min(s.duration_hours, 0);
      required(s.duration_minutes);
      min(s.duration_minutes, 0);
      max(s.duration_minutes, 59);
      required(s.duration_seconds);
      min(s.duration_seconds, 0);
      max(s.duration_seconds, 59);
      required(s.distance);
      min(s.distance, 0);
      required(s.repetitions);
      min(s.repetitions, 0);
      required(s.weight);
      min(s.weight, 0);
      validate(s.custom_type, ({ value }) => {
        if (this.showCustomType() && !value().trim()) {
          return {
            kind: 'required',
            message: this.translate.instant('Custom type is required'),
          };
        }
        return null;
      });
    },
    {
      submission: {
        action: async () => {
          await this.submitManualWorkout();
        },
      },
    },
  );

  public ngOnInit(): void {
    const id = this.route.snapshot.paramMap.get('id');
    if (id) {
      this.editMode.set(true);
      this.workoutId.set(parseInt(id, 10));
      this.loadWorkoutForEdit(parseInt(id, 10));
    } else {
      this.loadDefaultWorkoutVisibility();
    }
    this.loadEquipment();
  }

  private async loadDefaultWorkoutVisibility(): Promise<void> {
    try {
      const profileResponse = await firstValueFrom(this.profileApi.getProfile());
      const defaultVisibility = (profileResponse?.results?.profile?.default_workout_visibility ??
        'followers') as '' | 'followers' | 'public';
      this.defaultVisibility.set(defaultVisibility);
      this.manualWorkoutModel.update((m) => ({ ...m, visibility: defaultVisibility }));
    } catch (err) {
      console.error('Failed to load default workout visibility:', err);
    }
  }

  public async loadWorkoutForEdit(id: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.workoutsApi.getWorkout(id));

      if (response && response.results) {
        const workout = response.results;
        this.attachments.set(workout.attachments || []);
        this._manualWorkoutType.set(workout.type);

        const date = new Date(workout.date);
        const formattedDate = this.formatDateTimeLocal(date);

        const totalSeconds = workout.total_duration || 0;
        const durationHours = Math.floor(totalSeconds / 3600);
        const durationMinutes = Math.floor((totalSeconds % 3600) / 60);
        const durationSeconds = totalSeconds % 60;

        const normalizedPrefs = normalizeMetricPreferences(workout.metric_preferences);
        this.hasOriginalFile.set(Boolean(workout.has_file));
        this.storeOriginalFile.set(workout.store_original_file ?? true);
        this.initialMetricPreferences.set(normalizedPrefs);
        this.metricPreferences.set(normalizedPrefs);
        this.purgeDisabledData.set(false);

        this.manualWorkoutModel.set({
          name: workout.name || '',
          date: formattedDate,
          visibility: (workout.visibility ?? '') as '' | 'followers' | 'public',
          location: workout.address_string || '',
          duration_hours: durationHours,
          duration_minutes: durationMinutes,
          duration_seconds: durationSeconds,
          distance: workout.total_distance ? workout.total_distance / 1000 : 0,
          repetitions: workout.total_repetitions || 0,
          weight: workout.total_weight || 0,
          notes: workout.notes || '',
          custom_type: workout.custom_type || '',
          equipment_ids: workout.equipment?.map((e) => e.id) || [],
        });
      }
    } catch (err) {
      console.error('Failed to load workout:', err);
      this.error.set(this.translate.instant('Failed to load workout. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  private getDefaultDateTime(): string {
    return this.formatDateTimeLocal(new Date());
  }

  private formatDateTimeLocal(date: Date): string {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, '0');
    const day = String(date.getDate()).padStart(2, '0');
    const hours = String(date.getHours()).padStart(2, '0');
    const minutes = String(date.getMinutes()).padStart(2, '0');
    return `${year}-${month}-${day}T${hours}:${minutes}`;
  }

  private getTimezone(): string {
    return Intl.DateTimeFormat().resolvedOptions().timeZone;
  }

  public onAttachmentsChanged(attachments: WorkoutAttachment[]): void {
    this.attachments.set(attachments);
  }

  public async loadEquipment(): Promise<void> {
    try {
      const response = await firstValueFrom(
        this.equipmentApi.getEquipment({ page: 1, per_page: 100 }),
      );
      if (response) {
        this.equipment.set(response.results);
      }
    } catch (err) {
      console.error('Failed to load equipment:', err);
    }
  }

  private extractWorkoutApiError(err: unknown): string | null {
    return extractApiError(err, {
      codeMapper: (code) => {
        if (code === 'workout_already_exists') {
          return this.translate.instant('A workout with the same start time already exists.');
        }
        return null;
      },
    });
  }

  // Manual form handlers
  public updateManualWorkoutType(value: string): void {
    this._manualWorkoutType.set(value);
    if (value && !this.editMode()) {
      const sportName = this.translate.instant(getSportLabel(value));
      const shortDate = new Date().toLocaleDateString();
      this.manualWorkoutModel.update((m) => ({
        ...m,
        name: m.name.trim() ? m.name : `${sportName} — ${shortDate}`,
      }));
    }
  }

  public toggleEquipment(equipmentId: number): void {
    this.manualWorkoutModel.update((m) => {
      const currentIds = [...m.equipment_ids];
      const index = currentIds.indexOf(equipmentId);
      if (index > -1) {
        currentIds.splice(index, 1);
      } else {
        currentIds.push(equipmentId);
      }
      return { ...m, equipment_ids: currentIds };
    });
  }

  public isEquipmentSelected(equipmentId: number): boolean {
    return this.manualWorkoutModel().equipment_ids.includes(equipmentId);
  }

  public async submitManualWorkout(): Promise<void> {
    if (this.loading()) {
      return;
    }
    const type = this._manualWorkoutType();

    if (!type) {
      this.error.set(this.translate.instant('Please select a workout type'));
      return;
    }

    if (this.manualSignalForm().invalid()) {
      this.error.set(this.translate.instant('Please fill in all required fields'));
      return;
    }

    this.loading.set(true);
    this.error.set(null);
    this.success.set(null);

    try {
      const formValue = this.manualWorkoutModel();
      const workoutData: {
        name: string;
        date: string;
        timezone: string;
        type: string;
        visibility: '' | 'followers' | 'public';
        notes: string;
        equipment_ids: number[];
        location?: string;
        duration_hours?: number;
        duration_minutes?: number;
        duration_seconds?: number;
        distance?: number;
        repetitions?: number;
        weight?: number;
        custom_type?: string;
        store_original_file?: boolean;
        metric_preferences?: MetricPreferences;
        purge_disabled_data?: boolean;
      } = {
        name: formValue.name,
        date: formValue.date,
        timezone: this.getTimezone(),
        type,
        visibility: formValue.visibility,
        notes: formValue.notes,
        equipment_ids: formValue.equipment_ids,
        store_original_file: this.storeOriginalFile(),
        metric_preferences: this.metricPreferences(),
        purge_disabled_data:
          this.editMode() && this.showPurgeOption() ? this.purgeDisabledData() : undefined,
      };

      if (this.showLocation()) {
        workoutData.location = formValue.location;
      }

      if (this.showDuration()) {
        workoutData.duration_hours = formValue.duration_hours;
        workoutData.duration_minutes = formValue.duration_minutes;
        workoutData.duration_seconds = formValue.duration_seconds;
      }

      if (this.showDistance()) {
        workoutData.distance = formValue.distance;
      }

      if (this.showRepetitions()) {
        workoutData.repetitions = formValue.repetitions;
      }

      if (this.showWeight()) {
        workoutData.weight = formValue.weight;
      }

      if (this.showCustomType()) {
        workoutData.custom_type = formValue.custom_type;
      }

      const response = this.editMode()
        ? await firstValueFrom(this.workoutsApi.updateWorkout(this.workoutId()!, workoutData))
        : await firstValueFrom(this.workoutsApi.createWorkoutManual(workoutData));

      if (response) {
        if (!this.editMode() && this.pendingManualPhotos().length > 0) {
          try {
            await firstValueFrom(
              this.workoutsApi.uploadWorkoutAttachments(
                response.results.id,
                this.pendingManualPhotos(),
              ),
            );
            this.pendingManualPhotos.set([]);
          } catch (uploadErr) {
            console.error('Failed to upload workout photos:', uploadErr);
            this.error.set(
              this.translate.instant(
                'Workout created, but uploading some photos failed. You can retry on the edit page.',
              ),
            );
          }
        }

        this.success.set(
          this.editMode()
            ? this.translate.instant('Workout updated successfully')
            : this.translate.instant('Workout created successfully'),
        );
        setTimeout(() => {
          this.router.navigate(['/workouts', response.results.public_uuid || response.results.id]);
        }, 1500);
      }
    } catch (err) {
      console.error(`Failed to ${this.editMode() ? 'update' : 'create'} workout:`, err);
      const apiError = this.extractWorkoutApiError(err);
      const fallbackError = this.editMode()
        ? this.translate.instant('Failed to update workout. Please try again.')
        : this.translate.instant('Failed to create workout. Please try again.');

      this.error.set(apiError || fallbackError);
    } finally {
      this.loading.set(false);
    }
  }

  public navigateToWorkouts(): void {
    this.router.navigate(['/workouts']);
  }

  public setMetricStore(key: MetricKey, store: boolean): void {
    this.metricPreferences.update((prefs) => ({
      ...prefs,
      [key]: { ...prefs[key], store },
    }));
  }

  public setMetricVisibility(key: MetricKey, visibility: MetricVisibility): void {
    this.metricPreferences.update((prefs) => ({
      ...prefs,
      [key]: { ...prefs[key], visibility },
    }));
  }

  public metricLabel(key: MetricKey): string {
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
}

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { form, FormField, FormRoot, max, min, required, validate } from '@angular/forms/signals';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { Api } from '../../../../core/services/api';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import {
  FileUploadList,
  UploadFileItem,
} from '../../../../core/components/file-upload-list/file-upload-list';
import { Equipment } from '../../../../core/types/equipment';
import { WorkoutAttachment } from '../../../../core/types/workout';
import { WorkoutPhotosComponent } from '../../components/workout-photos/workout-photos';
import {
  ALL_METRIC_KEYS,
  defaultMetricPreferences,
  hasUnstoredWithOriginalFile,
  MetricKey,
  MetricPreferences,
  MetricVisibility,
  normalizeMetricPreferences,
} from '../../../../core/types/user';
import {
  getWorkoutTypeConfig,
  WORKOUT_TYPES,
  WorkoutTypeConfig,
} from '../../../../core/types/workout-types';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';

type PerFileUploadConfig = {
  type: string;
  visibility: '' | 'followers' | 'public';
  notes: string;
  photos: File[];
};

type FileUploadResultItem = {
  filename: string;
  status: 'success' | 'warning' | 'error';
  message: string;
  workoutId?: string | number;
};

@Component({
  selector: 'app-workout-create',
  imports: [
    AppIcon,
    FormField,
    FormRoot,
    FormsModule,
    FileUploadList,
    RouterLink,
    WorkoutPhotosComponent,
    TranslatePipe,
  ],
  templateUrl: './workout-create.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutCreate implements OnInit {
  private api = inject(Api);
  private router = inject(Router);
  private route = inject(ActivatedRoute);
  private translate = inject(TranslateService);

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
  public readonly storeOriginalFile = signal(true);
  public readonly metricPreferences = signal<MetricPreferences>(defaultMetricPreferences());
  public readonly purgeDisabledData = signal(false);
  public readonly showOriginalFileWarning = computed(() =>
    hasUnstoredWithOriginalFile(this.storeOriginalFile(), this.metricPreferences()),
  );

  // File upload form
  public readonly uploadFiles = signal<UploadFileItem[]>([]);
  public readonly pendingFilePhotos = signal<File[]>([]);
  public readonly perFileConfigs = signal<Map<File, PerFileUploadConfig>>(new Map());
  public readonly uploadResults = signal<FileUploadResultItem[]>([]);
  public readonly pendingManualPhotos = signal<File[]>([]);
  public readonly fileUploadModel = signal({
    type: 'auto',
    visibility: 'followers' as '' | 'followers' | 'public',
    notes: '',
  });

  public readonly fileUploadSignalForm = form(this.fileUploadModel, {
    submission: {
      action: async () => {
        this.submitFileUpload();
      },
    },
  });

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
          this.submitManualWorkout();
        },
      },
    },
  );

  public ngOnInit(): void {
    // Check if we're in edit mode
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
      const profileResponse = await firstValueFrom(this.api.getProfile());
      const defaultVisibility = (profileResponse?.results?.profile?.default_workout_visibility ??
        'followers') as '' | 'followers' | 'public';
      this.defaultVisibility.set(defaultVisibility);
      this.manualWorkoutModel.update((m) => ({ ...m, visibility: defaultVisibility }));
      this.fileUploadModel.update((m) => ({ ...m, visibility: defaultVisibility }));
    } catch (err) {
      console.error('Failed to load default workout visibility:', err);
    }
  }

  public async loadWorkoutForEdit(id: number): Promise<void> {
    this.loading.set(true);
    this.error.set(null);

    try {
      const response = await firstValueFrom(this.api.getWorkout(id));

      if (response && response.results) {
        const workout = response.results;
        this.attachments.set(workout.attachments || []);

        // Set manual workout type
        this._manualWorkoutType.set(workout.type);

        // Parse date to local datetime format
        const date = new Date(workout.date);
        const year = date.getFullYear();
        const month = String(date.getMonth() + 1).padStart(2, '0');
        const day = String(date.getDate()).padStart(2, '0');
        const hours = String(date.getHours()).padStart(2, '0');
        const minutes = String(date.getMinutes()).padStart(2, '0');
        const formattedDate = `${year}-${month}-${day}T${hours}:${minutes}`;

        // Calculate duration components from total_duration (in seconds)
        const totalSeconds = workout.total_duration || 0;
        const durationHours = Math.floor(totalSeconds / 3600);
        const durationMinutes = Math.floor((totalSeconds % 3600) / 60);
        const durationSeconds = totalSeconds % 60;

        this.storeOriginalFile.set(workout.store_original_file ?? true);
        this.metricPreferences.set(normalizeMetricPreferences(workout.metric_preferences));
        this.purgeDisabledData.set(false);

        // Update form with workout data
        this.manualWorkoutModel.set({
          name: workout.name || '',
          date: formattedDate,
          visibility: (workout.visibility ?? '') as '' | 'followers' | 'public',
          location: workout.address_string || '',
          duration_hours: durationHours,
          duration_minutes: durationMinutes,
          duration_seconds: durationSeconds,
          distance: workout.total_distance ? workout.total_distance / 1000 : 0, // Convert meters to km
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
    const now = new Date();
    const year = now.getFullYear();
    const month = String(now.getMonth() + 1).padStart(2, '0');
    const day = String(now.getDate()).padStart(2, '0');
    const hours = String(now.getHours()).padStart(2, '0');
    const minutes = String(now.getMinutes()).padStart(2, '0');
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
      const response = await firstValueFrom(this.api.getEquipment({ page: 1, per_page: 100 }));
      if (response) {
        this.equipment.set(response.results);
      }
    } catch (err) {
      console.error('Failed to load equipment:', err);
    }
  }

  public getFileConfig(file: File): PerFileUploadConfig {
    return (
      this.perFileConfigs().get(file) ?? {
        type: 'auto',
        visibility: this.defaultVisibility(),
        notes: '',
        photos: [],
      }
    );
  }

  public updateFileConfig(file: File, patch: Partial<PerFileUploadConfig>): void {
    this.perFileConfigs.update((prev) => {
      const next = new Map(prev);
      const current = next.get(file) ?? {
        type: 'auto',
        visibility: this.defaultVisibility(),
        notes: '',
        photos: [],
      };
      next.set(file, { ...current, ...patch });
      return next;
    });
  }

  public async submitFileUpload(): Promise<void> {
    if (this.loading()) {
      return;
    }
    const files = this.uploadFiles();
    if (files.length === 0) {
      this.error.set(this.translate.instant('Please select at least one file'));
      return;
    }

    this.loading.set(true);
    this.error.set(null);
    this.success.set(null);
    this.uploadResults.set([]);

    try {
      const createdWorkouts: { id: number; public_uuid?: string; name: string }[] = [];
      const results: FileUploadResultItem[] = [];
      const succeededFiles = new Set<File>();
      let hasWarnings = false;
      let hasErrors = false;

      const uploadEntries =
        files.length === 1
          ? [
              {
                item: files[0],
                type: this.fileUploadModel().type,
                visibility: this.fileUploadModel().visibility,
                notes: this.fileUploadModel().notes,
                photos: this.pendingFilePhotos(),
              },
            ]
          : files.map((item) => {
              const cfg = this.getFileConfig(item.file);
              return {
                item,
                type: cfg.type,
                visibility: cfg.visibility,
                notes: cfg.notes,
                photos: cfg.photos,
              };
            });

      for (const entry of uploadEntries) {
        const displayName = entry.item.name.trim() || entry.item.file.name;
        const formData = new FormData();
        formData.append('file', entry.item.file);
        formData.append('name', entry.item.name.trim());
        formData.append('type', entry.type === 'auto' ? '' : entry.type);
        formData.append('visibility', entry.visibility);
        formData.append('notes', entry.notes);

        try {
          const response = await firstValueFrom(this.api.createWorkoutFromFile(formData));
          const created = response?.results ?? [];
          createdWorkouts.push(...created);
          succeededFiles.add(entry.item.file);

          let photoFailed = false;
          if (entry.photos.length > 0 && created.length > 0) {
            for (const workout of created) {
              try {
                await firstValueFrom(this.api.uploadWorkoutAttachments(workout.id, entry.photos));
              } catch (uploadErr) {
                console.error('Failed to upload workout photos:', uploadErr);
                photoFailed = true;
              }
            }
          }

          if (photoFailed) {
            hasWarnings = true;
            results.push({
              filename: displayName,
              status: 'warning',
              message: this.translate.instant(
                'Workout created, but uploading some photos failed. You can retry on the edit page.',
              ),
              workoutId: created.length === 1 ? created[0].public_uuid || created[0].id : undefined,
            });
          } else {
            results.push({
              filename: displayName,
              status: 'success',
              message: this.translate.instant('Uploaded successfully'),
              workoutId: created.length === 1 ? created[0].public_uuid || created[0].id : undefined,
            });
          }
        } catch (fileErr) {
          console.error('Failed to upload workout file:', entry.item.file.name, fileErr);
          hasErrors = true;
          results.push({
            filename: displayName,
            status: 'error',
            message:
              this.extractApiError(fileErr) ||
              this.translate.instant('Failed to upload workouts. Please try again.'),
          });
        }
      }

      this.uploadResults.set(results);

      if (createdWorkouts.length > 0) {
        this.success.set(
          this.translate.instant('Successfully created {{count}} workout(s)', {
            count: createdWorkouts.length,
          }),
        );
      }

      if (hasErrors) {
        const failedCount = results.filter((r) => r.status === 'error').length;
        this.error.set(
          files.length === 1
            ? results[0].message
            : this.translate.instant('{{count}} file(s) failed to upload. See details below.', {
                count: failedCount,
              }),
        );
      } else if (hasWarnings) {
        this.error.set(
          this.translate.instant(
            'Workout created, but uploading some photos failed. You can retry on the edit page.',
          ),
        );
      }

      if (succeededFiles.size > 0) {
        this.uploadFiles.update((prev) => prev.filter((item) => !succeededFiles.has(item.file)));
        this.perFileConfigs.update((prev) => {
          const next = new Map(prev);
          for (const f of succeededFiles) {
            next.delete(f);
          }
          return next;
        });
      }

      if (!hasErrors && !hasWarnings) {
        this.pendingFilePhotos.set([]);
        this.fileUploadModel.set({
          type: 'auto',
          visibility: this.defaultVisibility(),
          notes: '',
        });
        const target =
          createdWorkouts.length === 1
            ? ['/workouts', createdWorkouts[0].public_uuid || createdWorkouts[0].id]
            : ['/workouts'];
        setTimeout(() => {
          this.router.navigate(target);
        }, 1500);
      }
    } finally {
      this.loading.set(false);
    }
  }

  private extractApiError(err: unknown): string | null {
    if (err instanceof HttpErrorResponse) {
      const apiErrorCodes = err.error?.error_codes;
      if (Array.isArray(apiErrorCodes) && apiErrorCodes.length > 0) {
        const mapped = this.mapApiErrorCode(apiErrorCodes[0]);
        if (mapped) {
          return mapped;
        }
      }

      const apiErrors = err.error?.errors;
      if (Array.isArray(apiErrors) && apiErrors.length > 0) {
        return apiErrors[0];
      }

      if (typeof err.error === 'string' && err.error.length > 0) {
        return err.error;
      }

      if (typeof err.message === 'string' && err.message.length > 0) {
        return err.message;
      }
    }

    return null;
  }

  private mapApiErrorCode(code: string): string | null {
    switch (code) {
      case 'workout_already_exists':
        return this.translate.instant('A workout with the same start time already exists.');
      default:
        return null;
    }
  }

  // Manual form handlers
  public updateManualWorkoutType(value: string): void {
    this._manualWorkoutType.set(value);
    // Pre-fill name with workout type and timestamp
    if (value) {
      const now = new Date();
      const timestamp = now.toISOString();
      const displayName = value.replace(/-/g, ' ');
      this.manualWorkoutModel.update((m) => ({ ...m, name: `${displayName} - ${timestamp}` }));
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
        purge_disabled_data: this.editMode() ? this.purgeDisabledData() : undefined,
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

      let response;
      if (this.editMode()) {
        // Update existing workout
        response = await firstValueFrom(this.api.updateWorkout(this.workoutId()!, workoutData));
      } else {
        // Create new workout
        response = await firstValueFrom(this.api.createWorkoutManual(workoutData));
      }

      if (response) {
        if (!this.editMode() && this.pendingManualPhotos().length > 0) {
          try {
            await firstValueFrom(
              this.api.uploadWorkoutAttachments(response.results.id, this.pendingManualPhotos()),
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
        // Navigate to workout detail after a short delay
        setTimeout(() => {
          this.router.navigate(['/workouts', response.results.public_uuid || response.results.id]);
        }, 1500);
      }
    } catch (err) {
      console.error(`Failed to ${this.editMode() ? 'update' : 'create'} workout:`, err);
      const apiError = this.extractApiError(err);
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

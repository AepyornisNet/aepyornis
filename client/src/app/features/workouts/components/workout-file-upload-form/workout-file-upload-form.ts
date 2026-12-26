import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { form, FormField, FormRoot } from '@angular/forms/signals';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { firstValueFrom } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import {
  FileUploadList,
  UploadFileItem,
} from '../../../../core/components/file-upload-list/file-upload-list';
import { WorkoutsApi } from '../../../../core/services/api';
import { WORKOUT_TYPES } from '../../../../core/types/workout-types';
import { extractApiError } from '../../../../core/utils/api-error';
import { WorkoutPhotosComponent } from '../workout-photos/workout-photos';

export type PerFileUploadConfig = {
  type: string;
  visibility: '' | 'followers' | 'public';
  notes: string;
  photos: File[];
};

export type FileUploadResultItem = {
  filename: string;
  status: 'success' | 'warning' | 'error';
  message: string;
  workoutId?: string | number;
};

@Component({
  selector: 'app-workout-file-upload-form',
  imports: [
    AppIcon,
    FileUploadList,
    FormField,
    FormRoot,
    FormsModule,
    RouterLink,
    TranslatePipe,
    WorkoutPhotosComponent,
  ],
  templateUrl: './workout-file-upload-form.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutFileUploadForm {
  private readonly workoutsApi = inject(WorkoutsApi);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);

  public readonly defaultVisibility = input<'' | 'followers' | 'public'>('followers');

  public readonly workoutTypes = WORKOUT_TYPES;
  public readonly loading = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly success = signal<string | null>(null);
  public readonly uploadFiles = signal<UploadFileItem[]>([]);
  public readonly pendingFilePhotos = signal<File[]>([]);
  public readonly perFileConfigs = signal<Map<File, PerFileUploadConfig>>(new Map());
  public readonly uploadResults = signal<FileUploadResultItem[]>([]);

  public readonly fileUploadModel = signal({
    type: 'auto',
    visibility: 'followers' as '' | 'followers' | 'public',
    notes: '',
  });

  public readonly fileUploadSignalForm = form(this.fileUploadModel, {
    submission: {
      action: async () => {
        await this.submitFileUpload();
      },
    },
  });

  public constructor() {
    effect(() => {
      const visibility = this.defaultVisibility();
      this.fileUploadModel.update((m) => ({ ...m, visibility }));
    });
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
          const response = await firstValueFrom(this.workoutsApi.createWorkoutFromFile(formData));
          const created = response?.results ?? [];
          createdWorkouts.push(...created);
          succeededFiles.add(entry.item.file);

          let photoFailed = false;
          if (entry.photos.length > 0 && created.length > 0) {
            for (const workout of created) {
              try {
                await firstValueFrom(
                  this.workoutsApi.uploadWorkoutAttachments(workout.id, entry.photos),
                );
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
              this.extractUploadError(fileErr) ||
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

  private extractUploadError(err: unknown): string | null {
    return extractApiError(err, {
      codeMapper: (code) => {
        if (code === 'workout_already_exists') {
          return this.translate.instant('A workout with the same start time already exists.');
        }
        return null;
      },
    });
  }
}

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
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
import { WorkoutPreview } from '../../../../core/types/workout';
import { WORKOUT_TYPES } from '../../../../core/types/workout-types';
import { extractApiError } from '../../../../core/utils/api-error';
import { WorkoutPhotosComponent } from '../workout-photos/workout-photos';
import { WorkoutRoutePreviewComponent } from '../workout-route-preview/workout-route-preview';

export type PerFileUploadConfig = {
  type: string;
  visibility: '' | 'followers' | 'public';
  notes: string;
  photos: File[];
};

export type FileUploadResultItem = {
  filename: string;
  status: 'success' | 'warning' | 'error' | 'skipped';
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
    WorkoutRoutePreviewComponent,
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

  // Live preview state
  public readonly previews = signal<WorkoutPreview[]>([]);
  public readonly previewLoading = signal(false);
  public readonly previewError = signal<string | null>(null);
  public readonly selectedFileIndex = signal<number | null>(null);
  public readonly activePreviewIndex = signal<number>(0);
  private previewRequestId = 0;

  public readonly duplicatePreviewsByFile = computed<Map<string, WorkoutPreview[]>>(() => {
    const map = new Map<string, WorkoutPreview[]>();
    for (const preview of this.previews()) {
      const list = map.get(preview.filename) ?? [];
      list.push(preview);
      map.set(preview.filename, list);
    }
    return map;
  });

  public readonly duplicateFilenames = computed<Set<string>>(() => {
    const dupes = new Set<string>();
    for (const [filename, list] of this.duplicatePreviewsByFile()) {
      if (list.length > 0 && list.every((p) => p.is_duplicate)) {
        dupes.add(filename);
      }
    }
    return dupes;
  });

  public readonly newUploadFiles = computed<UploadFileItem[]>(() => {
    const dupes = this.duplicateFilenames();
    return this.uploadFiles().filter((item) => !dupes.has(item.file.name));
  });

  public readonly duplicateCount = computed<number>(
    () => this.uploadFiles().length - this.newUploadFiles().length,
  );

  public readonly allFilesAreDuplicates = computed<boolean>(
    () => this.uploadFiles().length > 0 && this.newUploadFiles().length === 0,
  );

  public readonly singleDuplicatePreview = computed<WorkoutPreview | null>(() => {
    if (this.uploadFiles().length !== 1) {
      return null;
    }
    const list = this.previews();
    if (list.length > 0 && list.every((p) => p.is_duplicate)) {
      return list[0];
    }
    return null;
  });

  public readonly duplicateLinks = computed<{ label: string; workoutId: string | number }[]>(() => {
    const links: { label: string; workoutId: string | number }[] = [];
    for (const preview of this.previews()) {
      if (!preview.is_duplicate) {
        continue;
      }
      const workoutId = preview.existing_workout_uuid || preview.existing_workout_id;
      if (workoutId) {
        links.push({
          label: preview.existing_workout_name || preview.name || preview.filename,
          workoutId,
        });
      }
    }
    return links;
  });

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

  public onFilesChanged(items: UploadFileItem[]): void {
    void this.loadPreviews(items);
  }

  public onFileItemSelected(index: number): void {
    const files = this.uploadFiles();
    const item = files[index];
    if (!item) {
      return;
    }
    const previewIdx = this.previews().findIndex((p) => p.filename === item.file.name);
    if (previewIdx >= 0) {
      this.activePreviewIndex.set(previewIdx);
    }
  }

  private async loadPreviews(items: UploadFileItem[]): Promise<void> {
    const requestId = ++this.previewRequestId;
    if (items.length === 0) {
      this.previews.set([]);
      this.previewError.set(null);
      this.previewLoading.set(false);
      this.selectedFileIndex.set(null);
      this.activePreviewIndex.set(0);
      return;
    }

    this.previewLoading.set(true);
    this.previewError.set(null);

    const formData = new FormData();
    for (const item of items) {
      formData.append('file', item.file);
    }
    const selectedType = this.fileUploadModel().type;
    if (selectedType && selectedType !== 'auto' && items.length === 1) {
      formData.append('type', selectedType);
    }

    try {
      const response = await firstValueFrom(this.workoutsApi.previewWorkoutFiles(formData));
      if (requestId !== this.previewRequestId) {
        return;
      }
      const list = response?.results ?? [];
      this.previews.set(list);
      const selectedIdx = this.selectedFileIndex();
      if (selectedIdx === null || selectedIdx >= items.length) {
        this.selectedFileIndex.set(0);
        this.activePreviewIndex.set(0);
      } else {
        const selectedItem = items[selectedIdx];
        const previewIdx = list.findIndex((p) => p.filename === selectedItem?.file.name);
        this.activePreviewIndex.set(previewIdx >= 0 ? previewIdx : 0);
      }
    } catch (err) {
      if (requestId !== this.previewRequestId) {
        return;
      }
      console.error('Failed to preview workout file(s):', err);
      this.previews.set([]);
      this.previewError.set(
        this.extractUploadError(err) ||
          this.translate.instant('Could not parse this file for preview.'),
      );
    } finally {
      if (requestId === this.previewRequestId) {
        this.previewLoading.set(false);
      }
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

      const dupes = this.duplicateFilenames();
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

      if (uploadEntries.every((e) => dupes.has(e.item.file.name))) {
        return;
      }

      for (const entry of uploadEntries) {
        const displayName = entry.item.name.trim() || entry.item.file.name;
        if (dupes.has(entry.item.file.name)) {
          const existing = this.duplicatePreviewsByFile()
            .get(entry.item.file.name)
            ?.find((p) => p.is_duplicate);
          results.push({
            filename: displayName,
            status: 'skipped',
            message: existing?.existing_workout_name
              ? this.translate.instant('Skipped duplicate: {{name}}', {
                  name: existing.existing_workout_name,
                })
              : this.translate.instant('Skipped duplicate workout.'),
            workoutId: existing?.existing_workout_uuid || existing?.existing_workout_id,
          });
          continue;
        }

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
        const remaining = this.uploadFiles().filter((item) => !succeededFiles.has(item.file));
        this.uploadFiles.set(remaining);
        void this.loadPreviews(remaining);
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

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  model,
  OnDestroy,
  output,
  signal,
} from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Api } from '../../../../core/services/api';
import { WorkoutAttachment } from '../../../../core/types/workout';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import {
  ImageLightbox,
  LightboxImage,
} from '../../../../core/components/image-lightbox/image-lightbox';

const MAX_WORKOUT_IMAGES = 10;
const MAX_IMAGE_SIZE_BYTES = 10 * 1024 * 1024;
const ALLOWED_IMAGE_TYPES = ['image/png', 'image/jpeg', 'image/gif'];

type DisplayPhoto = {
  key: string;
  id?: number;
  stagedIndex?: number;
  url: string;
  filename: string;
};

@Component({
  selector: 'app-workout-photos',
  imports: [AppIcon, ImageLightbox, TranslatePipe],
  templateUrl: './workout-photos.html',
  styleUrl: './workout-photos.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutPhotosComponent implements OnDestroy {
  private api = inject(Api);
  private translate = inject(TranslateService);
  private readonly previewUrlMap = new Map<File, string>();

  public readonly workoutId = input<number | null>(null);
  public readonly workoutName = input<string>('');
  public readonly attachments = input<WorkoutAttachment[]>([]);
  public readonly canManage = input<boolean>(false);
  public readonly disabled = input<boolean>(false);
  public readonly embedded = input<boolean>(false);

  public readonly pendingFiles = model<File[]>([]);
  public readonly attachmentsChanged = output<WorkoutAttachment[]>();

  public readonly maxPhotos = MAX_WORKOUT_IMAGES;
  public readonly uploading = signal(false);
  public readonly deletingId = signal<number | null>(null);
  public readonly dragging = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly lightboxIndex = signal<number | null>(null);

  private readonly stagedPreviews = signal<{ file: File; url: string }[]>([]);

  public readonly isStagedMode = computed(() => this.workoutId() === null);

  public readonly displayPhotos = computed<DisplayPhoto[]>(() => {
    if (this.isStagedMode()) {
      return this.stagedPreviews().map((item, idx) => ({
        key: item.url,
        stagedIndex: idx,
        url: item.url,
        filename: item.file.name,
      }));
    }
    return this.attachments()
      .filter((att) => att.kind === 'image')
      .map((att) => ({
        key: String(att.id),
        id: att.id,
        url: att.url,
        filename: att.filename,
      }));
  });

  public readonly remainingSlots = computed(() =>
    Math.max(0, MAX_WORKOUT_IMAGES - this.displayPhotos().length),
  );

  public readonly isBusy = computed(() => this.uploading() || this.disabled());

  public readonly lightboxImages = computed<LightboxImage[]>(() =>
    this.displayPhotos().map((photo) => ({
      id: photo.id,
      url: photo.url,
      alt: photo.filename || this.workoutName(),
      caption: photo.filename,
      canDelete: this.canManage() && !this.disabled(),
    })),
  );

  public constructor() {
    effect(() => {
      const files = this.pendingFiles();
      const active = new Set(files);
      for (const [file, url] of this.previewUrlMap.entries()) {
        if (!active.has(file)) {
          URL.revokeObjectURL(url);
          this.previewUrlMap.delete(file);
        }
      }
      const next = files.map((file) => {
        let url = this.previewUrlMap.get(file);
        if (!url) {
          url = URL.createObjectURL(file);
          this.previewUrlMap.set(file, url);
        }
        return { file, url };
      });
      this.stagedPreviews.set(next);
    });
  }

  public ngOnDestroy(): void {
    for (const url of this.previewUrlMap.values()) {
      URL.revokeObjectURL(url);
    }
    this.previewUrlMap.clear();
  }

  public openLightbox(index: number): void {
    this.lightboxIndex.set(index);
  }

  public closeLightbox(): void {
    this.lightboxIndex.set(null);
  }

  public onFileInputChange(event: Event): void {
    const inputEl = event.target as HTMLInputElement | null;
    if (!inputEl?.files || inputEl.files.length === 0) {
      return;
    }
    const files = Array.from(inputEl.files);
    inputEl.value = '';
    void this.handleFiles(files);
  }

  public onDragOver(event: DragEvent): void {
    if (!this.canManage() || this.isBusy() || this.remainingSlots() === 0) {
      return;
    }
    event.preventDefault();
    this.dragging.set(true);
  }

  public onDragLeave(event: DragEvent): void {
    event.preventDefault();
    this.dragging.set(false);
  }

  public onDrop(event: DragEvent): void {
    event.preventDefault();
    this.dragging.set(false);
    if (!this.canManage() || this.isBusy() || this.remainingSlots() === 0) {
      return;
    }
    const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : [];
    if (files.length > 0) {
      void this.handleFiles(files);
    }
  }

  public async handleFiles(files: File[]): Promise<void> {
    if (!this.canManage() || files.length === 0 || this.isBusy()) {
      return;
    }

    const imageFiles = files.filter((f) => ALLOWED_IMAGE_TYPES.includes(f.type));
    if (imageFiles.length === 0) {
      this.error.set(
        this.translate.instant('Unsupported image format. Please choose PNG, JPEG, or GIF files.'),
      );
      return;
    }

    const oversized = imageFiles.find((f) => f.size > MAX_IMAGE_SIZE_BYTES);
    if (oversized) {
      this.error.set(
        this.translate.instant('Image "{{name}}" exceeds the 10 MB limit.', {
          name: oversized.name,
        }),
      );
      return;
    }

    if (imageFiles.length > this.remainingSlots()) {
      this.error.set(
        this.translate.instant('Maximum {{max}} photos per workout.', {
          max: MAX_WORKOUT_IMAGES,
        }),
      );
      return;
    }

    this.error.set(null);

    if (this.isStagedMode()) {
      this.pendingFiles.update((prev) => [...prev, ...imageFiles]);
      return;
    }

    const id = this.workoutId();
    if (id === null) {
      return;
    }

    this.uploading.set(true);
    try {
      const response = await firstValueFrom(this.api.uploadWorkoutAttachments(id, imageFiles));
      this.attachmentsChanged.emit(response?.results ?? []);
    } catch (err) {
      this.error.set(this.extractError(err));
    } finally {
      this.uploading.set(false);
    }
  }

  public removePhoto(photo: DisplayPhoto, event?: Event): void {
    event?.stopPropagation();
    if (!this.canManage() || this.disabled()) {
      return;
    }

    if (this.isStagedMode() && photo.stagedIndex !== undefined) {
      this.removeStagedPhoto(photo.stagedIndex);
      return;
    }

    if (photo.id !== undefined) {
      void this.deletePhoto(photo.id);
    }
  }

  private removeStagedPhoto(index: number): void {
    const updated = this.pendingFiles().filter((_, idx) => idx !== index);
    this.pendingFiles.set(updated);
    this.adjustLightboxAfterDelete(updated.length);
  }

  public async deletePhoto(attachmentId: number, event?: Event): Promise<void> {
    event?.stopPropagation();
    const id = this.workoutId();
    if (!this.canManage() || this.disabled() || id === null || this.deletingId() !== null) {
      return;
    }

    this.deletingId.set(attachmentId);
    this.error.set(null);
    try {
      const response = await firstValueFrom(this.api.deleteWorkoutAttachment(id, attachmentId));
      const updated = response?.results ?? [];
      this.attachmentsChanged.emit(updated);

      const remainingPhotos = updated.filter((a) => a.kind === 'image');
      this.adjustLightboxAfterDelete(remainingPhotos.length);
    } catch (err) {
      this.error.set(this.extractError(err));
    } finally {
      this.deletingId.set(null);
    }
  }

  public onLightboxDelete(image: LightboxImage): void {
    if (this.isStagedMode()) {
      const currentIdx = this.lightboxIndex();
      if (currentIdx !== null) {
        this.removeStagedPhoto(currentIdx);
      }
      return;
    }

    if (image.id !== undefined) {
      void this.deletePhoto(image.id);
    }
  }

  private adjustLightboxAfterDelete(remainingCount: number): void {
    const currentIdx = this.lightboxIndex();
    if (currentIdx === null) {
      return;
    }
    if (remainingCount === 0) {
      this.lightboxIndex.set(null);
    } else if (currentIdx >= remainingCount) {
      this.lightboxIndex.set(remainingCount - 1);
    }
  }

  private extractError(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      if (Array.isArray(err.error?.errors) && err.error.errors.length > 0) {
        return err.error.errors[0];
      }
      if (typeof err.error === 'string' && err.error.length > 0) {
        return err.error;
      }
    }
    return this.translate.instant('Failed to update workout photos. Please try again.');
  }
}

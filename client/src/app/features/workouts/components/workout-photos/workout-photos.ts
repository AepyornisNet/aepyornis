import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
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

@Component({
  selector: 'app-workout-photos',
  imports: [AppIcon, ImageLightbox, TranslatePipe],
  templateUrl: './workout-photos.html',
  styleUrl: './workout-photos.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkoutPhotosComponent {
  private api = inject(Api);
  private translate = inject(TranslateService);

  public readonly workoutId = input.required<number>();
  public readonly workoutName = input<string>('');
  public readonly attachments = input<WorkoutAttachment[]>([]);
  public readonly canManage = input<boolean>(false);

  public readonly attachmentsChanged = output<WorkoutAttachment[]>();

  public readonly maxPhotos = MAX_WORKOUT_IMAGES;
  public readonly uploading = signal(false);
  public readonly deletingId = signal<number | null>(null);
  public readonly dragging = signal(false);
  public readonly error = signal<string | null>(null);
  public readonly lightboxIndex = signal<number | null>(null);

  public readonly photos = computed(() => this.attachments().filter((att) => att.kind === 'image'));

  public readonly remainingSlots = computed(() =>
    Math.max(0, MAX_WORKOUT_IMAGES - this.photos().length),
  );

  public readonly lightboxImages = computed<LightboxImage[]>(() =>
    this.photos().map((att) => ({
      id: att.id,
      url: att.url,
      alt: att.filename || this.workoutName(),
      caption: att.filename,
      canDelete: this.canManage(),
    })),
  );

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
    void this.uploadFiles(files);
  }

  public onDragOver(event: DragEvent): void {
    if (!this.canManage() || this.uploading() || this.remainingSlots() === 0) {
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
    if (!this.canManage() || this.uploading() || this.remainingSlots() === 0) {
      return;
    }
    const files = event.dataTransfer?.files ? Array.from(event.dataTransfer.files) : [];
    if (files.length > 0) {
      void this.uploadFiles(files);
    }
  }

  public async uploadFiles(files: File[]): Promise<void> {
    if (!this.canManage() || files.length === 0 || this.uploading()) {
      return;
    }

    const imageFiles = files.filter((f) =>
      ['image/png', 'image/jpeg', 'image/gif'].includes(f.type),
    );
    if (imageFiles.length === 0) {
      this.error.set(
        this.translate.instant('Unsupported image format. Please choose PNG, JPEG, or GIF files.'),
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

    this.uploading.set(true);
    this.error.set(null);
    try {
      const response = await firstValueFrom(
        this.api.uploadWorkoutAttachments(this.workoutId(), imageFiles),
      );
      this.attachmentsChanged.emit(response?.results ?? []);
    } catch (err) {
      this.error.set(this.extractError(err));
    } finally {
      this.uploading.set(false);
    }
  }

  public async deletePhoto(attachmentId: number, event?: Event): Promise<void> {
    event?.stopPropagation();
    if (!this.canManage() || this.deletingId() !== null) {
      return;
    }

    this.deletingId.set(attachmentId);
    this.error.set(null);
    try {
      const response = await firstValueFrom(
        this.api.deleteWorkoutAttachment(this.workoutId(), attachmentId),
      );
      const updated = response?.results ?? [];
      this.attachmentsChanged.emit(updated);

      const remainingPhotos = updated.filter((a) => a.kind === 'image');
      const currentIdx = this.lightboxIndex();
      if (currentIdx !== null) {
        if (remainingPhotos.length === 0) {
          this.lightboxIndex.set(null);
        } else if (currentIdx >= remainingPhotos.length) {
          this.lightboxIndex.set(remainingPhotos.length - 1);
        }
      }
    } catch (err) {
      this.error.set(this.extractError(err));
    } finally {
      this.deletingId.set(null);
    }
  }

  public onLightboxDelete(image: LightboxImage): void {
    if (image.id !== undefined) {
      void this.deletePhoto(image.id);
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

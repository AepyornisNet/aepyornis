import {
  ChangeDetectionStrategy,
  Component,
  computed,
  HostListener,
  input,
  output,
} from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../app-icon/app-icon';

export type LightboxImage = {
  id?: number;
  url: string;
  alt: string;
  caption?: string;
  canDelete?: boolean;
};

@Component({
  selector: 'app-image-lightbox',
  imports: [AppIcon, TranslatePipe],
  templateUrl: './image-lightbox.html',
  styleUrl: './image-lightbox.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ImageLightbox {
  public readonly images = input<LightboxImage[]>([]);
  public readonly activeIndex = input<number | null>(null);
  public readonly deleting = input<boolean>(false);

  public readonly closed = output<void>();
  public readonly indexChanged = output<number>();
  public readonly deleteRequested = output<LightboxImage>();

  public readonly isOpen = computed(() => {
    const idx = this.activeIndex();
    return idx !== null && idx >= 0 && idx < this.images().length;
  });

  public readonly currentImage = computed<LightboxImage | null>(() => {
    const idx = this.activeIndex();
    const list = this.images();
    if (idx === null || idx < 0 || idx >= list.length) {
      return null;
    }
    return list[idx];
  });

  public readonly hasMultiple = computed(() => this.images().length > 1);

  @HostListener('document:keydown', ['$event'])
  public onKeyDown(event: KeyboardEvent): void {
    if (!this.isOpen()) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      this.close();
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      this.previous();
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      this.next();
    }
  }

  public close(): void {
    this.closed.emit();
  }

  public onBackdropClick(event: MouseEvent): void {
    if (event.target === event.currentTarget) {
      this.close();
    }
  }

  public previous(): void {
    const list = this.images();
    const idx = this.activeIndex();
    if (idx === null || list.length <= 1) {
      return;
    }
    this.indexChanged.emit((idx - 1 + list.length) % list.length);
  }

  public next(): void {
    const list = this.images();
    const idx = this.activeIndex();
    if (idx === null || list.length <= 1) {
      return;
    }
    this.indexChanged.emit((idx + 1) % list.length);
  }

  public onDeleteCurrent(): void {
    const img = this.currentImage();
    if (img) {
      this.deleteRequested.emit(img);
    }
  }
}

import {
  ChangeDetectionStrategy,
  Component,
  computed,
  ElementRef,
  input,
  linkedSignal,
  output,
  viewChild,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { hasIcon } from '../../../../core/types/icon-map';
import { HeatmapTrack } from '../../../../core/types/statistics';

const PAGE_SIZE = 20;
const SCROLL_LOAD_THRESHOLD_PX = 80;

@Component({
  selector: 'app-heatmap-route-inspector',
  imports: [
    AppIcon,
    FormatDatePipe,
    FormatDistancePipe,
    FormatDurationPipe,
    RouterLink,
    TranslatePipe,
  ],
  templateUrl: './heatmap-route-inspector.html',
  styleUrl: './heatmap-route-inspector.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HeatmapRouteInspector {
  private readonly listRef = viewChild<ElementRef<HTMLElement>>('listContainer');

  public readonly tracks = input.required<HeatmapTrack[]>();
  public readonly highlightedId = input<number | null>(null);

  public readonly closed = output<void>();
  public readonly trackHover = output<number | null>();

  public readonly sportLabel = getSportLabel;
  public readonly hasIcon = hasIcon;

  public readonly visibleCount = linkedSignal<HeatmapTrack[], number>({
    source: this.tracks,
    computation: () => {
      const container = this.listRef()?.nativeElement;
      if (container) {
        container.scrollTop = 0;
      }
      return PAGE_SIZE;
    },
  });

  public readonly visibleTracks = computed(() => this.tracks().slice(0, this.visibleCount()));
  public readonly remainingCount = computed(() =>
    Math.max(0, this.tracks().length - this.visibleCount()),
  );

  public loadMore(): void {
    if (this.remainingCount() <= 0) {
      return;
    }
    this.visibleCount.update((count) => Math.min(this.tracks().length, count + PAGE_SIZE));
  }

  public onListScroll(event: Event): void {
    if (this.remainingCount() <= 0) {
      return;
    }
    const el = event.target as HTMLElement | null;
    if (!el) {
      return;
    }
    const distanceToBottom = el.scrollHeight - el.scrollTop - el.clientHeight;
    if (distanceToBottom <= SCROLL_LOAD_THRESHOLD_PX) {
      this.loadMore();
    }
  }

  public onHover(id: number | null): void {
    this.trackHover.emit(id);
  }

  public onClose(): void {
    this.closed.emit();
  }
}

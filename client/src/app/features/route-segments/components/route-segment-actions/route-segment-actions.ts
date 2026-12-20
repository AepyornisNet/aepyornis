import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';

import { TranslatePipe } from '@ngx-translate/core';
import { Router } from '@angular/router';
import {
  NgbDropdown,
  NgbDropdownItem,
  NgbDropdownMenu,
  NgbDropdownToggle,
} from '@ng-bootstrap/ng-bootstrap';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { RouteSegment, RouteSegmentDetail } from '../../../../core/types/route-segment';
import { saveBlob } from '../../../../core/utils/file-saver';

@Component({
  selector: 'app-route-segment-actions',
  imports: [
    AppIcon,
    TranslatePipe,
    NgbDropdown,
    NgbDropdownToggle,
    NgbDropdownMenu,
    NgbDropdownItem,
  ],
  templateUrl: './route-segment-actions.html',
  styleUrl: './route-segment-actions.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RouteSegmentActionsComponent {
  public readonly routeSegment = input.required<RouteSegment | RouteSegmentDetail>();
  public readonly compact = input<boolean>(false);

  public readonly routeSegmentUpdated = output<void>();
  public readonly routeSegmentDeleted = output<void>();

  private api = inject(Api);
  private router = inject(Router);

  public readonly showDeleteConfirm = signal(false);
  public readonly isProcessing = signal(false);
  public readonly errorMessage = signal<string | null>(null);
  public readonly successMessage = signal<string | null>(null);

  public download(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.downloadRouteSegment(this.routeSegment().id).subscribe({
      next: (blob) => {
        this.isProcessing.set(false);

        const filename =
          (this.routeSegment() as RouteSegmentDetail).filename ||
          `route_segment_${this.routeSegment().id}.gpx`;
        saveBlob(blob, filename);

        this.successMessage.set('Download started');
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to download: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public edit(): void {
    this.router.navigate(['/route-segments', this.routeSegment().id, 'edit']);
  }

  public refresh(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.refreshRouteSegment(this.routeSegment().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        this.successMessage.set(response.results.message);
        this.routeSegmentUpdated.emit();
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to refresh: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public findMatches(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.findRouteSegmentMatches(this.routeSegment().id).subscribe({
      next: (response) => {
        this.isProcessing.set(false);
        this.successMessage.set(response.results.message);
        this.routeSegmentUpdated.emit();
        setTimeout(() => this.successMessage.set(null), 3000);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to find matches: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }

  public confirmDelete(): void {
    this.showDeleteConfirm.set(true);
  }

  public cancelDelete(): void {
    this.showDeleteConfirm.set(false);
  }

  public delete(): void {
    if (this.isProcessing()) {
      return;
    }

    this.isProcessing.set(true);
    this.errorMessage.set(null);

    this.api.deleteRouteSegment(this.routeSegment().id).subscribe({
      next: () => {
        this.isProcessing.set(false);
        this.showDeleteConfirm.set(false);
        this.routeSegmentDeleted.emit();
        this.router.navigate(['/route-segments']);
      },
      error: (err) => {
        this.isProcessing.set(false);
        this.errorMessage.set('Failed to delete: ' + (err.error?.errors?.[0] || err.message));
        setTimeout(() => this.errorMessage.set(null), 5000);
      },
    });
  }
}

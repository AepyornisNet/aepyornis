import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import { Router } from '@angular/router';
import {
  NgbDropdown,
  NgbDropdownItem,
  NgbDropdownMenu,
  NgbDropdownToggle,
} from '@ng-bootstrap/ng-bootstrap';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { Api } from '../../../../core/services/api';
import { RouteSegment, RouteSegmentDetail } from '../../../../core/types/route-segment';
import { createActionRunner } from '../../../../core/utils/feedback';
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
  private translate = inject(TranslateService);
  private readonly actions = createActionRunner();

  public readonly showDeleteConfirm = signal(false);
  public readonly isProcessing = this.actions.isProcessing;
  public readonly errorMessage = this.actions.errorMessage;
  public readonly successMessage = this.actions.successMessage;

  public download(): void {
    this.actions.run(this.api.downloadRouteSegment(this.routeSegment().id), {
      onSuccess: (blob) => {
        const filename =
          (this.routeSegment() as RouteSegmentDetail).filename ||
          `route_segment_${this.routeSegment().id}.gpx`;
        saveBlob(blob, filename);
        return this.translate.instant('Download started');
      },
      errorPrefix: this.translate.instant('Failed to download'),
    });
  }

  public edit(): void {
    this.router.navigate(['/route-segments', this.routeSegment().id, 'edit']);
  }

  public refresh(): void {
    this.actions.run(this.api.refreshRouteSegment(this.routeSegment().id), {
      onSuccess: (response) => {
        this.routeSegmentUpdated.emit();
        return response.results.message;
      },
      errorPrefix: this.translate.instant('Failed to refresh'),
    });
  }

  public findMatches(): void {
    this.actions.run(this.api.findRouteSegmentMatches(this.routeSegment().id), {
      onSuccess: (response) => {
        this.routeSegmentUpdated.emit();
        return response.results.message;
      },
      errorPrefix: this.translate.instant('Failed to find matches'),
    });
  }

  public confirmDelete(): void {
    this.showDeleteConfirm.set(true);
  }

  public cancelDelete(): void {
    this.showDeleteConfirm.set(false);
  }

  public delete(): void {
    this.actions.run(this.api.deleteRouteSegment(this.routeSegment().id), {
      onSuccess: () => {
        this.showDeleteConfirm.set(false);
        this.routeSegmentDeleted.emit();
        this.router.navigate(['/route-segments']);
      },
      errorPrefix: this.translate.instant('Failed to delete'),
    });
  }
}

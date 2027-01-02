import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
  TemplateRef,
  viewChild,
} from '@angular/core';

import { _, TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Router, RouterLink } from '@angular/router';
import { firstValueFrom } from 'rxjs';
import { NgbModal, NgbModalRef } from '@ng-bootstrap/ng-bootstrap';
import { ToursApi } from '../../../../core/services/api';
import { Tour } from '../../../../core/types/tour';
import { PaginationParams } from '../../../../core/types/api-response';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { BaseList, BaseListConfig } from '../../../../core/components/base-list/base-list';
import { PaginatedListView } from '../../../../core/components/paginated-list-view/paginated-list-view';
import { BaseTable } from '../../../../core/components/base-table/base-table';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { formatCompactDuration } from '../../../../core/utils/formatters';

@Component({
  selector: 'app-tours',
  imports: [
    AppIcon,
    BaseList,
    BaseTable,
    TranslatePipe,
    RouterLink,
    FormatDistancePipe,
    FormatDurationPipe,
    FormatDatePipe,
  ],
  templateUrl: './tours.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Tours extends PaginatedListView<Tour> implements OnInit {
  private api = inject(ToursApi);
  private router = inject(Router);
  private modalService = inject(NgbModal);
  private translate = inject(TranslateService);

  public readonly deleteModalTemplate = viewChild<TemplateRef<unknown>>('deleteModal');
  private activeModalRef?: NgbModalRef;

  // Alias for better template readability
  public tours = this.items;
  public readonly hasTours = computed(() => this.hasItems());

  public readonly toursListConfig: BaseListConfig = {
    title: _('Tours'),
    addButtonText: _('Add tour'),
  };

  public readonly selectedTour = signal<Tour | null>(null);

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public getTourLink = (tour: Tour): (string | number)[] => ['/tours', tour.id];

  public async loadData(page?: number): Promise<void> {
    if (page) {
      this.currentPage.set(page);
    }

    this.loading.set(true);
    this.error.set(null);

    const params: PaginationParams = {
      page: this.currentPage(),
      per_page: this.perPage(),
    };

    try {
      const response = await firstValueFrom(this.api.getTours(params));

      if (response) {
        this.updatePaginationState(response);
      }
    } catch (err) {
      console.error('Failed to load tours:', err);
      this.error.set(this.translate.instant('Failed to load tours. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public openCreatePage(): void {
    this.router.navigate(['/tours', 'create']);
  }

  public viewDetails(tour: Tour): void {
    this.router.navigate(['/tours', tour.id]);
  }

  public openDeleteModal(tour: Tour): void {
    this.selectedTour.set(tour);
    const template = this.deleteModalTemplate();
    if (template) {
      this.activeModalRef = this.modalService.open(template, { centered: true });
    }
  }

  public async deleteTour(): Promise<void> {
    const tour = this.selectedTour();
    if (!tour) {
      return;
    }

    try {
      await firstValueFrom(this.api.deleteTour(tour.id));
      this.activeModalRef?.close();
      this.selectedTour.set(null);
      this.loadData(this.currentPage());
    } catch (err) {
      console.error('Failed to delete tour:', err);
      this.error.set(this.translate.instant('Failed to delete tour. Please try again.'));
    }
  }
}

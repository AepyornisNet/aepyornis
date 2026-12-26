import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  inject,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { _, TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged, firstValueFrom, Subject } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { BaseList, BaseListConfig } from '../../../../core/components/base-list/base-list';
import { PaginatedListView } from '../../../../core/components/paginated-list-view/paginated-list-view';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';
import { Api } from '../../../../core/services/api';
import {
  RouteSegment,
  RouteSegmentDifficulty,
  RouteSegmentFilterParams,
  RouteSegmentListParams,
} from '../../../../core/types/route-segment';
import { WORKOUT_TYPES } from '../../../../core/types/workout-types';
import { RouteSegmentActionsComponent } from '../../../route-segments/components/route-segment-actions/route-segment-actions';
import { RouteSegmentsMap } from '../../components/route-segments-map/route-segments-map';

export type RouteSegmentsViewMode = 'list' | 'map';

@Component({
  selector: 'app-route-segments',
  imports: [
    FormsModule,
    RouterLink,
    AppIcon,
    RouteSegmentActionsComponent,
    RouteSegmentsMap,
    TranslatePipe,
    BaseList,
    FormatDistancePipe,
    FormatElevationPipe,
    FormatDatePipe,
  ],
  templateUrl: './route-segments.html',
  styleUrl: './route-segments.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[class.map-mode]': "viewMode() === 'map'",
  },
})
export class RouteSegments extends PaginatedListView<RouteSegment> {
  public readonly sportLabel = getSportLabel;
  public readonly sportCategories = WORKOUT_TYPES;
  private api = inject(Api);
  private router = inject(Router);
  private destroyRef = inject(DestroyRef);
  private translate = inject(TranslateService);
  private readonly searchSubject$ = new Subject<string>();

  // Alias for better template readability
  public routeSegments = this.items;
  public readonly hasRouteSegments = computed(() => this.hasItems());

  public readonly viewMode = signal<RouteSegmentsViewMode>('list');
  public readonly searchInput = signal('');
  public readonly searchQuery = signal('');
  public readonly category = signal('');
  public readonly difficulty = signal<RouteSegmentDifficulty>('');
  public readonly minDistanceKm = signal('');
  public readonly maxDistanceKm = signal('');
  public readonly minElevationGain = signal('');
  public readonly maxElevationGain = signal('');
  public readonly bidirectional = signal<'all' | 'true' | 'false'>('all');
  public readonly circular = signal<'all' | 'true' | 'false'>('all');
  public readonly owner = signal<'all' | 'mine'>('all');
  public readonly orderBy = signal<'created_at' | 'total_distance' | 'total_up' | 'name'>(
    'created_at',
  );
  public readonly orderDir = signal<'asc' | 'desc'>('desc');

  public readonly activeFilters = computed<RouteSegmentFilterParams>(() => {
    const params: RouteSegmentFilterParams = {
      order_by: this.orderBy(),
      order_dir: this.orderDir(),
    };

    const q = this.searchQuery().trim();
    if (q) {
      params.q = q;
    }
    if (this.category()) {
      params.category = this.category();
    }
    if (this.difficulty()) {
      params.difficulty = this.difficulty();
    }

    const minDist = parseFloat(this.minDistanceKm());
    if (!Number.isNaN(minDist) && minDist >= 0) {
      params.min_distance = minDist * 1000;
    }
    const maxDist = parseFloat(this.maxDistanceKm());
    if (!Number.isNaN(maxDist) && maxDist > 0) {
      params.max_distance = maxDist * 1000;
    }

    const minElev = parseFloat(this.minElevationGain());
    if (!Number.isNaN(minElev) && minElev >= 0) {
      params.min_elevation_gain = minElev;
    }
    const maxElev = parseFloat(this.maxElevationGain());
    if (!Number.isNaN(maxElev) && maxElev > 0) {
      params.max_elevation_gain = maxElev;
    }

    if (this.bidirectional() !== 'all') {
      params.bidirectional = this.bidirectional() === 'true';
    }
    if (this.circular() !== 'all') {
      params.circular = this.circular() === 'true';
    }
    if (this.owner() !== 'all') {
      params.owner = this.owner();
    }

    return params;
  });

  public readonly hasActiveFilters = computed(() => {
    return Boolean(
      this.searchQuery().trim() ||
      this.category() ||
      this.difficulty() ||
      this.minDistanceKm() ||
      this.maxDistanceKm() ||
      this.minElevationGain() ||
      this.maxElevationGain() ||
      this.bidirectional() !== 'all' ||
      this.circular() !== 'all' ||
      this.owner() !== 'all',
    );
  });

  public readonly routeSegmentListConfig: BaseListConfig = {
    title: _('Route segments'),
    addButtonText: _('Create route segment'),
    enableSearch: false,
    enableFilters: true,
  };

  public constructor() {
    super();

    this.searchSubject$
      .pipe(debounceTime(300), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe((query) => {
        this.searchQuery.set(query);
        this.loadData(1);
      });
  }

  public async loadData(page?: number): Promise<void> {
    if (page) {
      this.currentPage.set(page);
    }

    this.loading.set(true);
    this.error.set(null);

    const params: RouteSegmentListParams = {
      page: this.currentPage(),
      per_page: this.perPage(),
      ...this.activeFilters(),
    };

    try {
      const response = await firstValueFrom(this.api.getRouteSegments(params));

      if (response) {
        this.updatePaginationState(response);
      }
    } catch (err) {
      console.error('Failed to load route segments:', err);
      this.error.set(this.translate.instant('Failed to load route segments. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public onSearchInput(query: string): void {
    this.searchInput.set(query);
    this.searchSubject$.next(query);
  }

  public clearSearch(): void {
    this.searchInput.set('');
    this.searchQuery.set('');
    this.loadData(1);
  }

  public onFilterChange(): void {
    this.loadData(1);
  }

  public resetFilters(): void {
    this.searchInput.set('');
    this.searchQuery.set('');
    this.category.set('');
    this.difficulty.set('');
    this.minDistanceKm.set('');
    this.maxDistanceKm.set('');
    this.minElevationGain.set('');
    this.maxElevationGain.set('');
    this.bidirectional.set('all');
    this.circular.set('all');
    this.owner.set('all');
    this.orderBy.set('created_at');
    this.orderDir.set('desc');
    this.loadData(1);
  }

  public setViewMode(mode: RouteSegmentsViewMode): void {
    this.viewMode.set(mode);
  }

  public onAddRouteSegment(): void {
    this.router.navigate(['/route-segments/create']);
  }
}

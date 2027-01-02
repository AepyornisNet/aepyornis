import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
  TemplateRef,
  viewChild,
} from '@angular/core';

import { RouterLink } from '@angular/router';
import { firstValueFrom, Observable } from 'rxjs';
import { NgbModal, NgbModalRef } from '@ng-bootstrap/ng-bootstrap';
import { Api } from '../../../../core/services/api';
import { Workout } from '../../../../core/types/workout';
import { WorkoutListParams } from '../../../../core/types/workout';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { PaginatedListView } from '../../../../core/components/paginated-list-view/paginated-list-view';
import { WorkoutListActions } from '../../components/workout-list-actions/workout-list-actions';
import { _, TranslatePipe, TranslateService, Translation } from '@ngx-translate/core';
import { BaseList, BaseListConfig } from '../../../../core/components/base-list/base-list';
import { BaseTable } from '../../../../core/components/base-table/base-table';
import { AsyncPipe } from '@angular/common';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatDurationPipe } from '../../../../core/pipes/format-duration.pipe';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import { FormatDatePipe } from '../../../../core/pipes/format-date.pipe';
import { UnitFormatterService } from '../../../../core/services/unit-formatter';
import { FormsModule } from '@angular/forms';
import { saveBlob } from '../../../../core/utils/file-saver';
import { Equipment } from '../../../../core/types/equipment';
import { TourPicker } from '../../../tours/components/tour-picker/tour-picker';

type WorkoutListFilterState = {
  type: string;
  sub_type: string;
  since: string;
  orderBy: string;
  orderDir: 'desc' | 'asc';
};

type FilterOption = {
  value: string;
  label: Observable<Translation>;
};

@Component({
  selector: 'app-workouts',
  imports: [
    RouterLink,
    AppIcon,
    WorkoutListActions,
    TranslatePipe,
    BaseList,
    BaseTable,
    AsyncPipe,
    FormatSpeedPipe,
    FormatDurationPipe,
    FormatDistancePipe,
    FormatDatePipe,
    FormsModule,
    TourPicker,
  ],
  templateUrl: './workouts.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Workouts extends PaginatedListView<Workout> {
  private api = inject(Api);
  private translate = inject(TranslateService);
  private unitFormatter = inject(UnitFormatterService);
  private modalService = inject(NgbModal);

  public readonly baseList = viewChild.required(BaseList);
  public readonly addEquipmentModalTemplate = viewChild<TemplateRef<unknown>>('addEquipmentModal');
  public readonly addTourModalTemplate = viewChild<TemplateRef<unknown>>('addTourModal');
  private activeModalRef?: NgbModalRef;

  public readonly tourWorkoutIds = signal<number[]>([]);

  // Alias for better template readability
  public workouts = this.items;
  public readonly hasWorkouts = computed(() => this.hasItems());

  public readonly listConfig: BaseListConfig = {
    title: _('Workouts'),
    addButtonText: _('Add workout'),
    enableSearch: false,
    enableFilters: true,
    enableMultiSelect: true,
  };

  public readonly equipmentList = signal<Equipment[]>([]);
  public readonly selectedEquipmentId = signal<number | null>(null);
  public readonly showAddEquipmentModal = signal<boolean>(false);

  private async loadEquipment(): Promise<void> {
    try {
      const resp = await firstValueFrom(this.api.getEquipment());
      if (resp?.results) {
        this.equipmentList.set(resp.results);
      }
    } catch (err) {
      console.error('Failed to load equipment list:', err);
    }
  }

  public readonly availableTypes = signal<string[]>([]);
  public readonly subTypesByType = signal<Record<string, string[]>>({});
  public readonly availableSubTypes = computed(() => {
    const t = this.filterState().type;
    if (!t) {
      return [];
    }
    return this.subTypesByType()[t] || [];
  });
  public readonly sportLabel = getSportLabel;

  public formatSubType(subType: string): string {
    if (!subType) {
      return '';
    }
    return subType
      .split('_')
      .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
      .join(' ');
  }

  public readonly sinceOptions: FilterOption[] = [
    { value: 'forever', label: this.translate.stream('forever') },
    { value: '7 days', label: this.translate.stream('{{num}} days', { num: 7 }) },
    { value: '15 days', label: this.translate.stream('{{num}} days', { num: 15 }) },
    { value: '1 month', label: this.translate.stream('1 month') },
    { value: '3 months', label: this.translate.stream('{{num}} months', { num: 3 }) },
    { value: '6 months', label: this.translate.stream('{{num}} months', { num: 6 }) },
    { value: '1 year', label: this.translate.stream('1 year') },
    { value: '2 years', label: this.translate.stream('{{num}} years', { num: 2 }) },
    { value: '5 years', label: this.translate.stream('{{num}} years', { num: 5 }) },
    { value: '10 years', label: this.translate.stream('{{num}} years', { num: 10 }) },
  ];

  public readonly orderByOptions: FilterOption[] = [
    { value: 'date', label: this.translate.stream('Date') },
    { value: 'total_distance', label: this.translate.stream('Distance') },
    { value: 'total_duration', label: this.translate.stream('Duration') },
    { value: 'total_weight', label: this.translate.stream('Weight') },
    { value: 'total_repetitions', label: this.translate.stream('Repetitions') },
    { value: 'total_up', label: this.translate.stream('Elev Up') },
    { value: 'total_down', label: this.translate.stream('Elev Down') },
    { value: 'average_speed', label: this.translate.stream('Average speed') },
    { value: 'max_speed', label: this.translate.stream('Max speed') },
  ];

  public readonly orderDirOptions: FilterOption[] = [
    { value: 'desc', label: this.translate.stream('Descending') },
    { value: 'asc', label: this.translate.stream('Ascending') },
  ];

  private readonly _filters = signal<WorkoutListFilterState>({
    type: '',
    sub_type: '',
    since: 'forever',
    orderBy: 'date',
    orderDir: 'desc',
  });
  public readonly filterState = computed(() => this._filters());

  private readonly _orderByWithOwnColumn = new Set([
    'date',
    'total_distance',
    'total_duration',
    'average_speed_no_pause',
  ]);
  public readonly sortedColumnMeta = computed<FilterOption | null>(() => {
    const orderBy = this.filterState().orderBy;
    if (this._orderByWithOwnColumn.has(orderBy)) {
      return null;
    }
    return this.orderByOptions.find((option) => option.value === orderBy) ?? null;
  });

  public readonly getWorkoutLink = (workout: Workout): (string | number)[] => [
    '/workouts',
    workout.id,
  ];

  public getSortedColumnValue(workout: Workout): string {
    const orderBy = this.filterState().orderBy;
    switch (orderBy) {
      case 'total_weight': {
        const formatted = this.formatNumber(workout.total_weight, { maximumFractionDigits: 1 });
        return formatted !== null ? formatted : '-';
      }
      case 'total_repetitions': {
        const formatted = this.formatNumber(workout.total_repetitions, {
          maximumFractionDigits: 0,
        });
        return formatted !== null ? formatted : '-';
      }
      case 'total_up': {
        return this.unitFormatter.formatElevation(workout.total_up);
      }
      case 'total_down': {
        return this.unitFormatter.formatElevation(workout.total_down);
      }
      case 'average_speed': {
        return this.unitFormatter.formatSpeed(workout.average_speed, workout.type);
      }
      case 'max_speed': {
        return this.unitFormatter.formatSpeed(workout.max_speed, workout.type);
      }
      default:
        return '-';
    }
  }

  public async loadData(page?: number): Promise<void> {
    if (page) {
      this.currentPage.set(page);
    }

    this.loading.set(true);
    this.error.set(null);

    // Load pre-filtered type/subtype options if empty
    if (this.availableTypes().length === 0) {
      try {
        const filterOptionsResponse = await firstValueFrom(this.api.getWorkoutFilterOptions());
        if (filterOptionsResponse?.results) {
          this.availableTypes.set(filterOptionsResponse.results.types || []);
          this.subTypesByType.set(filterOptionsResponse.results.sub_types_by_type || {});
        }
      } catch (err) {
        console.error('Failed to load filter options:', err);
      }
    }

    if (this.equipmentList().length === 0) {
      await this.loadEquipment();
    }

    const filters = this.filterState();

    const params: WorkoutListParams = {
      page: this.currentPage(),
      per_page: this.perPage(),
      since: filters.since,
      order_by: filters.orderBy,
      order_dir: filters.orderDir,
    };

    if (filters.type) {
      params.type = filters.type;
    }
    if (filters.sub_type) {
      params.sub_type = filters.sub_type;
    }

    try {
      const response = await firstValueFrom(this.api.getWorkouts(params));

      if (response) {
        this.updatePaginationState(response);
      }
    } catch (err) {
      console.error('Failed to load workouts:', err);
      this.error.set(this.translate.instant('Failed to load workouts. Please try again.'));
    } finally {
      this.loading.set(false);
    }
  }

  public onWorkoutSubTypeFilterChange(value: string): void {
    this.handleFilterChange({ sub_type: value });
  }

  public onAddWorkout(): void {
    window.location.href = '/workouts/add';
  }

  public onWorkoutUpdated(workout: Workout): void {
    const index = this.items().findIndex((w) => w.id === workout.id);
    if (index >= 0) {
      const updatedItems = [...this.items()];
      updatedItems[index] = { ...updatedItems[index], ...workout };
      this.items.set(updatedItems);
    }
  }

  public onWorkoutDeleted(workoutId: number): void {
    const updatedItems = this.items().filter((w) => w.id !== workoutId);
    this.items.set(updatedItems);
    this.totalCount.update((count) => count - 1);

    // Remove from selection if it was selected
    const baseListComponent = this.baseList();
    if (baseListComponent.isItemSelected(workoutId)) {
      baseListComponent.toggleItemSelection(workoutId);
    }
  }

  public bulkDelete(): void {
    const selectedIds = Array.from(this.baseList().selectedItems());
    if (selectedIds.length === 0 || !confirm(`Delete ${selectedIds.length} workouts?`)) {
      return;
    }

    // Delete all selected workouts
    Promise.all(selectedIds.map((id) => firstValueFrom(this.api.deleteWorkout(id as number)))).then(
      () => {
        // Reload data after deletion
        this.baseList().clearSelection();
        this.loadData(this.currentPage());
      },
      (err) => {
        console.error('Failed to delete workouts:', err);
        this.error.set(this.translate.instant('Failed to delete some workouts. Please try again.'));
      },
    );
  }

  public bulkDownloadZip(): void {
    const selectedIds = Array.from(this.baseList().selectedItems()).map((id) => id as number);
    if (selectedIds.length === 0) {
      return;
    }

    this.api.downloadWorkoutsZip(selectedIds).subscribe({
      next: (blob) => {
        saveBlob(blob, 'workouts.zip');
      },
      error: (err) => {
        console.error('Failed to download ZIP:', err);
        this.error.set(this.translate.instant('Failed to download workouts ZIP.'));
      },
    });
  }

  public openAddEquipmentModal(): void {
    this.selectedEquipmentId.set(null);
    const template = this.addEquipmentModalTemplate();
    if (template) {
      this.activeModalRef = this.modalService.open(template, { centered: true });
    }
  }

  public closeAddEquipmentModal(): void {
    this.activeModalRef?.dismiss();
    this.selectedEquipmentId.set(null);
  }

  public bulkAddEquipment(): void {
    const selectedIds = Array.from(this.baseList().selectedItems()).map((id) => id as number);
    const equipId = this.selectedEquipmentId();
    if (selectedIds.length === 0 || !equipId) {
      return;
    }

    this.api.addEquipmentToWorkouts(selectedIds, [equipId]).subscribe({
      next: () => {
        this.activeModalRef?.close();
        this.selectedEquipmentId.set(null);
        this.baseList().clearSelection();
        this.loadData(this.currentPage());
      },
      error: (err) => {
        console.error('Failed to add equipment to workouts:', err);
        this.error.set(this.translate.instant('Failed to add equipment to workouts.'));
      },
    });
  }

  public openAddTourModal(): void {
    const selectedIds = Array.from(this.baseList().selectedItems()).map((id) => Number(id));
    if (selectedIds.length === 0) {
      return;
    }
    this.tourWorkoutIds.set(selectedIds);
    const template = this.addTourModalTemplate();
    if (template) {
      this.activeModalRef = this.modalService.open(template, { centered: true });
    }
  }

  public onWorkoutsAddedToTour(): void {
    this.activeModalRef?.close();
    this.tourWorkoutIds.set([]);
    this.baseList().clearSelection();
  }

  public isMultiSelectActive(): boolean {
    return this.baseList().multiSelectActive();
  }

  public isItemSelected(id: number): boolean {
    return this.baseList().isItemSelected(id);
  }

  public toggleItemSelection(id: number | string): void {
    this.baseList().toggleItemSelection(id);
  }

  public toggleSelectAll(): void {
    const baseListComponent = this.baseList();
    const allIds = this.workouts().map((w) => w.id);
    const allSelected = allIds.every((id) => baseListComponent.isItemSelected(id));
    if (allSelected) {
      baseListComponent.removeFromSelection(allIds);
    } else {
      baseListComponent.addToSelection(allIds);
    }
  }

  private handleFilterChange(update: Partial<WorkoutListFilterState>): void {
    this._filters.update((state) => ({
      ...state,
      ...update,
    }));
    this.loadData(1);
  }

  public onWorkoutTypeFilterChange(value: string): void {
    this.handleFilterChange({ type: value, sub_type: '' });
  }

  public onWorkoutSinceFilterChange(value: string): void {
    this.handleFilterChange({ since: value });
  }

  public onWorkoutOrderByChange(value: string): void {
    this.handleFilterChange({ orderBy: value });
  }

  public onWorkoutOrderDirChange(value: string): void {
    const dir: WorkoutListFilterState['orderDir'] = value === 'asc' ? 'asc' : 'desc';
    this.handleFilterChange({ orderDir: dir });
  }

  private formatNumber(
    value: number | null | undefined,
    options?: Intl.NumberFormatOptions,
  ): string | null {
    if (value === undefined || value === null) {
      return null;
    }
    return value.toLocaleString(undefined, options);
  }
}

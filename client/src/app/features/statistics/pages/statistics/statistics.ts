import { AsyncPipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  OnInit,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { _, TranslatePipe, TranslateService, Translation } from '@ngx-translate/core';
import { firstValueFrom, Observable } from 'rxjs';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { FormatDistancePipe } from '../../../../core/pipes/format-distance.pipe';
import {
  MeasurementsApi,
  ProfileApi,
  StatisticsApi,
  WorkoutsApi,
} from '../../../../core/services/api';
import { Measurement } from '../../../../core/types/measurement';
import {
  ActiveEquipmentUsage,
  Statistics as StatisticsData,
  StatisticsInsights,
} from '../../../../core/types/statistics';
import { UserPreferredUnits } from '../../../../core/types/user';
import { formatCompactDuration } from '../../../../core/utils/formatters';
import { ActivityConsistencyGrid } from '../../components/activity-consistency-grid/activity-consistency-grid';
import { MeasurementsTrendCard } from '../../components/measurements-trend-card/measurements-trend-card';
import { SportBreakdownCard } from '../../components/sport-breakdown/sport-breakdown';
import {
  StatisticChartComponent,
  StatisticChartUnit,
} from '../../components/statistic-chart/statistic-chart';
import { StatisticsKpiBar } from '../../components/statistics-kpi-bar/statistics-kpi-bar';
import { StatisticsNav } from '../../components/statistics-nav/statistics-nav';
import { WeekdayDistributionChart } from '../../components/weekday-distribution/weekday-distribution';
import { YearlyComparisonChart } from '../../components/yearly-comparison-chart/yearly-comparison-chart';

type StatisticOption = {
  key: string;
  label: Observable<Translation>;
};

type PerSelection = 'auto' | 'day' | 'week' | 'month' | 'year';

type VolumeMetricKey =
  'distance' | 'duration_seconds' | 'up' | 'workouts' | 'repetitions' | 'weight';

type VolumeMetricConfig = {
  key: VolumeMetricKey;
  label: string;
  unit: StatisticChartUnit;
  filterNoDuration: boolean;
};

type EquipmentBarItem = ActiveEquipmentUsage & {
  sharePct: number;
};

@Component({
  selector: 'app-statistics',
  imports: [
    AsyncPipe,
    RouterLink,
    TranslatePipe,
    AppIcon,
    FormatDistancePipe,
    StatisticsNav,
    StatisticsKpiBar,
    StatisticChartComponent,
    SportBreakdownCard,
    ActivityConsistencyGrid,
    WeekdayDistributionChart,
    YearlyComparisonChart,
    MeasurementsTrendCard,
  ],
  templateUrl: './statistics.html',
  styleUrl: './statistics.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Statistics implements OnInit {
  private readonly statisticsApi = inject(StatisticsApi);
  private readonly workoutsApi = inject(WorkoutsApi);
  private readonly measurementsApi = inject(MeasurementsApi);
  private readonly profileApi = inject(ProfileApi);
  private readonly translate = inject(TranslateService);

  private requestSeq = 0;

  public readonly statistics = signal<StatisticsData | null>(null);
  public readonly insights = signal<StatisticsInsights | null>(null);
  public readonly measurements = signal<Measurement[]>([]);
  public readonly preferredUnits = signal<UserPreferredUnits | null>(null);
  public readonly availableTypes = signal<string[]>([]);

  public readonly loading = signal(true);
  public readonly refreshing = signal(false);
  public readonly error = signal<string | null>(null);

  public readonly selectedSince = signal<string>('1 year');
  public readonly selectedPer = signal<PerSelection>('auto');
  public readonly selectedType = signal<string>('');

  public readonly selectedVolumeMetric = signal<VolumeMetricKey>('duration_seconds');

  public readonly formatDuration = (seconds: number): string =>
    formatCompactDuration(seconds, { showSecondsWhenShort: true });

  public readonly sinceOptions: StatisticOption[] = [
    { key: '7 days', label: this.translate.stream(_('{{num}} days'), { num: 7 }) },
    { key: '30 days', label: this.translate.stream(_('{{num}} days'), { num: 30 }) },
    { key: '3 months', label: this.translate.stream(_('{{num}} months'), { num: 3 }) },
    { key: '6 months', label: this.translate.stream(_('{{num}} months'), { num: 6 }) },
    { key: 'ytd', label: this.translate.stream(_('Year to date')) },
    { key: '1 year', label: this.translate.stream(_('1 year')) },
    { key: '2 years', label: this.translate.stream(_('{{num}} years'), { num: 2 }) },
    { key: '5 years', label: this.translate.stream(_('{{num}} years'), { num: 5 }) },
    { key: 'forever', label: this.translate.stream(_('All time')) },
  ];

  public readonly perOptions: { key: PerSelection; label: Observable<Translation> }[] = [
    { key: 'auto', label: this.translate.stream(_('Auto')) },
    { key: 'day', label: this.translate.stream(_('Day')) },
    { key: 'week', label: this.translate.stream(_('Week')) },
    { key: 'month', label: this.translate.stream(_('Month')) },
    { key: 'year', label: this.translate.stream(_('Year')) },
  ];

  public readonly resolvedPer = computed<'day' | 'week' | 'month' | 'year'>(() => {
    const per = this.selectedPer();
    if (per !== 'auto') {
      return per;
    }
    switch (this.selectedSince()) {
      case '7 days':
      case '30 days':
      case '1 month':
        return 'day';
      case '3 months':
      case '6 months':
      case 'ytd':
        return 'week';
      case '5 years':
      case '10 years':
      case 'forever':
        return 'year';
      default:
        return 'month';
    }
  });

  public readonly sportFilterOptions = computed<{ value: string; label: string }[]>(() =>
    this.availableTypes().map((value) => ({
      value,
      label: getSportLabel(value) || value,
    })),
  );

  public readonly availableVolumeMetrics = computed<VolumeMetricConfig[]>(() => {
    const stats = this.statistics();
    const base: VolumeMetricConfig[] = [
      { key: 'duration_seconds', label: _('Duration'), unit: 'duration', filterNoDuration: true },
      { key: 'distance', label: _('Distance'), unit: 'distance', filterNoDuration: true },
      { key: 'up', label: _('Elevation'), unit: 'elevation', filterNoDuration: true },
      { key: 'workouts', label: _('Workouts'), unit: 'count', filterNoDuration: false },
    ];

    if (!stats?.buckets) {
      return base;
    }

    let hasReps = false;
    let hasWeight = false;
    for (const group of Object.values(stats.buckets)) {
      for (const b of Object.values(group.buckets)) {
        if (b.repetitions > 0) {
          hasReps = true;
        }
        if (b.weight > 0) {
          hasWeight = true;
        }
      }
    }

    if (hasReps) {
      base.push({
        key: 'repetitions',
        label: _('Repetitions'),
        unit: 'count',
        filterNoDuration: false,
      });
    }
    if (hasWeight) {
      base.push({ key: 'weight', label: _('Weight'), unit: 'weight', filterNoDuration: false });
    }
    return base;
  });

  public readonly activeVolumeMetric = computed<VolumeMetricConfig>(() => {
    const options = this.availableVolumeMetrics();
    const selected = this.selectedVolumeMetric();
    return options.find((opt) => opt.key === selected) ?? options[0];
  });

  public readonly hasMeasurementTrends = computed<boolean>(() => {
    const items = this.measurements();
    const withWeight = items.filter((m) => typeof m.weight === 'number' && m.weight > 0).length;
    const withRhr = items.filter(
      (m) => typeof m.resting_heart_rate === 'number' && m.resting_heart_rate > 0,
    ).length;
    const withFtp = items.filter((m) => typeof m.ftp === 'number' && m.ftp > 0).length;
    return withWeight >= 2 || withRhr >= 2 || withFtp >= 2;
  });

  public readonly equipmentItems = computed<EquipmentBarItem[]>(() => {
    const list = this.insights()?.active_equipment ?? [];
    if (list.length === 0) {
      return [];
    }
    const useDistance = list.some((e) => e.distance > 0);
    const maxVal = Math.max(...list.map((e) => (useDistance ? e.distance : e.duration_seconds)), 1);
    return list.map((e) => ({
      ...e,
      sharePct: Math.max(
        6,
        Math.round(((useDistance ? e.distance : e.duration_seconds) / maxVal) * 100),
      ),
    }));
  });

  public readonly hasYearlyComparison = computed<boolean>(
    () => (this.insights()?.yearly_comparison?.length ?? 0) > 0,
  );

  public ngOnInit(): void {
    void this.loadStaticMetadata();
    void this.loadData();
  }

  public onSinceChange(value: string): void {
    this.selectedSince.set(value);
    void this.loadData();
  }

  public onPerChange(value: string): void {
    this.selectedPer.set(value as PerSelection);
    void this.loadData();
  }

  public onTypeChange(value: string): void {
    this.selectedType.set(value);
    void this.loadData();
  }

  private async loadStaticMetadata(): Promise<void> {
    const [profileRes, filterRes, measurementsRes] = await Promise.allSettled([
      firstValueFrom(this.profileApi.getProfile()),
      firstValueFrom(this.workoutsApi.getWorkoutFilterOptions()),
      firstValueFrom(this.measurementsApi.getMeasurements({ page: 1, per_page: 100 })),
    ]);

    if (profileRes.status === 'fulfilled' && profileRes.value?.results?.profile?.preferred_units) {
      this.preferredUnits.set(profileRes.value.results.profile.preferred_units);
    }
    if (filterRes.status === 'fulfilled' && filterRes.value?.results?.types) {
      this.availableTypes.set(filterRes.value.results.types);
    }
    if (measurementsRes.status === 'fulfilled' && measurementsRes.value?.results) {
      this.measurements.set(measurementsRes.value.results);
    }
  }

  private async loadData(): Promise<void> {
    const seq = ++this.requestSeq;
    const initialLoad = this.statistics() === null;
    if (initialLoad) {
      this.loading.set(true);
    } else {
      this.refreshing.set(true);
    }
    this.error.set(null);

    const since = this.selectedSince();
    const per = this.resolvedPer();
    const workoutType = this.selectedType() || undefined;

    try {
      const [statsRes, insightsRes] = await Promise.all([
        firstValueFrom(
          this.statisticsApi.getStatistics({
            since,
            per,
            workout_type: workoutType,
          }),
        ),
        firstValueFrom(
          this.statisticsApi.getStatisticsInsights({
            since,
            workout_type: workoutType,
          }),
        ),
      ]);

      if (seq !== this.requestSeq) {
        return;
      }

      if (statsRes?.results) {
        this.statistics.set(statsRes.results);
      }
      if (insightsRes?.results) {
        this.insights.set(insightsRes.results);
      }
    } catch (err) {
      if (seq !== this.requestSeq) {
        return;
      }
      console.error('Failed to load statistics:', err);
      this.error.set(this.translate.instant(_('Failed to load statistics. Please try again.')));
    } finally {
      if (seq === this.requestSeq) {
        this.loading.set(false);
        this.refreshing.set(false);
      }
    }
  }
}

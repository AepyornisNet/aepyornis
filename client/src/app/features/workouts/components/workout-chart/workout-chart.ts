import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  input,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';

import {
  CategoryScale,
  Chart,
  ChartConfiguration,
  ChartDataset,
  ChartOptions,
  Colors,
  Decimation,
  Filler,
  Legend,
  LinearScale,
  LineController,
  LineElement,
  Plugin,
  PointElement,
  ScriptableLineSegmentContext,
  TimeScale,
  Tooltip,
  TooltipItem,
} from 'chart.js';
import 'chartjs-adapter-date-fns';
import zoomPlugin from 'chartjs-plugin-zoom';
import { MapDataDetails, WorkoutDetail } from '../../../../core/types/workout';
import { WorkoutDetailCoordinatorService } from '../../services/workout-detail-coordinator.service';
import { User } from '../../../../core/services/user';
import { FTP_ZONE_COLORS, HR_ZONE_COLORS } from '../zone-colors';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { getMetricDef } from '../../../../core/config/metrics';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { FormatSpeedPipe } from '../../../../core/pipes/format-speed.pipe';
import { FormatElevationPipe } from '../../../../core/pipes/format-elevation.pipe';

Chart.register(
  TimeScale,
  CategoryScale,
  LinearScale,
  PointElement,
  LineController,
  LineElement,
  Filler,
  Decimation,
  Colors,
  Tooltip,
  Legend,
  zoomPlugin,
);

type MetricConfig = {
  formatter?: (val: number) => string;
  labelFormatter?: (val: number) => string;
  formatterYaxis?: boolean;
  yaxis?: boolean | { min?: number; max?: number; position?: string };
  hiddenByDefault?: boolean;
};

@Component({
  selector: 'app-workout-chart',
  templateUrl: './workout-chart.html',
  styleUrl: './workout-chart.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [AppIcon, TranslatePipe],
})
export class WorkoutChartComponent implements AfterViewInit, OnDestroy {
  private readonly chartCanvas = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');

  public readonly mapData = input<MapDataDetails | undefined>();
  public readonly extraMetrics = input<string[]>([]);
  public readonly viewMode = input<'time' | 'distance'>('time');
  public readonly workout = input<WorkoutDetail | null>(null);

  public readonly legendItems = signal<
    { label: string; hidden: boolean; datasetIndex: number; metricKey: string }[]
  >([]);

  // Opt-in planned target corridor overlay (off by default)
  public readonly showTargets = signal(false);

  public readonly hasPlannedTargets = computed(() => {
    const steps = this.workout()?.planned_workout?.steps;
    if (!steps?.length) {
      return false;
    }
    return steps.some(
      (s) =>
        s.target &&
        s.target.type !== 'open' &&
        (this.isFiniteNumber(s.target.resolved_low) ||
          this.isFiniteNumber(s.target.resolved_high)) &&
        ((this.isFiniteNumber(s.start_index) && this.isFiniteNumber(s.end_index)) ||
          Boolean(s.start_time && s.end_time)),
    );
  });

  private isFiniteNumber(value: number | null | undefined): value is number {
    return typeof value === 'number' && Number.isFinite(value);
  }

  public getMetricIcon(key: string): string {
    return getMetricDef(key).icon;
  }

  public getMetricColorClass(key: string): string {
    return getMetricDef(key).colorClass;
  }

  private translate = inject(TranslateService);
  private formatSpeedPipe = inject(FormatSpeedPipe);
  private formatElevationPipe = inject(FormatElevationPipe);
  private coordinatorService = inject(WorkoutDetailCoordinatorService);
  private userService = inject(User);
  private chart?: Chart;
  private timeLabels: number[] = [];
  private isUpdatingFromZoom = false; // Flag to prevent infinite loops
  private datasetMetricKeys: string[] = [];

  private get mapDataValue(): MapDataDetails | undefined {
    return this.mapData();
  }

  private get extraMetricsValue(): string[] {
    return this.extraMetrics();
  }

  public constructor() {
    // React to interval selection changes from the coordinator service
    effect(() => {
      const selection = this.coordinatorService.selectedInterval();
      const mapData = this.mapDataValue;

      // Don't react if the change came from our own zoom
      if (this.isUpdatingFromZoom) {
        return;
      }

      if (!mapData || !selection) {
        // Only reset zoom if there's no selection
        if (!selection && this.chart) {
          this.resetZoom();
        }
        return;
      }

      // Zoom to the selected interval
      const startTime = new Date(mapData.time[selection.startIndex]).getTime();
      const endTime = new Date(mapData.time[selection.endIndex]).getTime();
      this.zoomToRange(startTime, endTime);
    });

    // Update chart state when inputs change
    effect(() => {
      const mapData = this.mapDataValue;
      const metrics = this.extraMetricsValue;
      if (!mapData || mapData.time.length === 0 || !this.chart) {
        return;
      }

      // `metrics` dependency ensures we refresh datasets when requested metrics change
      void metrics;
      this.updateChart();
    });
  }

  public ngAfterViewInit(): void {
    setTimeout(() => {
      this.initChart();
    }, 100);
  }

  public ngOnDestroy(): void {
    if (this.chart) {
      this.chart.destroy();
    }
  }

  public zoomToRange(startTime: number, endTime: number): void {
    const mapData = this.mapDataValue;
    if (!this.chart || !mapData) {
      return;
    }

    let min = startTime;
    let max = endTime;

    if (this.viewMode() === 'distance') {
      // Convert time to distance
      const startIndex = this.timeLabels.indexOf(startTime);
      const endIndex = this.timeLabels.indexOf(endTime);
      if (startIndex >= 0 && endIndex >= 0) {
        min = mapData.distance[startIndex];
        max = mapData.distance[endIndex];
      }
    }

    this.chart.zoomScale('x', { min, max });
  }

  public resetZoom(): void {
    if (!this.chart) {
      return;
    }

    this.chart.resetZoom();
  }

  /**
   * Handle chart zoom/pan events and translate them to interval selections
   */
  private onChartZoom(chart: Chart): void {
    const mapData = this.mapDataValue;
    if (!mapData) {
      return;
    }

    // Get the current visible range from the chart
    const xScale = chart.scales['x'];
    if (!xScale) {
      return;
    }

    const visibleMin = xScale.min;
    const visibleMax = xScale.max;

    // Check if we're at full zoom (original bounds)
    const originalMin =
      this.viewMode() === 'time' ? new Date(mapData.time[0]).valueOf() : mapData.distance[0];
    const originalMax =
      this.viewMode() === 'time'
        ? new Date(mapData.time[mapData.time.length - 1]).valueOf()
        : mapData.distance[mapData.distance.length - 1];

    // If we're at full zoom, clear the selection
    if (Math.abs(visibleMin - originalMin) < 1 && Math.abs(visibleMax - originalMax) < 1) {
      this.isUpdatingFromZoom = true;
      this.coordinatorService.clearSelection();
      this.isUpdatingFromZoom = false;
      return;
    }

    // Find the indices corresponding to the visible range
    let startIndex = 0;
    let endIndex = mapData.time.length - 1;

    if (this.viewMode() === 'time') {
      // Find indices based on time
      for (let i = 0; i < mapData.time.length; i++) {
        const time = new Date(mapData.time[i]).valueOf();
        if (time >= visibleMin) {
          startIndex = i;
          break;
        }
      }
      for (let i = mapData.time.length - 1; i >= 0; i--) {
        const time = new Date(mapData.time[i]).valueOf();
        if (time <= visibleMax) {
          endIndex = i;
          break;
        }
      }
    } else {
      // Find indices based on distance
      for (let i = 0; i < mapData.distance.length; i++) {
        if (mapData.distance[i] >= visibleMin) {
          startIndex = i;
          break;
        }
      }
      for (let i = mapData.distance.length - 1; i >= 0; i--) {
        if (mapData.distance[i] <= visibleMax) {
          endIndex = i;
          break;
        }
      }
    }

    // Update the coordinator service with the new selection
    this.isUpdatingFromZoom = true;
    this.coordinatorService.selectInterval(startIndex, endIndex);
    this.isUpdatingFromZoom = false;
  }

  private updateLegendItems(): void {
    if (!this.chart) {
      return;
    }
    const items = this.chart.data.datasets.map((dataset, index) => {
      const meta = this.chart!.getDatasetMeta(index);
      return {
        label: dataset.label || '',
        hidden: meta.hidden === null ? Boolean(dataset.hidden) : meta.hidden,
        datasetIndex: index,
        metricKey: this.datasetMetricKeys[index] || '',
      };
    });
    this.legendItems.set(items);
  }

  public toggleDataset(item: { datasetIndex: number }): void {
    if (!this.chart) {
      return;
    }
    const index = item.datasetIndex;
    const meta = this.chart.getDatasetMeta(index);
    const dataset = this.chart.data.datasets[index];
    const isHidden = meta.hidden === null ? Boolean(dataset.hidden) : meta.hidden;
    meta.hidden = !isHidden;

    const yAxisID = meta.yAxisID;
    if (yAxisID && this.chart.options.scales![yAxisID]) {
      (this.chart.options.scales![yAxisID] as { display?: boolean }).display = !meta.hidden;
    }
    this.chart.update();
    this.updateLegendItems();
  }

  public toggleTargets(): void {
    const next = !this.showTargets();
    this.showTargets.set(next);

    if (!this.chart) {
      return;
    }

    if (next) {
      const targetMetrics = new Set(
        (this.workout()?.planned_workout?.steps ?? [])
          .filter(
            (s) =>
              s.target &&
              s.target.type !== 'open' &&
              (this.isFiniteNumber(s.target.resolved_low) ||
                this.isFiniteNumber(s.target.resolved_high)),
          )
          .map((s) => s.target!.type),
      );

      for (const metricKey of targetMetrics) {
        const dsIdx = this.datasetMetricKeys.indexOf(metricKey);
        if (dsIdx >= 0) {
          const meta = this.chart.getDatasetMeta(dsIdx);
          const ds = this.chart.data.datasets[dsIdx];
          const isHidden = meta.hidden === null ? Boolean(ds.hidden) : meta.hidden;
          if (isHidden) {
            meta.hidden = false;
            if (meta.yAxisID && this.chart.options.scales?.[meta.yAxisID]) {
              (this.chart.options.scales[meta.yAxisID] as { display?: boolean }).display = true;
            }
          }
        }
      }
      this.updateLegendItems();
    }

    this.chart.update();
  }

  private createTargetBandPlugin(): Plugin {
    return {
      id: 'plannedTargetBands',
      beforeDatasetsDraw: (chart): void => {
        if (!this.showTargets()) {
          return;
        }
        const steps = this.workout()?.planned_workout?.steps;
        const mapData = this.mapDataValue;
        const xScale = chart.scales['x'];
        if (!steps?.length || !mapData || !xScale) {
          return;
        }

        const { ctx, chartArea } = chart;
        if (!chartArea) {
          return;
        }

        ctx.save();
        ctx.beginPath();
        ctx.rect(
          chartArea.left,
          chartArea.top,
          chartArea.right - chartArea.left,
          chartArea.bottom - chartArea.top,
        );
        ctx.clip();

        for (const step of steps) {
          const target = step.target;
          if (
            !target ||
            target.type === 'open' ||
            (!this.isFiniteNumber(target.resolved_low) &&
              !this.isFiniteNumber(target.resolved_high))
          ) {
            continue;
          }

          const dsIdx = this.datasetMetricKeys.indexOf(target.type);
          if (dsIdx < 0) {
            continue;
          }
          const meta = chart.getDatasetMeta(dsIdx);
          const ds = chart.data.datasets[dsIdx];
          const isHidden = meta.hidden === null ? Boolean(ds.hidden) : meta.hidden;
          if (isHidden) {
            continue;
          }

          const yScale = chart.scales[meta.yAxisID || target.type];
          if (!yScale) {
            continue;
          }

          let xStartVal: number | null = null;
          let xEndVal: number | null = null;

          if (this.viewMode() === 'time') {
            if (this.isFiniteNumber(step.start_index) && mapData.time[step.start_index]) {
              xStartVal = new Date(mapData.time[step.start_index]).valueOf();
            } else if (step.start_time) {
              xStartVal = new Date(step.start_time).valueOf();
            }
            if (this.isFiniteNumber(step.end_index) && mapData.time[step.end_index]) {
              xEndVal = new Date(mapData.time[step.end_index]).valueOf();
            } else if (step.end_time) {
              xEndVal = new Date(step.end_time).valueOf();
            }
          } else {
            if (
              this.isFiniteNumber(step.start_index) &&
              this.isFiniteNumber(mapData.distance[step.start_index])
            ) {
              xStartVal = mapData.distance[step.start_index];
            }
            if (
              this.isFiniteNumber(step.end_index) &&
              this.isFiniteNumber(mapData.distance[step.end_index])
            ) {
              xEndVal = mapData.distance[step.end_index];
            }
          }

          if (xStartVal === null || xEndVal === null || xEndVal <= xStartVal) {
            continue;
          }

          const x1 = xScale.getPixelForValue(xStartVal);
          const x2 = xScale.getPixelForValue(xEndVal);
          if (x2 < chartArea.left || x1 > chartArea.right) {
            continue;
          }

          const yTop = this.isFiniteNumber(target.resolved_high)
            ? yScale.getPixelForValue(target.resolved_high)
            : chartArea.top;
          const yBottom = this.isFiniteNumber(target.resolved_low)
            ? yScale.getPixelForValue(target.resolved_low)
            : chartArea.bottom;

          const top = Math.min(yTop, yBottom);
          const height = Math.max(Math.abs(yBottom - yTop), 2);

          ctx.fillStyle = 'rgba(34, 197, 94, 0.16)';
          ctx.fillRect(x1, top, x2 - x1, height);

          ctx.strokeStyle = 'rgba(22, 163, 74, 0.65)';
          ctx.lineWidth = 1;
          ctx.setLineDash([4, 3]);
          if (this.isFiniteNumber(target.resolved_high)) {
            ctx.beginPath();
            ctx.moveTo(x1, yTop);
            ctx.lineTo(x2, yTop);
            ctx.stroke();
          }
          if (this.isFiniteNumber(target.resolved_low)) {
            ctx.beginPath();
            ctx.moveTo(x1, yBottom);
            ctx.lineTo(x2, yBottom);
            ctx.stroke();
          }
          ctx.setLineDash([]);
        }

        ctx.restore();
      },
    };
  }

  private initChart(): void {
    const canvasRef = this.chartCanvas();
    const mapData = this.mapDataValue;
    if (!canvasRef || !mapData || mapData.time.length === 0) {
      return;
    }

    const ctx = canvasRef.nativeElement.getContext('2d');
    if (!ctx) {
      return;
    }

    const config: ChartConfiguration = {
      type: 'line',
      data: {
        labels: this.getLabels(),
        datasets: this.getDatasets(),
      },
      options: this.getChartOptions(),
      plugins: [this.createTargetBandPlugin()],
    };

    this.chart = new Chart(ctx, config);
    this.updateLegendItems();
  }

  private updateChart(): void {
    const mapData = this.mapDataValue;
    if (!this.chart || !mapData || mapData.time.length === 0) {
      this.initChart();
      return;
    }

    this.chart.data.labels = this.getLabels();
    this.chart.data.datasets = this.getDatasets();
    this.chart.options = this.getChartOptions();
    this.chart.update();
    this.updateLegendItems();
  }

  private getLabels(): (number | Date)[] {
    const mapData = this.mapDataValue;
    if (!mapData) {
      return [];
    }

    this.timeLabels = mapData.time.map((timestamp: string) => new Date(timestamp).valueOf());

    if (this.viewMode() === 'time') {
      return this.timeLabels;
    } else {
      return mapData.distance;
    }
  }

  private getDatasets(): ChartDataset[] {
    const mapData = this.mapDataValue;
    if (!mapData) {
      return [];
    }

    const metrics = this.extraMetricsValue;
    const metricSettings = this.getMetricSettings();
    const datasets: ChartDataset[] = [];
    this.datasetMetricKeys = []; // Reset local metric keys tracker

    const hasDefaultSpeed = this.hasMeaningfulSeries(mapData.speed, false);
    const hasDefaultElevation = this.hasMeaningfulSeries(mapData.elevation, false);

    // Add speed dataset
    if (hasDefaultSpeed) {
      datasets.push({
        type: 'line',
        label: 'Speed',
        data: mapData.speed,
        yAxisID: 'speed',
        spanGaps: true,
        hidden: false,
        borderColor: getMetricDef('speed').color,
        backgroundColor: getMetricDef('speed').color,
      });
      this.datasetMetricKeys.push('speed');
    }

    // Add extra metrics
    if (mapData.extra_metrics) {
      let firstHiddenExtraMetricIdx = -1;

      for (const metric of metrics) {
        if (metric === 'speed') {
          continue;
        } // Already handled

        if (
          mapData.extra_metrics[metric] &&
          this.hasMeaningfulSeries(mapData.extra_metrics[metric], true)
        ) {
          const settings = metricSettings[metric];
          const hiddenByDefault = settings?.hiddenByDefault || true;
          const metricIndex = metrics.indexOf(metric);
          datasets.push({
            type: 'line',
            label: this.getMetricLabel(metric),
            data: mapData.extra_metrics[metric] as number[],
            yAxisID: metric,
            spanGaps: true,
            hidden: hiddenByDefault,
            borderColor: getMetricDef(metric, metricIndex).color,
            backgroundColor: getMetricDef(metric, metricIndex).color,
            ...(metric === 'heart-rate'
              ? {
                  segment: {
                    borderColor: (ctx: ScriptableLineSegmentContext): string =>
                      this.zoneColor(
                        mapData,
                        'hr-zone',
                        ctx.p0DataIndex,
                        HR_ZONE_COLORS,
                        getMetricDef('heart-rate').color,
                      ),
                  },
                }
              : {}),
            ...(metric === 'power'
              ? {
                  segment: {
                    borderColor: (ctx: ScriptableLineSegmentContext): string =>
                      this.zoneColor(
                        mapData,
                        'zone',
                        ctx.p0DataIndex,
                        FTP_ZONE_COLORS,
                        getMetricDef('power').color,
                      ),
                  },
                }
              : {}),
          });
          this.datasetMetricKeys.push(metric);

          if (hiddenByDefault && firstHiddenExtraMetricIdx < 0) {
            firstHiddenExtraMetricIdx = datasets.length - 1;
          }
        }
      }

      // Keep default behavior (speed/elevation visible) unless both are unavailable.
      // In that case, reveal the first available extra metric so the chart is not empty.
      if (!hasDefaultSpeed && !hasDefaultElevation && firstHiddenExtraMetricIdx >= 0) {
        datasets[firstHiddenExtraMetricIdx].hidden = false;
      }
    }

    // Add elevation dataset with area fill
    if (this.hasMeaningfulSeries(mapData.elevation, false)) {
      datasets.push({
        type: 'line',
        label: 'Elevation',
        data: mapData.elevation,
        yAxisID: 'elevation',
        fill: 'start',
        spanGaps: true,
        hidden: false,
        borderColor: getMetricDef('elevation').color,
        backgroundColor: getMetricDef('elevation').color + '20',
      });
      this.datasetMetricKeys.push('elevation');
    }

    return datasets;
  }

  private getMetricLabel(metric: string): string {
    const labels: Record<string, string> = {
      speed: this.translate.instant('Speed'),
      elevation: this.translate.instant('workout.elevation'),
      'heart-rate': this.translate.instant('Heart rate'),
      'respiration-rate': this.translate.instant('Respiration rate'),
      cadence: this.translate.instant('Cadence'),
      temperature: this.translate.instant('Temperature'),
      power: this.translate.instant('Power'),
    };
    return labels[metric] || metric;
  }

  private getChartOptions(): ChartOptions {
    const mapData = this.mapDataValue;
    if (!mapData) {
      return {};
    }

    const metricSettings = this.getMetricSettings();

    return {
      maintainAspectRatio: false,
      animation: false,
      scales: {
        x: {
          type: this.viewMode() === 'time' ? 'time' : 'linear',
          time: this.viewMode() === 'time' ? { unit: 'minute' } : undefined,
          min:
            this.viewMode() === 'time' ? new Date(mapData.time[0]).valueOf() : mapData.distance[0],
          max:
            this.viewMode() === 'time'
              ? new Date(mapData.time[mapData.time.length - 1]).valueOf()
              : mapData.distance[mapData.distance.length - 1],
          ticks: {
            callback: (val: string | number): string => {
              if (this.viewMode() === 'distance') {
                const numVal = val as number;
                return `${numVal % 1 ? numVal.toFixed(1) : numVal} km`;
              }
              return new Date(val as number).toTimeString().substr(0, 5);
            },
          },
        },
        ...this.buildYAxes(metricSettings),
      },
      elements: {
        point: {
          radius: 0,
        },
      },
      interaction: {
        mode: 'index',
        intersect: false,
      },
      onHover: (_, item): void => {
        if (item.length) {
          this.coordinatorService.selectHoverIndex(item[0].index);
        }
      },
      plugins: {
        decimation: {
          enabled: true,
          algorithm: 'lttb',
        },
        legend: {
          display: false,
        },
        tooltip: {
          callbacks: {
            title: (tooltipItems: TooltipItem<'line'>[]): string => {
              const items = tooltipItems;
              if (!items[0]) {
                return '';
              }
              const x = items[0].parsed.x as number;
              if (this.viewMode() === 'distance') {
                return `${x.toFixed(2)} km`;
              }
              return new Date(x).toTimeString().substr(0, 5);
            },
            label: (tooltipItem: unknown): string => {
              type TooltipItem = {
                dataset?: { label?: string; yAxisID?: string };
                formattedValue?: string;
                raw?: unknown;
              };
              const ti = tooltipItem as TooltipItem;
              const yAxisID = ti.dataset?.yAxisID as string | undefined;
              const settings = yAxisID ? metricSettings[yAxisID] : undefined;
              let value = ti.formattedValue ?? '';
              if (settings && settings.formatter) {
                value = settings.formatter(ti.raw as number);
              }
              return `${ti.dataset?.label}: ${value}`;
            },
          },
        },
        zoom: {
          limits: {
            x: { min: 'original', max: 'original' },
            y: { min: 'original', max: 'original' },
          },
          zoom: {
            drag: {
              enabled: true,
            },
            wheel: {
              enabled: true,
            },
            mode: 'x',
            onZoomComplete: ({ chart }: { chart: Chart }): void => {
              this.onChartZoom(chart);
            },
          },
        },
      },
    };
  }

  private buildYAxes(metricSettings: Record<string, MetricConfig>): Record<string, unknown> {
    const axes: Record<string, unknown> = {};

    for (const metric of Object.keys(metricSettings)) {
      if (metricSettings[metric].yaxis === false) {
        continue;
      }

      const yaxisConfig = metricSettings[metric].yaxis;
      const isYaxisObject = typeof yaxisConfig === 'object';

      axes[metric] = {
        display: !metricSettings[metric].hiddenByDefault,
        position: isYaxisObject && yaxisConfig.position ? yaxisConfig.position : 'left',
        ...(isYaxisObject ? yaxisConfig : {}),
        ticks: {
          callback: (val: number): string | number => {
            const settings = metricSettings[metric];
            if (settings.formatterYaxis && settings.labelFormatter) {
              return settings.labelFormatter(val);
            }
            return val;
          },
        },
      };
    }

    return axes;
  }

  private getMetricSettings(): Record<string, MetricConfig> {
    const workout = this.workout();

    return {
      speed: {
        formatter: (val: number) => `${this.formatSpeedPipe.transform(val, workout?.type)}`,
        labelFormatter: (val: number) => `${this.formatSpeedPipe.transform(val, workout?.type)}`,
        formatterYaxis: true,
        yaxis: { min: 0 },
      },
      elevation: {
        formatter: (val: number) => `${this.formatElevationPipe.transform(val)}`,
        labelFormatter: (val: number) => `${this.formatElevationPipe.transform(val)}`,
        formatterYaxis: true,
        yaxis: { position: 'right' },
      },
      'heart-rate': {
        formatter: (val: number) => `${val ?? '-'} bpm`,
        labelFormatter: (val: number) => `${val} bpm`,
        formatterYaxis: true,
        hiddenByDefault: true,
        yaxis: {},
      },
      cadence: {
        formatter: (val: number) => `${val ?? '-'}`,
        labelFormatter: (val: number) => `${val}`,
        formatterYaxis: true,
        hiddenByDefault: true,
        yaxis: { min: 0 },
      },
      temperature: {
        formatter: (val: number) => `${val ?? '-'} °C`,
        labelFormatter: (val: number) => `${val} °C`,
        formatterYaxis: true,
        hiddenByDefault: true,
        yaxis: {},
      },
      power: {
        formatter: (val: number) => `${val !== null && val !== undefined ? val.toFixed(0) : '-'} W`,
        labelFormatter: (val: number) => `${(val ?? 0).toFixed(0)} W`,
        formatterYaxis: true,
        hiddenByDefault: true,
        yaxis: { min: 0, position: 'right' },
      },
    };
  }

  private zoneColor(
    mapData: MapDataDetails,
    metricKey: string,
    index: number | undefined,
    palette: Record<number, string>,
    fallback: string,
  ): string {
    if (!mapData?.extra_metrics || index === undefined) {
      return fallback;
    }

    const zones = mapData.extra_metrics[metricKey] as (number | null | undefined)[] | undefined;
    if (!zones || index < 0 || index >= zones.length) {
      return fallback;
    }

    const zone = zones[index];
    if (typeof zone !== 'number') {
      return fallback;
    }

    return palette[zone] ?? fallback;
  }

  private hasMeaningfulSeries(
    values: (number | null | undefined)[] | undefined,
    allowZero: boolean,
  ): boolean {
    if (!Array.isArray(values)) {
      return false;
    }

    return values.some(
      (value) =>
        typeof value === 'number' && Number.isFinite(value) && (allowZero || Math.abs(value) > 0),
    );
  }
}

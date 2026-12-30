import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  effect,
  ElementRef,
  inject,
  input,
  OnDestroy,
  viewChild,
} from '@angular/core';
import {
  BarController,
  BarElement,
  CategoryScale,
  Chart,
  ChartConfiguration,
  ChartDataset,
  Colors,
  Filler,
  Legend,
  LinearScale,
  LineController,
  LineElement,
  PointElement,
  TimeScale,
  Tooltip,
} from 'chart.js';
import 'chartjs-adapter-date-fns';
import { TranslateService } from '@ngx-translate/core';
import { getSportLabel } from '../../../../core/i18n/sport-labels';
import { Statistics } from '../../../../core/types/statistics';
import { UserPreferredUnits } from '../../../../core/types/user';
import {
  convertDistance,
  convertElevation,
  convertSpeed,
  formatCadence,
  formatCompactDuration,
} from '../../../../core/utils/formatters';

Chart.register(
  TimeScale,
  CategoryScale,
  LinearScale,
  BarController,
  BarElement,
  LineController,
  LineElement,
  PointElement,
  Filler,
  Colors,
  Tooltip,
  Legend,
);

const SPORT_PALETTE: Record<string, string> = {
  running: '#fa7a1c',
  ultra: '#ea580c',
  cycling: '#3b82f6',
  e_biking: '#60a5fa',
  hiking: '#10b981',
  walking: '#34d399',
  mountaineering: '#059669',
  swimming: '#06b6d4',
  kayaking: '#0ea5e9',
  rowing: '#0284c7',
  alpine_skiing: '#a855f7',
  cross_country_skiing: '#c084fc',
  snowboarding: '#9333ea',
  training: '#ec4899',
  fitness_equipment: '#f43f5e',
  hiit: '#e11d48',
};

const FALLBACK_COLORS = ['#fa7a1c', '#3b82f6', '#10b981', '#a855f7', '#06b6d4', '#ec4899'];

export type StatisticChartMode = 'stacked-bar' | 'bar' | 'line';
export type StatisticChartUnit =
  | 'count'
  | 'duration'
  | 'distance'
  | 'elevation'
  | 'speed'
  | 'pace'
  | 'bpm'
  | 'watts'
  | 'cadence'
  | 'weight';

@Component({
  selector: 'app-statistic-chart',
  imports: [],
  template: `<div class="statistic-chart-wrap"><canvas #chartCanvas></canvas></div>`,
  styles: [
    `
      .statistic-chart-wrap {
        position: relative;
        height: 290px;
        width: 100%;
      }
    `,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StatisticChartComponent implements AfterViewInit, OnDestroy {
  private readonly chartCanvas = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');
  private readonly translate = inject(TranslateService);

  public readonly stats = input.required<Statistics | null>();
  public readonly preferredUnits = input<UserPreferredUnits>();
  public readonly filterNoDuration = input<boolean>(false);
  public readonly type = input.required<string>();
  public readonly unit = input<StatisticChartUnit>('count');
  public readonly chartMode = input<StatisticChartMode>('stacked-bar');
  public readonly per = input<'day' | 'week' | 'month' | 'year'>('month');

  private chart?: Chart;
  private currentChartType: 'bar' | 'line' = 'bar';

  public constructor() {
    effect(() => {
      const statsData = this.stats();
      this.preferredUnits();
      this.type();
      this.unit();
      this.per();
      const mode = this.chartMode();
      const desiredType = mode === 'line' ? 'line' : 'bar';

      if (this.chart && desiredType !== this.currentChartType) {
        this.chart.destroy();
        this.chart = undefined;
        this.initChart();
        return;
      }

      if (statsData && this.chart) {
        this.updateChart();
      }
    });
  }

  public ngAfterViewInit(): void {
    this.initChart();
  }

  public ngOnDestroy(): void {
    this.chart?.destroy();
  }

  private initChart(): void {
    const canvasRef = this.chartCanvas();
    if (!canvasRef) {
      return;
    }

    const ctx = canvasRef.nativeElement.getContext('2d');
    if (!ctx) {
      return;
    }

    const isLine = this.chartMode() === 'line';
    this.currentChartType = isLine ? 'line' : 'bar';

    const config: ChartConfiguration<'bar' | 'line'> = {
      type: this.currentChartType,
      data: {
        datasets: [],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        interaction: {
          mode: 'index',
          intersect: false,
        },
        plugins: {
          legend: {
            position: 'top',
            labels: {
              usePointStyle: true,
              pointStyle: 'circle',
              boxWidth: 12,
              boxHeight: 6,
              padding: 20,
            },
          },
          tooltip: {
            callbacks: {
              label: (context) => {
                const label = context.dataset.label || '';
                const value = context.parsed.y;
                if (value === null || value === undefined) {
                  return '';
                }
                return this.formatTooltipValue(label, value);
              },
            },
          },
        },
        scales: {
          x: {
            type: 'time',
            stacked: this.chartMode() === 'stacked-bar',
            time: {
              unit: this.per(),
            },
            grid: {
              display: false,
            },
          },
          y: {
            beginAtZero: !isLine,
            stacked: this.chartMode() === 'stacked-bar',
            reverse: this.unit() === 'pace',
            ticks: {
              callback: (value) => this.formatAxisValue(Number(value)),
            },
          },
        },
      },
    };

    this.chart = new Chart(ctx, config);
    this.updateChart();
  }

  private updateChart(): void {
    if (!this.chart) {
      return;
    }

    const statsData = this.stats();
    if (!statsData || !statsData.buckets) {
      this.chart.data.datasets = [];
      this.chart.update();
      return;
    }

    const timeUnit = this.per();
    const isStacked = this.chartMode() === 'stacked-bar';
    const isLine = this.chartMode() === 'line';
    const isPace = this.unit() === 'pace';

    const xScale = this.chart.options.scales?.['x'];
    if (xScale && 'time' in xScale && xScale.time) {
      xScale.time.unit = timeUnit;
      xScale.stacked = isStacked;
    }

    const yScale = this.chart.options.scales?.['y'];
    if (yScale) {
      (yScale as { stacked?: boolean; reverse?: boolean; beginAtZero?: boolean }).stacked =
        isStacked;
      (yScale as { stacked?: boolean; reverse?: boolean; beginAtZero?: boolean }).reverse = isPace;
      (yScale as { stacked?: boolean; reverse?: boolean; beginAtZero?: boolean }).beginAtZero =
        !isLine;
    }

    const entries = Object.entries(statsData.buckets);
    const datasets: ChartDataset<'bar' | 'line', { x: number; y: number }[]>[] = [];

    entries.forEach(([, value], idx) => {
      const color =
        SPORT_PALETTE[value.workout_type] ?? FALLBACK_COLORS[idx % FALLBACK_COLORS.length];

      const points = Object.values(value.buckets)
        .filter((e) => !this.filterNoDuration() || e.duration > 0)
        .map((e) => ({
          x: this.parseBucketTimestamp(e.bucket),
          y: this.getValueForType(e as unknown as Record<string, unknown>),
        }))
        .filter((pt) => Number.isFinite(pt.x) && Number.isFinite(pt.y) && (!isLine || pt.y > 0))
        .sort((a, b) => a.x - b.x);

      if (points.length === 0) {
        return;
      }

      const sportLabel = getSportLabel(value.workout_type) || value.local_workout_type;
      const translatedLabel = this.translate.instant(sportLabel);

      if (isLine) {
        datasets.push({
          type: 'line',
          label: translatedLabel,
          data: points,
          borderColor: color,
          backgroundColor: `${color}22`,
          pointBackgroundColor: color,
          pointRadius: 3,
          pointHoverRadius: 5,
          borderWidth: 2,
          tension: 0.3,
          spanGaps: true,
        });
      } else {
        datasets.push({
          type: 'bar',
          label: translatedLabel,
          data: points,
          backgroundColor: `${color}cc`,
          hoverBackgroundColor: color,
          borderRadius: 4,
          maxBarThickness: 36,
        });
      }
    });

    if (this.chart.options.plugins?.legend) {
      this.chart.options.plugins.legend.display = datasets.length > 1;
    }

    this.chart.data.datasets = datasets as unknown as ChartDataset[];
    this.chart.update();
  }

  private parseBucketTimestamp(bucket: string): number {
    const isoMatch = /^(\d{4})-(\d{2})-(\d{2})$/.exec(bucket);
    if (isoMatch) {
      return new Date(Number(isoMatch[1]), Number(isoMatch[2]) - 1, Number(isoMatch[3])).getTime();
    }
    const parsed = new Date(bucket);
    return parsed.getTime();
  }

  private getValueForType(bucket: Record<string, unknown>): number {
    const raw = bucket[this.type()];
    const numeric = typeof raw === 'number' && Number.isFinite(raw) ? raw : 0;
    const unitType = this.unit();
    const units = this.preferredUnits();

    switch (unitType) {
      case 'distance':
        return convertDistance(numeric, units?.distance ?? 'km') ?? 0;
      case 'elevation':
        return convertElevation(numeric, units?.elevation ?? 'm');
      case 'speed':
        return convertSpeed(numeric, units?.speed ?? 'km/h', 'cycling');
      case 'pace':
        return numeric > 0 ? convertSpeed(numeric, units?.speed ?? 'km/h', 'running') : 0;
      default:
        return numeric;
    }
  }

  private formatValue(value: number): string {
    const unitType = this.unit();
    const units = this.preferredUnits();

    switch (unitType) {
      case 'duration':
        return formatCompactDuration(value, { showSecondsWhenShort: true });
      case 'distance':
        return `${value.toFixed(1)} ${units?.distance ?? 'km'}`;
      case 'elevation':
        return `${Math.round(value)} ${units?.elevation ?? 'm'}`;
      case 'speed':
        return `${value.toFixed(1)} ${units?.speed ?? 'km/h'}`;
      case 'pace': {
        const paceUnit = (units?.speed ?? 'km/h') === 'km/h' ? 'km' : 'mi';
        let mins = Math.floor(value);
        let secs = Math.round((value - mins) * 60);
        if (secs === 60) {
          mins += 1;
          secs = 0;
        }
        return `${mins}:${secs.toString().padStart(2, '0')} /${paceUnit}`;
      }
      case 'bpm':
        return `${Math.round(value)} bpm`;
      case 'watts':
        return `${Math.round(value)} W`;
      case 'cadence':
        return formatCadence(value, this.type());
      case 'weight':
        return `${value.toFixed(1)} ${units?.weight ?? 'kg'}`;
      default:
        return `${Math.round(value)}`;
    }
  }

  private formatTooltipValue(label: string, value: number): string {
    return `${label}: ${this.formatValue(value)}`;
  }

  private formatAxisValue(value: number): string {
    return this.formatValue(value);
  }
}

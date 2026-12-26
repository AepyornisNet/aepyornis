import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  effect,
  ElementRef,
  input,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';
import {
  CategoryScale,
  Chart,
  ChartDataset,
  Legend,
  LinearScale,
  LineController,
  LineElement,
  PointElement,
  Tooltip,
} from 'chart.js';
import { _, TranslatePipe } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { YearlyComparisonSeries } from '../../../../core/types/statistics';
import { UserPreferredUnits } from '../../../../core/types/user';
import {
  convertDistance,
  convertElevation,
  formatCompactDuration,
} from '../../../../core/utils/formatters';

Chart.register(
  LineController,
  LineElement,
  PointElement,
  CategoryScale,
  LinearScale,
  Tooltip,
  Legend,
);

type YearlyMetric = 'distance' | 'duration_seconds' | 'up';

const YEAR_COLORS = ['#94a3b8', '#3b82f6', '#fa7a1c'];

@Component({
  selector: 'app-yearly-comparison-chart',
  imports: [AppIcon, TranslatePipe],
  template: `
    <section class="app-surface app-section h-100">
      <div class="app-section-head">
        <span class="app-eyebrow">
          <app-icon name="dashboard" size="14" />
          <span>{{ 'Year-over-Year Progress' | translate }}</span>
        </span>
        <div class="app-segmented-nav app-segmented-sm">
          @for (opt of metricOptions; track opt.key) {
            <button
              class="app-seg-item"
              type="button"
              [class.active]="selectedMetric() === opt.key"
              (click)="selectedMetric.set(opt.key)"
            >
              {{ opt.label | translate }}
            </button>
          }
        </div>
      </div>
      <div style="position: relative; height: 260px; width: 100%">
        <canvas #chartCanvas></canvas>
      </div>
    </section>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class YearlyComparisonChart implements AfterViewInit, OnDestroy {
  private readonly chartCanvas = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');

  public readonly series = input.required<YearlyComparisonSeries[]>();
  public readonly preferredUnits = input<UserPreferredUnits>();

  public readonly selectedMetric = signal<YearlyMetric>('distance');
  public readonly metricOptions: { key: YearlyMetric; label: string }[] = [
    { key: 'distance', label: _('Distance') },
    { key: 'duration_seconds', label: _('Duration') },
    { key: 'up', label: _('Elevation') },
  ];

  private chart?: Chart<'line'>;

  public constructor() {
    effect(() => {
      this.series();
      this.selectedMetric();
      this.preferredUnits();
      if (this.chart) {
        this.updateChart();
      }
    });
  }

  public ngAfterViewInit(): void {
    const ctx = this.chartCanvas()?.nativeElement.getContext('2d');
    if (!ctx) {
      return;
    }

    const monthLabels = Array.from({ length: 12 }, (_unused, idx) =>
      new Date(2026, idx, 1).toLocaleDateString(undefined, { month: 'short' }),
    );

    this.chart = new Chart(ctx, {
      type: 'line',
      data: {
        labels: monthLabels,
        datasets: [],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        interaction: { mode: 'index', intersect: false },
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
              label: (ctxItem): string =>
                `${ctxItem.dataset.label}: ${this.formatValue(ctxItem.parsed.y ?? 0)}`,
            },
          },
        },
        scales: {
          x: { grid: { display: false } },
          y: {
            beginAtZero: true,
            ticks: {
              callback: (v): string => this.formatValue(Number(v)),
            },
          },
        },
      },
    });
    this.updateChart();
  }

  public ngOnDestroy(): void {
    this.chart?.destroy();
  }

  private updateChart(): void {
    if (!this.chart) {
      return;
    }

    const now = new Date();
    const currentYear = now.getFullYear();
    const currentMonth = now.getMonth() + 1;
    const metric = this.selectedMetric();
    const units = this.preferredUnits();
    const allSeries = this.series();

    const datasets: ChartDataset<'line', (number | null)[]>[] = allSeries.map((item, idx) => {
      const isCurrentYear = item.year === currentYear;
      const colorOffset = Math.max(0, YEAR_COLORS.length - allSeries.length);
      const color = YEAR_COLORS[Math.min(YEAR_COLORS.length - 1, idx + colorOffset)];

      let running = 0;
      const data: (number | null)[] = [];
      for (let m = 1; m <= 12; m++) {
        if (isCurrentYear && m > currentMonth) {
          data.push(null);
          continue;
        }
        const pt = item.months.find((x) => x.month === m);
        const raw = pt ? pt[metric] : 0;
        if (metric === 'distance') {
          running += convertDistance(raw, units?.distance ?? 'km') ?? 0;
        } else if (metric === 'up') {
          running += convertElevation(raw, units?.elevation ?? 'm');
        } else {
          running += raw;
        }
        data.push(running);
      }

      return {
        label: String(item.year),
        data,
        borderColor: color,
        backgroundColor: `${color}1f`,
        borderWidth: isCurrentYear ? 2.8 : 1.8,
        borderDash: isCurrentYear ? undefined : [5, 4],
        pointRadius: isCurrentYear ? 3 : 2,
        tension: 0.25,
      };
    });

    this.chart.data.datasets = datasets;
    this.chart.update();
  }

  private formatValue(val: number): string {
    const metric = this.selectedMetric();
    const units = this.preferredUnits();
    if (metric === 'distance') {
      return `${val.toFixed(0)} ${units?.distance ?? 'km'}`;
    }
    if (metric === 'up') {
      return `${Math.round(val)} ${units?.elevation ?? 'm'}`;
    }
    return formatCompactDuration(val, { showSecondsWhenShort: true });
  }
}

import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  effect,
  ElementRef,
  inject,
  input,
  OnDestroy,
  signal,
  viewChild,
} from '@angular/core';
import { BarController, BarElement, CategoryScale, Chart, LinearScale, Tooltip } from 'chart.js';
import { _, TranslatePipe, TranslateService } from '@ngx-translate/core';
import { AppIcon } from '../../../../core/components/app-icon/app-icon';
import { WeekdaySummary } from '../../../../core/types/statistics';
import { UserPreferredUnits } from '../../../../core/types/user';
import { convertDistance, formatCompactDuration } from '../../../../core/utils/formatters';

Chart.register(BarController, BarElement, CategoryScale, LinearScale, Tooltip);

type WeekdayMetric = 'duration_seconds' | 'distance' | 'workouts';

@Component({
  selector: 'app-weekday-distribution',
  imports: [AppIcon, TranslatePipe],
  template: `
    <section class="app-surface app-section h-100">
      <div class="app-section-head">
        <span class="app-eyebrow">
          <app-icon name="date" size="14" />
          <span>{{ 'Training by Weekday' | translate }}</span>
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
      <div style="position: relative; height: 220px; width: 100%">
        <canvas #chartCanvas></canvas>
      </div>
    </section>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WeekdayDistributionChart implements AfterViewInit, OnDestroy {
  private readonly chartCanvas = viewChild<ElementRef<HTMLCanvasElement>>('chartCanvas');
  private readonly translate = inject(TranslateService);

  public readonly weekdayTotals = input.required<WeekdaySummary[]>();
  public readonly preferredUnits = input<UserPreferredUnits>();

  public readonly selectedMetric = signal<WeekdayMetric>('duration_seconds');
  public readonly metricOptions: { key: WeekdayMetric; label: string }[] = [
    { key: 'duration_seconds', label: _('Duration') },
    { key: 'distance', label: _('Distance') },
    { key: 'workouts', label: _('Workouts') },
  ];

  private readonly dayLabels = [
    _('Mon'),
    _('Tue'),
    _('Wed'),
    _('Thu'),
    _('Fri'),
    _('Sat'),
    _('Sun'),
  ];

  private chart?: Chart<'bar'>;

  public constructor() {
    effect(() => {
      this.weekdayTotals();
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

    this.chart = new Chart(ctx, {
      type: 'bar',
      data: {
        labels: this.dayLabels.map((d) => this.translate.instant(d)),
        datasets: [
          {
            data: [],
            backgroundColor: 'rgba(250, 122, 28, 0.78)',
            hoverBackgroundColor: '#fa7a1c',
            borderRadius: 6,
            maxBarThickness: 32,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        plugins: {
          legend: { display: false },
          tooltip: {
            callbacks: {
              label: (context): string => this.formatValue(context.parsed.y ?? 0),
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
    const metric = this.selectedMetric();
    const distUnit = this.preferredUnits()?.distance ?? 'km';
    const totals = this.weekdayTotals();

    const values = [0, 1, 2, 3, 4, 5, 6].map((dayIdx) => {
      const item = totals.find((t) => t.weekday === dayIdx);
      if (!item) {
        return 0;
      }
      if (metric === 'distance') {
        return convertDistance(item.distance, distUnit) ?? 0;
      }
      return item[metric];
    });

    this.chart.data.datasets[0].data = values;
    this.chart.update();
  }

  private formatValue(val: number): string {
    const metric = this.selectedMetric();
    if (metric === 'duration_seconds') {
      return formatCompactDuration(val, { showSecondsWhenShort: true });
    }
    if (metric === 'distance') {
      return `${val.toFixed(1)} ${this.preferredUnits()?.distance ?? 'km'}`;
    }
    return `${Math.round(val)}`;
  }
}
